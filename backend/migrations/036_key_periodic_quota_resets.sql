-- Independent per-period quota reset anchors allow resetting daily, weekly,
-- or monthly key usage without disturbing the other periodic cycles.
ALTER TABLE api_keys
    ADD COLUMN daily_quota_reset_at datetime(3) null,
    ADD COLUMN weekly_quota_reset_at datetime(3) null,
    ADD COLUMN monthly_quota_reset_at datetime(3) null;
