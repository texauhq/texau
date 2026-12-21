import { expect, it, vi } from 'vitest';
import type { TableColumn } from '@/services/types';

vi.mock('@/providers/CapabilitiesProvider', () => ({ useBillingEnabled: () => false }));
vi.mock('@/components/v3/ConnectRichApiContext', () => ({ useConnectRichApi: () => ({}) }));
vi.mock('@repo/design-system/components/ui/sonner', () => ({ toast: {} }));

import { runColumnsInOrder } from './useColumnRunner';

const c = (id: string, auto = false) =>
  ({ id, processorConfig: auto ? { run_settings: { auto_trigger: true } } : {} }) as unknown as TableColumn;

it('runs one at a time and stops at the first column that does not start', async () => {
  const order: string[] = [];
  const run = vi.fn(async (id: string) => {
    order.push(id);
    return id !== 'b';
  });
  expect(await runColumnsInOrder([c('a'), c('b'), c('c')], run)).toEqual(['a']);
  expect(order).toEqual(['a', 'b']);
});

it('skips later columns after an auto-trigger column', async () => {
  const run = vi.fn(async () => true);
  expect(await runColumnsInOrder([c('a'), c('b', true), c('c')], run)).toEqual(['a', 'b']);
  expect(run).toHaveBeenCalledTimes(2);
});
