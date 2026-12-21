'use client';

import type { ReactNode } from 'react';
import { LocalAuthProvider } from './client';

export function AuthProvider(props: {
  children: ReactNode;
  privacyUrl?: string;
  termsUrl?: string;
  helpUrl?: string;
  v3?: boolean;
}) {
  return <LocalAuthProvider>{props.children}</LocalAuthProvider>;
}
