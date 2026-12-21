import { expect, test, vi } from 'vitest';
import { ossSessionAccepted } from './session';

const API = 'http://backend.test/api/v1';

test('a 2xx from /users/me accepts the token', async () => {
  const fetchImpl = vi.fn<typeof fetch>().mockResolvedValue(
    new Response('{}', { status: 200 })
  );
  await expect(
    ossSessionAccepted({ token: 'tok', apiBase: API, fetchImpl })
  ).resolves.toBe(true);
  expect(fetchImpl).toHaveBeenCalledWith(
    `${API}/users/me`,
    expect.objectContaining({
      method: 'GET',
      redirect: 'manual',
      headers: expect.objectContaining({ authorization: 'Bearer tok' }),
    })
  );
});

test('a non-2xx does not accept the token', async () => {
  const fetchImpl = vi.fn<typeof fetch>().mockResolvedValue(
    new Response('no', { status: 401 })
  );
  await expect(
    ossSessionAccepted({ token: 'forged', apiBase: API, fetchImpl })
  ).resolves.toBe(false);
});

test('a redirect is not acceptance', async () => {
  const fetchImpl = vi.fn<typeof fetch>().mockResolvedValue(
    new Response(null, { status: 302 })
  );
  await expect(
    ossSessionAccepted({ token: 'tok', apiBase: API, fetchImpl })
  ).resolves.toBe(false);
});

test('a missing token or API base does not fetch', async () => {
  const fetchImpl = vi.fn<typeof fetch>();
  await expect(
    ossSessionAccepted({ token: null, apiBase: API, fetchImpl })
  ).resolves.toBe(false);
  await expect(
    ossSessionAccepted({ token: 'tok', apiBase: undefined, fetchImpl })
  ).resolves.toBe(false);
  expect(fetchImpl).not.toHaveBeenCalled();
});

test('an unreachable backend does not accept the token', async () => {
  const fetchImpl = vi.fn<typeof fetch>().mockRejectedValue(new Error('down'));
  await expect(
    ossSessionAccepted({ token: 'tok', apiBase: API, fetchImpl })
  ).resolves.toBe(false);
});
