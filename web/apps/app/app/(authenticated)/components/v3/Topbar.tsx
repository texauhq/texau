'use client';

import { ChevronRight, Search } from 'lucide-react';
import Link from 'next/link';
import {
  selectActiveWorkbookId,
  selectActiveWorkbookName,
} from '@/store/selectors';
import { usePathname } from 'next/navigation';
import { useEffect, useState } from 'react';
import { useSelector } from 'react-redux';
import { NotificationBell } from '../notifications/NotificationBell';
import { AccountMenu } from './AccountMenu';
import { CommandPalette } from './CommandPalette';
import { CreditsPill } from '@/billing/components/CreditsPill';
import { RichApiBalanceBadge } from './RichApiBalanceBadge';
import { shortcutLabel } from './shortcutLabel';

function under(pathname: string, prefix: string): boolean {
  return pathname === prefix || pathname.startsWith(`${prefix}/`);
}

export function sectionTitle(pathname: string): string {
  if (under(pathname, '/workbooks')) {
    return 'Workbooks';
  }
  if (under(pathname, '/schedulers')) {
    return 'Schedules';
  }
  // Webhooks owns its prefix. Other settings paths must not claim it.
  if (under(pathname, '/settings/webhooks')) {
    return 'Webhooks';
  }
  if (under(pathname, '/notifications')) {
    return 'Notifications';
  }
  if (under(pathname, '/settings/profile')) {
    return 'Profile';
  }
  if (under(pathname, '/settings/members')) {
    return 'Members';
  }
  if (under(pathname, '/settings/billing')) {
    return 'Billing';
  }
  if (under(pathname, '/settings/integrations')) {
    return 'Integrations and keys';
  }
  if (under(pathname, '/settings/schedules')) {
    return 'Schedules';
  }
  if (under(pathname, '/settings/prompts')) {
    return 'Prompts';
  }
  if (under(pathname, '/settings/usage')) {
    return 'Usage';
  }
  if (under(pathname, '/settings/activities')) {
    return 'Activity';
  }
  if (under(pathname, '/settings/api')) {
    return 'API';
  }
  if (under(pathname, '/settings')) {
    return 'Settings';
  }
  if (under(pathname, '/runs')) {
    return 'Run log';
  }
  if (under(pathname, '/trash')) {
    return 'Trash';
  }
  if (under(pathname, '/find-leads')) {
    return 'Find leads';
  }
  return 'Workbooks';
}

type Crumb = { label: string; href?: string };

// Prototype TX.top: settings pages sit under Settings, the rest is one crumb.
// Inside a workbook, the workbook name follows a link back to the list.
export function crumbsFor(
  pathname: string,
  workbook?: { id: string | null; name: string | null }
): Crumb[] {
  const title = sectionTitle(pathname);
  const workbookId = /^\/workbooks\/([^/]+)/.exec(pathname)?.[1];
  if (
    workbookId &&
    workbookId !== 'open' &&
    workbook?.name &&
    workbook.id === workbookId
  ) {
    return [
      { label: 'Workbooks', href: '/workbooks' },
      { label: workbook.name },
    ];
  }
  if (
    under(pathname, '/settings') &&
    title !== 'Settings' &&
    title !== 'Webhooks'
  ) {
    return [
      { label: 'Settings', href: '/settings/integrations' },
      { label: title },
    ];
  }
  return [{ label: title }];
}

export { shortcutLabel };

export function Topbar() {
  const pathname = usePathname() ?? '';
  const workbookId = useSelector(selectActiveWorkbookId);
  const workbookName = useSelector(selectActiveWorkbookName);
  const crumbs = crumbsFor(pathname, { id: workbookId, name: workbookName });
  // Closed on the server and the first client render. The shortcut is an effect.
  const [open, setOpen] = useState(false);
  // Server and first client render show Ctrl K, so hydration matches.
  const [hint, setHint] = useState('Ctrl K');
  useEffect(() => setHint(shortcutLabel(navigator.platform)), []);

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'k') {
        event.preventDefault();
        setOpen(true);
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, []);

  return (
    <header className="flex h-12 shrink-0 items-center gap-2 overflow-hidden border-b border-border px-4 lg:gap-4 lg:px-6">
      {/* Table routes (/workbooks/<id>/<id>) have no page h1 of their own. */}
      {/^\/workbooks\/[^/]+\/[^/]+/.test(pathname) ? (
        <h1 className="sr-only">{crumbs[crumbs.length - 1]?.label}</h1>
      ) : (
        <span className="sr-only">{crumbs.map((crumb) => crumb.label).join(', ')}</span>
      )}
      {crumbs.length > 1 ? (
      <nav
        aria-label="Breadcrumb"
        className="flex min-w-0 items-center gap-2 overflow-hidden text-sm text-muted-foreground"
      >
        {crumbs.map((crumb, index) =>
          index === crumbs.length - 1 ? (
            <span
              key={crumb.label}
              aria-current="page"
              className="truncate font-medium text-foreground"
            >
              {crumb.label}
            </span>
          ) : (
            <span
              key={crumb.label}
              className="flex shrink-0 items-center gap-2"
            >
              <Link
                href={crumb.href ?? '/'}
                className="text-muted-foreground no-underline hover:text-foreground hover:underline"
              >
                {crumb.label}
              </Link>
              <ChevronRight className="size-3.5" aria-hidden="true" />
            </span>
          )
        )}
      </nav>
      ) : null}
      <div className="ml-auto flex min-w-0 shrink-0 items-center gap-2 lg:shrink">
        <RichApiBalanceBadge />
        <CreditsPill />
        <button
          type="button"
          className="flex size-8 shrink-0 items-center justify-center rounded-md border border-border bg-background text-sm text-muted-foreground lg:w-60 lg:min-w-32 lg:shrink lg:justify-start lg:gap-2 lg:px-3"
          aria-label="Search and run commands"
          onClick={() => setOpen(true)}
        >
          <Search className="size-4 shrink-0" aria-hidden="true" />
          <span className="hidden min-w-0 flex-1 truncate text-left lg:block">
            Search or jump to
          </span>
          <kbd className="hidden shrink-0 rounded border border-border px-1.5 text-xs lg:block">
            {hint}
          </kbd>
        </button>
        <NotificationBell />
        <AccountMenu />
      </div>
      <CommandPalette open={open} onOpenChange={setOpen} />
    </header>
  );
}
