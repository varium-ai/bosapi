CREATE OR REPLACE VIEW usage_logs_read AS
SELECT id, request_id, usage_id, user_id, organization_id, api_key_id, model, upstream_model, endpoint, status_code, error_code,
  input_tokens, cache_read_tokens, cache_write_tokens, cache_read_cost_amount, cache_write_cost_amount,
  output_tokens, total_tokens, cost_amount, client_ip, is_stream, duration_ms, first_token_ms, created_at, rollup_applied
FROM usage_logs_v2
UNION ALL
SELECT id, request_id, usage_id, user_id, organization_id, api_key_id, model, upstream_model, endpoint, status_code, error_code,
  input_tokens, cache_read_tokens, cache_write_tokens, cache_read_cost_amount, cache_write_cost_amount,
  output_tokens, total_tokens, cost_amount, client_ip, is_stream, duration_ms, first_token_ms, created_at, rollup_applied
FROM usage_logs;

CREATE OR REPLACE VIEW usage_logs_pending AS
SELECT id, request_id, usage_id, user_id, organization_id, api_key_id, model, upstream_model, endpoint, status_code, error_code,
  input_tokens, cache_read_tokens, cache_write_tokens, cache_read_cost_amount, cache_write_cost_amount,
  output_tokens, total_tokens, cost_amount, client_ip, is_stream, duration_ms, first_token_ms, created_at, rollup_applied
FROM usage_logs_v2
WHERE rollup_applied = 0
UNION ALL
SELECT id, request_id, usage_id, user_id, organization_id, api_key_id, model, upstream_model, endpoint, status_code, error_code,
  input_tokens, cache_read_tokens, cache_write_tokens, cache_read_cost_amount, cache_write_cost_amount,
  output_tokens, total_tokens, cost_amount, client_ip, is_stream, duration_ms, first_token_ms, created_at, rollup_applied
FROM usage_logs
WHERE rollup_applied = 0;

ALTER TABLE gateway_quota_retries DROP COLUMN usage_status, DROP COLUMN cache_read_observed, DROP COLUMN cache_write_observed, DROP COLUMN usage_error;
ALTER TABLE usage_logs_v2 DROP COLUMN usage_status, DROP COLUMN cache_read_observed, DROP COLUMN cache_write_observed, DROP COLUMN usage_error;
ALTER TABLE usage_logs DROP COLUMN usage_status, DROP COLUMN cache_read_observed, DROP COLUMN cache_write_observed, DROP COLUMN usage_error;
