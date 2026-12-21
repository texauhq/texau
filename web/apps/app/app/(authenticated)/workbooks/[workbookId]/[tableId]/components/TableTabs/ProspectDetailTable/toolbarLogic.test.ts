import { describe, expect, it } from 'vitest';
import type { TableColumn } from '@/services/types';
import { columnDeletionOrder, panelsAfterOpen, filterButtonState, runConditionConflict, fromAdvancedFilter, isConditionComplete, toAdvancedFilter, quickViews, reorderColumns, resetViewThen, rowCountLabel, unfilteredRowTotal, toolbarMode, columnsLabel } from './toolbarLogic';

const col = (id: string, o: Partial<TableColumn> = {}) =>
  ({ id, type: 'text', name: id, description: null, createdAt: '', updatedAt: '', ...o }) as TableColumn;

describe('quickViews', () => {
  it('builds OR for has and AND for no across all email columns', () => {
    const cols = [col('a', { dataSemanticType: 'workEmail' }), col('b', { displayName: 'Personal E-mail' }), col('c', { displayName: 'Name' })];
    const [has, no] = quickViews(cols);
    expect(has).toMatchObject({ id: 'has-email', label: 'Has email', operator: 'and' });
    expect(has.conditions.map(c => [c.columnId, c.operator])).toEqual([['a', 'is_not_empty'], ['b', 'is_not_empty']]);
    expect(no).toMatchObject({ id: 'no-email', operator: 'and' });
    expect(no.conditions.every(c => c.operator === 'is_empty')).toBe(true);
  });
  it('keeps the has-email ORs in one flagged group under AND, so added rules narrow', () => {
    const [has] = quickViews([col('a', { dataSemanticType: 'email' }), col('b', { dataSemanticType: 'workEmail' })]);
    expect(has.operator).toBe('and');
    expect(has.conditions.every(c => c.orGroup)).toBe(true);
    const [one] = quickViews([col('a', { dataSemanticType: 'email' })]);
    expect(one.conditions[0].orGroup).toBeFalsy();
  });
  it('hides a pair when no column matches', () => {
    expect(quickViews([col('p', { dataSemanticType: 'mobilePhone' })]).map(v => v.id)).toEqual(['has-phone', 'no-phone']);
    expect(quickViews([col('x', { displayName: 'Company' })])).toEqual([]);
  });
  it('keeps a column out of both sets and ignores name when type matches', () => {
    const views = quickViews([col('a', { dataSemanticType: 'phone', displayName: 'Email phone' })]);
    expect(views.map(v => v.id)).toEqual(['has-phone', 'no-phone']);
  });
});
describe('quickViews email/phone with enrichment parents', () => {
  it('filters on the output child columns, never the processor parent whose JSON is set on every run row', () => {
    const cols = [
      col('par', { columnType: 'processor', displayName: 'Email Finder (Waterfall)', processorConfig: { a: 1 } }),
      col('em', { displayName: 'Email', dataSemanticType: 'email', parentColumnId: 'par', processorConfig: { a: 1 } }),
      col('ver', { columnType: 'processor', displayName: 'Verify Email' }),
      col('pp', { columnType: 'processor', displayName: 'Phone Finder (Waterfall)' }),
      col('ph', { displayName: 'Phone', dataSemanticType: 'number', parentColumnId: 'pp' }),
    ];
    const views = quickViews(cols);
    expect(views.find(v => v.id === 'has-email')?.conditions.map(c => c.columnId)).toEqual(['em']);
    expect(views.find(v => v.id === 'has-phone')?.conditions.map(c => c.columnId)).toEqual(['ph']);
  });
});
describe('quickViews enrichment', () => {
  const cols = [col('p', { processorConfig: { a: 1 } }), col('w', { waterfallGroupId: 'g' }), col('t', { displayName: 'Name' })];
  it('builds errored (OR group of failed) and enriched (AND of is_not_empty) over enrichment columns only', () => {
    const views = quickViews(cols);
    const errored = views.find(v => v.id === 'errored');
    const enriched = views.find(v => v.id === 'enriched');
    expect(errored).toMatchObject({ label: 'Errored rows', operator: 'and' });
    expect(errored?.conditions.map(c => [c.columnId, c.operator, c.orGroup])).toEqual([['p', 'failed', true], ['w', 'failed', true]]);
    expect(enriched).toMatchObject({ label: 'Fully enriched rows', operator: 'and' });
    expect(enriched?.conditions.map(c => [c.columnId, c.operator, c.orGroup])).toEqual([['p', 'is_not_empty', undefined], ['w', 'is_not_empty', undefined]]);
  });
  it('uses the waterfall parent only, not its provider children', () => {
    const wf = [col('par', { waterfallGroupId: 'g' }), col('c1', { waterfallGroupId: 'g', parentColumnId: 'par' }), col('c2', { waterfallGroup: { id: 'g' }, parentColumnId: 'par' })];
    for (const id of ['errored', 'enriched']) {
      expect(quickViews(wf).find(v => v.id === id)?.conditions.map(c => c.columnId)).toEqual(['par']);
    }
  });
  it('adds nothing without enrichment columns and keeps existing views first', () => {
    expect(quickViews([col('t')]).map(v => v.id)).toEqual([]);
    expect(quickViews([...cols, col('e', { dataSemanticType: 'email' })]).map(v => v.id)).toEqual(['has-email', 'no-email', 'errored', 'enriched']);
  });
});
describe('isConditionComplete', () => {
  it('needs a value unless the operator takes none', () => {
    expect(isConditionComplete({ id: '1', columnId: 'a', operator: 'is', value: '' })).toBe(false);
    expect(isConditionComplete({ id: '1', columnId: 'a', operator: 'is_empty' })).toBe(true);
    expect(isConditionComplete({ id: '1', columnId: '', operator: 'is_empty' })).toBe(false);
  });
});
describe('unfilteredRowTotal', () => {
  it('prefers the count from the data endpoint over table metadata', () => {
    // GET /tables/:id never fills rowCount, so metadata says 0 while the table has rows.
    expect(unfilteredRowTotal(13, 0)).toBe(13);
  });
  it('falls back to metadata only when it is a real count', () => {
    expect(unfilteredRowTotal(undefined, 40)).toBe(40);
    expect(unfilteredRowTotal(undefined, 0)).toBeUndefined();
    expect(unfilteredRowTotal(undefined, undefined)).toBeUndefined();
  });
});

describe('rowCountLabel', () => {
  it('formats', () => {
    expect(rowCountLabel(4, 8)).toBe('4 of 8 rows');
    expect(rowCountLabel(1)).toBe('1 row');
    expect(rowCountLabel(1200, 5000)).toBe('1,200 of 5,000 rows');
  });
});
describe('reorderColumns', () => {
  it('returns only changed orders and keeps unrelated columns', () => {
    const cols = [col('a', { columnOrder: 0 }), col('b', { columnOrder: 1 }), col('c', { columnOrder: 2 }), col('d', { columnOrder: 3 })];
    expect(reorderColumns(cols, 'c', 'a')).toEqual([{ id: 'c', columnOrder: 0 }, { id: 'a', columnOrder: 1 }, { id: 'b', columnOrder: 2 }]);
    expect(reorderColumns(cols, 'a', 'a')).toEqual([]);
  });
});

describe('resetViewThen', () => {
  it('clears the active view, then runs the filter action with its args', () => {
    const calls: string[] = [];
    const wrapped = resetViewThen(() => calls.push('clear'), (x: string) => calls.push(x));
    wrapped('edit');
    expect(calls).toEqual(['clear', 'edit']);
  });
});

describe('nested or group payload', () => {
  const g = (id: string, orGroup?: boolean) => ({ id, columnId: id, operator: 'is_not_empty' as const, orGroup });
  it('sends flagged rules as one or group and ANDs the rest', () => {
    expect(toAdvancedFilter([g('a', true), g('b', true), g('c')], 'and')).toEqual({
      operator: 'and',
      conditions: [{ columnId: 'c', operator: 'is_not_empty', value: '' }],
      groups: [{ operator: 'or', conditions: [
        { columnId: 'a', operator: 'is_not_empty', value: '' },
        { columnId: 'b', operator: 'is_not_empty', value: '' },
      ] }],
    });
  });
  it('stays flat without flags', () => {
    expect(toAdvancedFilter([g('a')], 'or').groups).toBeUndefined();
  });
  it('reads a saved or-view back as a flagged group under and', () => {
    const f = toAdvancedFilter([g('a', true), g('b', true), g('c')], 'and');
    const back = fromAdvancedFilter(f);
    expect(back.operator).toBe('and');
    expect(back.conditions.map(c => [c.columnId, !!c.orGroup])).toEqual([['c', false], ['a', true], ['b', true]]);
    const flat = fromAdvancedFilter({ operator: 'or', conditions: [{ columnId: 'a', operator: 'is_empty', value: '' }, { columnId: 'b', operator: 'is_empty', value: '' }] });
    expect(flat.operator).toBe('and');
    expect(flat.conditions.every(c => c.orGroup)).toBe(true);
  });
});

describe('legacy and config edge cases', () => {
  it('a single-rule saved OR view stays narrowable: it becomes a flagged group under and', () => {
    const f = fromAdvancedFilter({ operator: 'or', conditions: [{ columnId: 'a', operator: 'is_not_empty', value: '' }] });
    expect(f.operator).toBe('and');
    expect(f.conditions[0].orGroup).toBe(true);
    const sent = toAdvancedFilter([...f.conditions, { id: 'n', columnId: 'b', operator: 'is_empty' }], f.operator);
    expect(sent.operator).toBe('and');
    expect(sent.groups?.[0].conditions).toHaveLength(1);
    expect(sent.conditions).toHaveLength(1);
  });
  it('runConditionConflict ignores malformed run conditions', () => {
    const cols = [
      col('a', { columnOrder: 0 }),
      col('b', { columnOrder: 1, processorConfig: { run_settings: { run_conditions: { conditions: { columnId: 'a' }, groups: 'x' } } } } as any),
    ];
    expect(runConditionConflict(cols, [{ id: 'b', columnOrder: 0 }, { id: 'a', columnOrder: 1 }])).toBeNull();
  });
  it.each(['datasourceConfig', 'outConfig'])('runConditionConflict reads %s', key => {
    const cols = [
      col('a', { displayName: 'Email', columnOrder: 0 }),
      col('b', { columnOrder: 1, [key]: { run_settings: { run_conditions: { operator: 'and', conditions: [{ columnId: 'a' }] } } } } as any),
    ];
    expect(runConditionConflict(cols, [{ id: 'b', columnOrder: 0 }, { id: 'a', columnOrder: 1 }])).toBe('Email');
  });
});

describe('right panel slot', () => {
  it('opening Filters closes Columns and Actions', () => {
    expect(panelsAfterOpen('filters')).toEqual({ columns: false, filters: true, actions: false });
  });
  it('opening Columns closes Filters', () => {
    expect(panelsAfterOpen('columns')).toEqual({ columns: true, filters: false, actions: false });
  });
  it('opening Actions closes Filters and Columns', () => {
    expect(panelsAfterOpen('actions')).toEqual({ columns: false, filters: false, actions: true });
  });
});

describe('filterButtonState', () => {
  it('shows the rule count only when rules apply and the panel is closed', () => {
    expect(filterButtonState(false, 2)).toEqual({ pressed: false, active: true, label: 'Filter · 2' });
    expect(filterButtonState(true, 2)).toEqual({ pressed: true, active: true, label: 'Filter' });
    expect(filterButtonState(false, 0)).toEqual({ pressed: false, active: false, label: 'Filter' });
    expect(filterButtonState(true, 0)).toEqual({ pressed: true, active: true, label: 'Filter' });
  });
});

describe('toolbarMode', () => {
  it('picks a mode from the toolbar width', () => {
    expect(toolbarMode(1300)).toBe('full');
    expect(toolbarMode(972)).toBe('tight');
    expect(toolbarMode(1280 - 48 - 420)).toBe('tight');
    expect(toolbarMode(600)).toBe('compact');
    expect(toolbarMode(768 - 48)).toBe('compact');
  });
  it('columnsLabel shows visible over total', () => {
    expect(columnsLabel(14, 16)).toBe('14/16');
  });
});

it('deletes selected dependents first even when their inputs were dragged to the right', () => {
  const input = col('input', { columnOrder: 2 });
  const action = col('action', {
    columnOrder: 0,
    processorConfig: { run_settings: { depends_on: ['input'] } } as TableColumn['processorConfig'],
  });
  const output = col('output', { columnOrder: 1, parentColumnId: 'action' });
  expect(columnDeletionOrder([action, output, input], 'table')).toEqual([output, action, input]);
  expect(columnDeletionOrder([action], 'table')).toEqual([action]);
});
