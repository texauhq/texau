import { redirect } from 'next/navigation';
import { expect, test, vi } from 'vitest';
import Page from './page';

vi.mock('next/navigation', () => ({
  redirect: vi.fn(),
}));

test('/template sends to workbooks', () => {
  Page();
  expect(redirect).toHaveBeenCalledWith('/workbooks');
});
