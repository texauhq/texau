'use client';

import { useWorkspace } from '@/hooks/useWorkspace';
import {
  STEPS,
  dismiss,
  nextStep,
  parseProgress,
  readRaw,
  subscribe,
  type Step,
} from '@/lib/gettingStarted';
import { X } from 'lucide-react';
import Link from 'next/link';
import { useSyncExternalStore } from 'react';

const COPY: Record<Step, { text: string; href: string }> = {
  import: { text: 'Import a list', href: '/workbooks?new=1&import=1' },
  enrich: { text: 'Add an enrichment', href: '/workbooks' },
  run: { text: 'Run it', href: '/workbooks' },
  export: { text: 'Export or send', href: '/workbooks' },
};

export function GettingStarted() {
  const { currentWorkspace } = useWorkspace();
  const id = currentWorkspace?.id ?? '';
  const raw = useSyncExternalStore(
    subscribe,
    () => (id ? readRaw(id) : null),
    () => null
  );
  // Server snapshot is empty, so the card shows after hydration only.
  const hydrated = useSyncExternalStore(
    () => () => undefined,
    () => true,
    () => false
  );
  if (!id || !hydrated) {
    return null;
  }
  const progress = parseProgress(raw);
  const next = nextStep(progress);
  if (progress.dismissed || next === null) {
    return null;
  }
  const count = progress.done.length;
  return (
    <section
      aria-label="Getting started"
      className="v3-meter w-full rounded-[8px] border border-border p-3"
    >
      <div className="flex items-center justify-between gap-2 text-xs">
        <span className="font-medium text-foreground">Getting started</span>
        <span className="flex items-center gap-1 text-muted-foreground tabular-nums">
          {count} of {STEPS.length}
          <button
            type="button"
            aria-label="Hide getting started"
            className="grid size-6 place-items-center rounded hover:bg-accent"
            onClick={() => dismiss(id)}
          >
            <X className="size-3" aria-hidden="true" />
          </button>
        </span>
      </div>
      <div
        className="mt-2 h-1 overflow-hidden rounded-full bg-border"
        aria-hidden="true"
      >
        <div
          className="h-full rounded-full bg-primary"
          style={{ width: `${(count / STEPS.length) * 100}%` }}
        />
      </div>
      <Link
        href={next === 'import' ? COPY[next].href : (progress.href ?? COPY[next].href)}
        className="mt-2 block text-sm text-foreground no-underline hover:underline"
      >
        {COPY[next].text}
      </Link>
    </section>
  );
}
