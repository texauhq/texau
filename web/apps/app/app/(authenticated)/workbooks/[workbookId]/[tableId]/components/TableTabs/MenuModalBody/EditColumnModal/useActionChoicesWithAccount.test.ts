import { act, renderHook, waitFor } from '@testing-library/react';
import { beforeEach, expect, test, vi } from 'vitest';
import { useActionChoicesWithAccount } from './useActionChoicesWithAccount';

const getActionChoices = vi.hoisted(() => vi.fn());
const getConnectionsByPackageId = vi.hoisted(() => vi.fn());

vi.mock('@/services/workspaceTablesApi', () => ({
  useWorkspaceTablesApi: () => ({
    getActionChoices,
  }),
}));

vi.mock('@/services/integrationsApi', () => ({
  useIntegrationsApi: () => ({
    isAuthReady: true,
    getConnectionsByPackageId,
  }),
}));

beforeEach(() => {
  getActionChoices.mockReset().mockResolvedValue({ data: { choices: [] } });
  getConnectionsByPackageId.mockReset().mockResolvedValue({ data: [] });
});

test('passes column.accountId directly without fetching workspace connections', async () => {
  const { result } = renderHook(() =>
    useActionChoicesWithAccount('act-1', 'pkg-1', 'acct-col-1'),
  );

  await act(async () => {
    await result.current('campaign_id');
  });

  expect(getConnectionsByPackageId).not.toHaveBeenCalled();
  expect(getActionChoices).toHaveBeenCalledWith('act-1', 'campaign_id', 'acct-col-1');
});

test('falls back to connected workspace account for package when column.accountId is empty', async () => {
  getConnectionsByPackageId.mockResolvedValue({
    data: [{ id: 'acct-ws-99' }],
  });

  const { result } = renderHook(() =>
    useActionChoicesWithAccount('act-heyreach', 'pkg-heyreach', ''),
  );

  await waitFor(() => {
    expect(getConnectionsByPackageId).toHaveBeenCalledWith('pkg-heyreach');
  });

  await act(async () => {
    await result.current('campaign_id');
  });

  expect(getActionChoices).toHaveBeenCalledWith('act-heyreach', 'campaign_id', 'acct-ws-99');
});

test('resolves connected workspace account on demand if dropdown opens before effect resolves', async () => {
  let resolveConn!: (v: { data: { id: string }[] }) => void;
  getConnectionsByPackageId.mockImplementation(
    () =>
      new Promise((resolve) => {
        resolveConn = resolve;
      }),
  );

  const { result } = renderHook(() =>
    useActionChoicesWithAccount('act-heyreach', 'pkg-heyreach', undefined),
  );

  const fetchPromise = result.current('campaign_id');
  resolveConn({ data: [{ id: 'acct-ws-on-demand' }] });
  await act(async () => {
    await fetchPromise;
  });

  expect(getActionChoices).toHaveBeenCalledWith(
    'act-heyreach',
    'campaign_id',
    'acct-ws-on-demand',
  );
});
