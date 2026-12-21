import { describe, expect, test } from 'vitest';
import { isBillingLockBusy } from './billingLock';

describe('isBillingLockBusy', () => {
  test.each([
    [409, 'Another checkout is being opened. Try again in a moment.', true],
    [409, 'failed to create checkout session: Another billing change is in progress. Try again in a moment.', true],
    [409, 'Workspace with this name already exists', false],
    [409, undefined, false],
    [503, 'Another checkout is being opened. Try again in a moment.', false],
  ])('%s %s', (status, message, want) => {
    expect(isBillingLockBusy(status, message)).toBe(want);
  });
});
