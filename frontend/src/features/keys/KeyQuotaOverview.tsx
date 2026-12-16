import type { ReactNode } from 'react';
import { Popover, Progress, Typography } from 'antd';
import { useI18n } from '../../i18n';
import type { KeyQuotaData } from './KeyQuotaTable';
import {
  displayUsageRecord,
  quotaFields,
  quotaProgressColor,
  quotaResetAt,
  usageNumber,
} from './usagePresentation';
import './keyQuotaOverview.css';

export function KeyQuotaOverview({
  data,
  renderPeriodAction,
}: {
  data: KeyQuotaData;
  renderPeriodAction?: (period: 'daily' | 'weekly' | 'monthly') => ReactNode;
}) {
  const { t, formatCurrency, formatTokens, formatDateTime } = useI18n();
  const record = displayUsageRecord(data);
  return (
    <div className="key-quota-overview">
      {(['daily', 'weekly', 'monthly', 'total'] as const).map(period => {
        const hasLimit = (['amount', 'tokens'] as const).some(
          unit => record[quotaFields(period, unit).limit] != null,
        );
        const resetAt = hasLimit && period !== 'total' ? quotaResetAt(data, period) : null;
        return (
          <section className="key-quota-period" key={period}>
            <div className="key-quota-period-heading">
              <Typography.Title level={5}>{t(`keys.period_badge_${period}`)}</Typography.Title>
              {period !== 'total' && renderPeriodAction?.(period)}
            </div>
            <div className="key-quota-meters">
              {(['amount', 'tokens'] as const).map(unit => {
                const fields = quotaFields(period, unit);
                const limit = usageNumber(record[fields.limit]);
                const used = usageNumber(record[fields.used]);
                const remaining =
                  limit === null || used === null ? null : Math.max(0, limit - used);
                const percent =
                  limit === null || used === null
                    ? null
                    : limit === 0
                      ? 100
                      : Math.min(100, (used / limit) * 100);
                const remainingPercent =
                  remaining === null || limit === null
                    ? null
                    : limit === 0
                      ? 0
                      : (remaining / limit) * 100;
                const formatValue = (value: number | null) =>
                  value === null
                    ? t('keys.quota_usage_unavailable')
                    : unit === 'amount'
                      ? formatCurrency(value, { decimals: 2, minDecimals: 2 })
                      : formatTokens(value);
                const label = unit === 'amount' ? t('keys.usage_amount') : 'Token';
                const formatRemainingPercent = () =>
                  remainingPercent === null ? '—' : `${Number(remainingPercent.toFixed(1))}%`;
                const strokeColor = quotaProgressColor(percent);
                const details = (
                  <dl>
                    <div>
                      <dt>{t('keys.quota_used')}</dt>
                      <dd>{formatValue(used)}</dd>
                    </div>
                    <div>
                      <dt>{t('keys.quota_remaining')}</dt>
                      <dd>{limit === null ? t('keys.unlimited') : formatValue(remaining)}</dd>
                    </div>
                    <div>
                      <dt>{t(unit === 'amount' ? 'keys.limit_amount' : 'keys.limit_tokens')}</dt>
                      <dd>{limit === null ? t('keys.unlimited') : formatValue(limit)}</dd>
                    </div>
                  </dl>
                );
                if (unit === 'tokens') {
                  const progressLabel =
                    limit === null ? t('keys.unlimited') : formatRemainingPercent();
                  return (
                    <div className="key-quota-token" key={unit}>
                      <Typography.Text strong>
                        {label} · {t('keys.quota_remaining')}
                      </Typography.Text>
                      <Popover
                        title={label}
                        content={
                          <div className="key-quota-values key-quota-token-details">{details}</div>
                        }
                        trigger={['hover', 'focus']}
                      >
                        <div
                          className="key-quota-token-progress"
                          tabIndex={0}
                          role="img"
                          aria-label={`${label} ${t('keys.quota_remaining')}: ${progressLabel}`}
                        >
                          <Progress
                            type="line"
                            percent={remainingPercent ?? 0}
                            status={percent !== null && percent >= 100 ? 'exception' : 'normal'}
                            strokeColor={strokeColor}
                            format={() => progressLabel}
                          />
                        </div>
                      </Popover>
                    </div>
                  );
                }
                return (
                  <div className="key-quota-meter" key={unit}>
                    {limit !== null && (
                      <div
                        role="img"
                        aria-label={`${label}: ${t('keys.quota_used')} ${formatValue(used)}, ${t('keys.quota_remaining')} ${formatValue(remaining)}`}
                      >
                        <Progress
                          type="circle"
                          size={96}
                          percent={remainingPercent ?? 0}
                          status={percent !== null && percent >= 100 ? 'exception' : 'normal'}
                          strokeColor={strokeColor}
                          format={() => (
                            <span className="key-quota-remaining-label">
                              <span>{t('keys.quota_remaining')}</span>
                              <span>{formatRemainingPercent()}</span>
                            </span>
                          )}
                        />
                      </div>
                    )}
                    <div className="key-quota-values">
                      <Typography.Text strong>{label}</Typography.Text>
                      {details}
                    </div>
                  </div>
                );
              })}
            </div>
            {hasLimit && (
              <Typography.Text type="secondary" className="key-quota-reset">
                {resetAt ? (
                  <>
                    {t('keys.quota_reset_at')}:{' '}
                    <time dateTime={resetAt.toISOString()}>{formatDateTime(resetAt)}</time>
                  </>
                ) : (
                  t('keys.quota_no_reset')
                )}
              </Typography.Text>
            )}
          </section>
        );
      })}
    </div>
  );
}
