'use client';

import { Button } from '@repo/design-system/components/ui/button';
import { importPlan, importPreview } from '@/lib/pending';
import { useState } from 'react';

export function ImportFlow() {
  const preview = importPreview(['Name', 'Company Name', 'Company', 'Email']);
  const [open, setOpen] = useState(false);
  const [dedupe, setDedupe] = useState<'email' | 'keep'>('email');
  const [added, setAdded] = useState<number | null>(null);
  const [undone, setUndone] = useState(false);
  const plan = importPlan(dedupe);

  return (
    <section className="flex flex-col gap-4">
      <ul>
        {preview.columns.map((column) => (
          <li key={column.header} data-header={column.header}>
            <span>{column.header}</span>
            <span>{column.mapsTo ?? 'Unmapped'}</span>
          </li>
        ))}
      </ul>
      <Button type="button" variant="outline" size="sm" onClick={() => setOpen(true)}>
        Review
      </Button>
      {open ? (
        <>
          <dl>
            <dt>Rows found</dt>
            <dd>{plan.found}</dd>
            <dt>Will be added</dt>
            <dd>{plan.added}</dd>
            <dt>Will be skipped</dt>
            <dd>{plan.skipped}</dd>
          </dl>
          <fieldset>
            <legend>Rows already in the table</legend>
            <label>
              <input
                type="radio"
                name="dedupe"
                checked={dedupe === 'email'}
                onChange={() => setDedupe('email')}
              />
              Skip a row if its Email is already in the table
            </label>
            <label>
              <input
                type="radio"
                name="dedupe"
                checked={dedupe === 'keep'}
                onChange={() => setDedupe('keep')}
              />
              Keep every row, even repeats
            </label>
          </fieldset>
          <p>Not charged.</p>
          {added !== null && !undone ? <p>{added} rows added.</p> : null}
          {undone ? <p>Import undone.</p> : null}
          {added === null ? (
            <Button type="button" variant="outline" size="sm" onClick={() => setAdded(plan.added)}>
              Import {plan.added} rows
            </Button>
          ) : null}
          {added !== null && !undone ? (
            <Button type="button" variant="outline" size="sm" onClick={() => setUndone(true)}>
              Undo import
            </Button>
          ) : null}
        </>
      ) : null}
    </section>
  );
}
