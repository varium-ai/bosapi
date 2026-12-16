import React from 'react';
import { Form, Switch } from 'antd';
import { useI18n } from '../../i18n';

export const KeyQuotaSelfResetField: React.FC<{
  period: 'daily' | 'weekly' | 'monthly';
}> = ({ period }) => {
  const { t } = useI18n();
  return (
    <Form.Item
      name={`${period}_quota_self_reset_enabled`}
      label={t('keys.quota_self_reset_enabled', 'Allow users to reset this quota')}
      extra={t(
        'keys.quota_self_reset_help',
        'Applies when this period has a token or amount limit. Resets used quota and starts a new cycle.',
      )}
      valuePropName="checked"
      initialValue={false}
    >
      <Switch />
    </Form.Item>
  );
};
