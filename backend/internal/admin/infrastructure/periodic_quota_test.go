package infrastructure

import (
	"context"
	"database/sql/driver"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func TestResetPeriodicQuotaScopedUpdate(t *testing.T) {
	for _, tt := range []struct {
		name     string
		key, org uint64
		period   string
		rows     int64
		missing  bool
	}{
		{"single scoped key all", 7, 3, "all", 1, false},
		{"single scoped key daily", 7, 3, "daily", 1, false},
		{"single scoped key weekly", 7, 3, "weekly", 1, false},
		{"single scoped key monthly", 7, 3, "monthly", 1, false},
		{"all organization keys", 0, 3, "all", 42, false},
		{"platform single", 7, 0, "daily", 1, false},
		{"foreign or deleted key", 7, 3, "daily", 0, true},
		{"empty organization", 0, 3, "weekly", 0, false},
	} {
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
			at := time.Date(2026, 12, 7, 12, 0, 0, 123456789, time.UTC)
			ts := at.Truncate(time.Millisecond)

			var setClause string
			var args []driver.Value
			switch tt.period {
			case "daily":
				setClause = "`daily_quota_reset_at`=?,`updated_at`=?"
				args = []driver.Value{ts, sqlmock.AnyArg(), "deleted"}
			case "weekly":
				setClause = "`weekly_quota_reset_at`=?,`updated_at`=?"
				args = []driver.Value{ts, sqlmock.AnyArg(), "deleted"}
			case "monthly":
				setClause = "`monthly_quota_reset_at`=?,`updated_at`=?"
				args = []driver.Value{ts, sqlmock.AnyArg(), "deleted"}
			default:
				setClause = "`daily_quota_reset_at`=?,`monthly_quota_reset_at`=?,`quota_reset_start_at`=?,`weekly_quota_reset_at`=?,`updated_at`=?"
				args = []driver.Value{nil, nil, ts, nil, sqlmock.AnyArg(), "deleted"}
			}
			query := "UPDATE `api_keys` SET " + setClause + " WHERE status <> ?"
			if tt.key > 0 {
				query += " AND id = ?"
				args = append(args, tt.key)
			}
			if tt.org > 0 {
				query += " AND organization_id = ?"
				args = append(args, tt.org)
			}

			mock.ExpectBegin()
			expectation := mock.ExpectExec(regexp.QuoteMeta(query)).WithArgs(args...)
			expectation.WillReturnResult(sqlmock.NewResult(0, tt.rows))
			mock.ExpectCommit()

			count, err := NewAdminKeyRepository(db).ResetPeriodicQuota(context.Background(), tt.key, tt.org, tt.period, at)
			if tt.missing {
				if err != gorm.ErrRecordNotFound {
					t.Fatalf("error=%v", err)
				}
			} else if err != nil || count != tt.rows {
				t.Fatalf("count=%d err=%v", count, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestResetPeriodicQuotaRejectsUnscopedBulkUpdate(t *testing.T) {
	// A nil database proves rejection occurs before touching any rows.
	if _, err := NewAdminKeyRepository(nil).ResetPeriodicQuota(context.Background(), 0, 0, "all", time.Now()); err != gorm.ErrInvalidData {
		t.Fatalf("err=%v", err)
	}
	if _, err := NewAdminKeyRepository(nil).ResetPeriodicQuota(context.Background(), 7, 3, "yearly", time.Now()); err != gorm.ErrInvalidData {
		t.Fatalf("invalid period err=%v", err)
	}
}

func TestResetOwnPeriodicQuotaAtomicallyChecksScopePermissionAndLimits(t *testing.T) {
	for _, period := range []string{"daily", "weekly", "monthly"} {
		for _, rows := range []int64{0, 1} {
			t.Run(period+string(rune('0'+rows)), func(t *testing.T) {
				sqlDB, mock, err := sqlmock.New()
				if err != nil {
					t.Fatal(err)
				}
				defer sqlDB.Close()
				db, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}), &gorm.Config{DisableAutomaticPing: true})
				if err != nil {
					t.Fatal(err)
				}
				at := time.Now().UTC()
				query := "UPDATE `api_keys` SET `" + period + "_quota_reset_at`=?,`updated_at`=? WHERE (id = ? AND organization_id = ? AND status = ? AND (expires_at IS NULL OR expires_at > ?)) AND " + period + "_quota_self_reset_enabled = ? AND ((" + period + "_quota_tokens IS NOT NULL OR " + period + "_quota_amount IS NOT NULL)) AND (EXISTS (SELECT 1 FROM organizations WHERE organizations.id = api_keys.organization_id AND organizations.status = ?))"
				mock.ExpectBegin()
				mock.ExpectExec(regexp.QuoteMeta(query)).WithArgs(at.Truncate(time.Millisecond), sqlmock.AnyArg(), 7, 3, "active", at, true, "active").WillReturnResult(sqlmock.NewResult(0, rows))
				mock.ExpectCommit()
				allowed, err := NewAdminKeyRepository(db).ResetOwnPeriodicQuota(context.Background(), 7, 3, period, at)
				if err != nil || allowed != (rows == 1) {
					t.Fatalf("allowed=%v err=%v", allowed, err)
				}
				if err := mock.ExpectationsWereMet(); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestResetOwnPeriodicQuotaRejectsInvalidScopeAndInjection(t *testing.T) {
	for _, test := range []struct {
		id, org uint64
		period  string
	}{{0, 3, "daily"}, {7, 0, "weekly"}, {7, 3, "all"}, {7, 3, "daily; DROP TABLE api_keys"}} {
		if _, err := NewAdminKeyRepository(nil).ResetOwnPeriodicQuota(context.Background(), test.id, test.org, test.period, time.Now()); err != gorm.ErrInvalidData {
			t.Fatalf("err=%v", err)
		}
	}
}
