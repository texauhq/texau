/**
 * Returns the normalised URL when `value` is an http(s) URL, otherwise null.
 * Cell values come from imports, webhooks and providers, so a `javascript:`
 * or `data:` value must never reach `window.open`.
 */
export function safeExternalUrl(value: unknown): string | null {
  if (typeof value !== 'string') {
    return null;
  }
  try {
    const url = new URL(value.trim());
    return url.protocol === 'http:' || url.protocol === 'https:'
      ? url.href
      : null;
  } catch {
    return null;
  }
}

export function openExternalUrl(value: unknown): boolean {
  const href = safeExternalUrl(value);
  if (href === null) {
    return false;
  }
  window.open(href, '_blank', 'noopener,noreferrer');
  return true;
}
