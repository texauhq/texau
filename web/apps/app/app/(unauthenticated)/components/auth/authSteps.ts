import { safeNext } from '@/lib/safeNext';

type ClerkErrorLike = {
  errors?: { code?: string; message?: string; longMessage?: string }[];
};

// Plain-language text for the Clerk error codes people actually hit. Anything else uses Clerk's own message.
const MESSAGES: Record<string, string> = {
  form_identifier_not_found:
    'No account uses this email. Check it, or create an account.',
  form_password_incorrect:
    'That password is not right. Try again, or reset it.',
  form_code_incorrect:
    'That code is not right. Check the latest email and try again.',
  verification_expired: 'That code has expired. Send a new one.',
  form_identifier_exists:
    'An account already uses this email. Sign in instead.',
  form_password_pwned:
    'This password appeared in a data breach. Choose a different one.',
  form_password_length_too_short: 'Use at least 8 characters for the password.',
  too_many_requests: 'Too many tries. Wait a minute, then try again.',
  strategy_for_user_invalid:
    'This account cannot sign in that way. Try another option.',
};

export function authErrorCode(error: unknown): string | undefined {
  return (error as ClerkErrorLike | null)?.errors?.[0]?.code;
}

export function authErrorMessage(
  error: unknown,
  fallback = 'Something went wrong. Try again.'
): string {
  const first = (error as ClerkErrorLike | null)?.errors?.[0];
  if (!first) {
    return fallback;
  }
  return (
    (first.code && MESSAGES[first.code]) ||
    first.longMessage ||
    first.message ||
    fallback
  );
}

type Factor = {
  strategy: string;
  emailAddressId?: string;
  phoneNumberId?: string;
  safeIdentifier?: string;
};

/** The first-factor screens this form supports, from what Clerk says the account allows. */
export function firstFactorOptions(factors: Factor[] | null | undefined) {
  const list = factors ?? [];
  return {
    password: list.some((f) => f.strategy === 'password'),
    emailCode: list.find((f) => f.strategy === 'email_code'),
    reset: list.find((f) => f.strategy === 'reset_password_email_code'),
  };
}

/** Second factor to ask for first: an authenticator app, then a text code, then an email code. */
export function preferredSecondFactor(
  factors: Factor[] | null | undefined
): Factor | undefined {
  const list = factors ?? [];
  for (const strategy of ['totp', 'phone_code', 'email_code']) {
    const factor = list.find((f) => f.strategy === strategy);
    if (factor) {
      return factor;
    }
  }
  return list.find((f) => f.strategy === 'backup_code');
}

/** Where Google sends people back to, carrying the two safe destinations. */
export function ssoCallbackUrl(signInNext: string, signUpNext: string): string {
  const query = new URLSearchParams({ in: signInNext, up: signUpNext });
  return `/sso-callback?${query.toString()}`;
}

/** The callback page reads its destinations back; anything unsafe falls back. */
export function ssoDestinations(search: URLSearchParams): {
  signIn: string;
  signUp: string;
} {
  return {
    signIn: safeNext(search.get('in'), '/landing'),
    signUp: safeNext(search.get('up'), '/about-you'),
  };
}
