// @vitest-environment node
import { expect, test } from 'vitest';
import { encodeUser, readSession } from './session';
import { toLocalUser } from './user';

const jwt = (payload: object) =>
  `h.${Buffer.from(JSON.stringify(payload)).toString('base64url')}.s`;
const user = { id: 'u1', email: 'ada@example.com', name: 'Ada Lovelace' };

function jar(
  cookies: Record<string, string>
): (name: string) => string | undefined {
  return (name) => cookies[name];
}

test('valid session', () => {
  const s = readSession(
    jar({ tx_session: jwt({ exp: 2_000_000_000 }), tx_user: encodeUser(user) }),
    false,
    1_000_000_000_000
  );
  expect(s).toEqual({
    token: expect.any(String),
    user,
    expiresAt: 2_000_000_000_000,
  });
});

test('expired, missing or garbled cookies are signed out', () => {
  expect(
    readSession(
      jar({ tx_session: jwt({ exp: 1 }), tx_user: encodeUser(user) }),
      false,
      5_000
    )
  ).toBeNull();
  expect(readSession(jar({ tx_user: encodeUser(user) }), false)).toBeNull();
  expect(
    readSession(jar({ tx_session: jwt({}), tx_user: 'not-base64-json' }), false)
  ).toBeNull();
});

test('token without exp gets seven days', () => {
  expect(
    readSession(jar({ tx_session: 'opaque', tx_user: encodeUser(user) }), false, 0)
      ?.expiresAt
  ).toBe(7 * 86_400_000);
});

test('exp equal to now is signed out', () => {
  expect(
    readSession(
      jar({ tx_session: jwt({ exp: 5 }), tx_user: encodeUser(user) }),
      false,
      5_000
    )
  ).toBeNull();
});

test('toLocalUser splits names', () => {
  expect(toLocalUser({ ...user, name: 'Ada King Lovelace' })).toMatchObject({
    firstName: 'Ada',
    lastName: 'King Lovelace',
    fullName: 'Ada King Lovelace',
    primaryEmailAddress: { emailAddress: 'ada@example.com' },
  });
  expect(toLocalUser({ ...user, name: 'Ada' })).toMatchObject({
    firstName: 'Ada',
    lastName: null,
  });
  expect(toLocalUser({ ...user, name: '   ' })).toMatchObject({
    firstName: null,
    lastName: null,
    fullName: null,
  });
});

test('name updates are rejected on this server', async () => {
  const local = toLocalUser(user);
  await expect(local.update({})).rejects.toEqual({
    errors: [
      { longMessage: 'Name changes are not available on this server yet.' },
    ],
  });
  await expect(local.getSessions()).resolves.toEqual([]);
});
