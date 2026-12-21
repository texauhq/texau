'use client';

import {
  type Capabilities,
  type CapabilitiesSource,
  configUrl,
  defaultCapabilities,
  parseCapabilities,
} from '@/lib/capabilities';
import { edition } from '@/lib/edition';
import {
  createContext,
  type ReactNode,
  useContext,
  useEffect,
  useState,
} from 'react';

type Value = { capabilities: Capabilities; source: CapabilitiesSource };

const CapabilitiesContext = createContext<Value | null>(null);

// Module level, so remounts do not refetch.
let clientFetch: Promise<Capabilities | null> | null = null;

function fetchOnce(): Promise<Capabilities | null> {
  const url = configUrl(process.env.NEXT_PUBLIC_API_URL);
  if (!url) {
    return Promise.resolve(null);
  }
  clientFetch ??= fetch(url, { headers: { accept: 'application/json' } })
    .then((response) => (response.ok ? response.json() : null))
    .then(parseCapabilities)
    .catch(() => null);
  return clientFetch;
}

type CapabilitiesProviderProps = {
  readonly initial: Capabilities;
  readonly source: CapabilitiesSource;
  readonly children: ReactNode;
};

export function CapabilitiesProvider({
  initial,
  source,
  children,
}: CapabilitiesProviderProps) {
  const [value, setValue] = useState<Value>({ capabilities: initial, source });

  useEffect(() => {
    if (source !== 'default') {
      return;
    }
    let active = true;
    fetchOnce().then((parsed) => {
      if (active && parsed) {
        setValue({ capabilities: parsed, source: 'backend' });
      }
    });
    return () => {
      active = false;
    };
  }, [source]);

  return (
    <CapabilitiesContext.Provider value={value}>
      {children}
    </CapabilitiesContext.Provider>
  );
}

export function useCapabilities(): Capabilities {
  const value = useContext(CapabilitiesContext);
  return value ? value.capabilities : defaultCapabilities(edition());
}

export function useCapabilitiesSource(): CapabilitiesSource {
  return useContext(CapabilitiesContext)?.source ?? 'default';
}

export function useBillingEnabled(): boolean {
  const { billingEnabled } = useCapabilities();
  return edition() === 'hosted' && billingEnabled;
}

// Personal access tokens (Settings, API tokens). Off unless the backend says so.
export function useAgentAccessEnabled(): boolean {
  return useCapabilities().agentAccessEnabled;
}
