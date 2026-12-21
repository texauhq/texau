'use client';

import { isHosted } from '@/lib/edition';
import {
  changelogUrl,
  communityUrl,
  docsUrl,
  supportEmail,
} from '@/lib/publicUrls';
import { openChatwoot } from '../openChatwoot';
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from '@repo/design-system/components/ui/dialog';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@repo/design-system/components/ui/dropdown-menu';
import { CircleHelp } from 'lucide-react';
import { useEffect, useState, type ReactNode } from 'react';
import { shortcutLabel } from './shortcutLabel';

function openExternal(url: string) {
  window.open(url, '_blank', 'noopener,noreferrer');
}

function ShortcutsDialog({
  open,
  onOpenChange,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const [search, setSearch] = useState('Ctrl K');
  useEffect(() => setSearch(shortcutLabel(navigator.platform)), []);
  const rows: [string, string][] = [
    [search, 'Search or jump to'],
    ['[', 'Collapse or expand the sidebar'],
    [']', 'Open the Actions panel'],
    ['Enter', 'Open the selected row'],
    [`${search.startsWith('⌘') ? '⌘' : 'Ctrl'} Enter`, 'Run the selected row'],
    ['Space', 'Select the row'],
  ];
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent outsideClose>
        <DialogHeader>
          <DialogTitle>Keyboard shortcuts</DialogTitle>
        </DialogHeader>
        <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2 text-sm">
          {rows.map(([key, label]) => (
            <div key={label} className="contents">
              <dt>
                <kbd className="rounded border border-border px-1.5 text-xs">
                  {key}
                </kbd>
              </dt>
              <dd className="text-muted-foreground">{label}</dd>
            </div>
          ))}
        </dl>
      </DialogContent>
    </Dialog>
  );
}

type HelpMenuProps = {
  /** Replaces the default icon button, for the sidebar footer row. */
  trigger?: ReactNode;
  side?: 'top' | 'right' | 'bottom' | 'left';
  align?: 'start' | 'center' | 'end';
};

export function HelpMenu({ trigger, side, align = 'end' }: HelpMenuProps) {
  const [shortcuts, setShortcuts] = useState(false);
  const hosted = isHosted();
  const email = supportEmail();
  const docs = docsUrl();
  const changelog = changelogUrl();
  const community = communityUrl();
  const link = (label: string, url: string | null) =>
    url ? (
      <DropdownMenuItem onSelect={() => openExternal(url)}>
        {label}
      </DropdownMenuItem>
    ) : null;
  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          {trigger ?? (
            <button
              type="button"
              className="grid size-8 shrink-0 place-items-center rounded-[8px] hover:bg-accent"
              aria-label="Help"
            >
              <CircleHelp className="size-4" aria-hidden="true" />
            </button>
          )}
        </DropdownMenuTrigger>
        <DropdownMenuContent side={side} align={align}>
          {link('Documentation', docs)}
          <DropdownMenuItem onSelect={() => setShortcuts(true)}>
            Keyboard shortcuts
          </DropdownMenuItem>
          {link('What is new', changelog)}
          {link('Community', community)}
          {hosted ? (
            <>
              <DropdownMenuItem
                onSelect={() => {
                  openExternal(
                    'https://calendly.com/texau-v3/meet-with-product-expert'
                  );
                }}
              >
                Talk to an expert
              </DropdownMenuItem>
              <DropdownMenuItem
                onSelect={() => {
                  openChatwoot();
                }}
              >
                Chat with us
              </DropdownMenuItem>
            </>
          ) : (
            link('Email support', email ? `mailto:${email}` : null)
          )}
        </DropdownMenuContent>
      </DropdownMenu>
      <ShortcutsDialog open={shortcuts} onOpenChange={setShortcuts} />
    </>
  );
}
