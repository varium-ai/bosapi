import { Alert, Checkbox, Form, Switch } from 'antd';
import dayjs from 'dayjs';
import { KeyExpiryInput } from './KeyExpiryInput';
import { useI18n } from '../../i18n';

export interface PeriodQuotaResetOverrides {
  daily?: string | null;
  weekly?: string | null;
  monthly?: string | null;
}

function sameTimestamp(a?: string | null, b?: string | null): boolean {
  if (!a && !b) return true;
  if (!a || !b) return false;
  if (a === b) return true;
  const da = dayjs(a);
  const db = dayjs(b);
  return da.isValid() && db.isValid() && da.valueOf() === db.valueOf();
}

export function QuotaResetStartField({
  hasPeriodOverrides = false,
  periodOverrides,
  initialStart = null,
}: {
  hasPeriodOverrides?: boolean;
  periodOverrides?: PeriodQuotaResetOverrides;
  initialStart?: string | null;
}) {
  const { t } = useI18n();
  const form = Form.useFormInstance();
  const start = Form.useWatch('quota_reset_start_at', form);
  const useCalendar = Form.useWatch('use_calendar_quota_cycles', form);

  const activeOverrides = (['daily', 'weekly', 'monthly'] as const)
    .map(period => {
      const raw = periodOverrides?.[period];
      if (!raw) return null;
      const parsed = dayjs(raw);
      return {
        period,
        label: t(`keys.period_${period}`, period),
        formatted: parsed.isValid() ? parsed.format('YYYY-MM-DD HH:mm:ss') : raw,
      };
    })
    .filter(
      (
        item,
      ): item is { period: 'daily' | 'weekly' | 'monthly'; label: string; formatted: string } =>
        Boolean(item),
    );

  const effectiveHasOverrides = hasPeriodOverrides || activeOverrides.length > 0;
  const startChanged = !sameTimestamp(start, initialStart);
  const showingOverrides = effectiveHasOverrides && !useCalendar && !startChanged;
  const customEnabled = Boolean(start) || showingOverrides;

  return (
    <>
      <Form.Item name="use_calendar_quota_cycles" valuePropName="checked" hidden>
        <Checkbox />
      </Form.Item>
      <Form.Item label={t('keys.custom_quota_cycle', 'Custom quota cycle')}>
        <Switch
          checked={customEnabled}
          onChange={enabled => {
            form.setFieldValue('quota_reset_start_at', enabled ? new Date().toISOString() : null);
            form.setFieldValue('use_calendar_quota_cycles', !enabled);
          }}
        />
      </Form.Item>
      {showingOverrides && (
        <Alert
          type="info"
          showIcon
          style={{ marginBottom: 16 }}
          message={t('keys.period_overrides_active', 'Per-period quota reset anchors are active')}
          description={
            <>
              {activeOverrides.length > 0 && (
                <div>
                  {activeOverrides.map(item => `${item.label}: ${item.formatted}`).join(' · ')}
                </div>
              )}
              <div>
                {t(
                  'keys.period_overrides_help',
                  'Leave Cycle start time blank to keep these anchors, pick a time below to replace them with one shared cycle, or turn off Custom quota cycle to return to UTC calendar cycles.',
                )}
              </div>
            </>
          }
        />
      )}
      <Form.Item
        name="quota_reset_start_at"
        label={t('keys.quota_reset_start_at', 'Cycle start time')}
        extra={t(
          'keys.quota_cycle_help',
          'Default: UTC calendar. Custom cycles repeat every 24 hours, 7 days and 30 days from this time. Before the start time, periodic limits do not apply.',
        )}
      >
        <KeyExpiryInput
          disabled={!customEnabled}
          allowClear={false}
          placeholder={
            showingOverrides && !start
              ? t(
                  'keys.quota_reset_start_override_placeholder',
                  'Optional: pick a unified cycle start time',
                )
              : undefined
          }
        />
      </Form.Item>
    </>
  );
}
