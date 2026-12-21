'use client';

import type { Role } from '@/constants/roles';
import { useRole } from '@/hooks/useRole';
import { showBacklog } from '@/lib/backlog';
import { useBillingEnabled, useCapabilities } from '@/providers/CapabilitiesProvider';
import { useWorkbooksApi } from '@/services/workbooksApi';
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from '@repo/design-system/components/ui/command';
import {
  Dialog,
  DialogContent,
  DialogTitle,
} from '@repo/design-system/components/ui/dialog';
import { useRouter } from 'next/navigation';
import { useEffect, useRef, useState } from 'react';

// The palette only renders flag-on (Shell and the v3 404), so it follows core.js:300-315.
export type PaletteItem = {
  label: string;
  hint: string;
  href: string;
};

export type PaletteWorkbook = {
  id: string;
  name: string;
  tables?: { id: string; name: string }[];
};

const MAX_RESULTS = 12;

type Page = { label: string; href: string; owner?: boolean; backlog?: boolean };

const PAGES: Page[] = [
  { label: 'Workbooks', href: '/workbooks' },
  { label: 'Find leads', href: '/find-leads', backlog: true },
  { label: 'Schedules', href: '/schedulers' },
  { label: 'Webhooks', href: '/webhooks' },
  { label: 'Notifications', href: '/notifications' },
  { label: 'Integrations', href: '/settings/integrations' },
  { label: 'Members', href: '/settings/members' },
  // Billing stays owner only, as the backend requires.
  { label: 'Usage and billing', href: '/settings/usage', owner: true },
  { label: 'API keys', href: '/settings/api', backlog: true },
  { label: 'Prompts', href: '/settings/prompts', backlog: true },
  { label: 'Activity', href: '/settings/activities', backlog: true },
  { label: 'Profile', href: '/settings/profile' },
];

const ADD_KEY_HREF = '/settings/integrations?add=1';

// "Invite a member" is left out, because the v3 Members page is a stub
// with no invite dialog. Add it with /settings/members?invite=1 when that page ships.
const ACTIONS: PaletteItem[] = [
  { label: 'New workbook', hint: 'Action', href: '/workbooks?new=1' },
  {
    label: 'Import a CSV into a new workbook',
    hint: 'Action',
    href: '/workbooks?new=1&import=1',
  },
  {
    label: 'Add a provider key',
    hint: 'Action',
    href: ADD_KEY_HREF,
  },
];

function tablesOf(book: PaletteWorkbook): PaletteItem[] {
  if (!book.tables?.length) {
    return [
      { label: book.name, hint: 'Workbook', href: `/workbooks/${book.id}` },
    ];
  }
  return book.tables.map((table) => ({
    label: table.name,
    hint: book.name,
    href: `/workbooks/${book.id}/${table.id}`,
  }));
}

export function paletteItems(
  q: string,
  workbooks: PaletteWorkbook[],
  role: Role = 'member',
  backlog = showBacklog
): PaletteItem[] {
  const pages = PAGES.filter(
    (page) => (!page.owner || role === 'owner') && (!page.backlog || backlog)
  ).map((page) => ({ label: page.label, hint: 'Go to', href: page.href }));
  const query = q.trim().toLowerCase();
  return [...workbooks.flatMap(tablesOf), ...pages, ...ACTIONS]
    .filter((item) =>
      `${item.label} ${item.hint}`.toLowerCase().includes(query)
    )
    .slice(0, MAX_RESULTS);
}

export function CommandPalette({
  open,
  onOpenChange,
}: {
  open: boolean;
  onOpenChange: (o: boolean) => void;
}) {
  const { listWorkbooks, isAuthReady } = useWorkbooksApi();
  const { role } = useRole();
  const billing = useBillingEnabled();
  const { richApiRequired } = useCapabilities();
  const router = useRouter();
  const listRef = useRef(listWorkbooks);
  listRef.current = listWorkbooks;
  const [query, setQuery] = useState('');
  const [workbooks, setWorkbooks] = useState<PaletteWorkbook[]>([]);

  useEffect(() => {
    if (!open) {
      setQuery('');
      setWorkbooks([]);
    }
  }, [open]);

  useEffect(() => {
    if (!open || !isAuthReady) {
      return;
    }
    let cancelled = false;
    listRef
      .current({ page: 1, limit: 100 })
      .then((res) => {
        if (cancelled) {
          return;
        }
        const rows = Array.isArray(res?.data) ? res.data : [];
        setWorkbooks(
          rows.map((row) => ({
            id: row.id,
            name: row.name,
            tables: row.tables?.map((table) => ({
              id: table.id,
              name: table.name,
            })),
          }))
        );
      })
      .catch(() => {
        if (!cancelled) {
          setWorkbooks([]);
        }
      });
    return () => {
      cancelled = true;
    };
  }, [open, isAuthReady]);

  const items = paletteItems(query, workbooks, role).filter(
    (item) =>
      (billing || item.label !== 'Usage and billing') &&
      // TexAu Cloud has no provider key to add.
      (richApiRequired || item.href !== ADD_KEY_HREF)
  );

  const go = (href: string) => {
    onOpenChange(false);
    router.push(href);
  };

  // Radix Dialog gives the scrim, focus trap and Escape. cmdk `loop` wraps the arrows.
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        outsideClose
        aria-describedby={undefined}
        className="top-3 flex translate-y-0 flex-col gap-0 overflow-hidden p-0 sm:max-w-[560px] [@media(min-height:560px)]:top-24"
      >
        <DialogTitle className="px-3 pt-4 pb-2 text-base">
          Search and commands
        </DialogTitle>
        <Command className="h-auto min-h-0 [&_[data-slot=command-input-wrapper]]:shrink-0" shouldFilter={false} loop>
          <CommandInput
            autoFocus
            aria-label="Search"
            placeholder="Search workbooks, tables, pages and actions"
            className="h-9 py-0"
            value={query}
            onValueChange={setQuery}
          />
          <CommandList aria-label="Results" className="min-h-0 max-h-[360px]">
            {items.length === 0 ? (
              <CommandEmpty>
                Nothing matches. Try a workbook or table name.
              </CommandEmpty>
            ) : (
              <CommandGroup>
                {items.map((item) => (
                  <CommandItem
                    key={`${item.hint}:${item.href}:${item.label}`}
                    value={`${item.hint}:${item.href}:${item.label}`}
                    onSelect={() => go(item.href)}
                  >
                    <span className="min-w-0 flex-1 truncate">
                      {item.label}
                    </span>
                    <span className="shrink-0 text-xs text-muted-foreground">
                      {item.hint}
                    </span>
                  </CommandItem>
                ))}
              </CommandGroup>
            )}
          </CommandList>
        </Command>
      </DialogContent>
    </Dialog>
  );
}
