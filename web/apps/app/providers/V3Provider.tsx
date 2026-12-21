'use client';

import { createContext, useContext, type ReactNode } from 'react';

const V3Context = createContext(false);

type V3ProviderProps = {
  readonly initial: boolean;
  readonly children: ReactNode;
};

export function V3Provider({ initial, children }: V3ProviderProps) {
  return <V3Context.Provider value={initial}>{children}</V3Context.Provider>;
}

export function useV3(): boolean {
  return useContext(V3Context);
}
