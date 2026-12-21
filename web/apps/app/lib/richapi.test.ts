import { expect, test } from 'vitest';
import {
  RICHAPI_REFERRAL_URL,
  WORK_EMAIL_PROVIDER_ACTION_KEY,
  withoutHiddenActions,
  isRichApiNotConnected,
  richApiReferralUrl,
} from './richapi';

test('isRichApiNotConnected reads every error shape', () => {
  expect(
    isRichApiNotConnected({ status: 409, code: 'RICHAPI_NOT_CONNECTED' })
  ).toBe(true);
  expect(
    isRichApiNotConnected({
      status: 409,
      data: { error: 'x', code: 'RICHAPI_NOT_CONNECTED' },
    })
  ).toBe(true);
  expect(
    isRichApiNotConnected({
      status: 409,
      data: { error: { code: 'RICHAPI_NOT_CONNECTED' } },
    })
  ).toBe(true);
  expect(
    isRichApiNotConnected({ status: 409, message: 'already running' })
  ).toBe(false);
  expect(
    isRichApiNotConnected({ status: 400, code: 'RICHAPI_NOT_CONNECTED' })
  ).toBe(false);
  expect(isRichApiNotConnected(undefined)).toBe(false);
});


test('RICHAPI_REFERRAL_URL includes utm_source=texau-v3', () => {
  expect(RICHAPI_REFERRAL_URL).toBe('https://richapi.ai/?utm_source=texau-v3');
  expect(richApiReferralUrl()).toBe('https://richapi.ai/?utm_source=texau-v3');
  expect(richApiReferralUrl('/pricing')).toBe(
    'https://richapi.ai/pricing?utm_source=texau-v3'
  );
  expect(richApiReferralUrl('/billing?tab=topup')).toBe(
    'https://richapi.ai/billing?tab=topup&utm_source=texau-v3'
  );
});

test('withoutHiddenActions drops the waterfall-internal Work Email action', () => {
  const list = [{ actionKey: 'a' }, { actionKey: WORK_EMAIL_PROVIDER_ACTION_KEY }, { actionKey: 'b' }];
  expect(withoutHiddenActions(list)).toEqual([{ actionKey: 'a' }, { actionKey: 'b' }]);
  expect(withoutHiddenActions(undefined)).toEqual([]);
});

test('withoutHiddenActions hides the legacy Slack picker entry in lightweight search results', () => {
  const native = { id: '019e0019-0003-7000-8000-000000000005' };
  const legacy = { id: '019d423f-e783-7e2e-973e-b20bd1aa6600' };
  expect(withoutHiddenActions([legacy, native])).toEqual([native]);
});
