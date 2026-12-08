package infrastructure

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"bosapi/backend/internal/user/domain"
)

func TestUpdateAdminKeyClearsSinglePeriodOverridesWhenRequestedOrSharedAnchorChanges(t *testing.T) {
	oldStart := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	newStart := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name           string
		existing       *time.Time
		next           *time.Time
		expectClearAll bool
		useCalendar    bool
	}{
		{"unchanged nil preserves overrides", nil, nil, false, false},
		{"unchanged timestamp preserves overrides", &oldStart, &oldStart, false, false},
		{"set shared anchor clears overrides", nil, &newStart, true, false},
		{"change shared anchor clears overrides", &oldStart, &newStart, true, false},
		{"clear shared anchor clears overrides", &oldStart, nil, true, false},
		{"explicit calendar with nil shared anchor clears overrides", nil, nil, true, true},
		{"explicit calendar with shared anchor clears overrides", &oldStart, nil, true, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sqlDB, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer sqlDB.Close()
			db, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}), &gorm.Config{DisableAutomaticPing: true})
			if err != nil {
				t.Fatal(err)
			}

			mock.ExpectBegin()
			rows := sqlmock.NewRows([]string{"id", "organization_id", "status", "quota_reset_start_at", "daily_quota_reset_at", "weekly_quota_reset_at", "monthly_quota_reset_at"}).
				AddRow(uint64(7), uint64(3), "active", tt.existing, &newStart, &newStart, &newStart)
			mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `api_keys` WHERE (id = ? AND status <> ?) AND organization_id = ? ORDER BY `api_keys`.`id` LIMIT ? FOR UPDATE")).
				WithArgs(uint64(7), "deleted", uint64(3), 1).
				WillReturnRows(rows)

			if tt.expectClearAll {
				mock.ExpectExec(regexp.QuoteMeta("UPDATE `api_keys` SET `daily_quota_reset_at`=?,`monthly_quota_reset_at`=?,`name`=?,`quota_reset_start_at`=?,`weekly_quota_reset_at`=?,`updated_at`=? WHERE `id` = ?")).
					WithArgs(nil, nil, "renamed", tt.next, nil, sqlmock.AnyArg(), uint64(7)).
					WillReturnResult(sqlmock.NewResult(0, 1))
			} else {
				mock.ExpectExec(regexp.QuoteMeta("UPDATE `api_keys` SET `name`=?,`quota_reset_start_at`=?,`updated_at`=? WHERE `id` = ?")).
					WithArgs("renamed", tt.next, sqlmock.AnyArg(), uint64(7)).
					WillReturnResult(sqlmock.NewResult(0, 1))
			}
			mock.ExpectCommit()

			updates := map[string]any{
				"name":                 "renamed",
				"quota_reset_start_at": tt.next,
			}
			if tt.useCalendar {
				updates["use_calendar_quota_cycles"] = true
			}
			if err := NewKeyRepository(db).UpdateAdminKey(context.Background(), 7, 3, updates); err != nil {
				t.Fatalf("UpdateAdminKey failed: %v", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestPopulatePeriodicUsageSkipsCalendarQueryForCustomAnchorKeys(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}), &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC)
	dailyReset := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)

	// Only one query (customPeriodicUsageQueryScoped) should be issued;
	// natural-calendar periodicUsageQuery must be skipped.
	mock.ExpectQuery("SELECT \\* FROM .*AS quota_usage").
		WillReturnRows(sqlmock.NewRows([]string{"period", "tokens", "amount"}).
			AddRow(0, int64(10), 0.1).
			AddRow(1, int64(20), 0.2).
			AddRow(2, int64(30), 0.3))

	keys := []domain.APIKey{{ID: 7, DailyQuotaResetAt: &dailyReset}}
	if err := NewKeyRepository(db).populatePeriodicUsageAt(context.Background(), keys, now); err != nil {
		t.Fatalf("populatePeriodicUsageAt failed: %v", err)
	}
	if keys[0].DailyUsedTokens != 10 || keys[0].WeeklyUsedTokens != 20 || keys[0].MonthlyUsedTokens != 30 {
		t.Fatalf("unexpected usage: %+v", keys[0])
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestPopulateCustomPeriodicUsageBatchesSharedResetWindow(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}), &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC)
	sharedReset := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)

	// Three keys sharing the same reset anchor (e.g. after organization bulk reset)
	// must be fetched in a single batched GROUP BY query instead of N queries.
	mock.ExpectQuery("SELECT \\* FROM .*GROUP BY `entity_id`.*AS quota_usage").
		WillReturnRows(sqlmock.NewRows([]string{"entity_id", "period", "tokens", "amount"}).
			AddRow(uint64(1), 0, int64(100), 1.25).
			AddRow(uint64(1), 1, int64(200), 2.50).
			AddRow(uint64(2), 2, int64(300), 3.75))

	keys := []domain.APIKey{
		{ID: 1, QuotaResetStartAt: &sharedReset, DailyUsedTokens: 999},
		{ID: 2, QuotaResetStartAt: &sharedReset, DailyUsedTokens: 999},
		{ID: 3, QuotaResetStartAt: &sharedReset, DailyUsedTokens: 999, MonthlyUsedAmount: 9.9},
	}
	if err := NewKeyRepository(db).populatePeriodicUsageAt(context.Background(), keys, now); err != nil {
		t.Fatalf("populatePeriodicUsageAt failed: %v", err)
	}
	if keys[0].DailyUsedTokens != 100 || keys[0].WeeklyUsedTokens != 200 || keys[0].MonthlyUsedTokens != 0 {
		t.Fatalf("key 1 usage=%+v", keys[0])
	}
	if keys[1].DailyUsedTokens != 0 || keys[1].MonthlyUsedTokens != 300 || keys[1].MonthlyUsedAmount != 3.75 {
		t.Fatalf("key 2 usage=%+v", keys[1])
	}
	// Key 3 had no rows in the reset window; stale cached values must be zeroed.
	if keys[2].DailyUsedTokens != 0 || keys[2].MonthlyUsedAmount != 0 {
		t.Fatalf("key 3 stale usage not cleared: %+v", keys[2])
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestPopulateCustomPeriodicUsageBatchesMixedPerPeriodOverridesInOneQuery(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}), &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC)
	shared := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	dailyA := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	dailyB := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)

	// Keys 1 and 2 have different daily overrides but share weekly/monthly windows.
	// They must still be resolved in a single batched query (4 branches: dailyA, weekly, monthly, dailyB).
	mock.ExpectQuery("SELECT \\* FROM .*GROUP BY `entity_id`.*AS quota_usage").
		WillReturnRows(sqlmock.NewRows([]string{"entity_id", "period", "tokens", "amount"}).
			AddRow(uint64(1), 0, int64(11), 0.11).
			AddRow(uint64(1), 1, int64(100), 1.0).
			AddRow(uint64(1), 2, int64(1000), 10.0).
			AddRow(uint64(2), 0, int64(22), 0.22).
			AddRow(uint64(2), 1, int64(200), 2.0).
			AddRow(uint64(2), 2, int64(2000), 20.0))

	keys := []domain.APIKey{
		{ID: 1, QuotaResetStartAt: &shared, DailyQuotaResetAt: &dailyA},
		{ID: 2, QuotaResetStartAt: &shared, DailyQuotaResetAt: &dailyB},
	}
	if err := NewKeyRepository(db).populatePeriodicUsageAt(context.Background(), keys, now); err != nil {
		t.Fatalf("populatePeriodicUsageAt failed: %v", err)
	}
	if keys[0].DailyUsedTokens != 11 || keys[0].WeeklyUsedTokens != 100 || keys[0].MonthlyUsedTokens != 1000 {
		t.Fatalf("key 1 usage=%+v", keys[0])
	}
	if keys[1].DailyUsedTokens != 22 || keys[1].WeeklyUsedTokens != 200 || keys[1].MonthlyUsedTokens != 2000 {
		t.Fatalf("key 2 usage=%+v", keys[1])
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
