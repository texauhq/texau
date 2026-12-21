'use client';

import { useEffect, useSyncExternalStore } from 'react';

let owner: string | null = null;
const listeners = new Set<() => void>();

function emit() {
  for (const listener of listeners) {
    listener();
  }
}

export function claimPanel(id: string) {
  if (owner === id) {
    return;
  }
  owner = id;
  emit();
}

export function releasePanel(id: string) {
  if (owner !== id) {
    return;
  }
  owner = null;
  emit();
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

function getOwner() {
  return owner;
}

export function usePanelSlot(id: string): boolean {
  const current = useSyncExternalStore(subscribe, getOwner, getOwner);
  useEffect(() => {
    claimPanel(id);
    return () => releasePanel(id);
  }, [id]);
  return current === id;
}
