'use client';

import { useWorkspace } from '@/hooks/useWorkspace';
import { useRichApiRequired } from '@/hooks/useRichApiRequired';
import { useIntegrationsApi } from '@/services/integrationsApi';
import { usePathname } from 'next/navigation';
import { useEffect, useRef, useState } from 'react';
import {
  byWorkspace,
  listeners,
  type ProviderRow,
  type RichApiStatus,
  richApiReady,
  refreshRichApiConnected,
} from './richApiConnectedCache';

export type RichApiConnected = 'loading' | RichApiStatus;

type ProvidersPayload = {
  data?: ProviderRow[] | null;
};

export { refreshRichApiConnected };

function load(
  workspaceId: string,
  getProviders: () => Promise<ProvidersPayload>
): Promise<Exclude<RichApiConnected, 'loading'>> {
  const cached = byWorkspace.get(workspaceId);
  if (cached) {
    return cached;
  }
  const pending = Promise.resolve()
    .then(() => getProviders())
    .then((response) => {
      const data = Array.isArray(response?.data) ? response.data : [];
      return richApiReady(data) ? 'connected' : 'missing';
    })
    .catch(() => 'unknown' as const);
  byWorkspace.set(workspaceId, pending);
  return pending;
}

export function useRichApiConnected(): RichApiConnected {
  const richApiRequired = useRichApiRequired();
  const { currentWorkspace } = useWorkspace();
  const { getProviders, isAuthReady } = useIntegrationsApi();
  const pathname = usePathname() ?? '';
  const workspaceId = currentWorkspace?.id ?? '';
  const leftIntegrations = useRef(false);
  const [version, setVersion] = useState(0);
  const [status, setStatus] = useState<RichApiConnected>(
    richApiRequired ? 'loading' : 'connected'
  );

  useEffect(() => {
    const bump = () => setVersion((current) => current + 1);
    listeners.add(bump);
    return () => {
      listeners.delete(bump);
    };
  }, []);

  // biome-ignore lint/correctness/useExhaustiveDependencies: version bumps trigger reload on refreshRichApiConnected()
  useEffect(() => {
    if (!richApiRequired) {
      setStatus('connected');
      return;
    }
    // getProviders throws until auth is ready. Do not cache that miss.
    if (workspaceId === '' || isAuthReady === false) {
      return;
    }
    // The connect screen is where the key changes. Drop the cached read on
    // the way out so the bar can hide once the key is verified.
    const onIntegrations = pathname.startsWith('/settings/integrations');
    if (onIntegrations) {
      leftIntegrations.current = true;
    } else if (leftIntegrations.current) {
      leftIntegrations.current = false;
      byWorkspace.delete(workspaceId);
    }
    let active = true;
    load(workspaceId, getProviders).then((next) => {
      if (active) {
        setStatus(next);
      }
    });
    return () => {
      active = false;
    };
  }, [
    getProviders,
    isAuthReady,
    pathname,
    richApiRequired,
    version,
    workspaceId,
  ]);

  if (!richApiRequired) {
    return 'connected';
  }
  return status;
}
