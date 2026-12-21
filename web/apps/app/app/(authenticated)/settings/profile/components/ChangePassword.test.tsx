import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { ChangePassword } from './ChangePassword';

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

const api = vi.hoisted(() => ({ changePassword: vi.fn(), isAuthReady: true }));
vi.mock('@/services/authApi', () => ({ useAuthApi: () => api }));

beforeEach(() => {
  api.changePassword.mockReset();
});
afterEach(cleanup);

function fill(label: string, value: string) {
  fireEvent.change(screen.getByLabelText(label), { target: { value } });
}

function submit(current: string, next: string, confirm = next) {
  render(<ChangePassword />);
  fill('Current password', current);
  fill('New password', next);
  fill('Confirm new password', confirm);
  fireEvent.click(screen.getByRole('button', { name: 'Change password' }));
}

test('sends both passwords and confirms', async () => {
  api.changePassword.mockResolvedValue({ ok: true });
  submit('old-password', 'new-password-1');
  await waitFor(() => expect(screen.getByText('Password changed.')).toBeTruthy());
  expect(api.changePassword).toHaveBeenCalledWith({
    currentPassword: 'old-password',
    newPassword: 'new-password-1',
  });
});

test('reloads when the session token was replaced', async () => {
  const reload = vi.fn();
  vi.stubGlobal('location', { ...window.location, reload });
  api.changePassword.mockResolvedValue({ ok: true, sessionReplaced: true });
  submit('old-password', 'new-password-1');
  await waitFor(() => expect(reload).toHaveBeenCalledTimes(1));
  vi.unstubAllGlobals();
});

test('does not reload when the backend returned no token', async () => {
  const reload = vi.fn();
  vi.stubGlobal('location', { ...window.location, reload });
  api.changePassword.mockResolvedValue({ ok: true, sessionReplaced: false });
  submit('old-password', 'new-password-1');
  await waitFor(() => expect(screen.getByText('Password changed.')).toBeTruthy());
  expect(reload).not.toHaveBeenCalled();
  vi.unstubAllGlobals();
});

test('a short or mismatched new password never reaches the server', () => {
  submit('old-password', 'short');
  expect(screen.getByText(/at least 8 characters/)).toBeTruthy();
  cleanup();
  submit('old-password', 'new-password-1', 'new-password-2');
  expect(screen.getByText('The new passwords do not match.')).toBeTruthy();
  expect(api.changePassword).not.toHaveBeenCalled();
});

test('a wrong current password shows a plain message', async () => {
  api.changePassword.mockImplementation(async () => {
    throw { status: 401, code: 'INVALID_CREDENTIALS' };
  });
  submit('wrong-password', 'new-password-1');
  await waitFor(() =>
    expect(screen.getByText('The current password is not correct.')).toBeTruthy()
  );
});
