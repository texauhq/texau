import { expect, test } from 'vitest';
import { billingHome } from './billingGate';

test('billingHome sends oss to workbooks and leaves hosted on the page', () => {
  expect(billingHome(false)).toBe('/workbooks');
  expect(billingHome(true)).toBeNull();
});
