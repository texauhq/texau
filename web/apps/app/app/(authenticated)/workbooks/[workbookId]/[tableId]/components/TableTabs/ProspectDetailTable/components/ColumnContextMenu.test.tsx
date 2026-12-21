import { useState } from 'react';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import { ColumnContextMenu } from './ColumnContextMenu';

afterEach(() => {
  cleanup();
});

it('shows Run column and Rerun column when runnable columns are selected and fires handlers', () => {
  const onRunClick = vi.fn();
  const onRerunClick = vi.fn();

  render(
    <ColumnContextMenu
      x={10}
      y={20}
      selectedCount={1}
      runnableCount={1}
      onRunClick={onRunClick}
      onRerunClick={onRerunClick}
      onDeleteClick={vi.fn()}
      onHideClick={vi.fn()}
      onClose={vi.fn()}
      isHiding={false}
    />
  );

  fireEvent.click(screen.getByRole('menuitem', { name: 'Run column' }));
  expect(onRunClick).toHaveBeenCalledOnce();

  fireEvent.click(screen.getByRole('menuitem', { name: 'Rerun column' }));
  expect(onRerunClick).toHaveBeenCalledOnce();
});

it('hides Run/Rerun actions when no runnable columns are selected', () => {
  render(
    <ColumnContextMenu
      x={10}
      y={20}
      selectedCount={1}
      runnableCount={0}
      onRunClick={vi.fn()}
      onRerunClick={vi.fn()}
      onDeleteClick={vi.fn()}
      onHideClick={vi.fn()}
      onClose={vi.fn()}
      isHiding={false}
    />
  );

  expect(screen.queryByRole('menuitem', { name: 'Run column' })).toBeNull();
  expect(screen.queryByRole('menuitem', { name: 'Rerun column' })).toBeNull();
  expect(screen.getByRole('menuitem', { name: 'Delete 1 column' })).toBeTruthy();
});

it('opens a collision-aware menu near the viewport corner and supports keyboard navigation', async () => {
  render(
    <ColumnContextMenu
      x={window.innerWidth - 1}
      y={window.innerHeight - 1}
      selectedCount={2}
      onDeleteClick={vi.fn()}
      onHideClick={vi.fn()}
      onClose={vi.fn()}
      isHiding={false}
    />
  );
  const menu = await screen.findByRole('menu', { name: 'Selected column actions' });
  const first = screen.getByRole('menuitem', { name: 'Delete 2 columns' });
  const last = screen.getByRole('menuitem', { name: 'Hide 2 columns' });
  first.focus();
  fireEvent.keyDown(first, { key: 'End' });
  await vi.waitFor(() => expect(document.activeElement).toBe(last));
  fireEvent.keyDown(last, { key: 'Home' });
  await vi.waitFor(() => expect(document.activeElement).toBe(first));
  expect(menu.closest('[data-radix-popper-content-wrapper]')).toBeTruthy();
});

it('returns focus after selecting Run and leaves outside focus in place', async () => {
  const run = vi.fn();
  function Fixture() {
    const [open, setOpen] = useState(false);
    return (
      <>
        <button onClick={() => setOpen(true)}>Column</button>
        <button>Outside</button>
        {open && <ColumnContextMenu
          x={10}
          y={20}
          selectedCount={1}
          runnableCount={1}
          onRunClick={run}
          onDeleteClick={vi.fn()}
          onHideClick={vi.fn()}
          onClose={() => setOpen(false)}
          isHiding={false}
        />}
      </>
    );
  }
  render(<Fixture />);
  const opener = screen.getByRole('button', { name: 'Column' });
  opener.focus();
  fireEvent.click(opener);
  const item = screen.getByRole('menuitem', { name: 'Run column' });
  item.focus();
  fireEvent.keyDown(item, { key: 'Enter' });
  expect(run).toHaveBeenCalledOnce();
  await vi.waitFor(() => expect(document.activeElement).toBe(opener));

  fireEvent.click(opener);
  const outside = screen.getByRole('button', { name: 'Outside' });
  outside.focus();
  expect(document.activeElement).toBe(outside);
  await vi.waitFor(() => expect(screen.queryByRole('menu')).toBeNull());
  expect(document.activeElement).toBe(outside);
});
