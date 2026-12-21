import { expect, test, vi } from 'vitest';

const env = vi.hoisted(() => ({ backlog: false }));
vi.mock('@/lib/backlog', () => ({
  get showBacklog() {
    return env.backlog;
  },
}));
const nav = vi.hoisted(() => ({
  notFound: vi.fn(() => {
    throw new Error('NOT_FOUND');
  }),
  redirect: vi.fn(() => {
    throw new Error('REDIRECT');
  }),
}));
vi.mock('next/navigation', () => nav);

import Page from './page';

test('404s without the backlog flag', () => {
  env.backlog = false;
  expect(() => Page()).toThrow('NOT_FOUND');
  expect(nav.redirect).not.toHaveBeenCalled();
});

test('redirects with the backlog flag', () => {
  env.backlog = true;
  expect(() => Page()).toThrow('REDIRECT');
  expect(nav.redirect).toHaveBeenCalledWith('/settings/activities');
});
