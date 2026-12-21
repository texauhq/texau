import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { ForgotPasswordFlow, ResetPasswordFlow, VerifyEmailFlow } from './LocalEmailFlows';
import { LocalSignInFlow } from './LocalSignInFlow';
import { LocalSignUpFlow } from './LocalSignUpFlow';
import { localAuthMessage } from './localAuthSteps';

// The hosted client module does not export these. The oss build aliases this
// specifier to the local adapter, which does. surface.test.ts reads this import.
// @ts-expect-error hosted Clerk client has no localSignIn or localSignUp
import { localSignIn as ossLocalSignIn, localSignUp as ossLocalSignUp } from '@repo/auth/client';

void ossLocalSignIn;
void ossLocalSignUp;

const localSignIn = vi.hoisted(() => vi.fn());
const localSignUp = vi.hoisted(() => vi.fn());
const assign = vi.hoisted(() => vi.fn());
const lookupInvite = vi.hoisted(() => vi.fn());
const authState = vi.hoisted(() => ({ userId: null as string | null }));
vi.mock('@/services/membersApi', () => ({ getInviteByToken: lookupInvite }));

const caps = vi.hoisted(() => ({ emailEnabled: false, allowSignup: true }));
vi.mock('@/providers/CapabilitiesProvider', () => ({ useCapabilities: () => caps }));

vi.mock('next/navigation', () => ({
  useRouter: () => ({ push: vi.fn() }),
}));

vi.mock('@repo/auth/client', () => ({
  localSignIn: (...args: unknown[]) => localSignIn(...args),
  localSignUp: (...args: unknown[]) => localSignUp(...args),
  useAuth: () => ({ isLoaded: true, userId: authState.userId, getToken: () => Promise.resolve(authState.userId ? 'cached-fixture' : null) }),
  SignOutButton: ({ children }: { children: unknown }) => children,
  useSignIn: () => ({
    isLoaded: true,
    signIn: null,
    setActive: vi.fn(),
  }),
  useSignUp: () => ({
    isLoaded: true,
    signUp: null,
    setActive: vi.fn(),
  }),
}));

beforeEach(() => {
  caps.allowSignup = true;
  caps.emailEnabled = false;
  authState.userId = null;
  localSignIn.mockReset();
  localSignUp.mockReset();
  lookupInvite.mockReset();
  assign.mockReset();
  Object.defineProperty(window, 'location', {
    configurable: true,
    value: { assign },
  });
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function fill(label: string, value: string) {
  fireEvent.change(screen.getByLabelText(label), { target: { value } });
}

test('sign-in success goes to next', async () => {
  localSignIn.mockResolvedValue({ ok: true });
  render(<LocalSignInFlow next="/landing" signUpHref="/sign-up?redirect_url=%2Fworkbooks" />);

  const signInButton = screen.getByRole('button', { name: 'Sign in' });
  expect(signInButton.className).toContain('bg-secondary');
  expect(signInButton.className).toContain('text-secondary-foreground');

  fill('Email', 'maya@northbeam.io');
  fill('Password', 'correct-horse');
  fireEvent.click(signInButton);

  await waitFor(() => {
    expect(assign).toHaveBeenCalledWith('/landing');
  });
  expect(localSignIn).toHaveBeenCalledWith({
    email: 'maya@northbeam.io',
    password: 'correct-horse',
  });
  expect(screen.getByRole('link', { name: 'Create an account' }).getAttribute('href')).toBe(
    '/sign-up?redirect_url=%2Fworkbooks'
  );
});

test('sign-in success preserves deep link next and rejects unsafe return targets', async () => {
  localSignIn.mockResolvedValue({ ok: true });
  render(
    <LocalSignInFlow
      next="/landing?next=%2Fworkbooks%2Fwb1%2Ft1%3Fview%3D2"
      signUpHref="/sign-up"
    />
  );

  fill('Email', 'maya@northbeam.io');
  fill('Password', 'correct-horse');
  fireEvent.click(screen.getByRole('button', { name: 'Sign in' }));

  await waitFor(() => {
    expect(assign).toHaveBeenCalledWith(
      '/landing?next=%2Fworkbooks%2Fwb1%2Ft1%3Fview%3D2'
    );
  });
  cleanup();

  for (const unsafe of ['//evil.example', '///evil.example', 'http:evil.example', 'https://evil.example', '\\\\evil.example', '/sign-in']) {
    assign.mockReset();
    render(<LocalSignInFlow next={unsafe} signUpHref="/sign-up" />);
    fill('Email', 'maya@northbeam.io');
    fill('Password', 'correct-horse');
    fireEvent.click(screen.getByRole('button', { name: 'Sign in' }));
    await waitFor(() => {
      expect(assign).toHaveBeenCalledWith('/landing');
    });
    cleanup();
  }
});

test('wrong password shows the plain message', async () => {
  localSignIn.mockResolvedValue({ ok: false, status: 401 });
  render(<LocalSignInFlow next="/landing" signUpHref="/sign-up" />);

  fill('Email', 'maya@northbeam.io');
  fill('Password', 'nope');
  fireEvent.click(screen.getByRole('button', { name: 'Sign in' }));

  const alert = await screen.findByRole('alert');
  expect(alert.textContent).toContain(
    'That email and password do not match an account on this server.'
  );
  expect(assign).not.toHaveBeenCalled();
});

test('closed sign-ups show the exact banner', async () => {
  localSignUp.mockResolvedValue({ ok: false, status: 403 });
  render(<LocalSignUpFlow next="/about-you" signInHref="/sign-in" />);

  fill('First name', 'Maya');
  fill('Last name', 'Lindqvist');
  fill('Email', 'maya@northbeam.io');
  fill('Password', 'longenough');
  fireEvent.click(screen.getByRole('button', { name: 'Create account' }));

  expect(await screen.findByText('Sign-ups are closed on this server')).toBeTruthy();
  expect(
    screen.getByText('Ask the person who runs it to create your account.')
  ).toBeTruthy();
  expect(assign).not.toHaveBeenCalled();
});

test('direct signup shows a sign-in route when registration is closed', () => {
  caps.allowSignup = false;
  render(<LocalSignUpFlow next="/workbooks?invite=1" signInHref="/sign-in?redirect_url=%2Fworkbooks" />);

  expect(screen.queryByRole('button', { name: 'Create account' })).toBeNull();
  expect(screen.getByRole('link', { name: 'Sign in' }).getAttribute('href')).toBe(
    '/sign-in?redirect_url=%2Fworkbooks'
  );
  expect(lookupInvite).not.toHaveBeenCalled();
  expect(localSignUp).not.toHaveBeenCalled();
});

const inviteFixture = 'a'.repeat(64);

test('a pending local invitation allows signup on a closed server and returns to the invite', async () => {
  caps.allowSignup = false;
  lookupInvite.mockResolvedValue({ token: inviteFixture, status: 'pending', workspaceName: 'Fixture workspace' });
  localSignUp.mockResolvedValue({ ok: true });
  const next = `/invite?token=${inviteFixture}`;
  render(<LocalSignUpFlow next={next} signInHref="/sign-in" />);

  const submit = await screen.findByRole('button', { name: 'Create account' });
  fill('First name', 'Maya');
  fill('Last name', 'Lindqvist');
  fill('Email', 'maya@example.test');
  fill('Password', 'longenough');
  fireEvent.click(submit);

  await waitFor(() => expect(assign).toHaveBeenCalledWith(next));
  expect(lookupInvite).toHaveBeenCalledWith(inviteFixture);
  expect(localSignUp).toHaveBeenCalledWith({
    email: 'maya@example.test',
    password: 'longenough',
    name: 'Maya Lindqvist',
    inviteToken: inviteFixture,
  });
});

test.each([null, 'expired', 'accepted', 'declined'])(
  'a %s invite cannot open signup on a closed server',
  async (status) => {
    caps.allowSignup = false;
    lookupInvite.mockResolvedValue(status ? { token: inviteFixture, status } : null);
    render(<LocalSignUpFlow next={`/invite?inviteId=${inviteFixture}`} signInHref="/sign-in" />);

    expect(await screen.findByText(/Ask your admin for a new invitation/)).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Create account' })).toBeNull();
    expect(screen.queryByRole('link', { name: 'Back to invitation' })).toBeNull();
    expect(localSignUp).not.toHaveBeenCalled();
  }
);

test.each([
  ['/invite', null, false],
  ['/invite?token=short', null, true],
  [`/invite?token=${inviteFixture}`, null, true],
  [`/invite?token=${inviteFixture}`, 'expired', false],
])('an unavailable invitation drops the bad destination from fallback sign-in', async (next, status, allowSignup) => {
  caps.allowSignup = allowSignup;
  lookupInvite.mockResolvedValue(status ? { token: inviteFixture, status } : null);
  render(<LocalSignUpFlow next={next} signInHref={`/sign-in?redirect_url=${encodeURIComponent(next)}`} />);

  expect((await screen.findByRole('link', { name: 'Sign in' })).getAttribute('href')).toBe('/sign-in');
  const normalSignup = screen.queryByRole('link', { name: 'Create an account without this invitation' });
  expect(normalSignup?.getAttribute('href') ?? null).toBe(allowSignup ? '/sign-up' : null);
  expect(localSignUp).not.toHaveBeenCalled();
});

test('a temporary invite lookup error retries and keeps the sign-in destination', async () => {
  caps.allowSignup = false;
  lookupInvite
    .mockRejectedValueOnce(new Error('Unavailable'))
    .mockResolvedValueOnce({ token: inviteFixture, status: 'pending', workspaceName: 'Fixture workspace' });
  const next = `/invite?token=${inviteFixture}`;
  const signInHref = `/sign-in?redirect_url=${encodeURIComponent(next)}`;
  render(<LocalSignUpFlow next={next} signInHref={signInHref} />);

  const retry = await screen.findByRole('button', { name: 'Try again' });
  expect(screen.getByRole('link', { name: 'Sign in' }).getAttribute('href')).toBe(signInHref);
  fireEvent.click(retry);
  expect(await screen.findByRole('button', { name: 'Create account' })).toBeTruthy();
});

test('the initial sign-in screen leaves focus available for the browser skip link', () => {
  render(<LocalSignInFlow next="/landing" signUpHref="/sign-up" />);
  expect(document.activeElement).toBe(document.body);
});

test('blank signup focuses the first missing field and describes the password before submission', () => {
  render(<LocalSignUpFlow next="/about-you" signInHref="/sign-in" />);
  const submit = screen.getByRole('button', { name: 'Create account' });
  const firstName = screen.getByLabelText('First name');
  const password = screen.getByLabelText('Password');
  expect(document.getElementById(password.getAttribute('aria-describedby') ?? '')?.textContent ?? '')
    .toContain('At least 8 characters');

  fill('First name', '   ');
  submit.focus();
  fireEvent.click(submit);

  expect(document.activeElement).toBe(firstName);
  expect(firstName.getAttribute('aria-invalid')).toBe('true');
  expect(document.getElementById(firstName.getAttribute('aria-describedby') ?? '')?.textContent)
    .toContain('Enter your first name');
  expect(localSignUp).not.toHaveBeenCalled();
});

test('local sign-in rejects malformed email and focuses the field', () => {
  render(<LocalSignInFlow next="/landing" signUpHref="/sign-up" />);
  localSignIn.mockResolvedValue({ ok: false, status: 400 });
  const email = screen.getByLabelText('Email');

  fill('Email', 'invalid');
  fill('Password', 'correct-horse');
  fireEvent.click(screen.getByRole('button', { name: 'Sign in' }));

  expect(document.activeElement).toBe(email);
  expect(email.getAttribute('aria-invalid')).toBe('true');
  expect(localSignIn).not.toHaveBeenCalled();
});

test('busy signup rejects a second submit and restores the action after a rejection', async () => {
  let finish!: (result: { ok: false; status: number }) => void;
  localSignUp.mockReturnValue(new Promise((resolve) => { finish = resolve; }));
  render(<LocalSignUpFlow next="/about-you" signInHref="/sign-in" />);

  fill('First name', 'Maya');
  fill('Last name', 'Lindqvist');
  fill('Email', 'maya@northbeam.io');
  fill('Password', 'longenough');
  const submit = screen.getByRole<HTMLButtonElement>('button', { name: 'Create account' });
  fireEvent.click(submit);

  const pending = screen.getByRole<HTMLButtonElement>('button', { name: 'Creating account…' });
  expect(pending.disabled).toBe(true);
  fireEvent.submit(pending.form!);
  expect(localSignUp).toHaveBeenCalledTimes(1);

  finish({ ok: false, status: 409 });
  expect((await screen.findByRole<HTMLButtonElement>('button', { name: 'Create account' })).disabled).toBe(false);
  expect(screen.getByLabelText<HTMLInputElement>('Email').value).toBe('maya@northbeam.io');
});

test.each([
  ['forgot', <ForgotPasswordFlow />],
  ['reset', <ResetPasswordFlow token="fixture" />],
  ['verify', <VerifyEmailFlow token="fixture" next="/about-you" />],
])('%s recovery is unavailable when server email is disabled', (_flow, element) => {
  render(element);
  expect(screen.queryByRole('button')).toBeNull();
  expect(screen.getByRole('link', { name: 'Back to sign in' }).getAttribute('href')).toBe('/sign-in');
  expect(screen.getByText(/Contact your admin/)).toBeTruthy();
});

test('an expired verification link lets the user get a new link without losing their destination', async () => {
  caps.emailEnabled = true;
  vi.stubGlobal('fetch', vi.fn(async () => new Response(
    JSON.stringify({ error: 'This link has expired.' }), { status: 400 }
  )));
  render(<VerifyEmailFlow token="expired-fixture" next="/workbooks/w1/t1" />);

  expect((await screen.findByRole('alert')).textContent).toContain('This link has expired.');
  expect(screen.getByRole('link', { name: 'Get a new link' }).getAttribute('href')).toBe(
    '/verify-email?next=%2Fworkbooks%2Fw1%2Ft1'
  );
});

const currentSession = (id: string) => Response.json({
  signedIn: true, token: `session-fixture-${id}`, user: { id },
});
const verificationStatus = (emailVerified: boolean) => Response.json({
  data: { id: 'u1', email: 'maya@example.test', emailVerified },
});

test('the original tab checks once when focus and visibility events coincide and resumes the invitation', async () => {
  caps.emailEnabled = true;
  authState.userId = 'u1';
  const me = vi.fn<() => Promise<Response>>().mockResolvedValueOnce(verificationStatus(false));
  let finish!: (response: Response) => void;
  me.mockReturnValueOnce(new Promise((resolve) => { finish = resolve; }));
  vi.stubGlobal('fetch', vi.fn(async (url: string) => (
    url === '/api/auth/session' ? currentSession('u1') : me()
  )));
  const next = `/invite?token=${inviteFixture}`;
  render(<VerifyEmailFlow token="" next={next} />);

  expect(await screen.findByText(/return to this Check your email tab/i)).toBeTruthy();
  act(() => {
    window.dispatchEvent(new Event('focus'));
    document.dispatchEvent(new Event('visibilitychange'));
  });
  await waitFor(() => expect(me).toHaveBeenCalledTimes(2));
  finish(verificationStatus(true));
  await waitFor(() => expect(assign).toHaveBeenCalledWith(next));
  expect(me).toHaveBeenCalledTimes(2);
});

test('a prior account’s verified response cannot resume the flow after the browser account changes', async () => {
  caps.emailEnabled = true;
  authState.userId = 'u1';
  let account = 'u1';
  const me = vi.fn<() => Promise<Response>>().mockResolvedValueOnce(verificationStatus(false));
  let finish!: (response: Response) => void;
  me.mockReturnValueOnce(new Promise((resolve) => { finish = resolve; }));
  vi.stubGlobal('fetch', vi.fn(async (url: string) => (
    url === '/api/auth/session' ? currentSession(account) : me()
  )));
  render(<VerifyEmailFlow token="" next="/workbooks/w1/t1" />);

  fireEvent.click(await screen.findByRole('button', { name: "I've verified my email" }));
  await waitFor(() => expect(me).toHaveBeenCalledTimes(2));
  account = 'u2';
  finish(verificationStatus(true));

  expect((await screen.findByRole('link', { name: 'Sign in' })).getAttribute('href')).toBe('/sign-in');
  expect(assign).not.toHaveBeenCalled();
});

test('the email link confirms verification and points back to the original tab with a device fallback', async () => {
  caps.emailEnabled = true;
  vi.stubGlobal('fetch', vi.fn(async () => Response.json({ ok: true })));
  render(<VerifyEmailFlow token="verification-fixture" next="" />);

  expect(await screen.findByText(/return to the original Check your email tab/i)).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'Continue here' }));
  await waitFor(() => expect(assign).toHaveBeenCalledWith('/sign-in'));
});

test('short password never calls the server', async () => {
  render(<LocalSignUpFlow next="/about-you" signInHref="/sign-in" />);

  fill('First name', 'Maya');
  fill('Last name', 'Lindqvist');
  fill('Email', 'maya@northbeam.io');
  fill('Password', 'short');
  fireEvent.click(screen.getByRole('button', { name: 'Create account' }));

  expect(
    await screen.findByText('Use at least 8 characters for the password.')
  ).toBeTruthy();
  expect(screen.queryByText('At least 8 characters.')).toBeNull();
  expect(screen.getByLabelText('Password').getAttribute('aria-describedby')).toBe('local-su-password-error');
  expect(localSignUp).not.toHaveBeenCalled();
});

test('a missing last name never calls the server', async () => {
  render(<LocalSignUpFlow next="/about-you" signInHref="/sign-in" />);

  fill('First name', 'Maya');
  fill('Email', 'maya@northbeam.io');
  fill('Password', 'longenough');
  fireEvent.click(screen.getByRole('button', { name: 'Create account' }));

  expect(document.activeElement).toBe(screen.getByLabelText('Last name'));
  expect(screen.getByLabelText('Last name').getAttribute('aria-invalid')).toBe('true');
  expect(localSignUp).not.toHaveBeenCalled();
});

test('sign-up success goes to next', async () => {
  localSignUp.mockResolvedValue({ ok: true });
  render(<LocalSignUpFlow next="/about-you" signInHref="/sign-in?redirect_url=%2Fx" />);

  fill('First name', 'Maya');
  fill('Last name', 'Lindqvist');
  fill('Email', 'maya@northbeam.io');
  fill('Password', 'longenough');
  fireEvent.click(screen.getByRole('button', { name: 'Create account' }));

  await waitFor(() => {
    expect(assign).toHaveBeenCalledWith('/about-you');
  });
  expect(localSignUp).toHaveBeenCalledWith({
    email: 'maya@northbeam.io',
    password: 'longenough',
    name: 'Maya Lindqvist',
  });
  expect(screen.getByRole('link', { name: 'Sign in' }).getAttribute('href')).toBe(
    '/sign-in?redirect_url=%2Fx'
  );
});

test('no Google button; with email off, no reset link, only who to ask', () => {
  render(
    <>
      <LocalSignInFlow next="/landing" signUpHref="/sign-up" />
      <LocalSignUpFlow next="/about-you" signInHref="/sign-in" />
    </>
  );
  expect(screen.queryByText(/google/i)).toBeNull();
  expect(screen.queryByRole('link', { name: /forgot/i })).toBeNull();
  expect(screen.getByText(/Contact your admin/)).toBeTruthy();
});

test('with email on, sign-in links to forgot password', () => {
  caps.emailEnabled = true;
  render(<LocalSignInFlow next="/landing" signUpHref="/sign-up" />);
  expect(screen.getByRole('link', { name: 'Forgot password?' }).getAttribute('href')).toBe('/forgot-password');
  caps.emailEnabled = false;
});

test('sign-in offers account creation only when sign-ups are open', () => {
  render(<LocalSignInFlow next="/landing" signUpHref="/sign-up" />);
  expect(screen.getByRole('link', { name: 'Create an account' }).getAttribute('href')).toBe('/sign-up');
  cleanup();

  caps.allowSignup = false;
  render(<LocalSignInFlow next="/landing" signUpHref="/sign-up" />);
  expect(screen.queryByRole('link', { name: 'Create an account' })).toBeNull();
  caps.allowSignup = true;
});

test('localAuthMessage table', () => {
  expect(localAuthMessage('signup', { ok: false, status: 403 })).toEqual({
    title: 'Sign-ups are closed on this server',
    body: 'Ask the person who runs it to create your account.',
  });
  expect(localAuthMessage('signin', { ok: false, status: 401 })).toEqual({
    title: 'That email and password do not match an account on this server.',
  });
  expect(localAuthMessage('signup', { ok: false, status: 409 })).toEqual({
    title: 'An account already uses this email. Sign in instead.',
  });
  expect(localAuthMessage('signin', { ok: false, status: 429 })).toEqual({
    title: 'Too many tries. Wait a minute, then try again.',
  });
  expect(localAuthMessage('signup', { ok: false, status: 429 })).toEqual({
    title: 'Too many tries. Wait a minute, then try again.',
  });
  expect(
    localAuthMessage('signup', {
      ok: false,
      status: 400,
      message: 'Name is required',
    })
  ).toEqual({ title: 'Name is required' });
  expect(localAuthMessage('signin', { ok: false, status: 400 })).toEqual({
    title: 'Check the details, then try again.',
  });
  expect(localAuthMessage('signin', { ok: false, status: 0 })).toEqual({
    title: 'Could not reach the server. Try again.',
  });
  expect(
    localAuthMessage('signup', { ok: false, status: 503, message: 'down' })
  ).toEqual({ title: 'Could not reach the server. Try again.' });
  expect(
    localAuthMessage('signin', { ok: false, status: 404, message: 'Missing' })
  ).toEqual({ title: 'Missing' });
  expect(localAuthMessage('signup', { ok: false, status: 401 })).toEqual({
    title: 'Something went wrong. Try again.',
  });
  expect(localAuthMessage('signin', { ok: false, status: 403 })).toEqual({
    title: 'Something went wrong. Try again.',
  });
  expect(
    localAuthMessage('signup', { ok: false, status: 403, code: 'BAD_ORIGIN' })
  ).toEqual({
    title: 'This page is not the address this server was built for.',
    body: 'The proxy must pass the original Host, or the image must be built with that address.',
  });
});

test('with email on, sign-up goes to check your email, keeping next', async () => {
  caps.emailEnabled = true;
  localSignUp.mockResolvedValue({ ok: true });
  render(<LocalSignUpFlow next="/about-you" signInHref="/sign-in" />);
  fill('First name', 'Maya');
  fill('Last name', 'Lindqvist');
  fill('Email', 'maya@northbeam.io');
  fill('Password', 'longenough');
  fireEvent.click(screen.getByRole('button', { name: 'Create account' }));
  await vi.waitFor(() => expect(assign).toHaveBeenCalledWith('/verify-email?next=%2Fabout-you'));
  caps.emailEnabled = false;
});

test('sign-in button overrides the lighter secondary hover with a darker hover class', () => {
  render(<LocalSignInFlow next="/landing" signUpHref="/sign-up" />);
  const signInButton = screen.getByRole('button', { name: 'Sign in' });
  expect(signInButton.className).not.toContain('hover:bg-secondary/80');
  expect(signInButton.className).toContain('hover:bg-[color-mix(in_srgb,var(--secondary)_88%,black)]');
});
