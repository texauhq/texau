/**
 * @fileoverview Browser Storage Cleanup Utility
 *
 * Clears localStorage and sessionStorage during sign-out to ensure
 * no stale app data persists. Cookies are NOT cleared here because
 * Clerk's signOut() needs its own cookies to process the sign-out
 * request — clearing them beforehand causes an infinite redirect loop.
 */

/**
 * Clears localStorage and sessionStorage.
 * Called before Clerk's signOut() during the sign-out flow.
 *
 * Note: Cookies are intentionally NOT cleared here.
 * Clerk manages its own auth cookies during signOut().
 */
export function clearAllBrowserStorage(): void {
    try {
        window.localStorage.clear();
    } catch (error) {
        console.warn('[SignOut] Failed to clear localStorage:', error);
    }

    try {
        window.sessionStorage.clear();
    } catch (error) {
        console.warn('[SignOut] Failed to clear sessionStorage:', error);
    }
}
