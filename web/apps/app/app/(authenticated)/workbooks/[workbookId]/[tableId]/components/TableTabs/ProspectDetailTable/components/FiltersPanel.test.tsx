import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import { ProspectDetailTableContext, type ProspectDetailTableContextValue } from '../context/ProspectDetailTableContext';
import { operatorsFor } from '@/components/FilterBuilder';
import { FiltersPanel } from './FiltersPanel';

afterEach(cleanup);

// Radix Select does not open under jsdom; use native selects.
vi.mock('@repo/design-system/components/ui/select', () => ({
  Select: ({ value, onValueChange, children }: any) => (
    <select value={value} onChange={(e) => onValueChange(e.target.value)}>{children}</select>
  ),
  SelectTrigger: () => null,
  SelectValue: () => null,
  SelectContent: ({ children }: any) => <>{children}</>,
  SelectItem: ({ value, children }: any) => <option value={value}>{children}</option>,
}));

const cols = [
  { id: 'c1', displayName: 'Name', dataType: 'text' },
  { id: 'c2', displayName: 'Age', dataType: 'number' },
  { id: 'c3', displayName: 'Active', dataType: 'boolean' },
];

function setup(conditions: unknown[], over: Record<string, unknown> = {}) {
  const onFilterChange = vi.fn();
  const onClearFilter = vi.fn();
  const ctx = {
    state: {
      tableColumns: cols,
      filterConditions: conditions,
      pendingFilterConditions: conditions,
      pendingFilterOperator: 'and',
      filteredTotal: 4,
      unfilteredTotal: 8,
      canSaveNewView: true,
      canManageViews: true,
      ...over,
    },
    actions: { onFilterChange, onClearFilter },
  } as unknown as ProspectDetailTableContextValue;
  const onSaveAsView = vi.fn();
  const onClose = vi.fn();
  render(
    <ProspectDetailTableContext.Provider value={ctx}>
      <FiltersPanel onSaveAsView={onSaveAsView} onClose={onClose} />
    </ProspectDetailTableContext.Provider>
  );
  return { onFilterChange, onClearFilter, onSaveAsView, onClose };
}

const rules = [
  { id: 'a', columnId: 'c1', operator: 'is', value: 'x' },
  { id: 'b', columnId: 'c2', operator: 'is', value: '3' },
];

test('shows one block per rule with the row count', () => {
  setup(rules);
  expect(screen.getAllByRole('button', { name: 'Remove rule' })).toHaveLength(2);
  expect(screen.getByText('4 of 8 rows')).toBeTruthy();
  expect(screen.getByText('4 of 8 rows').className).toContain('tabular-nums');
});

test('remove calls onFilterChange without that rule', () => {
  const { onFilterChange } = setup(rules);
  fireEvent.click(screen.getAllByRole('button', { name: 'Remove rule' })[0]);
  expect(onFilterChange).toHaveBeenCalledWith([rules[1]], 'and');
});

test('hides the value input for is_empty', () => {
  setup([{ id: 'a', columnId: 'c1', operator: 'is_empty' }]);
  expect(screen.queryByRole('textbox')).toBeNull();
});

test('Save as view is hidden with no rules', () => {
  setup([]);
  expect(screen.queryByText('Save as view')).toBeNull();
});

test('Save as view shows with a complete rule', () => {
  setup(rules);
  expect(screen.getByText('Save as view')).toBeTruthy();
});

test('unfiltered table shows the full count', () => {
  setup([], { filteredTotal: undefined });
  expect(screen.getByText('8 rows')).toBeTruthy();
});

test('column change resets operator and value', () => {
  const { onFilterChange } = setup([{ id: 'a', columnId: 'c1', operator: 'contains', value: 'x' }]);
  fireEvent.change(screen.getAllByRole('combobox')[0], { target: { value: 'c2' } });
  const [next] = onFilterChange.mock.calls[0];
  expect(next[0]).toMatchObject({ columnId: 'c2', value: '' });
  expect(operatorsFor('number').map((o) => o.value)).toContain(next[0].operator);
});

test('Add rule uses the first column and its first operator', () => {
  const { onFilterChange } = setup([]);
  fireEvent.click(screen.getByRole('button', { name: /Add rule/ }));
  expect(onFilterChange.mock.calls[0][0][0]).toMatchObject({ columnId: 'c1', operator: operatorsFor('text')[0].value, value: '' });
});

test('is_any_of parses comma-separated values', () => {
  const { onFilterChange } = setup([{ id: 'a', columnId: 'c1', operator: 'is_any_of', value: '' }]);
  const input = screen.getByRole('textbox') as HTMLInputElement;
  expect(input.placeholder).toBe('Comma-separated values');
  fireEvent.change(input, { target: { value: 'a, b ,' } });
  expect(onFilterChange.mock.calls[0][0][0]).toMatchObject({ values: ['a', 'b'] });
});

test('boolean column shows a select, not a text input', () => {
  setup([{ id: 'a', columnId: 'c3', operator: 'is', value: 'true' }]);
  expect(screen.queryByRole('textbox')).toBeNull();
  expect(screen.getByText('True')).toBeTruthy();
});

test('hides Save as view without canManageViews', () => {
  setup(rules, { canManageViews: false });
  expect(screen.queryByText('Save as view')).toBeNull();
});

test('header says Filters and the close X calls onClose', () => {
  const { onClose } = setup(rules);
  expect(screen.getByText('Filters')).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'Close filters panel' }));
  expect(onClose).toHaveBeenCalled();
});

test('Clear calls onClearFilter', () => {
  const { onClearFilter } = setup(rules);
  fireEvent.click(screen.getByRole('button', { name: 'Clear' }));
  expect(onClearFilter).toHaveBeenCalledTimes(1);
});

test('adds a second filter value without losing the saved first value', () => {
  const { onFilterChange } = setup([{ id: 'a', columnId: 'c1', operator: 'is_any_of', values: ['1058'] }]);
  fireEvent.click(screen.getByRole('button', { name: 'Add value' }));
  fireEvent.change(screen.getAllByRole('textbox')[1], { target: { value: '123' } });
  expect(onFilterChange.mock.calls.at(-1)?.[0][0].values).toEqual(['1058', '123']);
});
