'use client';

import type { UpdateStatus } from '@/lib/updates';
import { useCapabilities } from '@/providers/CapabilitiesProvider';
import { useAdminApi } from '@/services/adminApi';
import { selectCurrentUser } from '@/store/selectors';
import { useEffect, useState } from 'react';
import { useSelector } from 'react-redux';

// One request per page load, shared by every component that asks.
let pending: Promise<UpdateStatus | null> | null = null;

export function resetUpdateStatusCache() {
  pending = null;
}

function isStatus(value: unknown): value is UpdateStatus {
  return (
    typeof value === 'object' &&
    value !== null &&
    typeof (value as UpdateStatus).current === 'string' &&
    typeof (value as UpdateStatus).latest === 'string' &&
    typeof (value as UpdateStatus).updateAvailable === 'boolean'
  );
}

export function useUpdateStatus(): { status: UpdateStatus | null } {
  const { edition } = useCapabilities();
  const user = useSelector(selectCurrentUser);
  const { getUpdateStatus, isAuthReady } = useAdminApi();
  const [status, setStatus] = useState<UpdateStatus | null>(null);
  const eligible = edition === 'oss' && user?.isPlatformAdmin === true;

  useEffect(() => {
    if (!eligible || isAuthReady === false) {
      return;
    }
    if (!pending) {
      pending = Promise.resolve()
        .then(() => getUpdateStatus())
        .then((body) => (isStatus(body) ? body : null))
        .catch(() => null);
    }
    let active = true;
    pending.then((next) => {
      if (active) {
        setStatus(next);
      }
    });
    return () => {
      active = false;
    };
  }, [eligible, getUpdateStatus, isAuthReady]);

  return { status: eligible ? status : null };
}
