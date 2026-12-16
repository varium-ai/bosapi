ALTER TABLE api_keys
    ADD COLUMN daily_quota_self_reset_enabled boolean NOT NULL DEFAULT false,
    ADD COLUMN weekly_quota_self_reset_enabled boolean NOT NULL DEFAULT false,
    ADD COLUMN monthly_quota_self_reset_enabled boolean NOT NULL DEFAULT false;
