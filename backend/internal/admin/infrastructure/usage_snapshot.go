package infrastructure

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"bosapi/backend/internal/admin/domain"
	"gorm.io/gorm"
)

type usageSnapshotSource struct {
	Mode             string     `json:"source_mode"`
	PendingRecords   int        `json:"pending_records"`
	PendingSaturated bool       `json:"pending_saturated"`
	OldestPendingAt  *time.Time `json:"oldest_pending_at,omitempty"`
}
type usageSnapshotEnvelope struct {
	Payload json.RawMessage     `json:"payload"`
	Source  usageSnapshotSource `json:"source"`
}

// Pending probes and summaries share one repeatable-read snapshot. Limit each
// physical pending branch; a saturated probe makes freshness unknown instead of
// reporting a false high-water mark. No all-history COUNT runs on this path.
func (r *AdminUsageRepository) loadUsageSnapshot(ctx context.Context, filter domain.AdminUsageFilter, load func(domain.AdminUsageRepository) (any, error)) (json.RawMessage, time.Time, error) {
	var data json.RawMessage
	now := time.Now()
	validUntil := now.Add(adminUsageCacheTTL)
	sourceInfo := usageSnapshotSource{Mode: "ledger"}
	err := r.database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		source := *r
		source.database = tx
		if r.dailyRollups && supportsUsageRollups(filter) {
			sourceInfo.Mode = "rollups_with_pending"
		}
		if r.materializedOnly && supportsUsageRollups(filter) {
			sourceInfo.Mode = "materialized_rollups"
			for _, table := range []string{"usage_logs", "usage_logs_v2"} {
				var rows []struct {
					CreatedAt                time.Time
					OrganizationID, APIKeyID uint64
					Model                    string
				}
				if err := tx.Table(table + " FORCE INDEX (idx_usage_rollup_pending)").Select("created_at, organization_id, api_key_id, model").Where("rollup_applied = 0").Order("id").Limit(1001).Scan(&rows).Error; err != nil {
					return err
				}
				if len(rows) == 1001 {
					sourceInfo.PendingSaturated = true
					validUntil = now
					continue
				}
				for _, row := range rows {
					if deadline := row.CreatedAt.Add(adminUsageCacheTTL); deadline.Before(validUntil) {
						validUntil = deadline
					}
					// Global probes constrain validity; exported counters remain
					// within the authorized filter rather than leaking other tenants.
					if filter.OrganizationID > 0 && row.OrganizationID != filter.OrganizationID {
						continue
					}
					if filter.APIKeyID > 0 && row.APIKeyID != filter.APIKeyID {
						continue
					}
					if filter.Model != "" && row.Model != filter.Model {
						continue
					}
					if filter.From != nil && row.CreatedAt.Before(*filter.From) {
						continue
					}
					if filter.To != nil && !row.CreatedAt.Before(*filter.To) {
						continue
					}
					sourceInfo.PendingRecords++
					if sourceInfo.OldestPendingAt == nil || row.CreatedAt.Before(*sourceInfo.OldestPendingAt) {
						at := row.CreatedAt
						sourceInfo.OldestPendingAt = &at
					}
				}
			}
		}
		value, err := load(&source)
		if err != nil {
			return err
		}
		data, err = json.Marshal(value)
		return err
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, validUntil, err
	}
	envelope, err := json.Marshal(usageSnapshotEnvelope{Payload: data, Source: sourceInfo})
	return envelope, validUntil, err
}
