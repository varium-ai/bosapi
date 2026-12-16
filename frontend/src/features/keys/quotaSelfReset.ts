import type { APIKeyRecord } from './types';

export const quotaSelfResetPeriods = (key: Partial<APIKeyRecord>) =>
  (['daily', 'weekly', 'monthly'] as const).filter(
    period =>
      key[`${period}_quota_self_reset_enabled`] === true &&
      (key[`${period}_quota_tokens`] != null || key[`${period}_quota_amount`] != null),
  );
