/**
 * Opens the Chatwoot widget panel. Retries briefly if the SDK has not finished loading.
 */
export function openChatwoot(): void {
  if (typeof window === 'undefined') return;

  const tryOpen = (attempt: number) => {
    const toggle = (
      window as Window & {
        $chatwoot?: { toggle?: (state?: 'open' | 'close') => void };
      }
    ).$chatwoot?.toggle;

    if (toggle) {
      toggle('open');
      return;
    }
    if (attempt >= 20) return;
    window.setTimeout(() => tryOpen(attempt + 1), 150);
  };

  tryOpen(0);
}
