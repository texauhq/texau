let leaving = false;

export function resetLocalSessionExpiry(): void {
  leaving = false;
}

// One flight. A second 401 while logout is in progress must not loop.
export async function expireLocalSession(): Promise<void> {
  if (leaving || typeof window === 'undefined') {
    return;
  }
  leaving = true;
  try {
    await fetch('/api/auth/logout', {
      method: 'POST',
      credentials: 'same-origin',
    });
  } catch {
    // Clearing the cookies is the logout. A dead auth route must not trap the user.
  }
  window.location.assign('/sign-in');
}
