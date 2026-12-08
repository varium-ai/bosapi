package migrations

import (
	"strings"
	"testing"
)

func TestUsageObservationMigrationPreservesUnknownHistoryAndViews(t *testing.T) {
	raw, err := Files.ReadFile("044_usage_observation.sql")
	if err != nil {
		t.Fatal(err)
	}
	up := string(raw)
	downRaw, err := Files.ReadFile("044_usage_observation.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	down := string(downRaw)
	for _, table := range []string{"usage_logs", "usage_logs_v2", "gateway_quota_retries"} {
		if !strings.Contains(up, "ALTER TABLE "+table+"\n") || !strings.Contains(down, "ALTER TABLE "+table+" DROP COLUMN usage_status") {
			t.Fatalf("missing migration/rollback: %s", table)
		}
	}
	if strings.Count(up, "DEFAULT 'unknown'") != 3 || strings.Contains(up, "UPDATE usage_logs") {
		t.Fatal("historical cache observation must remain unknown")
	}
	for _, view := range []string{"usage_logs_read", "usage_logs_pending"} {
		if !strings.Contains(up, "CREATE OR REPLACE VIEW "+view) || !strings.Contains(down, "CREATE OR REPLACE VIEW "+view) {
			t.Fatalf("missing view: %s", view)
		}
	}
	if strings.Count(up, "rollup_applied, usage_status, cache_read_observed, cache_write_observed, usage_error") != 4 {
		t.Fatal("both branches of both views must retain observations")
	}
	if strings.Index(down, "CREATE OR REPLACE VIEW") > strings.Index(down, "DROP COLUMN") {
		t.Fatal("rollback must replace views before dropping their columns")
	}
}
