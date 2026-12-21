'use client';

import { useCapabilities } from '@/providers/CapabilitiesProvider';

/** Whether the instance requires workspaces to connect their own RichAPI key. */
export function useRichApiRequired(): boolean {
  return useCapabilities().richApiRequired;
}
