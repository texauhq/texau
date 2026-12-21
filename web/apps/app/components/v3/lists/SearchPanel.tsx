'use client';

import { type LeadRow, previewLeads } from '@/lib/pending';
import { type FormEvent, useState } from 'react';

// Workbook names are a fixed local list. Lead preview runs only on submit.
const LOCAL_WORKBOOKS = [{ query: 'acme', label: 'Workbook Acme' }];

function workbookLabel(query: string): string | null {
  const trimmed = query.trim().toLowerCase();
  if (trimmed === '') {
    return null;
  }
  const hit = LOCAL_WORKBOOKS.find((item) => item.query === trimmed);
  return hit ? hit.label : 'No matches';
}

export function SearchPanel() {
  const [query, setQuery] = useState('');
  const [leads, setLeads] = useState<LeadRow[] | null>(null);
  const workbook = workbookLabel(query);

  function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    const next = String(data.get('q') ?? '').trim();
    setLeads(previewLeads(next).rows);
  }

  return (
    <section className="flex flex-col gap-4">
      <h1 className="font-medium text-2xl">Search</h1>
      <form className="flex flex-col gap-2" onSubmit={onSubmit}>
        <label className="text-sm" htmlFor="v3-search">
          Search
        </label>
        <input
          className="h-9 rounded-md border border-input bg-background px-3 text-sm"
          id="v3-search"
          name="q"
          onChange={(event) => setQuery(event.target.value)}
          type="text"
          value={query}
        />
        <button
          className="h-9 w-fit rounded-md bg-primary px-4 text-primary-foreground text-sm"
          type="submit"
        >
          Search
        </button>
      </form>
      {workbook ? <p>{workbook}</p> : null}
      {leads !== null && leads.length > 0 ? (
        <ul className="flex flex-col gap-1">
          {leads.map((row) => (
            <li key={`${row.name}-${row.company}`}>
              <span>{row.name}</span>
              <span>{row.company}</span>
              <span>{row.title}</span>
            </li>
          ))}
        </ul>
      ) : null}
    </section>
  );
}
