import { fireEvent, render, screen } from '@testing-library/react';
import { renderToStaticMarkup } from 'react-dom/server';
import { expect, it, vi } from 'vitest';
import { FilterBuilder, FilterValues, operatorsFor } from './FilterBuilder';
import type { TableColumn } from '@/services/types';

const columns = [{ id: 'c1', name: 'Name', dataType: 'text' }] as unknown as TableColumn[];
const props = { columns, tableId: 't1', onChange: () => {} };

it('prints its own title and a full-width Add filter by default', () => {
  const html = renderToStaticMarkup(<FilterBuilder {...props} />);
  expect(html).toContain('>Filter<');
  expect(html).toContain('Add filter');
});

it('hideLabel drops the title and shows the compact empty state', () => {
  const html = renderToStaticMarkup(<FilterBuilder {...props} hideLabel />);
  expect(html).not.toContain('>Filter<');
  expect(html).toContain('No filters yet.');
  expect(html).toContain('Add filter');
});

it('labels is_any_of and is_none_of as is any of / is none of', () => {
  const ops = operatorsFor('text');
  expect(ops.find((o) => o.value === 'is_any_of')?.label).toBe('is any of');
  expect(ops.find((o) => o.value === 'is_none_of')?.label).toBe('is none of');
});

it('[QA02] preserves separate values through add, paste, remove and reopening', () => {
  const onChange = vi.fn();
  const rule = { id: 'list', columnId: 'c1', operator: 'is_any_of' } as const;
  const first = render(<FilterValues condition={rule} onChange={onChange} />);
  fireEvent.change(screen.getByRole('textbox', { name: 'Value 1' }), { target: { value: '1058' } });
  fireEvent.click(screen.getByRole('button', { name: 'Add value' }));
  fireEvent.change(screen.getByRole('textbox', { name: 'Value 2' }), { target: { value: '123' } });
  expect(onChange).toHaveBeenLastCalledWith({ value: undefined, values: ['1058', '123'] });

  first.unmount();
  render(<FilterValues condition={{ ...rule, values: ['1058', '123'] }} onChange={onChange} />);
  expect(screen.getAllByRole('textbox').map((field) => (field as HTMLInputElement).value)).toEqual(['1058', '123']);
  fireEvent.paste(screen.getByRole('textbox', { name: 'Value 2' }), {
    clipboardData: { getData: () => '123\n456' },
  });
  expect(onChange).toHaveBeenLastCalledWith({ value: undefined, values: ['1058', '123', '456'] });
  fireEvent.click(screen.getByRole('button', { name: 'Remove value 2' }));
  expect(onChange).toHaveBeenLastCalledWith({ value: undefined, values: ['1058', '456'] });
});
