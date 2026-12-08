package migrations

import "testing"

func TestUsageObservationMigrationMySQL(t *testing.T) {
	conn, ctx := legacyBindingsTestDatabase(t)
	apply := func(name string) {
		t.Helper()
		script, err := Files.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := conn.ExecContext(ctx, string(script)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	for _, name := range []string{"001_initial_schema.sql", "004_usage_error_code.sql", "015_usage_first_token.sql", "017_usage_daily_rollups.sql", "020_key_usage_covering_index.sql", "023_usage_log_transition.sql", "024_cache_usage.sql", "029_gateway_quota_retries.sql"} {
		apply(name)
	}
	insert := `INSERT INTO usage_logs (request_id,usage_id,organization_id,api_key_id,model,endpoint,status_code,input_tokens,output_tokens,total_tokens,cost_amount,created_at) VALUES (?, 'usage',2,7,'model','responses',200,10,1,11,0,UTC_TIMESTAMP())`
	if _, err := conn.ExecContext(ctx, insert, "historical"); err != nil {
		t.Fatal(err)
	}
	apply("044_usage_observation.sql")
	// Rolling-upgrade writers that omit the new fields still insert unknown usage.
	if _, err := conn.ExecContext(ctx, insert, "old_writer"); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"historical", "old_writer"} {
		var status string
		var read, write bool
		if err := conn.QueryRowContext(ctx, "SELECT usage_status,cache_read_observed,cache_write_observed FROM usage_logs_read WHERE request_id=?", id).Scan(&status, &read, &write); err != nil || status != "unknown" || read || write {
			t.Fatalf("%s: status=%s read=%t write=%t err=%v", id, status, read, write, err)
		}
	}
	if _, err := conn.ExecContext(ctx, `INSERT INTO usage_logs_v2 (id,request_id,usage_id,organization_id,api_key_id,model,endpoint,status_code,input_tokens,output_tokens,total_tokens,cost_amount,created_at,usage_status,cache_read_observed,cache_write_observed) VALUES (999,'measured_zero','usage',2,7,'model','responses',200,10,1,11,0,UTC_TIMESTAMP(),'observed',true,true)`); err != nil {
		t.Fatal(err)
	}
	var status string
	var read, write bool
	if err := conn.QueryRowContext(ctx, "SELECT usage_status,cache_read_observed,cache_write_observed FROM usage_logs_pending WHERE request_id='measured_zero'").Scan(&status, &read, &write); err != nil || status != "observed" || !read || !write {
		t.Fatalf("measured zero: status=%s read=%t write=%t err=%v", status, read, write, err)
	}
	apply("044_usage_observation.down.sql")
	var rows, tokens int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*),SUM(total_tokens) FROM usage_logs_read").Scan(&rows, &tokens); err != nil || rows != 3 || tokens != 33 {
		t.Fatalf("rollback changed ledger: rows=%d tokens=%d err=%v", rows, tokens, err)
	}
}
