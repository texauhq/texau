import { describe, expect, test } from 'vitest';
import { LEAD_SEARCH_ACTION_ID } from '@/constants/actions';
import type { TableColumn } from '@/services/types';
import {
  LEAD_SEARCH_MAX_LIMIT,
  LEAD_SEARCH_PAGE_SIZE,
  buildLoadMoreDatasourceConfig,
  findLeadSearchDatasourceColumn,
  getDatasourceLimit,
  getNextLeadSearchLimit,
} from './leadSearchPagination';

const makeCol = (over: Partial<TableColumn> = {}): TableColumn =>
  ({
    id: 'col-ds-1',
    name: 'lead_search',
    displayName: 'Lead Search',
    columnType: 'datasource',
    dataType: 'json',
    actionId: LEAD_SEARCH_ACTION_ID,
    datasourceConfig: {
      action_id: LEAD_SEARCH_ACTION_ID,
      input_mapping: {
        title: 'CTO, VP Engineering',
        location: 'United States',
        seniority: 'c_suite',
        limit: '25',
      },
      output_mapping: { full_name: true, email: true },
      run_settings: { auto_trigger: false, depends_on: [], run_conditions: '', trigger_columns: [] },
    },
    ...over,
  }) as TableColumn;

describe('leadSearchPagination', () => {
  test('findLeadSearchDatasourceColumn finds AI Ark column by actionId or actionKey only', () => {
    const staticCol = { id: 'c1', columnType: 'static' } as TableColumn;
    expect(findLeadSearchDatasourceColumn([staticCol])).toBeNull();

    const byId = makeCol();
    expect(findLeadSearchDatasourceColumn([staticCol, byId])).toBe(byId);

    const byKey = makeCol({
      actionId: 'other-id',
      action: { actionKey: 'texau-lead-search' },
      datasourceConfig: { action_id: 'other-id', input_mapping: { title: 'CEO' } },
    });
    expect(findLeadSearchDatasourceColumn([byKey])).toBe(byKey);

    // Another action with a `limit` input is not a lead search column.
    const otherWithLimit = makeCol({
      actionId: 'custom-ds',
      datasourceConfig: { action_id: 'custom-ds', input_mapping: { limit: '25', keywords: 'saas' } },
    });
    expect(findLeadSearchDatasourceColumn([otherWithLimit])).toBeNull();
  });

  test('getDatasourceLimit parses string, number, static wrapper, and falls back to 25', () => {
    expect(getDatasourceLimit(makeCol())).toBe(25);
    expect(
      getDatasourceLimit(makeCol({ datasourceConfig: { input_mapping: { limit: 75 } } }))
    ).toBe(75);
    expect(
      getDatasourceLimit(makeCol({ datasourceConfig: { input_mapping: { limit: { static: '50' } } } }))
    ).toBe(50);
    expect(
      getDatasourceLimit(makeCol({ datasourceConfig: { input_mapping: { title: 'CTO' } } }))
    ).toBe(LEAD_SEARCH_PAGE_SIZE);
  });

  test('getNextLeadSearchLimit increments by 25 and caps at 1000', () => {
    expect(getNextLeadSearchLimit(25, 25)).toBe(50);
    expect(getNextLeadSearchLimit(50, 50)).toBe(75);
    expect(getNextLeadSearchLimit(25, 40)).toBe(65);
    expect(getNextLeadSearchLimit(990, 990)).toBe(LEAD_SEARCH_MAX_LIMIT);
    expect(getNextLeadSearchLimit(1000, 1000)).toBe(LEAD_SEARCH_MAX_LIMIT);
  });

  test('buildLoadMoreDatasourceConfig preserves all existing search filters and config while updating limit', () => {
    const col = makeCol();
    const updated = buildLoadMoreDatasourceConfig(col, 50);
    expect(updated).toEqual({
      action_id: LEAD_SEARCH_ACTION_ID,
      input_mapping: {
        title: 'CTO, VP Engineering',
        location: 'United States',
        seniority: 'c_suite',
        limit: '50',
      },
      output_mapping: { full_name: true, email: true },
      run_settings: { auto_trigger: false, depends_on: [], run_conditions: '', trigger_columns: [] },
    });
    // Original column config is not mutated
    expect(col.datasourceConfig.input_mapping.limit).toBe('25');
  });
});
