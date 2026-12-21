import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import LandingPage from './page';

const { router, invites, destination } = vi.hoisted(() => ({
  router: { replace: vi.fn() },
  invites: vi.fn(),
  destination: { next: '' },
}));

vi.mock('next/navigation', () => ({
  useRouter: () => router,
  useSearchParams: () => new URLSearchParams({ next: destination.next }),
}));
vi.mock('react-redux', () => ({ useSelector: () => [] }));
vi.mock('@/services/membersApi', () => ({
  useMembersApi: () => ({ getUserPendingInvites: invites, isAuthReady: true }),
}));
vi.mock('../components/TexAuLoader', () => ({ default: () => null }));

afterEach(() => {
  cleanup();
  router.replace.mockReset();
  invites.mockReset();
  destination.next = '';
});

test('an invite lookup failure stays on landing and retries the lookup', async () => {
  invites.mockRejectedValueOnce(new Error('Unavailable')).mockResolvedValueOnce({ data: [{}] });
  render(<LandingPage />);

  const retry = await screen.findByRole('button', { name: 'Try again' });
  expect(screen.getByRole('alert').textContent).toContain('Could not load your invitations');
  expect(router.replace).not.toHaveBeenCalled();
  fireEvent.click(retry);
  await waitFor(() => expect(router.replace).toHaveBeenCalledWith('/select-workspace'));
});

test('a safe requested destination can load when the invite service is unavailable', async () => {
  destination.next = '/workbooks/w1/t1';
  invites.mockRejectedValue(new Error('Unavailable'));
  render(<LandingPage />);
  await waitFor(() => expect(router.replace).toHaveBeenCalledWith('/workbooks/w1/t1'));
});
