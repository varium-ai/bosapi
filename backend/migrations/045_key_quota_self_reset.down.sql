ALTER TABLE api_keys
    DROP COLUMN daily_quota_self_reset_enabled,
    DROP COLUMN weekly_quota_self_reset_enabled,
    DROP COLUMN monthly_quota_self_reset_enabled;
