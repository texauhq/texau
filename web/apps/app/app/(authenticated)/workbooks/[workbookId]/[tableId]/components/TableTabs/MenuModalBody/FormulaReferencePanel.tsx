'use client';

import { Button } from '@repo/design-system/components/ui/button';
import { CopyButton } from '@repo/design-system/components/ui/CopyButton';
import { Dialog, DialogContent, DialogTitle } from '@repo/design-system/components/ui/dialog';
import { Input } from '@repo/design-system/components/ui/input';
import { SidePanelCompanion } from '@repo/design-system/components/ui/responsive-side-panel';
import { X } from 'lucide-react';
import { createContext, useContext, useLayoutEffect, useRef, useState } from 'react';
import { formulaReference, formulaReferenceEntries } from './formulaReference';

export const FormulaReferenceDockContext = createContext<HTMLDivElement | null>(null);

const dockMinWidth = 960; // Leave 220px for the table beside the 320px reference and 420px editor.
const selectClassName = 'h-9 w-full rounded-md border border-input bg-background px-2 text-sm';

export function FormulaReferencePanel({
  id,
  hasDraft,
  disabled,
  onClose,
  onUseExample,
}: {
  id: string;
  hasDraft: boolean;
  disabled: boolean;
  onClose: () => void;
  onUseExample: (formula: string, close: boolean) => void;
}) {
  const dock = useContext(FormulaReferenceDockContext);
  const frame = dock?.parentElement;
  const [isDocked, setIsDocked] = useState(() => (frame?.clientWidth ?? 0) >= dockMinWidth);
  const [search, setSearch] = useState('');
  const [category, setCategory] = useState('');
  const [activeName, setActiveName] = useState('DOMAIN');
  const searchRef = useRef<HTMLInputElement>(null);

  useLayoutEffect(() => {
    if (!frame) return;
    const measure = () => setIsDocked(frame.clientWidth >= dockMinWidth);
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(frame);
    return () => observer.disconnect();
  }, [frame]);

  useLayoutEffect(() => {
    if (isDocked && dock) searchRef.current?.focus({ preventScroll: true });
  }, [isDocked, dock]);

  if (!dock) return null;

  const terms = search.trim().toLowerCase().split(/\s+/);
  const matches = formulaReferenceEntries.filter((entry) =>
    (!category || entry.category === category) &&
    terms.every((term) => `${entry.name} ${entry.category} ${entry.description} ${entry.syntax}`.toLowerCase().includes(term))
  );
  const selected = matches.find((entry) => entry.name === activeName) ?? matches[0];
  const alias = selected?.alias;
  const content = (
    <>
      <div className="shrink-0 space-y-3 border-b px-4 py-3">
        <Input
          ref={searchRef}
          icon="Search"
          type="search"
          aria-label="Search formula functions"
          placeholder="Search functions"
          value={search}
          onChange={(event) => {
            setSearch(event.target.value);
            setCategory('');
            setActiveName('');
          }}
        />
        <label className="block space-y-1 text-sm font-medium">
          <span>Category</span>
          <select
            className={selectClassName}
            value={category}
            onChange={(event) => {
              setCategory(event.target.value);
              setActiveName('');
            }}
          >
            <option value="">All categories</option>
            {Object.keys(formulaReference).map((name) => <option key={name}>{name}</option>)}
          </select>
        </label>
        <label className="block space-y-1 text-sm font-medium">
          <span>Function</span>
          <select
            className={selectClassName}
            value={selected?.name ?? ''}
            disabled={!selected}
            onChange={(event) => setActiveName(event.target.value)}
          >
            {!selected && <option value="">No matches</option>}
            {matches.map((entry) => <option key={entry.name}>{entry.name}</option>)}
          </select>
        </label>
        <p className="text-xs text-muted-foreground" role="status">
          {matches.length} of {formulaReferenceEntries.length} function names
        </p>
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain px-4 py-3">
        {selected ? (
          <div className="space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <h4 className="break-all font-mono text-sm font-semibold">{selected.name}</h4>
              {alias && (
                <Button type="button" size="sm" variant="outline" onClick={() => {
                  setSearch('');
                  setActiveName(alias);
                }}>
                  {alias}
                </Button>
              )}
            </div>
            <p className="text-sm text-muted-foreground">{selected.description}</p>
            <div className="space-y-1">
              <p className="text-xs font-medium">Syntax</p>
              <code className="block break-all rounded-md bg-muted px-2 py-2 text-xs">{selected.name}({selected.syntax})</code>
            </div>
            <div className="space-y-1">
              <p className="text-xs font-medium">{selected.setup ? 'Template' : 'Example'}</p>
              <code className="block break-all rounded-md bg-muted px-2 py-2 text-xs">{selected.example}</code>
              {selected.result && <p className="text-xs text-muted-foreground">Returns <code>{selected.result}</code></p>}
              {selected.setup && <p className="text-xs text-muted-foreground">{selected.setup}</p>}
            </div>
            <div className="flex flex-wrap items-center gap-2">
              {!selected.setup && (
                <Button type="button" size="sm" variant="outline" disabled={disabled} onClick={() => onUseExample(selected.example, !isDocked)}>
                  {hasDraft ? 'Replace with example' : 'Try in editor'}
                </Button>
              )}
              <CopyButton text={selected.example} label={selected.setup ? 'Copy template' : 'Copy example'} />
            </div>
          </div>
        ) : (
          <p className="text-sm text-muted-foreground">No matching functions. Try another search or category.</p>
        )}
      </div>
      <details className="shrink-0 border-t px-4 py-3 text-xs">
        <summary className="cursor-pointer text-sm font-medium">Formula syntax</summary>
        <div className="mt-2 space-y-2 text-muted-foreground">
          <p>Type <kbd>/</kbd> in the editor to insert a column like <code>{'{{Email}}'}</code>. Read nested fields with <code>{'{{Enrichment}}.company.industry'}</code>.</p>
          <p>Put text in quotes. Brackets mark optional arguments, and an ellipsis means you can pass more arguments.</p>
          <p>Math <code>+ - * / % ^</code><br />Compare <code>{'= == != < <= > >='}</code><br />Logic <code>{'AND OR && || !'}</code><br />Join text <code>&amp;</code></p>
        </div>
      </details>
    </>
  );

  if (!isDocked) {
    return (
      <Dialog open onOpenChange={(open) => { if (!open) onClose(); }}>
        <DialogContent
          id={id}
          aria-describedby={undefined}
          className="flex max-h-[min(75dvh,40rem)] flex-col gap-0 overflow-hidden p-0"
          escapeClose
          onOpenAutoFocus={(event) => {
            event.preventDefault();
            searchRef.current?.focus();
          }}
          onCloseAutoFocus={(event) => event.preventDefault()}
        >
          <DialogTitle className="shrink-0 border-b px-4 py-4 pr-12 text-base">Formula reference</DialogTitle>
          {content}
        </DialogContent>
      </Dialog>
    );
  }

  return (
    <SidePanelCompanion container={dock}>
      <section
        id={id}
        aria-labelledby={`${id}-title`}
        className="flex max-h-full min-h-0 flex-col overflow-hidden rounded-lg border bg-background shadow-sm"
        onKeyDown={(event) => {
          if (event.key !== 'Escape') return;
          event.preventDefault();
          event.stopPropagation();
          onClose();
        }}
      >
        <div className="flex shrink-0 items-center justify-between gap-2 border-b px-4 py-3">
          <h3 id={`${id}-title`} className="text-base font-semibold">Formula reference</h3>
          <Button type="button" size="icon-sm" variant="ghost" aria-label="Close formula reference" onClick={onClose}>
            <X className="size-4" />
          </Button>
        </div>
        {content}
      </section>
    </SidePanelCompanion>
  );
}
