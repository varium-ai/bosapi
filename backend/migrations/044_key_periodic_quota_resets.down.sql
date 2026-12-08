ALTER TABLE api_keys
    DROP COLUMN monthly_quota_reset_at,
    DROP COLUMN weekly_quota_reset_at,
    DROP COLUMN daily_quota_reset_at;
