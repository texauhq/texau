import hostedFixture from '@/lib/__fixtures__/config.hosted.json';
import ossFixture from '@/lib/__fixtures__/config.oss.json';
import type { Capabilities } from '@/lib/capabilities';
import { CapabilitiesProvider } from '@/providers/CapabilitiesProvider';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { AddMemberModal } from './AddMemberModal';

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });


const api = vi.hoisted(() => ({ inviteMember: vi.fn(), isAuthReady: true }));

vi.mock('@/services/membersApi', () => ({ useMembersApi: () => api }));
vi.mock('@/hooks/useWorkspace', () => ({
  useWorkspace: () => ({ currentWorkspace: { id: 'ws_1', role: 'OWNER' } }),
}));

vi.mock('@repo/design-system/components/ui/select', () => {
  const Pass = ({ children }: { children?: ReactNode }) => <div>{children}</div>;
  return {
    Select: Pass,
    SelectContent: Pass,
    SelectItem: Pass,
    SelectTrigger: Pass,
    SelectValue: () => null,
  };
});

const link = 'http://localhost:3000/invite/abc';
const writeText = vi.fn();

beforeEach(() => {
  api.inviteMember.mockReset();
  api.inviteMember.mockResolvedValue({ message: 'ok', inviteLink: link });
  writeText.mockReset();
  writeText.mockResolvedValue(undefined);
  Object.assign(navigator, { clipboard: { writeText } });
});

afterEach(cleanup);

function renderModal(fixture: typeof ossFixture, onClose = vi.fn()) {
  render(
    <CapabilitiesProvider initial={fixture as Capabilities} source="backend">
      <AddMemberModal isOpen onClose={onClose} />
    </CapabilitiesProvider>
  );
  fireEvent.change(screen.getByLabelText('Email address'), {
    target: { value: 'new@example.com' },
  });
  fireEvent.click(screen.getByRole('button', { name: 'Send invite' }));
  return onClose;
}

test('shows the invite link with a copy button when email is off', async () => {
  const onClose = renderModal(ossFixture);
  const field = await screen.findByLabelText('Invite link');
  expect((field as HTMLInputElement).value).toBe(link);
  expect(onClose).not.toHaveBeenCalled();

  fireEvent.click(screen.getByRole('button', { name: /Copy link/ }));
  await waitFor(() => expect(writeText).toHaveBeenCalledWith(link));
  expect(await screen.findByText('Copied')).toBeTruthy();
});

test('closes without showing a link when email is on', async () => {
  const onClose = renderModal(hostedFixture);
  await waitFor(() => expect(onClose).toHaveBeenCalled());
  expect(screen.queryByLabelText('Invite link')).toBeNull();
});

test('names the dialog from its title and ignores an outside pointer after typing', () => {
  const onClose = vi.fn();
  render(
    <CapabilitiesProvider initial={hostedFixture as Capabilities} source="backend">
      <AddMemberModal isOpen onClose={onClose} />
    </CapabilitiesProvider>
  );

  expect(screen.getByRole('dialog', { name: 'Add new member' })).toBeTruthy();
  fireEvent.change(screen.getByLabelText('Email address'), {
    target: { value: 'new@example.com' },
  });
  fireEvent.pointerDown(document.body, { button: 0, pointerType: 'mouse' });
  expect(onClose).not.toHaveBeenCalled();
});
