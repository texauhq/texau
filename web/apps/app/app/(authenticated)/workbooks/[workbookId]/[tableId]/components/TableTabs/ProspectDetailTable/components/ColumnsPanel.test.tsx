import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import { ColumnsPanel } from './ColumnsPanel';

afterEach(cleanup);

const cols: any[] = [
  { id: 'a', displayName: 'Name', columnOrder: 0, isVisible: true },
  { id: 'b', displayName: 'Work Email', columnOrder: 1, isVisible: false },
  { id: 'c', columnName: 'Phone', columnOrder: 2 },
];

function setup() {
  const props = { columns: cols, onToggle: vi.fn(), onShowAll: vi.fn(), onHideAll: vi.fn(), onReorder: vi.fn(), onClose: vi.fn() };
  render(<ColumnsPanel {...props} />);
  return props;
}

test('search filters the list', () => {
  setup();
  fireEvent.change(screen.getByPlaceholderText('Search columns'), { target: { value: 'email' } });
  expect(screen.queryByText('Name')).toBeNull();
  expect(screen.getByText('Work Email')).toBeTruthy();
});

test('switch calls onToggle', () => {
  const props = setup();
  fireEvent.click(screen.getAllByRole('switch')[0]);
  expect(props.onToggle).toHaveBeenCalledWith(cols[0]);
});

test('hidden column is struck through', () => {
  setup();
  expect(screen.getByText('Work Email').className).toContain('line-through');
  expect(screen.getByText('Name').className).not.toContain('line-through');
  expect(screen.getAllByRole('switch').map((s) => s.getAttribute('aria-checked'))).toEqual(['true', 'false', 'true']);
});

test('drag handles are disabled while searching', () => {
  setup();
  const handle = () => screen.getAllByLabelText('Drag to reorder')[0];
  expect(handle().getAttribute('aria-disabled')).not.toBe('true');
  fireEvent.change(screen.getByPlaceholderText('Search columns'), { target: { value: 'n' } });
  expect(handle().getAttribute('aria-disabled')).toBe('true');
});

test('Select all targets only the search results and asks to delete the selected columns', () => {
  const change = vi.fn();
  const request = vi.fn();
  const renderPanel = (ids: string[]) => <ColumnsPanel columns={cols} onToggle={vi.fn()} onShowAll={vi.fn()}
    onHideAll={vi.fn()} onReorder={vi.fn()} onClose={vi.fn()}
    selection={{ ids: new Set(ids), onChange: change, onDelete: request }} />;
  const { rerender } = render(renderPanel([]));
  fireEvent.click(screen.getByRole('checkbox', { name: 'Select Name' }));
  expect(change).toHaveBeenLastCalledWith(new Set(['a']));
  fireEvent.change(screen.getByPlaceholderText('Search columns'), { target: { value: 'n' } });
  fireEvent.click(screen.getByRole('checkbox', { name: 'Select all matching columns' }));
  expect(change).toHaveBeenLastCalledWith(new Set(['a', 'c']));
  rerender(renderPanel(['a', 'c']));
  expect(request).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole('button', { name: 'Delete 2 columns' }));
  expect(request).toHaveBeenCalledTimes(1);
});

test('read-only panels have no bulk selection', () => {
  setup();
  expect(screen.queryByRole('checkbox')).toBeNull();
});
