import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, test, vi } from 'vitest';
import { SAVED_VIEWS_EMPTY, SavedViewsMenu, saveViewBlockedReason } from './SavedViewsMenu';

// Radix popper does not render under jsdom here (duplicate React in floating-ui); use inline stand-ins.
vi.mock('@repo/design-system/components/ui/dropdown-menu', () => ({
  DropdownMenu: ({ open, children }: any) => <div data-open={open}>{children}</div>,
  DropdownMenuTrigger: ({ children }: any) => <>{children}</>,
  DropdownMenuContent: ({ children }: any) => <div>{children}</div>,
  DropdownMenuSeparator: () => <hr />,
  DropdownMenuItem: ({ children, onSelect, disabled }: any) => (
    <div role="menuitem" aria-disabled={disabled} onClick={() => !disabled && onSelect?.()}>{children}</div>
  ),
}));

test('the save-view tooltip names the reason it is disabled', () => {
  expect(saveViewBlockedReason(false, true)).toMatch(/up to 20 views/);
  expect(saveViewBlockedReason(true, false)).toMatch(/Apply at least one filter/);
  expect(saveViewBlockedReason(true, true)).toBeNull();
});

test('the empty state tells the user how to get a view', () => {
  expect(SAVED_VIEWS_EMPTY).toBe('No saved views yet. Apply a filter, then save it as a view.');
});

const emailCol2 = { id: 'e2', displayName: 'Personal Email', dataSemanticType: 'personalEmail' };
const emailCol = { id: 'e1', displayName: 'Work Email', dataSemanticType: 'workEmail' };
const nameCol = { id: 'n1', displayName: 'Name' };
const savedView = { id: 'v1', name: 'My view' };

function setup(over: Record<string, unknown> = {}) {
  const props = {
    views: [savedView],
    activeViewId: null,
    canSaveNewView: true,
    hasActiveFilters: true,
    canManageViews: true,
    columns: [emailCol, emailCol2, nameCol],
    filterConditions: [],
    filterOperator: 'and',
    onClearFilter: vi.fn(),
    onApply: vi.fn(),
    onApplyConditions: vi.fn(),
    onClearActiveView: vi.fn(),
    onSaveCurrent: vi.fn(),
    onRename: vi.fn(),
    onDelete: vi.fn(),
    menuOpen: true,
    ...over,
  } as any;
  const utils = render(<SavedViewsMenu {...props} />);
  return { props, ...utils };
}

const menuItems = () => screen.getAllByRole('menuitem').map((e) => e.textContent).filter((t) => t !== 'Rename' && t !== 'Delete');

describe('view switcher', () => {
  afterEach(cleanup);

  test('lists quick views above saved views', () => {
    setup();
    expect(menuItems()).toEqual(['All rows', 'Has email', 'No email', 'My view', 'Save current as view']);
  });

  test('no email pair when the table has no email column', () => {
    setup({ columns: [nameCol] });
    expect(menuItems()).toEqual(['All rows', 'My view', 'Save current as view']);
  });

  test('button shows All rows with no view', () => {
    setup({ menuOpen: false });
    expect(screen.getByTitle('Saved views').textContent).toContain('All rows');
  });

  test('button shows the active view name', () => {
    setup({ menuOpen: false, activeViewId: 'v1' });
    expect(screen.getByTitle('Saved views').textContent).toContain('My view');
  });

  test('picking Has email applies its conditions with operator or and clears the saved view', () => {
    const { props } = setup();
    fireEvent.click(screen.getByText('Has email'));
    expect(props.onApplyConditions).toHaveBeenCalledWith(
      [expect.objectContaining({ columnId: 'e1', operator: 'is_not_empty', orGroup: true }), expect.objectContaining({ columnId: 'e2' })],
      'and',
    );
    expect(props.onClearActiveView).toHaveBeenCalled();
  });

  test('button shows the quick view label while its conditions are applied, and resets when they change', () => {
    const { props, rerender } = setup();
    fireEvent.click(screen.getByText('Has email'));
    const applied = props.onApplyConditions.mock.calls[0][0];
    rerender(<SavedViewsMenu {...props} menuOpen={false} filterConditions={applied} filterOperator="and" />);
    expect(screen.getByTitle('Saved views').textContent).toContain('Has email');
    rerender(<SavedViewsMenu {...props} menuOpen={false} filterConditions={[{ ...applied[0], operator: "is_empty" }]} filterOperator="and" />);
    expect(screen.getByTitle('Saved views').textContent).toContain('All rows');
  });

  test('All rows clears filters and the active view without calling onClearFilter', () => {
    const { props } = setup({ activeViewId: 'v1' });
    fireEvent.click(screen.getByText('All rows'));
    expect(props.onApplyConditions).toHaveBeenCalledWith([], 'and');
    expect(props.onClearActiveView).toHaveBeenCalled();
    expect(props.onClearFilter).not.toHaveBeenCalled();
  });

  test('quick label drops when only the operator changes, and ignores condition ids', () => {
    const { props, rerender } = setup();
    fireEvent.click(screen.getByText('Has email'));
    const applied = props.onApplyConditions.mock.calls[0][0];
    const renamed = applied.map((c: any) => ({ ...c, id: 'other' }));
    rerender(<SavedViewsMenu {...props} menuOpen={false} filterConditions={renamed} filterOperator="and" />);
    expect(screen.getByTitle('Saved views').textContent).toContain('Has email');
    rerender(<SavedViewsMenu {...props} menuOpen={false} filterConditions={renamed} filterOperator="or" />);
    expect(screen.getByTitle('Saved views').textContent).toContain('All rows');
  });

  test('picking a saved view after a quick view shows the saved view name', () => {
    const { props, rerender } = setup();
    fireEvent.click(screen.getByText('Has email'));
    fireEvent.click(screen.getByText('My view'));
    expect(props.onApply).toHaveBeenCalledWith(savedView);
    rerender(<SavedViewsMenu {...props} menuOpen={false} activeViewId="v1" />);
    expect(screen.getByTitle('Saved views').textContent).toContain('My view');
  });
});
