import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from '@testing-library/react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { SignInFlow } from './SignInFlow';
import { SignUpFlow } from './SignUpFlow';
import {
  authErrorMessage,
  preferredSecondFactor,
  ssoCallbackUrl,
  ssoDestinations,
} from './authSteps';

const router = vi.hoisted(() => ({ push: vi.fn() }));
const clerk = vi.hoisted(() => ({
  signIn: null as unknown,
  signUp: null as unknown,
  setActive: vi.fn(),
  passwordEnabled: true,
}));

vi.mock('next/navigation', () => ({ useRouter: () => router }));
vi.mock('@repo/auth/client', () => ({
  useClerk: () => ({
    __unstable__environment: {
      userSettings: {
        attributes: { password: { enabled: clerk.passwordEnabled } },
      },
    },
  }),
  useSignIn: () => ({
    isLoaded: true,
    signIn: clerk.signIn,
    setActive: clerk.setActive,
  }),
  useSignUp: () => ({
    isLoaded: true,
    signUp: clerk.signUp,
    setActive: clerk.setActive,
  }),
}));

// Radix Checkbox measures itself; jsdom has no ResizeObserver.
globalThis.ResizeObserver ??= class {
  observe() {}
  unobserve() {}
  disconnect() {}
} as unknown as typeof ResizeObserver;

beforeEach(() => {
  clerk.passwordEnabled = true;
  router.push.mockReset();
  clerk.setActive.mockReset();
});
afterEach(cleanup);

test('helpers: error wording, second-factor order, safe Google destinations', () => {
  expect(
    authErrorMessage({ errors: [{ code: 'form_password_incorrect' }] })
  ).toMatch(/password is not right/);
  expect(
    authErrorMessage({
      errors: [{ code: 'other', longMessage: 'Clerk says no' }],
    })
  ).toBe('Clerk says no');
  expect(authErrorMessage(new Error('x'))).toBe(
    'Something went wrong. Try again.'
  );
  expect(
    preferredSecondFactor([
      { strategy: 'backup_code' },
      { strategy: 'phone_code' },
      { strategy: 'totp' },
    ])?.strategy
  ).toBe('totp');
  const url = new URL(
    ssoCallbackUrl('/landing?next=/workbooks', '/about-you'),
    'https://x.test'
  );
  expect(ssoDestinations(url.searchParams)).toEqual({
    signIn: '/landing?next=/workbooks',
    signUp: '/about-you',
  });
  expect(
    ssoDestinations(new URLSearchParams('in=https://evil.test&up=//evil'))
  ).toEqual({
    signIn: '/landing',
    signUp: '/about-you',
  });
});

function fakeSignIn() {
  const resource = {
    id: 'sia_1',
    status: null as string | null,
    createdSessionId: null as string | null,
    supportedFirstFactors: [] as {
      strategy: string;
      emailAddressId?: string;
    }[],
    supportedSecondFactors: [] as { strategy: string }[],
    create: vi.fn(async () => {
      resource.status = 'needs_first_factor';
      resource.supportedFirstFactors = [
        { strategy: 'password' },
        { strategy: 'email_code', emailAddressId: 'idn_1' },
        { strategy: 'reset_password_email_code', emailAddressId: 'idn_1' },
      ];
      return resource;
    }),
    attemptFirstFactor: vi.fn(),
    prepareFirstFactor: vi.fn(async () => resource),
    attemptSecondFactor: vi.fn(async () => {
      resource.status = 'complete';
      resource.createdSessionId = 'sess_2';
      return resource;
    }),
    prepareSecondFactor: vi.fn(async () => resource),
    authenticateWithRedirect: vi.fn(),
    resetPassword: vi.fn(),
  };
  return resource;
}

test('sign-in: email, wrong then right password, two-step code, then the session opens', async () => {
  const signIn = fakeSignIn();
  signIn.attemptFirstFactor
    .mockRejectedValueOnce({ errors: [{ code: 'form_password_incorrect' }] })
    .mockImplementationOnce(async () => {
      signIn.status = 'needs_second_factor';
      signIn.supportedSecondFactors = [
        { strategy: 'totp' },
        { strategy: 'backup_code' },
      ];
      return signIn;
    });
  clerk.signIn = signIn;
  render(
    <SignInFlow next="/landing" signUpNext="/about-you" signUpHref="/sign-up" />
  );

  fireEvent.change(screen.getByLabelText('Work email'), {
    target: { value: 'maya@northbeam.io' },
  });
  fireEvent.click(screen.getByRole('button', { name: 'Continue with email' }));
  expect(await screen.findByLabelText('Password')).toBeTruthy();
  expect(signIn.create).toHaveBeenCalledWith({
    identifier: 'maya@northbeam.io',
  });
  expect(screen.getByRole('button', { name: 'Forgot password?' })).toBeTruthy();
  const passwordSubmit = screen.getByRole('button', { name: 'Sign in' });
  expect(passwordSubmit.className).toContain('bg-secondary');
  expect(passwordSubmit.className).toContain('text-secondary-foreground');

  fireEvent.change(screen.getByLabelText('Password'), {
    target: { value: 'nope' },
  });
  fireEvent.click(screen.getByRole('button', { name: 'Sign in' }));
  expect(await screen.findByText(/password is not right/)).toBeTruthy();

  fireEvent.change(screen.getByLabelText('Password'), {
    target: { value: 'right-one' },
  });
  fireEvent.click(screen.getByRole('button', { name: 'Sign in' }));
  expect(await screen.findByLabelText('Authenticator code')).toBeTruthy();
  expect(
    screen.getByRole('button', { name: 'Use a backup code' })
  ).toBeTruthy();

  fireEvent.change(screen.getByLabelText('Authenticator code'), {
    target: { value: '123456' },
  });
  fireEvent.click(screen.getByRole('button', { name: 'Verify' }));
  await waitFor(() => expect(router.push).toHaveBeenCalledWith('/landing'));
  expect(signIn.attemptSecondFactor).toHaveBeenCalledWith({
    strategy: 'totp',
    code: '123456',
  });
  expect(clerk.setActive).toHaveBeenCalledWith({ session: 'sess_2' });
});

test('hosted sign-in retains the email and offers a new code after an expired one', async () => {
  const signIn = fakeSignIn();
  signIn.attemptFirstFactor.mockRejectedValue({ errors: [{ code: 'verification_expired' }] });
  clerk.signIn = signIn;
  render(<SignInFlow next="/landing" signUpNext="/about-you" signUpHref="/sign-up" />);

  fireEvent.change(screen.getByLabelText('Work email'), { target: { value: 'maya@northbeam.io' } });
  fireEvent.click(screen.getByRole('button', { name: 'Continue with email' }));
  fireEvent.click(await screen.findByRole('button', { name: 'Email me a code instead' }));
  const code = await screen.findByLabelText<HTMLInputElement>('Code');
  fireEvent.change(code, { target: { value: '123456' } });
  fireEvent.click(screen.getByRole('button', { name: 'Continue' }));
  expect(await screen.findByRole('alert')).toBeTruthy();
  expect(code.value).toBe('123456');

  fireEvent.click(screen.getByRole('button', { name: 'Send a new code' }));
  expect((await screen.findByRole('status')).textContent).toContain('Sent a new code');
  expect(screen.getByText('maya@northbeam.io')).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'Use a different email' }));
  const email = screen.getByLabelText<HTMLInputElement>('Work email');
  expect(email.value).toBe('maya@northbeam.io');
  expect(document.activeElement).toBe(email);
});

test('sign-in: Google goes through the callback with both destinations', async () => {
  const signIn = fakeSignIn();
  clerk.signIn = signIn;
  render(
    <SignInFlow next="/landing" signUpNext="/about-you" signUpHref="/sign-up" />
  );
  fireEvent.click(screen.getByRole('button', { name: 'Continue with Google' }));
  await waitFor(() =>
    expect(signIn.authenticateWithRedirect).toHaveBeenCalledWith({
      strategy: 'oauth_google',
      redirectUrl: '/sso-callback?in=%2Flanding&up=%2Fabout-you',
      redirectUrlComplete: '/landing',
    })
  );
});

test('hosted signup describes the password and focuses invalid work email', () => {
  const create = vi.fn();
  clerk.signUp = { id: null, create };
  render(<SignUpFlow next="/about-you" signInNext="/landing" signInHref="/sign-in" />);

  const password = screen.getByLabelText('Password');
  expect(document.getElementById(password.getAttribute('aria-describedby') ?? '')?.textContent ?? '')
    .toContain('At least 8 characters');
  const email = screen.getByLabelText('Work email');
  const submit = screen.getByRole('button', { name: 'Create account' });
  submit.focus();
  fireEvent.click(submit);

  expect(document.activeElement).toBe(email);
  expect(email.getAttribute('aria-invalid')).toBe('true');
  expect(create).not.toHaveBeenCalled();
});

test('sign-up: with passwords off in Clerk, it sends only the email and asks for the code', async () => {
  clerk.passwordEnabled = false;
  const signUp = {
    id: null,
    unverifiedFields: ['email_address'],
    create: vi.fn(async () => signUp),
    prepareEmailAddressVerification: vi.fn(async () => signUp),
  };
  clerk.signUp = signUp;
  render(<SignUpFlow next="/about-you" signInNext="/landing" signInHref="/sign-in" />);

  expect(screen.queryByLabelText('Password')).toBeNull();
  fireEvent.change(screen.getByLabelText('Work email'), { target: { value: 'maya@northbeam.io' } });
  fireEvent.click(screen.getByRole('button', { name: 'Create account' }));
  expect(await screen.findByLabelText('Verification code')).toBeTruthy();
  expect(signUp.create).toHaveBeenCalledWith({ emailAddress: 'maya@northbeam.io' });
});

test('hosted sign-in rejects a second submit while checking the password', async () => {
  const signIn = fakeSignIn();
  let reject!: (error: unknown) => void;
  signIn.attemptFirstFactor.mockReturnValue(new Promise((_resolve, fail) => { reject = fail; }));
  clerk.signIn = signIn;
  render(<SignInFlow next="/landing" signUpNext="/about-you" signUpHref="/sign-up" />);

  fireEvent.change(screen.getByLabelText('Work email'), { target: { value: 'maya@northbeam.io' } });
  fireEvent.click(screen.getByRole('button', { name: 'Continue with email' }));
  const password = await screen.findByLabelText<HTMLInputElement>('Password');
  fireEvent.change(password, { target: { value: 'incorrect' } });
  fireEvent.click(screen.getByRole('button', { name: 'Show password' }));
  expect(password.type).toBe('text');
  expect(signIn.attemptFirstFactor).not.toHaveBeenCalled();

  fireEvent.click(screen.getByRole('button', { name: 'Sign in' }));
  const pending = screen.getByRole<HTMLButtonElement>('button', { name: 'Signing in…' });
  expect(pending.disabled).toBe(true);
  fireEvent.submit(pending.form!);
  expect(signIn.attemptFirstFactor).toHaveBeenCalledTimes(1);

  reject({ errors: [{ code: 'form_password_incorrect' }] });
  expect((await screen.findByRole<HTMLButtonElement>('button', { name: 'Sign in' })).disabled).toBe(false);
  expect(password.value).toBe('incorrect');
});

test('sign-up: create, verify the emailed code, add required details, then the session opens', async () => {
  const signUp = {
    id: null as string | null,
    status: null as string | null,
    createdSessionId: null as string | null,
    unverifiedFields: [] as string[],
    missingFields: [] as string[],
    emailAddress: null,
    firstName: null,
    lastName: null,
    create: vi.fn(async () => {
      Object.assign(signUp, {
        id: 'sua_1',
        status: 'missing_requirements',
        unverifiedFields: ['email_address'],
        missingFields: ['first_name', 'legal_accepted'],
      });
      return signUp;
    }),
    prepareEmailAddressVerification: vi.fn(async () => signUp),
    attemptEmailAddressVerification: vi.fn(async () => {
      signUp.unverifiedFields = [];
      return signUp;
    }),
    update: vi.fn(async () => {
      Object.assign(signUp, {
        status: 'complete',
        createdSessionId: 'sess_9',
        missingFields: [],
      });
      return signUp;
    }),
    authenticateWithRedirect: vi.fn(),
  };
  clerk.signUp = signUp;
  render(
    <SignUpFlow next="/about-you" signInNext="/landing" signInHref="/sign-in" />
  );

  fireEvent.change(screen.getByLabelText('Work email'), {
    target: { value: 'maya@northbeam.io' },
  });
  fireEvent.change(screen.getByLabelText('Password'), {
    target: { value: 'short' },
  });
  fireEvent.click(screen.getByRole('button', { name: 'Create account' }));
  expect(
    await screen.findByText(/at least 8 characters for the password/)
  ).toBeTruthy();
  expect(signUp.create).not.toHaveBeenCalled();

  fireEvent.change(screen.getByLabelText('Password'), {
    target: { value: 'long-enough' },
  });
  fireEvent.click(screen.getByRole('button', { name: 'Create account' }));
  expect(await screen.findByLabelText('Verification code')).toBeTruthy();
  expect(signUp.prepareEmailAddressVerification).toHaveBeenCalledWith({
    strategy: 'email_code',
  });

  fireEvent.change(screen.getByLabelText('Verification code'), {
    target: { value: '424242' },
  });
  fireEvent.click(screen.getByRole('button', { name: 'Verify email' }));
  expect(await screen.findByLabelText('First name')).toBeTruthy();
  expect(screen.queryByLabelText('Last name')).toBeNull();

  fireEvent.change(screen.getByLabelText('First name'), {
    target: { value: 'Maya' },
  });
  fireEvent.click(screen.getByRole('button', { name: 'Finish' }));
  expect(await screen.findByText('Accept the terms to continue.')).toBeTruthy();

  fireEvent.click(screen.getByRole('checkbox'));
  fireEvent.click(screen.getByRole('button', { name: 'Finish' }));
  await waitFor(() => expect(router.push).toHaveBeenCalledWith('/about-you'));
  expect(signUp.update).toHaveBeenCalledWith({
    firstName: 'Maya',
    legalAccepted: true,
  });
  expect(clerk.setActive).toHaveBeenCalledWith({ session: 'sess_9' });
});
