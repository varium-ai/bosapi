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

func TestUpdateAdminKeyClearsSinglePeriodOverridesOnlyWhenSharedAnchorChanges(t *testing.T) {
	oldStart := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	newStart := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name           string
		existing       *time.Time
		next           *time.Time
		expectClearAll bool
	}{
		{"unchanged nil preserves overrides", nil, nil, false},
		{"unchanged timestamp preserves overrides", &oldStart, &oldStart, false},
		{"set shared anchor clears overrides", nil, &newStart, true},
		{"change shared anchor clears overrides", &oldStart, &newStart, true},
		{"clear shared anchor clears overrides", &oldStart, nil, true},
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
			rows := sqlmock.NewRows([]string{"id", "organization_id", "status", "quota_reset_start_at"}).
				AddRow(uint64(7), uint64(3), "active", tt.existing)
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
