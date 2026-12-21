import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import { OssCellContextMenu } from './OssCellContextMenu';

afterEach(cleanup);

test('OssCellContextMenu renders items, executes action on click, and closes on Escape', () => {
  const onAction = vi.fn();
  const onClose = vi.fn();

  render(
    <OssCellContextMenu
      x={100}
      y={200}
      items={[
        { name: 'History', action: onAction },
        { name: 'Lock cell', action: vi.fn() },
      ]}
      onClose={onClose}
    />
  );

  const menu = screen.getByRole('menu');
  expect(menu).toBeTruthy();

  fireEvent.click(screen.getByRole('menuitem', { name: 'History' }));
  expect(onAction).toHaveBeenCalledTimes(1);
  expect(onClose).toHaveBeenCalledTimes(1);

  fireEvent.keyDown(window, { key: 'Escape' });
  expect(onClose).toHaveBeenCalledTimes(2);
});


test('OssCellContextMenu clamps to viewport bounds and supports arrow-key navigation', () => {
  Object.defineProperty(window, 'innerWidth', { value: 400, configurable: true });
  Object.defineProperty(window, 'innerHeight', { value: 300, configurable: true });

  render(
    <OssCellContextMenu
      x={390}
      y={290}
      items={[
        { name: 'History', action: vi.fn() },
        { name: 'Lock cell', action: vi.fn() },
      ]}
      onClose={vi.fn()}
    />
  );

  const menu = screen.getByRole('menu');
  expect(Number.parseInt(menu.style.left, 10)).toBeLessThanOrEqual(400 - 180);
  expect(Number.parseInt(menu.style.top, 10)).toBeLessThan(290);

  const first = screen.getByRole('menuitem', { name: 'History' });
  const second = screen.getByRole('menuitem', { name: 'Lock cell' });
  expect(document.activeElement).toBe(first);

  fireEvent.keyDown(window, { key: 'ArrowDown' });
  expect(document.activeElement).toBe(second);

  fireEvent.keyDown(window, { key: 'ArrowUp' });
  expect(document.activeElement).toBe(first);
});
