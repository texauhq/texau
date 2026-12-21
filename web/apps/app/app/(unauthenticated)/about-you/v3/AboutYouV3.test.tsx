import type { ReactNode } from 'react';
import { V3Provider } from '@/providers/V3Provider';
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from '@testing-library/react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import AboutYouRoute from '../page';
import { AboutYouV3, QUESTION_IDS } from './AboutYouV3';

// The shared Checkbox measures its size through Radix.
globalThis.ResizeObserver ??= class {
  observe() {}
  unobserve() {}
  disconnect() {}
};

const routerState = vi.hoisted(() => ({
  push: vi.fn(),
  replace: vi.fn(),
}));

const ensureAccount = vi.hoisted(() => vi.fn());
const auth = vi.hoisted(() => ({ isSignedIn: true }));
vi.mock('@/lib/ensureAccount', async (original) => ({
  ...(await original<typeof import('@/lib/ensureAccount')>()),
  ensureAccount,
}));

const client = vi.hoisted(() => ({
  post: vi.fn(),
  put: vi.fn(),
}));

// Radix Select does not open in jsdom. A native select keeps the label, options and value.
vi.mock('@repo/design-system/components/ui/select', () => {
  type P = { children?: ReactNode; value?: string; onValueChange?: (v: string) => void };
  return {
    Select: ({ children, value, onValueChange }: P) => (
      <select id="ob-role" value={value} onChange={(e) => onValueChange?.(e.target.value)}>
        <option value="">Choose one</option>
        {children}
      </select>
    ),
    SelectTrigger: () => null,
    SelectValue: () => null,
    SelectContent: ({ children }: P) => <>{children}</>,
    SelectItem: ({ children, value }: P) => <option value={value}>{children}</option>,
  };
});
vi.mock('@/services/apiClient', () => ({
  createApiClient: () => client,
}));

vi.mock('next/navigation', () => ({
  useRouter: () => routerState,
}));

vi.mock('@repo/auth/client', () => ({
  useAuth: () => ({
    isLoaded: true,
    isSignedIn: auth.isSignedIn,
    getToken: async () => 'jwt',
  }),
  useUser: () => ({ user: { id: 'user_1', firstName: 'Ann', lastName: null } }),
  SignOutButton: ({ children }: { children?: ReactNode }) => <>{children}</>,
}));

vi.mock('next/image', () => ({
  default: () => null,
}));

beforeEach(() => {
  routerState.push.mockReset();
  routerState.replace.mockReset();
  client.post.mockReset().mockResolvedValue({});
  client.put.mockReset().mockResolvedValue({});
  auth.isSignedIn = true;
  ensureAccount.mockReset().mockResolvedValue(ok);
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  sessionStorage.clear();
  vi.unstubAllEnvs();
});

const SUB = 'All optional. Your first goal decides what we show you first.';
const OSS_SUB = 'All optional. It sets what you see first, nothing else.';
const ok = { ok: true, pendingInvites: 0, joinableWorkspaces: 0 };
const check = (name: string) =>
  fireEvent.click(screen.getByRole('checkbox', { name }));
const press = (name: string) =>
  fireEvent.click(screen.getByRole('button', { name }));

test('about you is optional, and Skip says so to the server', async () => {
  render(<AboutYouV3 />);

  expect(screen.getByRole('heading', { name: 'About you' })).toBeTruthy();
  expect(screen.getByText(SUB)).toBeTruthy();
  expect(screen.getByRole('list', { name: 'Setup steps' })).toBeTruthy();
  expect(screen.getByRole('option', { name: 'Founder' })).toBeTruthy();
  expect(screen.getByRole('radio', { name: '2 to 10' })).toBeTruthy();
  expect(ensureAccount).toHaveBeenCalledTimes(1);
  expect(ensureAccount.mock.calls[0][1]).toEqual({
    firstName: 'Ann',
    lastName: null,
  });

  press('Skip');
  await waitFor(() =>
    expect(routerState.push).toHaveBeenCalledWith('/create-workspace?signup=1')
  );
  await waitFor(() => expect(client.put).toHaveBeenCalledTimes(1));
  expect(client.put.mock.calls[0].slice(0, 2)).toEqual([
    '/users/me',
    { isOnboarded: true, onboardingAnswers: { version: 1, skipped: true } },
  ]);
  expect(client.post).not.toHaveBeenCalled();
});

test('Skip leaves even when the server does not answer', async () => {
  client.put.mockRejectedValue({ status: 503 });
  render(<AboutYouV3 />);
  press('Skip');
  await waitFor(() =>
    expect(routerState.push).toHaveBeenCalledWith('/create-workspace?signup=1')
  );
});

test('Continue sends one PUT with stable keys, and keeps the answers when it fails', async () => {
  client.put.mockRejectedValueOnce({ status: 400 });
  render(<AboutYouV3 />);

  fireEvent.change(screen.getByLabelText('Your role'), {
    target: { value: 'revops_gtm' },
  });
  fireEvent.click(screen.getByRole('radio', { name: '11 to 50' }));
  // Ticked in the other order: the first goal in the list counts.
  check('Score or write copy with AI columns');
  check('Build a list of companies or people from scratch');
  press('Continue');

  expect(await screen.findByText('Your answers did not save')).toBeTruthy();
  expect(routerState.push).not.toHaveBeenCalled();
  expect(client.put).toHaveBeenCalledTimes(1);
  expect((screen.getByLabelText('Your role') as HTMLSelectElement).value).toBe(
    'revops_gtm'
  );

  press('Try again');
  await waitFor(() =>
    expect(routerState.push).toHaveBeenCalledWith(
      '/create-workspace?signup=1&goal=search'
    )
  );
  expect(client.put).toHaveBeenCalledTimes(2);
  expect(client.put.mock.calls[1].slice(0, 2)).toEqual([
    '/users/me',
    {
      isOnboarded: true,
      onboardingAnswers: {
        version: 1,
        role: 'revops_gtm',
        teamSize: '11_50',
        goals: ['build_list', 'ai_columns'],
      },
    },
  ]);
  expect(client.post).not.toHaveBeenCalled();
});

test('untouched Continue leaves empty answers out', async () => {
  render(<AboutYouV3 />);
  expect(screen.queryAllByRole('radio', { checked: true })).toHaveLength(0);
  expect(screen.queryAllByRole('checkbox', { checked: true })).toHaveLength(0);
  press('Continue');
  await waitFor(() =>
    expect(routerState.push).toHaveBeenCalledWith('/create-workspace?signup=1')
  );
  expect(client.put.mock.calls[0][1]).toEqual({ isOnboarded: true });
});

test.each([
  ['Find emails and phones for a list I have', 'list'],
  ['Build a list of companies or people from scratch', 'search'],
  ['Score or write copy with AI columns', 'ai'],
  ['Keep my CRM up to date', 'crm'],
])('the goal "%s" goes on as %s', async (label, goal) => {
  render(<AboutYouV3 />);
  check(label);
  press('Continue');
  await waitFor(() =>
    expect(routerState.push).toHaveBeenCalledWith(
      `/create-workspace?signup=1&goal=${goal}`
    )
  );
});

test.each(['Skip', 'Continue'])('after Back, the answers are still there and %s keeps them', async (button) => {
  render(<AboutYouV3 />);
  check('Build a list of companies or people from scratch');
  press('Continue');
  await waitFor(() => expect(routerState.push).toHaveBeenCalledTimes(1));
  cleanup();

  render(<AboutYouV3 />);
  const goal = screen.getByRole('checkbox', {
    name: 'Build a list of companies or people from scratch',
  });
  expect(goal.getAttribute('aria-checked')).toBe('true');
  // Cleared, so that Continue has nothing to send.
  fireEvent.click(goal);
  press(button);
  await waitFor(() => expect(routerState.push).toHaveBeenCalledTimes(2));
  expect(routerState.push).toHaveBeenLastCalledWith(
    '/create-workspace?signup=1&goal=search'
  );
  await waitFor(() => expect(client.put).toHaveBeenCalledTimes(2));
  expect(client.put.mock.calls[1][1]).toEqual({ isOnboarded: true });
});

test('the goal goes along to the workspace choice', async () => {
  ensureAccount.mockResolvedValue({ ...ok, joinableWorkspaces: 1 });
  render(<AboutYouV3 />);
  check('Keep my CRM up to date');
  press('Continue');
  await waitFor(() =>
    expect(routerState.push).toHaveBeenCalledWith('/select-workspace?goal=crm')
  );
});

test('Skip waits at most 5 seconds for the account', async () => {
  vi.useFakeTimers();
  ensureAccount.mockReturnValue(new Promise(() => undefined));
  render(<AboutYouV3 />);
  press('Skip');
  await vi.advanceTimersByTimeAsync(4900);
  expect(routerState.push).not.toHaveBeenCalled();
  await vi.advanceTimersByTimeAsync(200);
  expect(routerState.push).toHaveBeenCalledWith('/create-workspace?signup=1');
});

test('Skip works while Continue is saving, and leaves once with the answers kept', async () => {
  let finish: (value: unknown) => void = () => undefined;
  client.put.mockReturnValue(
    new Promise((resolve) => {
      finish = resolve;
    })
  );
  render(<AboutYouV3 />);
  check('Keep my CRM up to date');
  press('Continue');
  await waitFor(() => expect(client.put).toHaveBeenCalledTimes(1));
  press('Skip');
  await waitFor(() =>
    expect(routerState.push).toHaveBeenCalledWith(
      '/create-workspace?signup=1&goal=crm'
    )
  );
  finish({});
  await new Promise((resolve) => setTimeout(resolve, 10));
  expect(routerState.push).toHaveBeenCalledTimes(1);
  expect(client.put).toHaveBeenCalledTimes(1);
});

test.each([
  ['disposable', 0],
  ['not_verified', 0],
  ['already_registered', 0],
  ['temporary', 1],
])('Skip with the account failure %s', async (reason, pushes) => {
  ensureAccount.mockResolvedValue({ ok: false, reason });
  render(<AboutYouV3 />);
  await screen.findByRole('alert');
  press('Skip');
  await waitFor(() => expect(ensureAccount).toHaveBeenCalledTimes(2));
  await new Promise((resolve) => setTimeout(resolve, 10));
  expect(routerState.push).toHaveBeenCalledTimes(pushes);
  expect(screen.getByRole('button', { name: 'Skip' }).hasAttribute('disabled')).toBe(pushes === 1);
});

test.each([
  [{ pendingInvites: 1 }, 'Continue'],
  [{ joinableWorkspaces: 2 }, 'Continue'],
  [{ pendingInvites: 1 }, 'Skip'],
])('%j goes to the workspace choice after %s', async (counts, button) => {
  ensureAccount.mockResolvedValue({ ...ok, ...counts });
  render(<AboutYouV3 />);
  press(button);
  await waitFor(() =>
    expect(routerState.push).toHaveBeenCalledWith('/select-workspace')
  );
});

test('Continue waits for the account before it saves', async () => {
  let finish: (value: typeof ok) => void = () => undefined;
  ensureAccount.mockReturnValue(
    new Promise((resolve) => {
      finish = resolve;
    })
  );
  render(<AboutYouV3 />);
  press('Continue');
  await Promise.resolve();
  expect(client.put).not.toHaveBeenCalled();
  finish(ok);
  await waitFor(() => expect(client.put).toHaveBeenCalledTimes(1));
  expect(ensureAccount).toHaveBeenCalledTimes(1);
});

test('leaving the page during a save does not pull the user back', async () => {
  let finish: (value: unknown) => void = () => undefined;
  client.put.mockReturnValue(
    new Promise((resolve) => {
      finish = resolve;
    })
  );
  const { unmount } = render(<AboutYouV3 />);
  press('Continue');
  await waitFor(() => expect(client.put).toHaveBeenCalled());
  unmount();
  finish({});
  await new Promise((resolve) => setTimeout(resolve, 10));
  expect(routerState.push).not.toHaveBeenCalled();
});

test.each([
  [
    'disposable',
    'This email address cannot be used',
    'Temporary addresses are not accepted. Sign out and use a work or personal address.',
    'Sign out',
  ],
  [
    'not_verified',
    'Verify your email first',
    'Open the code we sent you, then try again.',
    'Try again',
  ],
  [
    'already_registered',
    'This email already has an account',
    'Sign out and sign in the way you did before, or contact support@texau.com.',
    'Sign out',
  ],
  [
    'temporary',
    'We could not set up your account yet',
    'Nothing is lost. Try again in a moment.',
    'Try again',
  ],
])('account failure %s says what to do', async (reason, title, body, button) => {
  ensureAccount.mockResolvedValue({ ok: false, reason });
  render(<AboutYouV3 />);
  const alert = await screen.findByRole('alert');
  expect(alert.textContent).toContain(title);
  expect(alert.textContent).toContain(body);
  expect(screen.getByRole('button', { name: button })).toBeTruthy();

  press('Continue');
  await waitFor(() => expect(ensureAccount).toHaveBeenCalledTimes(2));
  expect(client.put).not.toHaveBeenCalled();
  expect(routerState.push).not.toHaveBeenCalled();
});

test('after a failed account, Try again sets it up and Continue goes on', async () => {
  ensureAccount.mockResolvedValueOnce({ ok: false, reason: 'temporary' });
  render(<AboutYouV3 />);
  fireEvent.click(await screen.findByRole('button', { name: 'Try again' }));
  await waitFor(() => expect(screen.queryByRole('alert')).toBeNull());
  press('Continue');
  await waitFor(() => expect(routerState.push).toHaveBeenCalledTimes(1));
  expect(ensureAccount).toHaveBeenCalledTimes(2);
});

test('a signed-out visitor goes to sign in', async () => {
  auth.isSignedIn = false;
  render(<AboutYouV3 />);
  await waitFor(() =>
    expect(routerState.replace).toHaveBeenCalledWith('/sign-in')
  );
  expect(ensureAccount).not.toHaveBeenCalled();
});

test('self-host keeps its copy, its answer routes and its next screen', async () => {
  vi.stubEnv('NEXT_PUBLIC_TEXAU_EDITION', 'oss');
  client.post.mockRejectedValueOnce(new Error('down'));
  render(<AboutYouV3 />);
  expect(screen.getByText(OSS_SUB)).toBeTruthy();
  fireEvent.change(screen.getByLabelText('Your role'), {
    target: { value: 'founder' },
  });
  fireEvent.click(screen.getByRole('radio', { name: 'Just me' }));
  check('Build a list of companies or people from scratch');
  press('Continue');
  expect(await screen.findByText('Your answers did not save')).toBeTruthy();
  expect(client.put).not.toHaveBeenCalled();

  client.post.mockClear();
  press('Try again');
  await waitFor(() =>
    expect(routerState.push).toHaveBeenCalledWith('/create-workspace?signup=1')
  );
  expect(client.post.mock.calls).toEqual([
    [`/onboarding/questionnaire/${QUESTION_IDS.role}`, { answerText: 'Founder' }],
    [`/onboarding/questionnaire/${QUESTION_IDS.team}`, { answerText: 'Just me' }],
    [
      `/onboarding/questionnaire/${QUESTION_IDS.goals}`,
      { answerTextArray: ['Build a list of companies or people from scratch'] },
    ],
  ]);
  expect(client.put).toHaveBeenCalledWith('/users/me', { isOnboarded: true });
  expect(ensureAccount).not.toHaveBeenCalled();
});

test('a true flag shows about you and a false flag keeps the old questions', () => {
  const { unmount } = render(
    <V3Provider initial={true}>
      <AboutYouRoute />
    </V3Provider>
  );
  expect(screen.getByRole('heading', { name: 'About you' })).toBeTruthy();
  expect(
    screen.queryByRole('heading', { name: 'Tell us about yourself' })
  ).toBeNull();
  unmount();

  render(
    <V3Provider initial={false}>
      <AboutYouRoute />
    </V3Provider>
  );
  expect(
    screen.getByRole('heading', { name: 'Tell us about yourself' })
  ).toBeTruthy();
  expect(screen.getByText('Company Name')).toBeTruthy();
  expect(screen.queryByText(SUB)).toBeNull();
});
