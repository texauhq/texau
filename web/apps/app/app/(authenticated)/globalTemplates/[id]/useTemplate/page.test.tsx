import { StrictMode } from 'react';
import { cleanup, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import UseTemplatePage from './page';

const routerState = vi.hoisted(() => ({
  replace: vi.fn(),
}));

const templateApiState = vi.hoisted(() => ({
  cloneTemplate: vi.fn(),
  isAuthReady: true,
}));

const toastState = vi.hoisted(() => ({
  error: vi.fn(),
}));

vi.mock('next/navigation', () => ({
  useParams: () => ({ id: 'tpl_people' }),
  useRouter: () => routerState,
}));

vi.mock('react-redux', () => ({
  useSelector: () => ({ id: 'ws_1', name: 'North' }),
}));

vi.mock('@/services/useTemplateApi', () => ({
  useTemplateApi: () => templateApiState,
}));

vi.mock('@repo/design-system/components/ui/sonner', () => ({
  toast: {
    error: (...args: unknown[]) => toastState.error(...args),
  },
}));

beforeEach(() => {
  routerState.replace.mockReset();
  templateApiState.cloneTemplate.mockReset();
  toastState.error.mockReset();
});

afterEach(() => {
  cleanup();
});

test('clones template and redirects to the new workbook table', async () => {
  templateApiState.cloneTemplate.mockResolvedValue({
    workbook_id: 'wb_123',
    table_instance_id: 'tbl_456',
  });

  render(<UseTemplatePage />);

  await waitFor(() => {
    expect(templateApiState.cloneTemplate).toHaveBeenCalledWith('tpl_people', {
      workspaceId: 'ws_1',
    });
  });
  await waitFor(() => {
    expect(routerState.replace).toHaveBeenCalledWith('/workbooks/wb_123/tbl_456');
  });
});

test('shows error message when cloning fails', async () => {
  templateApiState.cloneTemplate.mockRejectedValue(new Error('boom'));

  render(<UseTemplatePage />);

  expect(await screen.findByText('Failed to create workbook from template')).toBeTruthy();
  expect(toastState.error).toHaveBeenCalledWith('Failed to create workbook from template');
});

test('still redirects under StrictMode even when cloneTemplate identity changes across renders', async () => {
  let resolveClone!: (value: { workbook_id: string; table_instance_id: string }) => void;
  templateApiState.cloneTemplate.mockImplementation(
    () =>
      new Promise((resolve) => {
        resolveClone = resolve;
      })
  );

  const { rerender } = render(
    <StrictMode>
      <UseTemplatePage />
    </StrictMode>
  );

  await waitFor(() => {
    expect(templateApiState.cloneTemplate).toHaveBeenCalledTimes(1);
  });

  // Simulate a new cloneTemplate function reference on re-render while request is in flight.
  templateApiState.cloneTemplate = vi.fn(templateApiState.cloneTemplate);
  rerender(
    <StrictMode>
      <UseTemplatePage />
    </StrictMode>
  );

  resolveClone({ workbook_id: 'wb_strict', table_instance_id: 'tbl_strict' });

  await waitFor(() => {
    expect(routerState.replace).toHaveBeenCalledWith('/workbooks/wb_strict/tbl_strict');
  });
});
