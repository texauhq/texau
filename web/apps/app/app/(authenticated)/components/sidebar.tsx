'use client';

import { UserProfileMenu } from './UserProfileMenu';
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroupContent,
  SidebarHeader,
  SidebarInset,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarTrigger,
  useSidebar,
} from '@repo/design-system/components/ui/sidebar';
import { cn } from '@repo/design-system/lib/utils';
import {
  Video,
  // LayoutDashboard, // Dashboard navigation is temporarily disabled.
  MessagesSquare,
  Package,
  Settings,
  Table,
} from 'lucide-react';
import Link from 'next/link';
import { usePathname } from 'next/navigation';
import type { ReactNode } from 'react';
import { openChatwoot } from './openChatwoot';
import { SidebarWorkspaceSwitcher } from './SidebarWorkspaceSwitcher';

type GlobalSidebarProperties = {
  readonly children: ReactNode;
};

// TexAu Logo SVG Component (Original - DO NOT CHANGE)
const TexAuLogo = ({ className }: { className?: string }) => (
  <svg className={className} width="45" height="44" viewBox="0 0 45 44" fill="none" xmlns="http://www.w3.org/2000/svg" role="img" aria-label="TexAu Logo">
    <title>TexAu Logo</title>
    <path fillRule="evenodd" clipRule="evenodd" d="M22.4199 13.28C23.1099 13.28 23.6699 13.81 23.6699 14.45V22.48C23.6699 23.13 23.1099 23.65 22.4199 23.65C21.7299 23.65 21.1699 23.12 21.1699 22.48V14.45C21.1699 13.8 21.7299 13.28 22.4199 13.28Z" fill="#3890E0" />
    <path fillRule="evenodd" clipRule="evenodd" d="M17.8506 2.48999C17.1606 2.48999 16.6006 3.00999 16.6006 3.64999V20.01C16.6006 20.65 17.1606 21.17 17.8506 21.17C18.5406 21.17 19.1006 20.65 19.1006 20.01V3.64999C19.1006 3.00999 18.5406 2.48999 17.8506 2.48999Z" fill="url(#sidebar_paint0)" />
    <path fillRule="evenodd" clipRule="evenodd" d="M22.4199 0C21.7299 0 21.1699 0.53 21.1699 1.17V22.48C21.1699 23.13 21.7299 23.65 22.4199 23.65C23.1099 23.65 23.6699 23.12 23.6699 22.48V1.17C23.6699 0.52 23.1099 0 22.4199 0Z" fill="url(#sidebar_paint1)" />
    <path fillRule="evenodd" clipRule="evenodd" d="M13.4902 4.97998C12.9202 4.97998 12.4502 5.50998 12.4502 6.14998V17.5C12.4502 18.15 12.9102 18.68 13.4902 18.68C14.0702 18.68 14.5302 18.15 14.5302 17.51V6.15998C14.5302 5.50998 14.0702 4.98998 13.4902 4.98998V4.97998Z" fill="url(#sidebar_paint2)" />
    <path fillRule="evenodd" clipRule="evenodd" d="M26.7705 2.90991C26.2005 2.90991 25.7305 3.42991 25.7305 4.06991V20.4299C25.7305 21.0699 26.1905 21.5899 26.7705 21.5899C27.3505 21.5899 27.8105 21.0699 27.8105 20.4299V4.06991C27.8105 3.42991 27.3505 2.90991 26.7705 2.90991Z" fill="url(#sidebar_paint3)" />
    <path fillRule="evenodd" clipRule="evenodd" d="M31.1299 5.3999C30.4399 5.3999 29.8799 5.9299 29.8799 6.5699V17.9099C29.8799 18.5699 30.4399 19.0999 31.1299 19.0999C31.8199 19.0999 32.3799 18.5699 32.3799 17.9299V6.5699C32.3799 5.9199 31.8199 5.3999 31.1299 5.3999Z" fill="url(#sidebar_paint4)" />
    <path fillRule="evenodd" clipRule="evenodd" d="M5.59957 22.8301C5.02957 22.8301 4.55957 23.3601 4.55957 24.0201V40.7401C4.55957 41.4001 5.01957 41.9301 5.59957 41.9301C6.17957 41.9301 6.63957 41.4001 6.63957 40.7401V24.0201C6.63957 23.3601 6.17957 22.8301 5.59957 22.8301Z" fill="url(#sidebar_paint5)" />
    <path fillRule="evenodd" clipRule="evenodd" d="M9.95996 20.3401C9.26996 20.3401 8.70996 20.8701 8.70996 21.5101V42.8201C8.70996 43.2501 8.96996 43.6101 9.33996 43.8201C9.51996 43.9201 9.72996 44.0001 9.95996 44.0001C10.19 44.0001 10.39 43.9301 10.58 43.8201C10.95 43.6201 11.21 43.2501 11.21 42.8201V21.5101C11.21 20.8601 10.65 20.3401 9.95996 20.3401Z" fill="url(#sidebar_paint6)" />
    <path fillRule="evenodd" clipRule="evenodd" d="M1.25 25.3201C0.56 25.3201 0 25.8501 0 26.4901V37.8401C0 38.4901 0.56 39.0201 1.25 39.0201C1.94 39.0201 2.5 38.4901 2.5 37.8501V26.5001C2.5 25.8501 1.94 25.3301 1.25 25.3301V25.3201Z" fill="url(#sidebar_paint7)" />
    <path fillRule="evenodd" clipRule="evenodd" d="M14.5303 23.25C13.8403 23.25 13.2803 23.77 13.2803 24.41V40.77C13.2803 41.25 13.5903 41.66 14.0403 41.84C14.1903 41.9 14.3503 41.93 14.5203 41.93C14.6903 41.93 14.8603 41.9 15.0003 41.84C15.4503 41.66 15.7603 41.25 15.7603 40.77V24.41C15.7603 23.77 15.2003 23.25 14.5103 23.25H14.5303Z" fill="url(#sidebar_paint8)" />
    <path fillRule="evenodd" clipRule="evenodd" d="M18.8896 25.74C18.3196 25.74 17.8496 26.27 17.8496 26.91V38.25C17.8496 38.91 18.3096 39.44 18.8896 39.44C19.4696 39.44 19.9296 38.91 19.9296 38.27V26.92C19.9296 26.27 19.4696 25.75 18.8896 25.75V25.74Z" fill="url(#sidebar_paint9)" />
    <path fillRule="evenodd" clipRule="evenodd" d="M30.2998 22.8301C29.6098 22.8301 29.0498 23.3601 29.0498 24.0201V40.7401C29.0498 41.4001 29.6098 41.9301 30.2998 41.9301C30.9898 41.9301 31.5498 41.4001 31.5498 40.7401V24.0201C31.5498 23.3601 30.9898 22.8301 30.2998 22.8301Z" fill="url(#sidebar_paint10)" />
    <path fillRule="evenodd" clipRule="evenodd" d="M34.6601 20.3401C34.0901 20.3401 33.6201 20.8701 33.6201 21.5101V42.8201C33.6201 43.2801 33.8601 43.6701 34.2001 43.8601C34.3401 43.9401 34.4901 43.9901 34.6601 43.9901C34.8301 43.9901 34.9801 43.9401 35.1201 43.8601C35.4601 43.6701 35.7001 43.2801 35.7001 42.8201V21.5101C35.7001 20.8601 35.2401 20.3401 34.6601 20.3401Z" fill="url(#sidebar_paint11)" />
    <path fillRule="evenodd" clipRule="evenodd" d="M25.7402 25.3201C25.0502 25.3201 24.4902 25.8501 24.4902 26.4901V37.8401C24.4902 38.4901 25.0502 39.0201 25.7402 39.0201C26.4302 39.0201 26.9902 38.4901 26.9902 37.8501V26.5001C26.9902 25.8501 26.4302 25.3301 25.7402 25.3301V25.3201Z" fill="url(#sidebar_paint12)" />
    <path fillRule="evenodd" clipRule="evenodd" d="M39.0205 23.25C38.3305 23.25 37.7705 23.77 37.7705 24.41V40.77C37.7705 41.25 38.0805 41.66 38.5305 41.84C38.6805 41.9 38.8405 41.93 39.0105 41.93C39.1805 41.93 39.3505 41.9 39.4905 41.84C39.9405 41.66 40.2505 41.25 40.2505 40.77V24.41C40.2505 23.77 39.6905 23.25 39.0005 23.25H39.0205Z" fill="url(#sidebar_paint13)" />
    <path fillRule="evenodd" clipRule="evenodd" d="M43.5898 25.74C42.8998 25.74 42.3398 26.27 42.3398 26.91V38.25C42.3398 38.91 42.8998 39.44 43.5898 39.44C44.2798 39.44 44.8398 38.91 44.8398 38.27V26.92C44.8398 26.27 44.2798 25.75 43.5898 25.75V25.74Z" fill="url(#sidebar_paint14)" />
    <defs>
      <linearGradient id="sidebar_paint0" x1="16.96" y1="17.24" x2="20.96" y2="6.32" gradientUnits="userSpaceOnUse"><stop stopColor="#C64D74" /><stop offset="1" stopColor="#1268C5" /></linearGradient>
      <linearGradient id="sidebar_paint1" x1="21.53" y1="18.67" x2="27.52" y2="5.77" gradientUnits="userSpaceOnUse"><stop stopColor="#C64D74" /><stop offset="1" stopColor="#1268C5" /></linearGradient>
      <linearGradient id="sidebar_paint2" x1="12.75" y1="15.80" x2="15.41" y2="7.57" gradientUnits="userSpaceOnUse"><stop stopColor="#C64D74" /><stop offset="1" stopColor="#1268C5" /></linearGradient>
      <linearGradient id="sidebar_paint3" x1="26.03" y1="17.66" x2="30.60" y2="7.29" gradientUnits="userSpaceOnUse"><stop stopColor="#C64D74" /><stop offset="1" stopColor="#1268C5" /></linearGradient>
      <linearGradient id="sidebar_paint4" x1="30.24" y1="16.22" x2="32.52" y2="7.75" gradientUnits="userSpaceOnUse"><stop stopColor="#C64D74" /><stop offset="1" stopColor="#1268C5" /></linearGradient>
      <linearGradient id="sidebar_paint5" x1="6.22" y1="43.10" x2="3.14" y2="27.19" gradientUnits="userSpaceOnUse"><stop stopColor="#3E08AD" /><stop offset="1" stopColor="#AB3CD9" /></linearGradient>
      <linearGradient id="sidebar_paint6" x1="10.71" y1="45.45" x2="6.78" y2="25.79" gradientUnits="userSpaceOnUse"><stop stopColor="#3E08AD" /><stop offset="1" stopColor="#AB3CD9" /></linearGradient>
      <linearGradient id="sidebar_paint7" x1="2.00" y1="39.86" x2="0.65" y2="28.18" gradientUnits="userSpaceOnUse"><stop stopColor="#3E08AD" /><stop offset="1" stopColor="#AB3CD9" /></linearGradient>
      <linearGradient id="sidebar_paint8" x1="15.26" y1="43.08" x2="12.76" y2="27.33" gradientUnits="userSpaceOnUse"><stop stopColor="#3E08AD" /><stop offset="1" stopColor="#AB3CD9" /></linearGradient>
      <linearGradient id="sidebar_paint9" x1="19.51" y1="40.28" x2="17.90" y2="28.66" gradientUnits="userSpaceOnUse"><stop stopColor="#3E08AD" /><stop offset="1" stopColor="#AB3CD9" /></linearGradient>
      <linearGradient id="sidebar_paint10" x1="30.83" y1="21.34" x2="29.71" y2="39.85" gradientUnits="userSpaceOnUse"><stop stopColor="#FEE11E" /><stop offset="1" stopColor="#C64D74" /></linearGradient>
      <linearGradient id="sidebar_paint11" x1="35.10" y1="18.50" x2="33.04" y2="41.31" gradientUnits="userSpaceOnUse"><stop stopColor="#FEE11E" /><stop offset="1" stopColor="#C64D74" /></linearGradient>
      <linearGradient id="sidebar_paint12" x1="26.27" y1="24.25" x2="25.69" y2="37.55" gradientUnits="userSpaceOnUse"><stop stopColor="#FEE11E" /><stop offset="1" stopColor="#C64D74" /></linearGradient>
      <linearGradient id="sidebar_paint13" x1="39.54" y1="21.80" x2="38.45" y2="39.89" gradientUnits="userSpaceOnUse"><stop stopColor="#FEE11E" /><stop offset="1" stopColor="#C64D74" /></linearGradient>
      <linearGradient id="sidebar_paint14" x1="44.12" y1="24.67" x2="43.54" y2="37.97" gradientUnits="userSpaceOnUse"><stop stopColor="#FEE11E" /><stop offset="1" stopColor="#C64D74" /></linearGradient>
    </defs>
  </svg>
);

const navRowClass =
  'relative h-9.5 w-full rounded-md px-3 font-sans font-normal text-sm text-foreground hover:bg-muted hover:text-foreground/80 data-[active=true]:bg-running-soft data-[active=true]:font-normal data-[active=true]:text-foreground';

function ActiveMarker() {
  return (
    <span
      aria-hidden="true"
      className="pointer-events-none absolute inset-y-1 left-0 w-[3px] rounded-full bg-primary"
    />
  );
}

// Navigation items matching Figma design
const navItems = [
  // {
  //   title: 'Dashboard',
  //   url: '/dashboard',
  //   icon: LayoutDashboard,
  // },
  {
    title: 'Templates',
    url: '/globalTemplates',
    icon: Package,
  },
  {
    title: 'Workbooks',
    url: '/workbooks',
    icon: Table,
  },
];

export const GlobalSidebar = ({ children }: GlobalSidebarProperties) => {
  const sidebar = useSidebar();
  const pathname = usePathname();

  return (
    <>
      <Sidebar
        variant="inset"
        collapsible="icon"
        className="border-border border-r"
      >
        <SidebarHeader className="border-b-0">
          <SidebarMenu>
            <SidebarMenuItem
              className={cn(
                'flex items-center py-3',
                sidebar.open ? 'justify-between gap-2 px-2' : 'justify-center px-2'
              )}
            >
              {sidebar.open ? (
                <>
                  <button
                    type="button"
                    onClick={() => sidebar.toggleSidebar()}
                    className="flex min-w-0 flex-1 cursor-pointer items-center gap-3 border-0 bg-transparent p-0"
                  >
                    <TexAuLogo className="h-8 w-8 shrink-0" />
                    <span className="truncate font-semibold text-lg text-foreground">TexAu</span>
                  </button>
                  <SidebarTrigger
                    className="shrink-0 text-muted-foreground hover:bg-muted hover:text-foreground"
                    aria-label="Collapse sidebar"
                  />
                </>
              ) : (
                <SidebarTrigger
                  className="shrink-0 text-muted-foreground hover:bg-muted hover:text-foreground"
                  aria-label="Expand sidebar"
                />
              )}
            </SidebarMenuItem>
          </SidebarMenu>
        </SidebarHeader>

        {/* Navigation Items */}
        <SidebarContent className="mt-3 px-2">
          <SidebarGroupContent>
            <SidebarMenu className="flex flex-col gap-1">
              {/* Workspace Switcher — same container as nav items for consistent padding */}
              <SidebarMenuItem
                className={cn(
                  'mb-2 flex flex-col justify-center',
                  sidebar.open ? 'items-start' : 'items-center'
                )}
              >
                <SidebarWorkspaceSwitcher sidebarOpen={sidebar.open} />
              </SidebarMenuItem>

              {navItems.map((item) => {
                const isActive = pathname === item.url || pathname.startsWith(`${item.url}/`);
                return (
                  <SidebarMenuItem
                    key={item.title}
                    className={cn(
                      "flex flex-col justify-center",
                      sidebar.open ? "items-start" : "items-center"
                    )}
                  >
                    <SidebarMenuButton
                      asChild
                      isActive={isActive}
                      tooltip={item.title}
                      className={cn(
                        navRowClass,
                        !sidebar.open && "justify-center px-2"
                      )}
                    >
                      <Link href={item.url} className="flex items-center gap-3" aria-label={item.title}>
                        {isActive ? <ActiveMarker /> : null}
                        <item.icon className="h-5 w-5 shrink-0 stroke-[1.5]" strokeWidth={1.5} aria-hidden="true" />
                        {sidebar.open && <span className="truncate">{item.title}</span>}
                      </Link>
                    </SidebarMenuButton>
                  </SidebarMenuItem>
                );
              })}
            </SidebarMenu>
          </SidebarGroupContent>
        </SidebarContent>

        <SidebarFooter className="mt-auto px-2">
          <SidebarMenu className="flex flex-col gap-1">
            <SidebarMenuItem
              className={cn(
                'flex justify-center',
                sidebar.open ? 'items-start' : 'items-center'
              )}
            >
              <SidebarMenuButton
                type="button"
                onClick={() => window.open('https://calendly.com/texau-v3/meet-with-product-expert', '_blank')}
                tooltip="Talk to expert"
                className={cn(
                  navRowClass,
                  !sidebar.open && 'justify-center px-2'
                )}
              >
                <Video className="h-5 w-5 shrink-0 stroke-[1.5]" aria-hidden="true" />
                {sidebar.open && <span className="truncate">Talk to expert</span>}
              </SidebarMenuButton>
            </SidebarMenuItem>

            <SidebarMenuItem
              className={cn(
                'flex justify-center',
                sidebar.open ? 'items-start' : 'items-center'
              )}
            >
              <SidebarMenuButton
                type="button"
                onClick={() => openChatwoot()}
                tooltip="Chat with us"
                className={cn(
                  navRowClass,
                  !sidebar.open && 'justify-center px-2'
                )}
              >
                <MessagesSquare className="h-5 w-5 shrink-0 stroke-[1.5]" aria-hidden="true" />
                {sidebar.open && <span className="truncate">Chat with us</span>}
              </SidebarMenuButton>
            </SidebarMenuItem>

            {/* Settings */}
            <SidebarMenuItem
              className={cn(
                "flex justify-center",
                sidebar.open ? "items-start" : "items-center"
              )}
            >
              <SidebarMenuButton
                asChild
                isActive={pathname === '/settings' || pathname.startsWith('/settings/')}
                tooltip="Settings"
                className={cn(
                  navRowClass,
                  !sidebar.open && "justify-center px-2"
                )}
              >
                <Link href="/settings" className="flex items-center gap-2" aria-label="Settings">
                  {pathname === '/settings' || pathname.startsWith('/settings/') ? (
                    <ActiveMarker />
                  ) : null}
                  <Settings className="h-5 w-5 shrink-0 stroke-[1.5]" strokeWidth={1.5} aria-hidden="true" />
                  {sidebar.open && <span className="truncate">Settings</span>}
                </Link>
              </SidebarMenuButton>
            </SidebarMenuItem>

            {/* Profile */}
            <SidebarMenuItem className={cn(
              'flex items-center',
              sidebar.open ? 'justify-start' : 'justify-center'
            )}>
              <UserProfileMenu sidebarOpen={sidebar.open} />
            </SidebarMenuItem>
          </SidebarMenu>
        </SidebarFooter >
      </Sidebar >
      <SidebarInset>{children}</SidebarInset>
    </>
  );
};
