import { useIntegrationsApi, type KeyDependents } from '@/services/integrationsApi';
import { Button } from '@repo/design-system/components/ui/button';
import { useEffect, useRef, useState } from 'react';

const count = (n: number, noun: string) => `${n} ${noun}${n === 1 ? '' : 's'}`;

export function usedBy(dependents: KeyDependents | null) {
  if (!dependents) return 'Could not check what uses this key.';
  const { columns, schedules } = dependents;
  return columns.length + schedules.length
    ? `Used by ${count(columns.length, 'column')} and ${count(schedules.length, 'schedule')}.`
    : 'Nothing uses it now.';
}

export function useKeyUsage(id?: string) {
  const { getKeyDependents } = useIntegrationsApi();
  const request = useRef(getKeyDependents);
  request.current = getKeyDependents;
  const [attempt, setAttempt] = useState(0);
  const [result, setResult] = useState<{ id: string; attempt: number; uses: KeyDependents | null }>();
  useEffect(() => {
    if (!id) {
      setResult(undefined);
      return;
    }
    let live = true;
    void request.current(id).then(
      (uses) => { if (live) setResult({ id, attempt, uses }); },
      () => { if (live) setResult({ id, attempt, uses: null }); }
    );
    return () => { live = false; };
  }, [id, attempt]);

  return {
    dependents: result && result.id === id && result.attempt === attempt ? result.uses : 'loading' as const,
    retry: () => setAttempt((n) => n + 1),
  };
}

export function KeyUsage({ dependents, retry }: ReturnType<typeof useKeyUsage>) {
  const names = dependents && dependents !== 'loading' ? [...dependents.columns, ...dependents.schedules] : [];
  return (
    <div className="space-y-2 text-sm text-muted-foreground wrap-anywhere">
      <p role="status">{dependents === 'loading' ? 'Checking what uses this key…' : usedBy(dependents)}</p>
      {dependents === null ? <Button type="button" size="sm" variant="outline" onClick={retry}>Retry usage check</Button> : null}
      {names.length ? <ul className="list-disc pl-5">{names.map((name, i) => <li key={i}>{name}</li>)}</ul> : null}
    </div>
  );
}
