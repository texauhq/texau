import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { RichApiBalanceBadge } from './RichApiBalanceBadge';

const mockState = vi.hoisted(() => ({
  richApiRequired: true,
  connected: 'connected' as 'loading' | 'connected' | 'missing' | 'unknown',
  workspaceId: 'ws_1',
  testConnection: vi.fn(),
}));

vi.mock('@/providers/CapabilitiesProvider', () => ({
  useCapabilities: () => ({ richApiRequired: mockState.richApiRequired }),
}));

vi.mock('@/hooks/useRichApiConnected', () => ({
  useRichApiConnected: () => mockState.connected,
}));

vi.mock('@/hooks/useWorkspace', () => ({
  useWorkspace: () => ({
    currentWorkspace: mockState.workspaceId
      ? { id: mockState.workspaceId, role: 'OWNER' }
      : null,
  }),
}));

vi.mock('@/services/integrationsApi', () => ({
  useIntegrationsApi: () => ({
    isAuthReady: true,
    testConnection: mockState.testConnection,
  }),
}));

beforeEach(() => {
  mockState.richApiRequired = true;
  mockState.connected = 'connected';
  mockState.workspaceId = 'ws_1';
  mockState.testConnection.mockReset();
});

afterEach(() => {
  cleanup();
});

test('auto-fetches RichAPI balance once on workspace load and refreshes on click', async () => {
  mockState.testConnection.mockResolvedValue({
    ok: true,
    balance: 1200,
    charged: false,
  });

  render(<RichApiBalanceBadge />);

  const link = await screen.findByRole('link', { name: /RichAPI balance: 1,200 credits left/i });
  expect(mockState.testConnection).toHaveBeenCalledTimes(1);
  expect(mockState.testConnection).toHaveBeenCalledWith('richapi');
  expect(link.getAttribute('href')).toBe(
    'https://richapi.ai/?utm_source=texau-v3'
  );
  expect(link.getAttribute('target')).toBe('_blank');

  fireEvent.click(screen.getByRole('button', { name: /check RichAPI balance/i }));
  await waitFor(() => expect(mockState.testConnection).toHaveBeenCalledTimes(2));
});

test('marks low RichAPI balance with warning state', async () => {
  mockState.workspaceId = 'ws_low';
  mockState.testConnection.mockResolvedValue({
    ok: true,
    balance: 15,
    charged: false,
  });

  render(<RichApiBalanceBadge />);

  const link = await screen.findByRole('link', { name: /RichAPI balance: 15 credits left/i });
  expect(link.getAttribute('data-low-balance')).toBe('true');
});

test('renders nothing when RichAPI is not connected', async () => {
  mockState.connected = 'missing';
  const { container } = render(<RichApiBalanceBadge />);
  await waitFor(() => {
    expect(container.firstChild).toBeNull();
  });
  expect(mockState.testConnection).not.toHaveBeenCalled();
});

test('[QA21] auto-queries the saved key once on mount and displays zero', async () => {
  mockState.testConnection.mockResolvedValue({ ok: true, balance: 0 });

  render(<RichApiBalanceBadge />);
  await screen.findByRole('link', { name: /RichAPI balance: 0 credits left/i });
  expect(mockState.testConnection).toHaveBeenCalledTimes(1);
  expect(mockState.testConnection).toHaveBeenCalledWith('richapi');
});

test.each([
  [{ ok: true, balance: null }, 'RichAPI did not return a balance. Check your usage on RichAPI.'],
  [{ ok: false, balance: null, message: 'RichAPI took too long to respond. Try again.' }, 'RichAPI took too long to respond. Try again.'],
  [{ ok: false, balance: null, message: 'RichAPI rate limit reached. Wait before trying again.' }, 'RichAPI rate limit reached. Wait before trying again.'],
  [{ ok: false, balance: null, message: 'RichAPI rejected the saved key. Update it in Integrations.' }, 'RichAPI rejected the saved key. Update it in Integrations.'],
])('[QA21] shows retry state and releases the check button on error', async (result, message) => {
  mockState.testConnection.mockResolvedValue(result);
  render(<RichApiBalanceBadge />);
  await screen.findByText(message);
  await screen.findByText('Retry balance');
  const button = screen.getByRole('button', { name: /check RichAPI balance/i });
  expect((button as HTMLButtonElement).disabled).toBe(false);
  expect(mockState.testConnection).toHaveBeenCalledTimes(1);
});
