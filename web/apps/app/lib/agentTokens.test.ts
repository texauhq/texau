import { describe, expect, test } from 'vitest';
import {
  canGrant,
  canManageWorkspaceTokens,
  displayStatus,
  expiryState,
  scopeDenyReason,
  validateTokenForm,
} from './agentTokens';

const now = new Date('2026-12-12T12:00:00Z');
const inDays = (days: number) =>
  new Date(now.getTime() + days * 86_400_000).toISOString();

describe('role rules mirror the backend', () => {
  test('a viewer may grant only tables:read', () => {
    expect(canGrant('VIEWER', 'tables:read')).toBe(true);
    expect(canGrant('VIEWER', 'tables:write')).toBe(false);
    expect(canGrant('VIEWER', 'runs:execute')).toBe(false);
    expect(scopeDenyReason('VIEWER', 'tables:build')).toBe(
      'Needs the Editor role or higher. Your role in this workspace is Viewer.'
    );
  });

  test('editors, admins and owners may grant every scope', () => {
    for (const role of ['EDITOR', 'ADMIN', 'OWNER']) {
      expect(canGrant(role, 'tables:build')).toBe(true);
      expect(scopeDenyReason(role, 'runs:execute')).toBeNull();
    }
  });

  test('an unknown role grants nothing, as on the server', () => {
    expect(canGrant('MEMBER', 'tables:read')).toBe(false);
    expect(canGrant(undefined, 'tables:read')).toBe(false);
    expect(scopeDenyReason(null, 'tables:read')).toContain('not known');
  });

  test('only admins and owners manage the workspace list', () => {
    expect(canManageWorkspaceTokens('OWNER')).toBe(true);
    expect(canManageWorkspaceTokens('ADMIN')).toBe(true);
    expect(canManageWorkspaceTokens('EDITOR')).toBe(false);
    expect(canManageWorkspaceTokens('VIEWER')).toBe(false);
    expect(canManageWorkspaceTokens(undefined)).toBe(false);
  });
});

describe('validateTokenForm', () => {
  const ok = { name: 'Claude', scopes: ['tables:read' as const], days: '30' };

  test('accepts a valid form', () => {
    expect(validateTokenForm(ok, 'EDITOR')).toEqual({});
  });

  test('name is 1 to 80 characters after trimming, counted in code points', () => {
    expect(validateTokenForm({ ...ok, name: '   ' }, 'EDITOR').name).toBe(
      'Enter a name.'
    );
    expect(
      validateTokenForm({ ...ok, name: 'a'.repeat(81) }, 'EDITOR').name
    ).toBe('Use 80 characters or fewer.');
    expect(
      validateTokenForm({ ...ok, name: ` ${'a'.repeat(80)} ` }, 'EDITOR').name
    ).toBeUndefined();
    // 80 emoji are 160 UTF-16 units but 80 runes on the server.
    expect(
      validateTokenForm({ ...ok, name: '\u{1F600}'.repeat(80) }, 'EDITOR').name
    ).toBeUndefined();
  });

  test('days is a whole number from 1 to 90', () => {
    for (const days of ['0', '91', '1.5', '', 'abc', '-3']) {
      expect(validateTokenForm({ ...ok, days }, 'EDITOR').days).toBe(
        'Enter a whole number of days from 1 to 90.'
      );
    }
    for (const days of ['1', '90', ' 30 ']) {
      expect(validateTokenForm({ ...ok, days }, 'EDITOR').days).toBeUndefined();
    }
  });

  test('needs a scope the role can grant', () => {
    expect(validateTokenForm({ ...ok, scopes: [] }, 'EDITOR').scopes).toBe(
      'Choose at least one permission.'
    );
    expect(
      validateTokenForm({ ...ok, scopes: ['rows:write'] }, 'VIEWER').scopes
    ).toBe('Your role cannot grant rows:write.');
  });
});

describe('expiry and status', () => {
  test('expires soon within 7 days, expired at or after the date', () => {
    expect(expiryState({ status: 'active', expiresAt: inDays(30) }, now)).toBe(
      'ok'
    );
    expect(expiryState({ status: 'active', expiresAt: inDays(3) }, now)).toBe(
      'soon'
    );
    expect(expiryState({ status: 'active', expiresAt: inDays(-1) }, now)).toBe(
      'expired'
    );
    expect(expiryState({ status: 'expired', expiresAt: inDays(10) }, now)).toBe(
      'expired'
    );
  });

  test('revoked wins; an active token past its date shows expired', () => {
    expect(
      displayStatus({ status: 'revoked', expiresAt: inDays(-5) }, now)
    ).toBe('revoked');
    expect(
      displayStatus({ status: 'active', expiresAt: inDays(-1) }, now)
    ).toBe('expired');
    expect(displayStatus({ status: 'active', expiresAt: inDays(5) }, now)).toBe(
      'active'
    );
  });
});
