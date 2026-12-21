// Kept free of API imports so ConnectRichApiContext can refresh the status
// without loading the API client (and env validation) into every consumer.

export type RichApiStatus = 'connected' | 'missing' | 'unknown';

export const byWorkspace = new Map<string, Promise<RichApiStatus>>();

export const listeners = new Set<() => void>();

/** Clears the cached RichAPI status and triggers mounted hooks to reload. */
export function refreshRichApiConnected(): void {
  byWorkspace.clear();
  for (const notify of listeners) {
    notify();
  }
}

export type ProviderRow = {
  packageKey?: string;
  isConnected?: boolean;
  connectionStatus?: string | null;
};

// isConnected means a row exists. connectionStatus is the verification flag
// the providers payload adds when a row exists. Hide only when that flag is
// absent or "verified"; pending, error and expired still need a key.
export function richApiReady(providers: ProviderRow[]): boolean {
  const provider = providers.find((item) => item.packageKey === 'richapi');
  if (!provider?.isConnected) {
    return false;
  }
  if (
    provider.connectionStatus === undefined ||
    provider.connectionStatus === null
  ) {
    return true;
  }
  return provider.connectionStatus === 'verified';
}
