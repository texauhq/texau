import { SidebarProvider } from '@repo/design-system/components/ui/sidebar';
import { cleanup, render, screen } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { GlobalSidebar } from './sidebar';

vi.mock('next/link', () => ({
  default: ({
    href,
    children,
    ...props
  }: {
    href: string;
    children?: ReactNode;
  }) => (
    <a href={href} {...props}>
      {children}
    </a>
  ),
}));

vi.mock('next/navigation', () => ({
  usePathname: () => '/workbooks',
  useRouter: () => ({ push: vi.fn() }),
}));

vi.mock('./UserProfileMenu', () => ({ UserProfileMenu: () => null }));
vi.mock('./SidebarWorkspaceSwitcher', () => ({
  SidebarWorkspaceSwitcher: () => null,
}));

beforeEach(() => {
  Object.defineProperty(window, 'innerWidth', {
    configurable: true,
    value: 1280,
  });
  window.matchMedia = (query: string) =>
    ({
      matches: false,
      media: query,
      addEventListener: () => {},
      removeEventListener: () => {},
      addListener: () => {},
      removeListener: () => {},
      dispatchEvent: () => false,
      onchange: null,
    }) as unknown as MediaQueryList;
});

afterEach(() => {
  cleanup();
});

function renderSidebar(open = true) {
  return render(
    <SidebarProvider open={open}>
      <GlobalSidebar>
        <div>content</div>
      </GlobalSidebar>
    </SidebarProvider>
  );
}

function primaryMarker(root: HTMLElement) {
  return [...root.querySelectorAll('span')].find((span) => {
    const classes = span.className;
    return (
      classes.includes('bg-primary') &&
      (classes.includes('w-[3px]') || classes.includes('border-l-[3px]'))
    );
  });
}

test('the active item uses the running ground and a 3px primary marker', () => {
  renderSidebar();
  const workbooks = screen.getByRole('link', { name: 'Workbooks' });
  expect(workbooks.className).toContain('bg-running-soft');
  expect(primaryMarker(workbooks)).toBeTruthy();
});

test('nav items use weight 400', () => {
  renderSidebar();
  const items = [
    screen.getByRole('link', { name: 'Workbooks' }),
    screen.getByRole('link', { name: 'Settings' }),
    screen.getByRole('button', { name: 'Talk to expert' }),
    screen.getByRole('button', { name: 'Chat with us' }),
  ];
  for (const item of items) {
    expect(item.className).toContain('font-normal');
    expect(item.className).toContain('rounded-md');
    expect(item.className).toContain('h-9.5');
    expect(item.className).not.toContain('font-light');
  }
});

test('the collapsed sidebar still shows the marker', () => {
  renderSidebar(false);
  const workbooks = screen.getByRole('link', { name: 'Workbooks' });
  expect(primaryMarker(workbooks)).toBeTruthy();
});
