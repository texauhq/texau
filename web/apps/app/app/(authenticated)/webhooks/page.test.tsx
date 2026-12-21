import { cookies } from 'next/headers';
import { redirect } from 'next/navigation';
import { beforeEach, expect, test, vi } from 'vitest';
import Page from './page';

vi.mock('next/headers', () => ({
  cookies: vi.fn(),
}));

vi.mock('next/navigation', () => ({
  redirect: vi.fn(),
}));

function jar(values: Record<string, string | undefined>) {
  return {
    get(name: string) {
      const value = values[name];
      return value === undefined ? undefined : { value };
    },
  };
}

beforeEach(() => {
  vi.mocked(redirect).mockClear();
});

test('flag off still sends /webhooks to workbooks', async () => {
  vi.mocked(cookies).mockResolvedValue(jar({ 'tx-v3': '0' }) as Awaited<ReturnType<typeof cookies>>);
  await Page();
  expect(redirect).toHaveBeenCalledWith('/workbooks');
});

test('flag on sends /webhooks to the settings list', async () => {
  vi.mocked(cookies).mockResolvedValue(
    jar({}) as Awaited<ReturnType<typeof cookies>>,
  );
  await Page();
  expect(redirect).toHaveBeenCalledWith('/settings/webhooks');
});
