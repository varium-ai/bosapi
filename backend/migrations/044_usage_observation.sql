-- Unknown historical observations must not be interpreted as measured zero cache usage.
ALTER TABLE usage_logs
 ADD COLUMN usage_status varchar(16) NOT NULL DEFAULT 'unknown',
 ADD COLUMN cache_read_observed boolean NOT NULL DEFAULT false,
 ADD COLUMN cache_write_observed boolean NOT NULL DEFAULT false,
 ADD COLUMN usage_error varchar(64) NOT NULL DEFAULT '',
 ALGORITHM=INSTANT;

ALTER TABLE usage_logs_v2
 ADD COLUMN usage_status varchar(16) NOT NULL DEFAULT 'unknown',
 ADD COLUMN cache_read_observed boolean NOT NULL DEFAULT false,
 ADD COLUMN cache_write_observed boolean NOT NULL DEFAULT false,
 ADD COLUMN usage_error varchar(64) NOT NULL DEFAULT '',
 ALGORITHM=INSTANT;

ALTER TABLE gateway_quota_retries
 ADD COLUMN usage_status varchar(16) NOT NULL DEFAULT 'unknown',
 ADD COLUMN cache_read_observed boolean NOT NULL DEFAULT false,
 ADD COLUMN cache_write_observed boolean NOT NULL DEFAULT false,
 ADD COLUMN usage_error varchar(64) NOT NULL DEFAULT '',
 ALGORITHM=INSTANT;

CREATE OR REPLACE VIEW usage_logs_read AS
SELECT id, request_id, usage_id, user_id, organization_id, api_key_id, model, upstream_model, endpoint, status_code, error_code,
  input_tokens, cache_read_tokens, cache_write_tokens, cache_read_cost_amount, cache_write_cost_amount,
  output_tokens, total_tokens, cost_amount, client_ip, is_stream, duration_ms, first_token_ms, created_at, rollup_applied, usage_status, cache_read_observed, cache_write_observed, usage_error
FROM usage_logs_v2
UNION ALL
SELECT id, request_id, usage_id, user_id, organization_id, api_key_id, model, upstream_model, endpoint, status_code, error_code,
  input_tokens, cache_read_tokens, cache_write_tokens, cache_read_cost_amount, cache_write_cost_amount,
  output_tokens, total_tokens, cost_amount, client_ip, is_stream, duration_ms, first_token_ms, created_at, rollup_applied, usage_status, cache_read_observed, cache_write_observed, usage_error
FROM usage_logs;

CREATE OR REPLACE VIEW usage_logs_pending AS
SELECT id, request_id, usage_id, user_id, organization_id, api_key_id, model, upstream_model, endpoint, status_code, error_code,
  input_tokens, cache_read_tokens, cache_write_tokens, cache_read_cost_amount, cache_write_cost_amount,
  output_tokens, total_tokens, cost_amount, client_ip, is_stream, duration_ms, first_token_ms, created_at, rollup_applied, usage_status, cache_read_observed, cache_write_observed, usage_error
FROM usage_logs_v2
WHERE rollup_applied = 0
UNION ALL
SELECT id, request_id, usage_id, user_id, organization_id, api_key_id, model, upstream_model, endpoint, status_code, error_code,
  input_tokens, cache_read_tokens, cache_write_tokens, cache_read_cost_amount, cache_write_cost_amount,
  output_tokens, total_tokens, cost_amount, client_ip, is_stream, duration_ms, first_token_ms, created_at, rollup_applied, usage_status, cache_read_observed, cache_write_observed, usage_error
FROM usage_logs
WHERE rollup_applied = 0;

