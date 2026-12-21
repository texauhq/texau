'use client';
import { pageWidth } from '@/app/(authenticated)/components/v3/PageContainer';
import { BILLING_ALLOWED_ROLES } from '@/constants/roles';
import { showBacklog } from '@/lib/backlog';
import { edition } from '@/lib/edition';
import {
  useAgentAccessEnabled,
  useBillingEnabled,
} from '@/providers/CapabilitiesProvider';
import { useV3 } from '@/providers/V3Provider';
import { selectActiveWorkspace } from '@/store/selectors';
import { Button } from '@repo/design-system/components/ui/button';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@repo/design-system/components/ui/dropdown-menu';
import {
  tabsListVariants,
  tabsTriggerVariants,
} from '@repo/design-system/components/ui/tabs';
import { cn } from '@repo/design-system/lib/utils';
import {
  ActivityIcon,
  CalendarIcon,
  ChevronDown,
  CreditCardIcon,
  GaugeIcon,
  KeyIcon,
  KeyRoundIcon,
  PlugIcon,
  ServerIcon,
  Sparkles,
  UserIcon,
  UsersIcon,
  WebhookIcon,
} from 'lucide-react';
import type { LucideIcon } from 'lucide-react';
import Link from 'next/link';
import { usePathname } from 'next/navigation';
import type { ReactNode } from 'react';
import { useEffect, useMemo, useRef } from 'react';
import { useSelector } from 'react-redux';

// Note: Metadata is exported from a separate template.tsx file for SEO

type SettingsLayoutProperties = {
  readonly children: ReactNode;
};

type SettingsTab = {
  title: string;
  href: string;
  icon: LucideIcon;
  requiresRole?: string[];
};

const settingsTabs: SettingsTab[] = [
  {
    title: 'Profile',
    href: '/settings/profile',
    icon: UserIcon,
  },
  {
    title: 'Members',
    href: '/settings/members',
    icon: UsersIcon,
  },
  {
    title: 'Billing',
    href: '/settings/billing',
    icon: CreditCardIcon,
    requiresRole: BILLING_ALLOWED_ROLES, // Billing is restricted to OWNER. ADMIN, MEMBER, EDITOR, and VIEWER must not see this tab
  },
  {
    title: 'Integrations',
    href: '/settings/integrations',
    icon: PlugIcon,
  },
  {
    title: 'Webhooks',
    href: '/settings/webhooks',
    icon: WebhookIcon,
  },
  {
    title: 'Schedules',
    href: '/settings/schedules',
    icon: CalendarIcon,
  },
  {
    title: 'Prompts',
    href: '/settings/prompts',
    icon: Sparkles,
  },
  // Activity tab commented out - APIs not ready
  // {
  //     title: 'Activity',
  //     href: '/settings/activities',
  //     icon: ActivityIcon,
  // },
  // API tab commented out - not ready for release
  // {
  //     title: 'API',
  //     href: '/settings/api',
  //     icon: KeyIcon,
  // },
];

// Personal access tokens. Shown only when the backend reports agentAccessEnabled.
const apiTokensTab: SettingsTab = {
  title: 'API tokens',
  href: '/settings/api-tokens',
  icon: KeyRoundIcon,
};

// v3 order from the prototype (settings.js TABS). Webhooks and schedules live in the v3 sidebar.
// API and Activity are stubs on mocks, so they stay behind the backlog switch.
// `setup` appends Server setup. Hosted passes false, so hosted tabs stay as they are.
const v3Tabs = ({
  billing,
  setup,
  apiTokens,
}: {
  billing: boolean;
  setup: boolean;
  apiTokens: boolean;
}): SettingsTab[] => [
  {
    title: 'Integrations and keys',
    href: '/settings/integrations',
    icon: PlugIcon,
  },
  ...(billing
    ? [
        {
          title: 'Usage',
          href: '/settings/usage',
          icon: GaugeIcon,
          requiresRole: BILLING_ALLOWED_ROLES,
        },
        {
          title: 'Billing',
          href: '/settings/billing',
          icon: CreditCardIcon,
          requiresRole: BILLING_ALLOWED_ROLES,
        },
      ]
    : []),
  { title: 'Members', href: '/settings/members', icon: UsersIcon },
  { title: 'Profile', href: '/settings/profile', icon: UserIcon },
  { title: 'Prompts', href: '/settings/prompts', icon: Sparkles },
  ...(apiTokens ? [apiTokensTab] : []),
  ...(showBacklog
    ? [
        { title: 'API', href: '/settings/api', icon: KeyIcon },
        { title: 'Activity', href: '/settings/activities', icon: ActivityIcon },
      ]
    : []),
  ...(setup
    ? [
        {
          title: 'Server setup',
          href: '/settings/setup',
          icon: ServerIcon,
        },
      ]
    : []),
];

function revealLink(link: HTMLAnchorElement) {
  const scroller = link.parentElement;
  if (!scroller?.clientWidth) return;
  const bounds = scroller.getBoundingClientRect();
  const target = link.getBoundingClientRect();
  if (target.left < bounds.left + 4) {
    scroller.scrollLeft += target.left - bounds.left - 4;
  } else if (target.right > bounds.right - 4) {
    scroller.scrollLeft += target.right - bounds.right + 4;
  }
}

export default function SettingsLayout({ children }: SettingsLayoutProperties) {
  const pathname = usePathname();
  const activeWorkspace = useSelector(selectActiveWorkspace);
  const v3 = useV3();
  const billing = useBillingEnabled();
  const apiTokens = useAgentAccessEnabled();
  const activeLink = useRef<HTMLAnchorElement>(null);
  const tabsScroller = useRef<HTMLDivElement>(null);

  // Filter tabs based on user role
  const visibleTabs = useMemo(() => {
    const userRole = activeWorkspace?.role;
    const tabs = v3
      ? v3Tabs({ billing, setup: edition() === 'oss', apiTokens })
      : [...settingsTabs, ...(apiTokens ? [apiTokensTab] : [])];

    return tabs.filter((tab) => {
      if (!billing && (tab.href === '/settings/billing' || tab.href === '/settings/usage')) {
        return false;
      }
      if (!tab.requiresRole) return true;

      // Check if user's role is in the required roles
      return userRole && tab.requiresRole.includes(userRole);
    });
  }, [activeWorkspace?.role, apiTokens, billing, v3]);

  const currentTab = visibleTabs.find(
    ({ href }) => pathname === href || (v3 && pathname?.startsWith(`${href}/`))
  );
  useEffect(() => {
    const scroller = tabsScroller.current;
    if (!v3 || !scroller) return;
    if (activeLink.current) revealLink(activeLink.current);
    if (typeof ResizeObserver === 'undefined') return;
    let width = scroller.getBoundingClientRect().width;
    const observer = new ResizeObserver(() => {
      const nextWidth = scroller.getBoundingClientRect().width;
      if (nextWidth === width) return;
      width = nextWidth;
      const focused = scroller.ownerDocument.activeElement;
      const link = focused instanceof HTMLAnchorElement && focused.parentElement === scroller
        ? focused
        : activeLink.current;
      if (link) revealLink(link);
    });
    observer.observe(scroller);
    return () => observer.disconnect();
  }, [currentTab, pathname, v3]);

  if (v3 && pathname === '/settings/webhooks') {
    return <div className="min-h-0 flex-1 overflow-auto">{children}</div>;
  }

  return (
    <div className="flex h-full flex-col">
      {/* Settings Header */}
      {/* Horizontal Navigation */}
      <div className="border-b bg-background/95 backdrop-blur supports-[backdrop-filter]:bg-background/60">
        <div className={v3 ? pageWidth : 'container px-6'}>
          {v3 ? (
            <div className="flex min-h-16 items-center">
              <h1 className="font-semibold text-xl">Settings</h1>
            </div>
          ) : null}
          <nav aria-label="Settings sections" className="flex min-w-0">
            {v3 ? (
              <div className="w-full pb-3 sm:hidden">
                <DropdownMenu>
                  <DropdownMenuTrigger asChild>
                    <Button
                      type="button"
                      variant="outline"
                      className="w-full justify-between"
                      aria-label={currentTab ? `Settings section: ${currentTab.title}` : 'Settings sections'}
                    >
                      <span className="truncate">{currentTab?.title ?? 'Choose section'}</span>
                      <ChevronDown aria-hidden="true" />
                    </Button>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="start" className="w-(--radix-dropdown-menu-trigger-width)">
                    {visibleTabs.map((tab) => (
                      <DropdownMenuItem key={tab.href} asChild>
                        <Link href={tab.href} aria-current={tab === currentTab ? 'page' : undefined}>
                          {tab.title}
                        </Link>
                      </DropdownMenuItem>
                    ))}
                  </DropdownMenuContent>
                </DropdownMenu>
              </div>
            ) : null}
            <div
              ref={v3 ? tabsScroller : undefined}
              className={cn(
                tabsListVariants({ variant: 'underline' }),
                v3 && 'hidden min-w-0 gap-5 overflow-x-auto border-b-0 px-1 sm:flex xl:gap-8'
              )}
            >
              {visibleTabs.map((tab) => {
                const isActive = tab === currentTab;
                return (
                  <Link
                    key={tab.href}
                    href={tab.href}
                    ref={v3 && isActive ? activeLink : undefined}
                    onFocus={v3 ? (event) => revealLink(event.currentTarget) : undefined}
                    data-state={isActive ? 'active' : 'inactive'}
                    className={cn(
                      tabsTriggerVariants({ variant: 'underline' }),
                      v3 && 'shrink-0 focus-visible:outline-offset-[-2px]'
                    )}
                    aria-current={isActive ? 'page' : undefined}
                  >
                    {tab.title}
                  </Link>
                );
              })}
            </div>
          </nav>
        </div>
      </div>

      {/* Settings Content */}
      <div className="min-h-0 flex-1 overflow-auto">
        <div className={v3 ? `${pageWidth} pt-6 pb-12` : 'container px-6 pt-6 pb-24'}>
          {children}
        </div>
      </div>
    </div>
  );
}
