const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const ts = require('typescript');
const vm = require('node:vm');
const filename = path.resolve(__dirname, '../src/features/keys/quotaSelfReset.ts');
const compiled = ts.transpileModule(fs.readFileSync(filename, 'utf8'), {
  compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2020 },
}).outputText;
const moduleContext = { exports: {} };
vm.runInNewContext(compiled, moduleContext, { filename });
const periods = key => Array.from(moduleContext.exports.quotaSelfResetPeriods(key));

test('portal hides resets by default even when periodic quotas exist', () => {
  assert.deepEqual(periods({ daily_quota_tokens: 100, weekly_quota_amount: 10 }), []);
  assert.deepEqual(periods({ daily_quota_tokens: 100, daily_quota_self_reset_enabled: false }), []);
});

test('portal exposes each authorized period independently for token or amount limits', () => {
  for (const period of ['daily', 'weekly', 'monthly']) {
    for (const unit of ['tokens', 'amount']) {
      for (const limit of [0, 100]) {
        assert.deepEqual(
          periods({
            [`${period}_quota_self_reset_enabled`]: true,
            [`${period}_quota_${unit}`]: limit,
          }),
          [period],
        );
      }
    }
  }
});

test('portal hides authorized periods without limits and preserves the other buttons', () => {
  assert.deepEqual(
    periods({
      daily_quota_self_reset_enabled: true,
      daily_quota_tokens: null,
      daily_quota_amount: null,
      weekly_quota_self_reset_enabled: true,
      weekly_quota_tokens: 100,
      monthly_quota_self_reset_enabled: true,
      monthly_quota_amount: 10,
    }),
    ['weekly', 'monthly'],
  );
});
