import { afterEach, expect, test, vi } from 'vitest';
import { landing } from './landing';

afterEach(() => vi.unstubAllEnvs());

test('self-host opens the plain create screen', () => {
  vi.stubEnv('NEXT_PUBLIC_TEXAU_EDITION', 'oss');
  expect(landing({ workspaces: 0, pendingInvites: 0, next: null })).toBe(
    '/create-workspace'
  );
});

test('landing lets a safe next win before any workspace rule', () => {
  expect(landing({ workspaces: 2, pendingInvites: 1, next: '/settings' })).toBe(
    '/settings'
  );
  expect(
    landing({
      workspaces: 0,
      pendingInvites: 0,
      next: '/invite/accept?token=t',
    })
  ).toBe('/invite/accept?token=t');
});

test('landing ignores an unsafe next and applies the workspace rules', () => {
  expect(
    landing({ workspaces: 1, pendingInvites: 0, next: 'https://evil.com' })
  ).toBe('/workbooks');
  expect(
    landing({ workspaces: 2, pendingInvites: 0, next: 'https://evil.com' })
  ).toBe('/select-workspace');
  expect(landing({ workspaces: 1, pendingInvites: 1, next: '/sign-in' })).toBe(
    '/select-workspace'
  );
  expect(
    landing({ workspaces: 0, pendingInvites: 0, next: '//evil.com' })
  ).toBe('/create-workspace?signup=1');
});

test('landing sends invites or many workspaces to choose, one home, none to create', () => {
  expect(landing({ workspaces: 1, pendingInvites: 1, next: null })).toBe(
    '/select-workspace'
  );
  expect(landing({ workspaces: 0, pendingInvites: 1, next: null })).toBe(
    '/select-workspace'
  );
  expect(landing({ workspaces: 2, pendingInvites: 0, next: null })).toBe(
    '/select-workspace'
  );
  expect(landing({ workspaces: 1, pendingInvites: 0, next: null })).toBe(
    '/workbooks'
  );
  expect(landing({ workspaces: 0, pendingInvites: 0, next: null })).toBe(
    '/create-workspace?signup=1'
  );
});
