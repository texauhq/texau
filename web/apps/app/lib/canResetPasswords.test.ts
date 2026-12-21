import { expect, test } from 'vitest';
import { canResetPasswords } from './canResetPasswords';

const base = { canManageMembers: true, isPlatformAdmin: true, localAuth: true };

test('shown to a platform admin managing members on local auth', () => {
  expect(canResetPasswords(base)).toBe(true);
});

test('hidden when the flag is false or missing', () => {
  expect(canResetPasswords({ ...base, isPlatformAdmin: false })).toBe(false);
  expect(canResetPasswords({ ...base, isPlatformAdmin: undefined })).toBe(false);
});

test('hidden without member management or local auth', () => {
  expect(canResetPasswords({ ...base, canManageMembers: false })).toBe(false);
  expect(canResetPasswords({ ...base, localAuth: false })).toBe(false);
});
