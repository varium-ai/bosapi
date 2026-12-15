export type UsageRecord = Record<string, unknown>;
export const quotaPeriods = ['total', 'daily', 'weekly', 'monthly'] as const;
export type QuotaPeriod = (typeof quotaPeriods)[number];
export interface QuotaSummary {
  period: QuotaPeriod;
  unit: 'amount' | 'tokens';
  used: number | null;
  limit: number;
  ratio: number | null;
}

export function usageNumber(value: unknown): number | null {
  return typeof value === 'number' && Number.isFinite(value) && value >= 0 ? value : null;
}

export function quotaProgressColor(percent: number | null): string {
  if (percent === null || !Number.isFinite(percent) || percent < 0) return '#d9d9d9';
  if (percent >= 100) return '#ef4444';
  if (percent >= 95) return '#f97316';
  if (percent >= 75) return '#eab308';
  if (percent >= 50) return '#22c55e';
  return '#1677ff';
}

export function quotaFields(period: QuotaPeriod, unit: 'amount' | 'tokens') {
  return period === 'total'
    ? { used: `quota_used_${unit}`, limit: `quota_${unit}` }
    : { used: `${period}_used_${unit}`, limit: `${period}_quota_${unit}` };
}

export function quotaResetAt(
  record: UsageRecord,
  period: Exclude<QuotaPeriod, 'total'>,
  now = Date.now(),
): Date {
  const dayMs = 24 * 60 * 60 * 1000;
  const anchorValue = record[`${period}_quota_reset_at`] ?? record.quota_reset_start_at;
  const anchor = typeof anchorValue === 'string' ? Date.parse(anchorValue) : Number.NaN;
  if (Number.isFinite(anchor)) {
    const durations = { daily: dayMs, weekly: 7 * dayMs, monthly: 30 * dayMs };
    const duration = durations[period];
    const cycles = Math.max(0, Math.floor((now - anchor) / duration));
    return new Date(anchor + (cycles + 1) * duration);
  }
  const current = new Date(now);
  if (period === 'daily') {
    current.setUTCHours(24, 0, 0, 0);
  } else if (period === 'weekly') {
    const daysUntilMonday = (8 - current.getUTCDay()) % 7 || 7;
    current.setUTCDate(current.getUTCDate() + daysUntilMonday);
    current.setUTCHours(0, 0, 0, 0);
  } else {
    current.setUTCMonth(current.getUTCMonth() + 1, 1);
    current.setUTCHours(0, 0, 0, 0);
  }
  return current;
}

// Prefer monetary quotas, falling back to tokens; all limits remain in the popover.
export function primaryQuota(record: UsageRecord): QuotaSummary | null {
  const quotas: QuotaSummary[] = [];
  for (const unit of ['amount', 'tokens'] as const) {
    for (const period of quotaPeriods) {
      const fields = quotaFields(period, unit);
      const limit = usageNumber(record[fields.limit]);
      if (limit === null) continue;
      const used = usageNumber(record[fields.used]);
      quotas.push({
        period,
        unit,
        used,
        limit,
        ratio: used === null ? null : limit === 0 ? 1 : used / limit,
      });
    }
  }
  const amounts = quotas.filter(quota => quota.unit === 'amount');
  return (
    (amounts.length ? amounts : quotas).sort((a, b) => (b.ratio ?? -1) - (a.ratio ?? -1))[0] ?? null
  );
}

export function displayUsageRecord(record: UsageRecord): UsageRecord {
  if (
    !record.usage_stats_status ||
    ['ready', 'refreshing', 'refresh_failed'].includes(String(record.usage_stats_status))
  )
    return record;
  const result = { ...record };
  for (const period of ['daily', 'weekly', 'monthly'])
    for (const unit of ['amount', 'tokens']) result[`${period}_used_${unit}`] = null;
  return result;
}
