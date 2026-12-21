import { expect, test } from 'vitest';
import { can, denyMessage, toRole } from './roles';

test('role helpers', () => {
    expect(toRole('OWNER')).toBe('owner');
    expect(toRole('ADMIN')).toBe('admin');
    for (const r of ['MEMBER', 'EDITOR', 'VIEWER', 'BILLING', 'owner', '', null, undefined]) {
        expect(toRole(r)).toBe('member');
    }
    expect(can('owner', 'owner')).toBe(true);
    expect(can('admin', 'owner')).toBe(false);
    expect(can('admin', 'admin')).toBe(true);
    expect(can('member', 'admin')).toBe(false);
    expect(can('member', 'member')).toBe(true);
    expect(can('owner', 'admin')).toBe(true);
    expect(can('owner', 'member')).toBe(true);
    expect(can('admin', 'member')).toBe(true);
    expect(denyMessage('member', 'admin')).toBe('Your role is Member. Ask an Admin or Owner to do this.');
    expect(denyMessage('admin', 'owner')).toBe('Your role is Admin. Ask an Owner to do this.');
    expect(denyMessage('member', 'owner')).toBe('Your role is Member. Ask an Owner to do this.');
});
