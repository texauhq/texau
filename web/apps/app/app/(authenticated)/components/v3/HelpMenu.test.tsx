import { cleanup, render, screen } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, expect, test, vi } from 'vitest';
import { HelpMenu } from './HelpMenu';

const edition = vi.hoisted(() => ({ hosted: true }));
const urls = vi.hoisted(() => ({
  email: null as string | null,
  docs: null as string | null,
}));

vi.mock('@/lib/edition', () => ({
  isHosted: () => edition.hosted,
}));

vi.mock('@/lib/publicUrls', () => ({
  supportEmail: () => urls.email,
  docsUrl: () => urls.docs,
  changelogUrl: () => null,
  communityUrl: () => null,
}));

vi.mock('../openChatwoot', () => ({
  openChatwoot: vi.fn(),
}));

vi.mock('@repo/design-system/components/ui/dropdown-menu', () => ({
  DropdownMenu: ({ children }: { children?: ReactNode }) => <div>{children}</div>,
  DropdownMenuTrigger: ({ children }: { children?: ReactNode }) => <>{children}</>,
  DropdownMenuContent: ({ children }: { children?: ReactNode }) => (
    <div>{children}</div>
  ),
  DropdownMenuItem: ({ children }: { children?: ReactNode }) => (
    <div>{children}</div>
  ),
}));

afterEach(() => {
  cleanup();
  edition.hosted = true;
  urls.email = null;
  urls.docs = null;
});

test('hosted keeps the chat button and the Calendly link', () => {
  render(<HelpMenu />);
  expect(screen.getByText('Chat with us')).toBeTruthy();
  expect(screen.getByText('Talk to an expert')).toBeTruthy();
});

test('oss never renders empty and hides chat and Calendly', () => {
  edition.hosted = false;
  render(<HelpMenu />);
  expect(screen.getByText('Keyboard shortcuts')).toBeTruthy();
  expect(screen.queryByText('Chat with us')).toBeNull();
  expect(screen.queryByText('Talk to an expert')).toBeNull();
});

test('hosted shows Documentation when a docs url is set', () => {
  urls.docs = 'https://docs.example/guide';
  render(<HelpMenu />);
  expect(screen.getByText('Documentation')).toBeTruthy();
});

test('oss shows a configured docs or support item and still hides chat', () => {
  edition.hosted = false;
  urls.docs = 'https://docs.example/guide';
  urls.email = 'help@example.com';
  render(<HelpMenu />);
  expect(screen.getByText('Documentation')).toBeTruthy();
  expect(screen.getByText('Email support')).toBeTruthy();
  expect(screen.queryByText('Chat with us')).toBeNull();
  expect(screen.queryByText('Talk to an expert')).toBeNull();
});
