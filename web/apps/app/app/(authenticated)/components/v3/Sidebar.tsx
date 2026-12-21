'use client';

import { canAccessBilling } from '@/constants/roles';
import { useWorkspace } from '@/hooks/useWorkspace';
import { showBacklog } from '@/lib/backlog';
import { useBillingEnabled } from '@/providers/CapabilitiesProvider';
import { useV3 } from '@/providers/V3Provider';
import { Button } from '@repo/design-system/components/ui/button';
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@repo/design-system/components/ui/tooltip';
import { cn } from '@repo/design-system/lib/utils';
import {
  BarChart3,
  Bot,
  CircleHelp,
  Clock,
  History,
  Package,
  PanelLeftClose,
  PanelLeftOpen,
  Plug,
  Search,
  Settings,
  Table,
  Trash2,
  UserPlus,
  Webhook,
  type LucideIcon,
} from 'lucide-react';
import Link from 'next/link';
import type { ReactNode } from 'react';
import { UserProfileMenu } from '../UserProfileMenu';
import { GettingStarted } from './GettingStarted';
import { HelpMenu } from './HelpMenu';
import { WorkspaceMenu } from './WorkspaceMenu';

type SidebarProps = {
  pathname: string;
  rail: boolean;
  meter: ReactNode;
  /** Absent on narrow screens, where the rail is forced. */
  onToggle?: () => void;
};

type NavLink = {
  href: string;
  label: string;
  icon: LucideIcon;
  shortcut?: string;
};

type NavGroup = { label: string; links: NavLink[] };

const PRIMARY: NavLink[] = [
  { href: '/workbooks', label: 'Workbooks', icon: Table },
  { href: '/schedulers', label: 'Schedules', icon: Clock },
  { href: '/settings/webhooks', label: 'Webhooks', icon: Webhook },
  { href: '/settings/integrations', label: 'Settings', icon: Settings },
];

const INVITE: NavLink = {
  href: '/settings/members',
  label: 'Invite teammates',
  icon: UserPlus,
};

// Groups follow the owner's N1 list. /webhooks redirects to the settings list.
function v3Groups({
  billing,
  owner,
}: {
  billing: boolean;
  owner: boolean;
}): NavGroup[] {
  return [
    {
      label: 'Build',
      links: [
        { href: '/workbooks', label: 'Workbooks', icon: Table },
        { href: '/globalTemplates', label: 'Templates', icon: Package },
        ...(showBacklog
          ? [{ href: '/find-leads', label: 'Find leads', icon: Search }]
          : []),
      ],
    },
    {
      label: 'Automate',
      links: [
        { href: '/schedulers', label: 'Schedules', icon: Clock },
        { href: '/webhooks', label: 'Webhooks', icon: Webhook },
        { href: '/runs', label: 'Run log', icon: History },
      ],
    },
    {
      label: 'Workspace',
      links: [
        ...(billing && owner
          ? [{ href: '/settings/usage', label: 'Usage', icon: BarChart3 }]
          : []),
        { href: '/settings/integrations', label: 'Integrations', icon: Plug },
        ...(showBacklog
          ? [{ href: '/settings/api', label: 'Agent access', icon: Bot }]
          : []),
        { href: '/trash', label: 'Trash', icon: Trash2 },
        { href: '/settings/profile', label: 'Settings', icon: Settings },
      ],
    },
  ];
}

function isUnder(pathname: string, href: string): boolean {
  return pathname === href || pathname.startsWith(`${href}/`);
}

// Settings stays current on /settings paths that no other entry owns.
function isCurrent(pathname: string, link: NavLink): boolean {
  switch (link.href) {
    case '/settings/webhooks':
    case '/webhooks':
      return (
        isUnder(pathname, '/settings/webhooks') ||
        isUnder(pathname, '/webhooks')
      );
    case '/settings/integrations':
      // Legacy shell: Settings owns every /settings path but webhooks.
      return link.label === 'Settings'
        ? isUnder(pathname, '/settings') &&
            !isUnder(pathname, '/settings/webhooks')
        : isUnder(pathname, '/settings/integrations');
    case '/settings/usage':
      return (
        isUnder(pathname, '/settings/usage') ||
        isUnder(pathname, '/settings/billing')
      );
    case '/settings/profile':
      return (
        link.label === 'Settings' &&
        isUnder(pathname, '/settings') &&
        !isUnder(pathname, '/settings/webhooks') &&
        !isUnder(pathname, '/settings/integrations') &&
        !isUnder(pathname, '/settings/usage') &&
        !isUnder(pathname, '/settings/billing') &&
        !isUnder(pathname, '/settings/api')
      );
    default:
      return isUnder(pathname, link.href);
  }
}

function SideLink({
  link,
  pathname,
  rail,
}: {
  link: NavLink;
  pathname: string;
  rail: boolean;
}) {
  const current = isCurrent(pathname, link);
  const Icon = link.icon;
  const anchor = (
    <Link
      href={link.href}
      aria-current={current ? 'page' : undefined}
      aria-label={link.label}
      className={cn(
        'relative flex h-9 items-center gap-3 rounded-[8px] text-sm text-foreground no-underline hover:bg-accent',
        current && 'font-medium text-primary',
        rail ? 'w-9 justify-center px-0' : 'px-3'
      )}
    >
      {current ? <span data-current-marker aria-hidden="true" className="absolute inset-y-2 left-0 rounded-full border-l-2 border-current" /> : null}
      <Icon className="size-4 shrink-0" aria-hidden="true" strokeWidth={1.75} />
      <span className="v3-label truncate" hidden={rail || undefined}>
        {link.label}
      </span>
    </Link>
  );
  if (!rail) {
    return anchor;
  }
  return (
    <Tooltip>
      <TooltipTrigger asChild>{anchor}</TooltipTrigger>
      <TooltipContent side="right">
        {link.label}
        {link.shortcut ? (
          <kbd className="ml-2 text-xs text-muted-foreground">
            {link.shortcut}
          </kbd>
        ) : null}
      </TooltipContent>
    </Tooltip>
  );
}

export function Sidebar({ pathname, rail, meter, onToggle }: SidebarProps) {
  const v3 = useV3();
  const billing = useBillingEnabled();
  const { currentWorkspace } = useWorkspace();
  const owner = canAccessBilling(currentWorkspace?.role ?? '');
  const groups: NavGroup[] = v3
    ? v3Groups({ billing, owner })
    : [{ label: '', links: PRIMARY }];
  const toggle = onToggle ? (
    <Tooltip>
      <TooltipTrigger asChild>
        <Button
          type="button"
          variant="ghost"
          onClick={onToggle}
          aria-expanded={!rail}
          aria-label={rail ? 'Expand sidebar' : 'Collapse sidebar'}
          className="size-8 shrink-0 p-0 text-muted-foreground"
        >
          {rail ? (
            <PanelLeftOpen className="size-4" aria-hidden="true" strokeWidth={1.75} />
          ) : (
            <PanelLeftClose className="size-4" aria-hidden="true" strokeWidth={1.75} />
          )}
        </Button>
      </TooltipTrigger>
      <TooltipContent side={rail ? 'right' : 'bottom'}>
        {rail ? 'Expand sidebar' : 'Collapse sidebar'}
        <kbd className="ml-2 text-xs text-muted-foreground">[</kbd>
      </TooltipContent>
    </Tooltip>
  ) : null;
  const help = (
    <HelpMenu
      side="right"
      align="end"
      trigger={
        <button
          type="button"
          aria-label="Help"
          className={cn(
            'flex h-9 items-center gap-3 rounded-[8px] text-sm text-foreground hover:bg-accent',
            rail ? 'w-9 justify-center px-0' : 'w-full px-3'
          )}
        >
          <CircleHelp className="size-4 shrink-0" aria-hidden="true" strokeWidth={1.75} />
          <span className="v3-label truncate" hidden={rail || undefined}>
            Help
          </span>
        </button>
      }
    />
  );
  return (
    <aside
      aria-label="Main"
      className={cn(
        'v3-side flex h-full min-h-0 flex-col gap-1 overflow-hidden border-r border-border bg-muted pb-3',
        rail ? 'items-center px-1.5' : 'px-2'
      )}
    >
      <div
        className={cn('flex flex-col items-center', rail ? '-mx-1.5 w-[calc(100%+12px)]' : '-mx-2 w-[calc(100%+16px)]')}
      >
        <div
          className={cn(
            'flex h-12 w-full shrink-0 items-center border-b border-border',
            rail ? 'justify-center' : 'justify-between px-3'
          )}
        >
          <Link
            href="/workbooks"
            aria-label="TexAu home"
            className="flex h-8 items-center gap-2 rounded-[8px] px-2 no-underline hover:bg-accent"
          >
            <img src="/texau-symbol.svg" width={20} height={19} alt="" />
            <span
              className="v3-label text-base font-semibold tracking-tight text-foreground"
              hidden={rail || undefined}
            >
              TexAu
            </span>
          </Link>
          {rail ? null : toggle}
        </div>
        {rail && toggle ? <div className="mt-2">{toggle}</div> : null}
      </div>
      <div className={cn('mt-2', rail ? 'flex justify-center' : 'w-full')}>
        <WorkspaceMenu rail={rail} />
      </div>
      <nav className={cn('flex min-h-0 flex-1 flex-col overflow-y-auto', rail ? 'items-center' : 'w-full')}>
        {groups.map((group, index) => (
          <div
            key={group.label || 'main'}
            className={cn(
              'flex flex-col gap-0.5',
              rail ? 'items-center' : 'w-full'
            )}
          >
            {group.label ? (
              rail ? (
                index > 0 ? (
                  <div className="mx-auto my-2 h-px w-6 bg-border" />
                ) : null
              ) : (
                <p
                  className={cn(
                    'v3-label px-3 pb-1 text-xs font-medium text-muted-foreground',
                    index === 0 ? 'pt-2' : 'pt-4'
                  )}
                >
                  {group.label}
                </p>
              )
            ) : null}
            {group.links.map((link) => (
              <SideLink
                key={link.href}
                link={link}
                pathname={pathname}
                rail={rail}
              />
            ))}
          </div>
        ))}
      </nav>
      <div
        className={cn(
          'v3-foot mt-auto flex flex-col gap-2 border-t border-border pt-3',
          rail ? 'w-full items-center px-0' : 'px-0'
        )}
      >
        {v3 && !rail ? <GettingStarted /> : null}
        {meter}
        {v3 ? (
          <>
            <SideLink link={INVITE} pathname="" rail={rail} />
            {help}
          </>
        ) : (
          <div className="w-full">
            <UserProfileMenu sidebarOpen={!rail} />
          </div>
        )}
      </div>
    </aside>
  );
}
