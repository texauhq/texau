import { expect, test } from 'vitest';
import { aiLockedForPlan } from '@/billing/aiPlanLock';
import { chargeLines, spendCheck } from '@/billing/money';
import { hasHostedSource } from '@/lib/buildOutput';

test('self-hosting uses provider keys even with a billing flag', () => {
  expect(hasHostedSource).toBe(false);
  expect(aiLockedForPlan(true, null)).toBe(false);
  expect(spendCheck(10, 0, null, true, null)).toEqual({ ok: true });
  expect(chargeLines({ credits: 10, aiUsd: 0, lookups: [{ provider: 'Example', credits: 10 }] }, 0, true)).toEqual(['Runs on your Example key. Provider charges go to that key.']);
});
