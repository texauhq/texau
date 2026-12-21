import type { Capabilities } from '@/lib/capabilities';
import ossFixture from '@/lib/__fixtures__/config.oss.json';
import { CapabilitiesProvider } from '@/providers/CapabilitiesProvider';
import type { Member } from '@/services/membersApi';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { ResetPasswordDialog } from './ResetPasswordDialog';

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

const api = vi.hoisted(() => ({ adminResetPassword: vi.fn(), isAuthReady: true }));
vi.mock('@/services/authApi', () => ({ useAuthApi: () => api }));

// Radix dialogs load a second React copy under vitest; a plain stub is enough here.
vi.mock('@repo/design-system/components/ui/dialog', () => {
  const Pass = ({ children }: { children?: ReactNode }) => <div>{children}</div>;
  return {
    Dialog: ({ open, children }: { open: boolean; children?: ReactNode }) =>
      open ? <div role="dialog">{children}</div> : null,
    DialogContent: Pass,
    DialogHeader: Pass,
    DialogDescription: Pass,
    DialogTitle: ({ children }: { children?: ReactNode }) => <h2>{children}</h2>,
  };
});

const member = {
  id: 'm1',
  userId: 'u1',
  user: { id: 'u1', email: 'sam@example.com', firstName: 'Sam', lastName: 'Lee' },
} as Member;

beforeEach(() => {
  api.adminResetPassword.mockReset();
});
afterEach(cleanup);

function renderDialog(emailEnabled: boolean) {
  render(
    <CapabilitiesProvider
      initial={{ ...ossFixture, emailEnabled } as Capabilities}
      source="backend"
    >
      <ResetPasswordDialog member={member} onClose={vi.fn()} />
    </CapabilitiesProvider>
  );
}

test('without email the admin sets a password and sees it to pass on', async () => {
  api.adminResetPassword.mockResolvedValue({
    message: 'Password reset successfully',
    data: { userId: 'u1', method: 'password_set' },
  });
  renderDialog(false);
  fireEvent.change(screen.getByLabelText('Temporary password'), {
    target: { value: 'temp-pass-123' },
  });
  fireEvent.click(screen.getByRole('button', { name: 'Reset password' }));

  const shown = await screen.findByLabelText('Temporary password');
  expect((shown as HTMLInputElement).value).toBe('temp-pass-123');
  expect(api.adminResetPassword).toHaveBeenCalledWith('u1', 'temp-pass-123');
});

test('without email a blank password is refused before any call', () => {
  renderDialog(false);
  fireEvent.click(screen.getByRole('button', { name: 'Reset password' }));
  expect(screen.getByText(/Enter a temporary password/)).toBeTruthy();
  expect(api.adminResetPassword).not.toHaveBeenCalled();
});

test('with email a blank password sends a reset link', async () => {
  api.adminResetPassword.mockResolvedValue({
    message: 'Password reset successfully',
    data: { userId: 'u1', method: 'email_sent' },
  });
  renderDialog(true);
  fireEvent.click(screen.getByRole('button', { name: 'Reset password' }));
  await waitFor(() =>
    expect(screen.getByText(/reset link was emailed to sam@example.com/)).toBeTruthy()
  );
  expect(api.adminResetPassword).toHaveBeenCalledWith('u1', undefined);
});
