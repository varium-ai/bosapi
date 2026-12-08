package infrastructure

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"bosapi/backend/internal/admin/domain"
	"bosapi/backend/internal/platform/snapshot"
	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func TestUsageSnapshotSourceFreshnessAndTenantScope(t *testing.T) {
	conn, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: conn, SkipInitializeWithVersion: true}), &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	repo := NewPreaggregatedAdminUsageRepository(db)
	repo.materializedOnly = true
	oldest := time.Now().UTC().Add(-5 * time.Minute).Truncate(time.Microsecond)
	unrelated := oldest.Add(-time.Minute)
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT .* FROM usage_logs FORCE INDEX").WillReturnRows(sqlmock.NewRows([]string{"created_at", "organization_id", "api_key_id", "model"}).AddRow(oldest, 9, 7, "model").AddRow(unrelated, 10, 8, "other"))
	mock.ExpectQuery("SELECT .* FROM usage_logs_v2 FORCE INDEX").WillReturnRows(sqlmock.NewRows([]string{"created_at", "organization_id", "api_key_id", "model"}))
	mock.ExpectCommit()
	raw, until, err := repo.loadUsageSnapshot(context.Background(), domain.AdminUsageFilter{OrganizationID: 9}, func(domain.AdminUsageRepository) (any, error) {
		return []domain.AdminUsagePoint{{InputTokens: 100, CacheReadTokens: 90}}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	metadata := &domain.UsageSnapshotMetadata{}
	payload, err := usageSnapshotPayload(snapshot.Value{Data: raw}, metadata)
	if err != nil {
		t.Fatal(err)
	}
	var points []domain.AdminUsagePoint
	if err := json.Unmarshal(payload, &points); err != nil {
		t.Fatal(err)
	}
	if len(points) != 1 || metadata.SourceMode != "materialized_rollups" || metadata.PendingRecords != 1 || metadata.OldestPendingAt == nil || !metadata.OldestPendingAt.Equal(oldest) || metadata.BusinessTimezone != "UTC" {
		t.Fatalf("metadata=%+v points=%+v", metadata, points)
	}
	if !until.Equal(unrelated.Add(adminUsageCacheTTL)) {
		t.Fatalf("global backlog no longer bounds validity: %v", until)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
