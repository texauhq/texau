import hostedFixture from '@/lib/__fixtures__/config.hosted.json';
import ossFixture from '@/lib/__fixtures__/config.oss.json';
import type { Capabilities } from '@/lib/capabilities';
import { CapabilitiesProvider } from '@/providers/CapabilitiesProvider';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { GetInviteLinkAction } from './GetInviteLinkAction';
import { InviteLinkPanel } from './InviteLinkPanel';

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

const api = vi.hoisted(() => ({ getInviteLink: vi.fn() }));
const toast = vi.hoisted(() => ({ error: vi.fn() }));
vi.mock('@/services/membersApi', () => ({ useMembersApi: () => api }));
vi.mock('@repo/design-system/components/ui/sonner', () => ({ toast }));
// Radix tooltips load a second React copy under vitest; plain stubs are enough here.
vi.mock('@repo/design-system/components/ui/tooltip', () => {
  const Pass = ({ children }: { children?: ReactNode }) => <>{children}</>;
  return { Tooltip: Pass, TooltipTrigger: Pass, TooltipContent: () => null };
});

beforeEach(() => {
  api.getInviteLink.mockReset();
  toast.error.mockReset();
});
afterEach(cleanup);

function Harness({
  onUnavailable,
  fixture = ossFixture,
}: {
  onUnavailable: () => void;
  fixture?: typeof ossFixture;
}) {
  return (
    <CapabilitiesProvider initial={fixture as Capabilities} source="backend">
    <GetInviteLinkAction
      inviteId="inv_1"
      onLink={(link) =>
        render(
          <InviteLinkPanel
            link={link}
            onDone={() => undefined}
            note="Earlier links for this invite no longer work."
          />
        )
      }
      onUnavailable={onUnavailable}
    />
    </CapabilitiesProvider>
  );
}

test('success hands over the link, shown with the earlier-links line', async () => {
  api.getInviteLink.mockResolvedValue({ inviteLink: 'https://app.example/invite/new' });
  render(<Harness onUnavailable={vi.fn()} />);
  fireEvent.click(screen.getByRole('button', { name: 'Get invite link' }));
  await waitFor(() =>
    expect((screen.getByLabelText('Invite link') as HTMLInputElement).value).toBe(
      'https://app.example/invite/new'
    )
  );
  expect(api.getInviteLink).toHaveBeenCalledWith('inv_1');
  expect(screen.getByText('Earlier links for this invite no longer work.')).toBeTruthy();
});

test('a 409 shows a message and refreshes the list', async () => {
  api.getInviteLink.mockRejectedValue({ status: 409 });
  const onUnavailable = vi.fn();
  render(<Harness onUnavailable={onUnavailable} />);
  fireEvent.click(screen.getByRole('button', { name: 'Get invite link' }));
  await waitFor(() => expect(onUnavailable).toHaveBeenCalledTimes(1));
  expect(toast.error).toHaveBeenCalledWith(
    'This invitation was already answered, so it has no link.'
  );
});

test('a 404 shows a message and refreshes the list', async () => {
  api.getInviteLink.mockRejectedValue({ status: 404 });
  const onUnavailable = vi.fn();
  render(<Harness onUnavailable={onUnavailable} />);
  fireEvent.click(screen.getByRole('button', { name: 'Get invite link' }));
  await waitFor(() => expect(onUnavailable).toHaveBeenCalledTimes(1));
  expect(toast.error).toHaveBeenCalledWith('This invitation no longer exists.');
});

test('shows the action with the local auth provider and hides it with Clerk', () => {
  render(<Harness onUnavailable={vi.fn()} />);
  expect(screen.getByRole('button', { name: 'Get invite link' })).toBeTruthy();
  cleanup();
  render(<Harness onUnavailable={vi.fn()} fixture={hostedFixture as typeof ossFixture} />);
  expect(screen.queryByRole('button', { name: 'Get invite link' })).toBeNull();
});
