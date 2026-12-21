import 'server-only';
import { cache } from 'react';
import {
  type Capabilities,
  type CapabilitiesSource,
  configUrl,
  defaultCapabilities,
  parseCapabilities,
} from './capabilities';
import { type Edition, edition } from './edition';

type CapabilitiesResult = {
  capabilities: Capabilities;
  source: CapabilitiesSource;
};

export async function fetchCapabilities(
  base: string | undefined,
  ed: Edition,
  fetchImpl: typeof fetch = fetch
): Promise<CapabilitiesResult> {
  const fallback: CapabilitiesResult = {
    capabilities: defaultCapabilities(ed),
    source: 'default',
  };
  const url = configUrl(base);
  if (!url) {
    return fallback;
  }
  try {
    const response = await fetchImpl(url, {
      next: { revalidate: 300 },
      signal: AbortSignal.timeout(3000),
      headers: { accept: 'application/json' },
    });
    if (!response.ok) {
      return fallback;
    }
    const parsed = parseCapabilities(await response.json());
    return parsed ? { capabilities: parsed, source: 'backend' } : fallback;
  } catch {
    return fallback;
  }
}

// One call per request. Next's data cache keeps the result for 300 s.
export const getCapabilities = cache(() =>
  fetchCapabilities(
    process.env.TEXAU_API_INTERNAL_URL ?? process.env.NEXT_PUBLIC_API_URL,
    edition()
  )
);
