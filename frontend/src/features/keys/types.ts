import type { KeyTemplateSettings } from './templateSettings';
import type { UsageRecord } from './usagePresentation';

export interface APIKeyRecord extends Partial<KeyTemplateSettings>, UsageRecord {
  id: number;
  name: string;
  status: string;
  organization_id: number;
  security_inspection_upstream_enabled?: boolean;
  security_inspection_downstream_enabled?: boolean;
  org_id?: number;
  key_prefix?: string;
  key_suffix?: string;
  masked_key?: string;
  daily_quota_reset_at?: string | null;
  weekly_quota_reset_at?: string | null;
  monthly_quota_reset_at?: string | null;
}

export interface APIKeyFormValues extends Partial<KeyTemplateSettings> {
  name: string;
  status?: string;
  api_key?: string;
  use_calendar_quota_cycles?: boolean;
  security_inspection_upstream_enabled?: boolean;
  security_inspection_downstream_enabled?: boolean;
  quota_5h?: number | null;
  quota_1d?: number | null;
  quota_7d?: number | null;
  quota_5h_amount?: number | null;
  quota_1d_amount?: number | null;
  quota_7d_amount?: number | null;
  rate_limit_qps?: number;
}
