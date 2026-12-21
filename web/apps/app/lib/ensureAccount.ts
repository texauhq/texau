import { isHosted } from '@/lib/edition';
import { createApiClient } from '@/services/apiClient';

export type AccountFailure =
  | 'not_verified'
  | 'disposable'
  | 'already_registered'
  | 'inactive'
  | 'temporary';

export type AccountResult =
  | { ok: true; pendingInvites: number; joinableWorkspaces: number }
  | { ok: false; reason: AccountFailure };

type Names = { firstName?: string | null; lastName?: string | null };

type AccountBody = {
  data?: { pendingInvites?: number; joinableWorkspaces?: number };
};

const RETRY_WAITS_MS = [500, 1500];
const TRY_LIMIT_MS = 10_000;

const FAILURES: Record<string, AccountFailure> = {
  EMAIL_NOT_VERIFIED: 'not_verified',
  DISPOSABLE_EMAIL: 'disposable',
  EMAIL_ALREADY_REGISTERED: 'already_registered',
  ACCOUNT_INACTIVE: 'inactive',
};

const NOTHING_OPEN: AccountResult = {
  ok: true,
  pendingInvites: 0,
  joinableWorkspaces: 0,
};

function canRetry(error: unknown): boolean {
  // No status means that no answer arrived.
  const status = (error as { status?: number } | null)?.status ?? 0;
  return status === 0 || status === 429 || status >= 500;
}

/** Clerk's token may be old or not ready yet. A suspended account has its own code, ACCOUNT_INACTIVE. */
function canRetrySignIn(error: unknown): boolean {
  return (
    canRetry(error) ||
    (error as { code?: string } | null)?.code === 'UNAUTHORIZED'
  );
}

async function readyToken(
  getToken: () => Promise<string | null>
): Promise<string> {
  const token = await getToken();
  if (!token) {
    throw { status: 0, message: 'No session token yet' };
  }
  return token;
}

/** Three tries of at most 10 seconds each. Only for requests that are safe to repeat. */
export async function withRetry<T>(
  run: (signal: AbortSignal) => Promise<T>,
  retryable: (error: unknown) => boolean = canRetry
): Promise<T> {
  for (let attempt = 0; ; attempt += 1) {
    const controller = new AbortController();
    let timer: ReturnType<typeof setTimeout> | undefined;
    const limit = new Promise<never>((_resolve, reject) => {
      timer = setTimeout(() => {
        controller.abort();
        reject({ status: 0, message: 'The server did not answer in time' });
      }, TRY_LIMIT_MS);
    });
    try {
      return await Promise.race([run(controller.signal), limit]);
    } catch (error) {
      if (attempt >= RETRY_WAITS_MS.length || !retryable(error)) {
        throw error;
      }
    } finally {
      clearTimeout(timer);
    }
    await new Promise((resolve) =>
      setTimeout(resolve, RETRY_WAITS_MS[attempt])
    );
  }
}

/** The Clerk user a session token is for. Empty when the token cannot be read. */
function subjectOf(token: string | null): string {
  try {
    const payload = (token ?? '').split('.')[1] ?? '';
    const json = atob(payload.replace(/-/g, '+').replace(/_/g, '/'));
    return (JSON.parse(json) as { sub?: string }).sub ?? '';
  } catch {
    return '';
  }
}

async function request(
  getToken: () => Promise<string | null>,
  names: Names,
  subject: string
): Promise<AccountResult> {
  try {
    const response = await withRetry(async (signal) => {
      const token = await readyToken(getToken);
      if (subjectOf(token) !== subject) {
        // Someone else signed in between two tries. These names are not theirs.
        throw { status: 401, message: 'The signed-in user changed' };
      }
      return createApiClient(token).post<AccountBody>(
        '/auth/clerk',
        {
          token,
          firstName: names.firstName ?? '',
          lastName: names.lastName ?? '',
        },
        { signal }
      );
    }, canRetrySignIn);
    const counts = response.data.data;
    return {
      ok: true,
      pendingInvites: counts?.pendingInvites ?? 0,
      joinableWorkspaces: counts?.joinableWorkspaces ?? 0,
    };
  } catch (error) {
    const { code, message } = (error ?? {}) as {
      code?: string;
      message?: string;
    };
    // The code comes first: the EMAIL_ALREADY_REGISTERED text also says "already exists".
    const reason = code ? FAILURES[code] : undefined;
    if (reason) {
      return { ok: false, reason };
    }
    // The API before this release answers 409 for a user it already has.
    return message?.includes('already exists')
      ? NOTHING_OPEN
      : { ok: false, reason: 'temporary' };
  }
}

// By user: after a quick sign-out and sign-in the next user must not get the answer of the last.
const inFlight = new Map<string, Promise<AccountResult>>();

/**
 * Makes the backend account behind a Clerk sign-in, or finds it. Safe to call from every entry
 * screen. Calls at the same time for one user share one request. It never rejects. Self-host has its account
 * from sign-up, so it sends nothing.
 */
export async function ensureAccount(
  getToken: () => Promise<string | null>,
  names: Names = {}
): Promise<AccountResult> {
  if (!isHosted()) {
    return NOTHING_OPEN;
  }
  let subject: string;
  try {
    subject = subjectOf(await withRetry(() => readyToken(getToken)));
  } catch {
    return { ok: false, reason: 'temporary' };
  }
  const running = inFlight.get(subject);
  if (running) {
    return running;
  }
  const started = request(getToken, names, subject).finally(() => {
    inFlight.delete(subject);
  });
  inFlight.set(subject, started);
  return started;
}
