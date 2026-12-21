'use client';

import { refreshRichApiConnected } from '@/hooks/richApiConnectedCache';
import { CONNECT_RICHAPI_HREF } from '@/lib/richapi';
import {
  createContext,
  lazy,
  Suspense,
  useCallback,
  useContext,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from 'react';

const LazyApiKeyDialog = lazy(() =>
  import('./ApiKeyDialog').then((mod) => ({ default: mod.ApiKeyDialog }))
);

export type ConnectRichApiContextValue = {
  openConnectRichApi: (onConnected?: () => void) => void;
};

const ConnectRichApiContext = createContext<ConnectRichApiContextValue | null>(
  null
);

const DEFAULT_CONNECT_RICHAPI: ConnectRichApiContextValue = {
  openConnectRichApi: () => {
    if (typeof window !== 'undefined') {
      window.location.assign(CONNECT_RICHAPI_HREF);
    }
  },
};

export function ConnectRichApiProvider({
  children,
}: {
  children: ReactNode;
}) {
  const [open, setOpen] = useState(false);
  const [mounted, setMounted] = useState(false);
  const onConnectedRef = useRef<(() => void) | undefined>(undefined);

  const openConnectRichApi = useCallback((onConnected?: () => void) => {
    onConnectedRef.current = onConnected;
    setMounted(true);
    setOpen(true);
  }, []);

  const handleOpenChange = useCallback((next: boolean) => {
    setOpen(next);
    if (!next) {
      onConnectedRef.current = undefined;
    }
  }, []);

  const handleSaved = useCallback(() => {
    const callback = onConnectedRef.current;
    onConnectedRef.current = undefined;
    refreshRichApiConnected();
    callback?.();
  }, []);

  const value = useMemo(
    () => ({ openConnectRichApi }),
    [openConnectRichApi]
  );

  return (
    <ConnectRichApiContext.Provider value={value}>
      {children}
      {mounted ? (
        <Suspense fallback={null}>
          <LazyApiKeyDialog
            open={open}
            onOpenChange={handleOpenChange}
            providerKey="richapi"
            onSaved={handleSaved}
          />
        </Suspense>
      ) : null}
    </ConnectRichApiContext.Provider>
  );
}

/**
 * Opens the in-place RichAPI key modal when inside `ConnectRichApiProvider`.
 * Safely falls back to `/settings/integrations?add=1` when called outside the provider.
 */
export function useConnectRichApi(): ConnectRichApiContextValue {
  const ctx = useContext(ConnectRichApiContext);
  return ctx ?? DEFAULT_CONNECT_RICHAPI;
}
