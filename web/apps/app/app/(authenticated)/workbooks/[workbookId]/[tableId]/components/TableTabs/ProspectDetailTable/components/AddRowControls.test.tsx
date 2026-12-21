import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, expect, test, vi } from 'vitest';
import { AddRowControls } from './AddRowControls';

vi.mock('@repo/design-system/components/ui/dropdown-menu', () => ({
  DropdownMenu: ({ children }: { children?: ReactNode }) => <div>{children}</div>,
  DropdownMenuTrigger: ({ children }: { children?: ReactNode }) => <>{children}</>,
  DropdownMenuContent: ({ children }: { children?: ReactNode }) => <div role="menu">{children}</div>,
  DropdownMenuItem: ({ children, onSelect }: { children?: ReactNode; onSelect?: () => void }) => (
    <div role="menuitem" onClick={() => onSelect?.()}>{children}</div>
  ),
}));

afterEach(cleanup);

const setup = (over = {}) => {
  const props = { isAddRowLoading: false, onAddRowClick: vi.fn(), onImportCsv: vi.fn(), ...over };
  render(<AddRowControls {...props} />);
  return props;
};

test('Add row adds exactly one row', () => {
  const p = setup();
  fireEvent.click(screen.getByRole('button', { name: 'Add row' }));
  expect(p.onAddRowClick).toHaveBeenCalledWith(1);
});

test('Import CSV calls onImportCsv and is hidden without it', () => {
  const p = setup();
  fireEvent.click(screen.getByRole('button', { name: 'Import CSV' }));
  expect(p.onImportCsv).toHaveBeenCalled();
  cleanup();
  setup({ onImportCsv: undefined });
  expect(screen.queryByRole('button', { name: 'Import CSV' })).toBeNull();
});

test('buttons are disabled while a request is in flight', () => {
  setup({ isAddRowLoading: true });
  expect((screen.getByRole('button', { name: 'Add row' }) as HTMLButtonElement).disabled).toBe(true);
  expect((screen.getByRole('button', { name: 'More ways to add rows' }) as HTMLButtonElement).disabled).toBe(true);
});

test('Load more leads button renders when handler is provided, calls it on click, and disables when loading or at max', () => {
  const onLoadMoreLeads = vi.fn();
  setup({ onLoadMoreLeads });
  const btn = screen.getByRole('button', { name: 'Load more leads' }) as HTMLButtonElement;
  expect(btn.disabled).toBe(false);
  fireEvent.click(btn);
  expect(onLoadMoreLeads).toHaveBeenCalledTimes(1);

  cleanup();
  setup({ onLoadMoreLeads, isLoadingMoreLeads: true });
  const loadingBtn = screen.getByRole('button', { name: 'Loading more leads...' }) as HTMLButtonElement;
  expect(loadingBtn.disabled).toBe(true);

  cleanup();
  setup({ onLoadMoreLeads, isLoadMoreLeadsAtMax: true });
  const maxBtn = screen.getByRole('button', { name: 'Load more leads' }) as HTMLButtonElement;
  expect(maxBtn.disabled).toBe(true);

  cleanup();
  setup({ onLoadMoreLeads: undefined });
  expect(screen.queryByRole('button', { name: /Load more leads/i })).toBeNull();
});

test('custom row input wrapper has w-24 and inner input has px-2', () => {
  setup();
  const input = screen.getByRole('spinbutton', { name: 'Number of rows to add' });
  expect(input.className).toContain('px-2');
  expect(input.closest('.space-y-1')?.className).toContain('w-24');
});
