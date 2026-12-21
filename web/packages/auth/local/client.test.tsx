import { useState } from 'react';
import { afterEach, expect, test, vi } from 'vitest';
// Installed on the app. This package does not depend on Testing Library.
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from '../../../apps/app/node_modules/@testing-library/react';
import {
  LocalAuthProvider,
  SignOutButton,
  localSignUp,
  useAuth,
} from './client';

const user = { id: 'u1', email: 'ada@example.com', name: 'Ada Lovelace' };

function json(body: unknown, status = 200): Response {
  return Response.json(body, { status });
}

function signedIn(token: string, expiresAt: number) {
  return { signedIn: true, token, expiresAt, user };
}

function AuthProbe() {
  const auth = useAuth();
  const [token, setToken] = useState('');
  return (
    <div>
      <span data-testid="state">
        {`${auth.isLoaded}:${String(auth.isSignedIn)}:${auth.userId ?? ''}`}
      </span>
      <button
        type="button"
        onClick={() => {
          auth.getToken().then((value) => setToken(value ?? 'null'));
        }}
      >
        read token
      </button>
      <span data-testid="token">{token}</span>
    </div>
  );
}

const LOADED_PREFIX = /^true:/;

const seen: Array<() => Promise<string | null>> = [];

function IdentityProbe() {
  const auth = useAuth();
  const [tick, setTick] = useState(0);
  seen.push(auth.getToken);
  return (
    <button type="button" onClick={() => setTick((value) => value + 1)}>
      {`${auth.isLoaded}:${tick}`}
    </button>
  );
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

test('a fresh session loads once and getToken reuses the cached token', async () => {
  const fetchMock = vi.fn(async () =>
    json(signedIn('t1', Date.now() + 3_600_000))
  );
  vi.stubGlobal('fetch', fetchMock);

  render(
    <LocalAuthProvider>
      <AuthProbe />
    </LocalAuthProvider>
  );

  await waitFor(() => {
    expect(screen.getByTestId('state').textContent).toBe('true:true:u1');
  });
  expect(fetchMock).toHaveBeenCalledTimes(1);
  expect(fetchMock).toHaveBeenCalledWith('/api/auth/session', {
    credentials: 'same-origin',
    cache: 'no-store',
  });

  fireEvent.click(screen.getByRole('button', { name: 'read token' }));
  await waitFor(() => {
    expect(screen.getByTestId('token').textContent).toBe('t1');
  });
  expect(fetchMock).toHaveBeenCalledTimes(1);
});

test('a token inside the 60s window is refreshed once', async () => {
  let calls = 0;
  const fetchMock = vi.fn(() => {
    calls += 1;
    if (calls === 1) {
      return json(signedIn('t1', Date.now() + 30_000));
    }
    return json(signedIn('t2', Date.now() + 3_600_000));
  });
  vi.stubGlobal('fetch', fetchMock);

  render(
    <LocalAuthProvider>
      <AuthProbe />
    </LocalAuthProvider>
  );

  await waitFor(() => {
    expect(screen.getByTestId('state').textContent).toBe('true:true:u1');
  });

  fireEvent.click(screen.getByRole('button', { name: 'read token' }));
  await waitFor(() => {
    expect(screen.getByTestId('token').textContent).toBe('t2');
  });
  expect(fetchMock).toHaveBeenCalledTimes(2);
  expect(fetchMock).toHaveBeenLastCalledWith('/api/auth/session', {
    credentials: 'same-origin',
    cache: 'no-store',
  });
});

test('a signed-out session has no token', async () => {
  const fetchMock = vi.fn(async () => json({ signedIn: false }));
  vi.stubGlobal('fetch', fetchMock);

  render(
    <LocalAuthProvider>
      <AuthProbe />
    </LocalAuthProvider>
  );

  await waitFor(() => {
    expect(screen.getByTestId('state').textContent).toBe('true:false:');
  });

  fireEvent.click(screen.getByRole('button', { name: 'read token' }));
  await waitFor(() => {
    expect(screen.getByTestId('token').textContent).toBe('null');
  });
});

test('getToken keeps one identity across a re-render', async () => {
  seen.length = 0;
  const fetchMock = vi.fn(async () =>
    json(signedIn('t1', Date.now() + 3_600_000))
  );
  vi.stubGlobal('fetch', fetchMock);

  render(
    <LocalAuthProvider>
      <IdentityProbe />
    </LocalAuthProvider>
  );

  await waitFor(() => {
    expect(screen.getByRole('button').textContent).toMatch(LOADED_PREFIX);
  });
  fireEvent.click(screen.getByRole('button'));
  await waitFor(() => {
    expect(screen.getByRole('button').textContent).toBe('true:1');
  });

  expect(seen.length).toBeGreaterThan(1);
  expect(new Set(seen).size).toBe(1);
});

test('SignOutButton posts logout then assigns /sign-in', async () => {
  const fetchMock = vi.fn(async () => json({ signedIn: false }));
  vi.stubGlobal('fetch', fetchMock);
  const assign = vi.fn();
  const replace = vi.fn();
  Object.defineProperty(window, 'location', {
    configurable: true,
    value: { assign, replace },
  });

  render(
    <LocalAuthProvider>
      <SignOutButton />
    </LocalAuthProvider>
  );

  fireEvent.click(screen.getByRole('button', { name: 'Sign out' }));
  await waitFor(() => {
    expect(assign).toHaveBeenCalledWith('/sign-in');
  });
  expect(fetchMock).toHaveBeenCalledWith(
    '/api/auth/logout',
    expect.objectContaining({ method: 'POST', credentials: 'same-origin' })
  );
});

test('SignOutButton refuses an off-site or control-character redirectUrl', async () => {
  const fetchMock = vi.fn(async () => json({ ok: true }));
  vi.stubGlobal('fetch', fetchMock);
  const assign = vi.fn();
  Object.defineProperty(window, 'location', {
    configurable: true,
    value: { assign },
  });
  for (const bad of ['https://evil.example', '/%09/evil.example', '/\n/evil.example']) {
    assign.mockClear();
    const { unmount } = render(
      <LocalAuthProvider>
        <SignOutButton redirectUrl={bad} />
      </LocalAuthProvider>
    );
    fireEvent.click(screen.getByRole('button', { name: 'Sign out' }));
    await waitFor(() => {
      expect(assign).toHaveBeenCalledWith('/sign-in');
    });
    unmount();
  }
});

test('localSignUp reports a closed server and a network failure', async () => {
  const fetchMock = vi.fn();
  vi.stubGlobal('fetch', fetchMock);
  fetchMock.mockResolvedValueOnce(json({ error: 'Sign-ups are closed' }, 403));

  await expect(
    localSignUp({ email: 'ada@example.com', password: 'secret', name: 'Ada' })
  ).resolves.toEqual({
    ok: false,
    status: 403,
    message: 'Sign-ups are closed',
  });
  expect(fetchMock).toHaveBeenCalledWith(
    '/api/auth/signup',
    expect.objectContaining({ method: 'POST' })
  );

  fetchMock.mockRejectedValueOnce(new TypeError('fetch failed'));
  await expect(
    localSignUp({ email: 'ada@example.com', password: 'secret', name: 'Ada' })
  ).resolves.toEqual({ ok: false, status: 0 });
});

test('localSignUp forwards an invitation to the existing signup route', async () => {
  const inviteToken = 'a'.repeat(64);
  const input = { email: 'ada@example.test', password: 'fixture-password', name: 'Ada Fixture', inviteToken };
  const fetchMock = vi.fn(async () => json({ user }, 200));
  vi.stubGlobal('fetch', fetchMock);

  expect(await localSignUp(input)).toEqual({ ok: true });
  expect(fetchMock).toHaveBeenCalledWith('/api/auth/signup', expect.objectContaining({
    method: 'POST',
    body: JSON.stringify(input),
  }));
});
