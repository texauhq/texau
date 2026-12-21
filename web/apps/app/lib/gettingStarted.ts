export const STEPS = ['import', 'enrich', 'run', 'export'] as const;
export type Step = (typeof STEPS)[number];

/** href is the last table a step was done in, so later steps can link back to it. */
export type Progress = { done: Step[]; dismissed: boolean; href?: string };

const EVENT = 'texau:gs';
const EMPTY: Progress = { done: [], dismissed: false };

const key = (workspaceId: string) => `texau.gs.${workspaceId}`;

function parse(raw: string | null): Progress {
  if (!raw) {
    return EMPTY;
  }
  try {
    const value = JSON.parse(raw) as Partial<Progress>;
    const done = Array.isArray(value.done)
      ? STEPS.filter((s) => value.done?.includes(s))
      : [];
    const href =
      typeof value.href === 'string' && value.href.startsWith('/workbooks/')
        ? value.href
        : undefined;
    return { done, dismissed: value.dismissed === true, ...(href && { href }) };
  } catch {
    return EMPTY;
  }
}

/** Raw stored string. Stable for useSyncExternalStore snapshots. */
export function readRaw(workspaceId: string): string | null {
  try {
    return window.localStorage.getItem(key(workspaceId));
  } catch {
    return null;
  }
}

export function readProgress(workspaceId: string): Progress {
  return parse(readRaw(workspaceId));
}

export function parseProgress(raw: string | null): Progress {
  return parse(raw);
}

function write(workspaceId: string, progress: Progress) {
  try {
    window.localStorage.setItem(key(workspaceId), JSON.stringify(progress));
  } catch {
    return;
  }
  window.dispatchEvent(new Event(EVENT));
}

export function markStep(
  workspaceId: string,
  step: Step,
  href?: string
): void {
  if (!workspaceId || typeof window === 'undefined') {
    return;
  }
  const current = readProgress(workspaceId);
  if (current.done.includes(step)) {
    return;
  }
  write(workspaceId, {
    ...current,
    done: [...current.done, step],
    ...(href && { href }),
  });
}

/** Forget the stored link when the workbook or table it points at is gone (404). */
export function clearHref(workspaceId: string, id: string): void {
  if (!workspaceId || !id || typeof window === 'undefined') return;
  const current = readProgress(workspaceId);
  const [, , workbookId, tableId] = current.href?.split(/[?#]/, 1)[0].split('/') ?? [];
  if (workbookId !== id && tableId !== id) return;
  const { href: _gone, ...rest } = current;
  write(workspaceId, rest);
}

export function dismiss(workspaceId: string): void {
  if (!workspaceId || typeof window === 'undefined') return;
  write(workspaceId, { ...readProgress(workspaceId), dismissed: true });
}

/** First step not yet done, in STEPS order. */
export function nextStep(progress: Progress): Step | null {
  return STEPS.find((s) => !progress.done.includes(s)) ?? null;
}

export function subscribe(onChange: () => void): () => void {
  window.addEventListener('storage', onChange);
  window.addEventListener(EVENT, onChange);
  return () => {
    window.removeEventListener('storage', onChange);
    window.removeEventListener(EVENT, onChange);
  };
}
