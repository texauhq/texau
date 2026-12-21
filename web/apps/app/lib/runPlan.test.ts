import { describe, expect, it, test } from 'vitest';
import { RICHAPI_MESSAGE } from './richapi';
import {
  autoCascadeDescendants,
  columnAutoTriggers,
  columnFill,
  showsFillBar,
  columnRunBody,
  isPureDerivedColumn,
  isFreeFormulaRun,
  columnsForManualRun,
  descendantColumns,
  ESTIMATE_RETRY,
  estimateGate,
  plural,
  deleteRowsLabel,
  runBlockedReason,
  runJobId,
  runJobIds,
  runLabel,
  runningLabel,
  runPopoverColumns,
  runStartFailure,
  runTitle,
  runTooltip,
  sumEstimates,
} from './runPlan';

test('runLabel shows the row count only', () => {
  expect(runLabel([], 0)).toBe('Run');
  expect(runLabel([{ name: 'Email' }], 0)).toBe('Run');
  expect(runLabel([{ name: 'Email' }], 207)).toBe('Run 207 rows');
  expect(runLabel([{ name: 'Email' }, { name: 'Phone' }], 1)).toBe('Run 1 row');
  expect(runLabel([{ name: 'Email' }], 12400)).toBe('Run 12,400 rows');
  expect(runTooltip([{ name: 'Email' }], 207)).toBe('Run Email? on 207 rows');
});

test('estimateGate treats only a 404 as no estimate', () => {
  expect(estimateGate({ status: 404, message: 'Not found' })).toEqual({
    ok: true,
  });
  expect(estimateGate({ status: 500, message: 'Boom' })).toEqual({
    ok: false,
    message: ESTIMATE_RETRY,
  });
  expect(estimateGate(new Error('network'))).toEqual({
    ok: false,
    message: ESTIMATE_RETRY,
  });
});

test('runStartFailure: RichAPI before plain 409', () => {
  expect(
    runStartFailure({ status: 409, code: 'RICHAPI_NOT_CONNECTED' })
  ).toEqual({ kind: 'richapi', message: RICHAPI_MESSAGE });
  expect(runStartFailure({ status: 409 })).toEqual({
    kind: 'running',
    message: 'These cells are already running. Wait for the current run to finish.',
  });
  expect(runStartFailure({ status: 402 })).toEqual({ kind: 'balance' });
});

test('runStartFailure branches on the status code', () => {
  expect(runStartFailure({ status: 402, message: 'x' })).toEqual({
    kind: 'balance',
  });
  expect(runStartFailure({ status: 409, message: 'x' })).toEqual({
    kind: 'running',
    message: 'These cells are already running. Wait for the current run to finish.',
  });
  expect(runStartFailure({ status: 500, message: 'x' })).toEqual({
    kind: 'other',
    message: 'The run did not start.',
  });
  expect(runStartFailure(undefined)).toEqual({
    kind: 'other',
    message: 'The run did not start.',
  });
});

test('plural counts with a thousands separator', () => {
  expect(plural(1, 'cell')).toBe('1 cell');
  expect(plural(1200, 'row')).toBe('1,200 rows');
});

test('runTitle names up to two columns', () => {
  expect(runTitle([{ name: 'Email' }])).toBe('Run Email?');
  expect(runTitle([{ name: 'Email' }, { name: 'Phone' }])).toBe(
    'Run Email and Phone?'
  );
  expect(runTitle([{ name: 'A' }, { name: 'B' }, { name: 'C' }])).toBe(
    'Run 3 columns?'
  );
});

test('sumEstimates adds counts and merges provider lookups', () => {
  const one = {
    willRun: 3,
    skipped: 1,
    credits: 3,
    lookups: [{ provider: 'Hunter', credits: 3 }],
    aiUsd: 0.5,
  };
  const two = {
    willRun: 2,
    skipped: 4,
    credits: 0,
    lookups: [
      { provider: 'Hunter', credits: 2 },
      { provider: 'Apollo', credits: 1 },
    ],
    aiUsd: 0,
  };
  expect(sumEstimates([one, two])).toEqual({
    willRun: 5,
    skipped: 5,
    credits: 3,
    lookups: [
      { provider: 'Hunter', credits: 5 },
      { provider: 'Apollo', credits: 1 },
    ],
    aiUsd: 0.5,
  });
  expect(sumEstimates([])).toEqual({
    willRun: 0,
    skipped: 0,
    credits: 0,
    lookups: [],
    aiUsd: 0,
  });
});

test('runningLabel counts cells left when totals are known', () => {
  expect(runningLabel([])).toBe('Running');
  expect(runningLabel([{ done: 0, total: 0 }])).toBe('Running');
  expect(
    runningLabel([
      { done: 3, total: 10 },
      { done: 0, total: 0 },
      { done: 9, total: 10 },
    ])
  ).toBe('Running, 8 cells left');
  expect(runningLabel([{ done: 9, total: 10 }])).toBe('Running, 1 cell left');
});

test('columnsForManualRun keeps a sole or last auto-trigger column', () => {
  expect(
    columnsForManualRun([
      { id: 'echo', autoTrigger: true, columnOrder: 1 },
    ]).map((column) => column.id)
  ).toEqual(['echo']);
  expect(
    columnsForManualRun([
      { id: 'echo', autoTrigger: true, columnOrder: 1 },
      { id: 'email', columnOrder: 2 },
    ]).map((column) => column.id)
  ).toEqual(['email']);
  expect(
    columnsForManualRun([
      { id: 'email', columnOrder: 1 },
      { id: 'echo', autoTrigger: true, columnOrder: 2 },
    ]).map((column) => column.id)
  ).toEqual(['email', 'echo']);
  expect(
    columnsForManualRun([
      { id: 'echo', autoTrigger: true, columnOrder: 4 },
      { id: 'email', columnOrder: 4 },
    ]).map((column) => column.id)
  ).toEqual(['email']);
});

test('columnsForManualRun treats an equal column order as later', () => {
  expect(
    columnsForManualRun([
      { id: 'email', columnOrder: 4 },
      { id: 'echo', autoTrigger: true, columnOrder: 4 },
    ]).map((column) => column.id)
  ).toEqual(['email']);
});

test('columnsForManualRun omits an auto-trigger column when a later datasource would run', () => {
  const columns = [
    {
      id: 'echo',
      columnType: 'derived',
      displayName: 'Echo',
      columnOrder: 1,
      derivedConfig: { run_settings: { auto_trigger: true } },
    },
    {
      id: 'feed',
      columnType: 'datasource',
      name: 'Feed',
      columnOrder: 2,
    },
  ];
  const shown = runPopoverColumns(columns);
  expect(shown.map((column) => column.id)).toEqual(['echo']);
  expect(
    columnsForManualRun(shown, columns).map((column) => column.id)
  ).toEqual([]);
});

test('columnsForManualRun keeps an auto-trigger column when the only later column is a regular child', () => {
  const columns = [
    {
      id: 'echo',
      columnType: 'derived',
      displayName: 'Echo',
      columnOrder: 1,
      derivedConfig: { run_settings: { auto_trigger: true } },
    },
    {
      id: 'child',
      columnType: 'processor',
      name: 'Child',
      columnOrder: 2,
      parentColumnId: 'echo',
    },
  ];
  expect(
    columnsForManualRun(runPopoverColumns(columns), columns).map(
      (column) => column.id
    )
  ).toEqual(['echo', 'child']);
});

test('columnsForManualRun omits an auto-trigger column when a later waterfall child would run', () => {
  const columns = [
    {
      id: 'echo',
      columnType: 'derived',
      displayName: 'Echo',
      columnOrder: 1,
      derivedConfig: { run_settings: { auto_trigger: true } },
    },
    {
      id: 'step',
      columnType: 'processor',
      name: 'Step',
      columnOrder: 2,
      parentColumnId: 'wf',
      waterfallGroupId: 'g1',
    },
  ];
  expect(
    columnsForManualRun(runPopoverColumns(columns), columns).map(
      (column) => column.id
    )
  ).toEqual(['step']);
});

test('runPopoverColumns flags auto-trigger on processor, derived, and out columns', () => {
  expect(
    runPopoverColumns([
      { id: 'src', columnType: 'static', name: 'Source', columnOrder: 0 },
      {
        id: 'echo',
        columnType: 'derived',
        displayName: 'Echo',
        columnOrder: 1,
        derivedConfig: { run_settings: { auto_trigger: true } },
      },
      {
        id: 'out',
        type: 'out',
        name: 'Out',
        columnOrder: 2,
        outConfig: { run_settings: { auto_trigger: true } },
      },
      {
        id: 'email',
        columnType: 'processor',
        name: 'Email',
        columnOrder: 3,
        processorConfig: { run_settings: { auto_trigger: false } },
      },
    ])
  ).toEqual([
    { id: 'echo', name: 'Echo', autoTrigger: true, columnOrder: 1 },
    { id: 'out', name: 'Out', autoTrigger: true, columnOrder: 2 },
    { id: 'email', name: 'Email', autoTrigger: false, columnOrder: 3 },
  ]);
  expect(columnAutoTriggers({})).toBe(false);
});

test('runPopoverColumns keeps waterfall fields so the popover can spot a waterfall parent', () => {
  expect(
    runPopoverColumns([
      { id: 'wf', columnType: 'derived', name: 'Email', waterfallGroupId: 'g1', parentColumnId: null },
      { id: 'p1', columnType: 'processor', name: 'Provider', waterfallGroupId: 'g1', parentColumnId: 'wf' },
    ])
  ).toEqual([
    { id: 'wf', name: 'Email', autoTrigger: false, columnOrder: undefined, waterfallGroupId: 'g1' },
    { id: 'p1', name: 'Provider', autoTrigger: false, columnOrder: undefined, waterfallGroupId: 'g1', parentColumnId: 'wf' },
  ]);
});

test('columnRunBody starts one run for every column with the filter', () => {
  expect(
    columnRunBody(
      {
        columnIds: ['a', 'b'],
        rowIds: ['r1'],
        onlyEmpty: true,
        statusIn: ['failed'],
      },
      'org',
      'user'
    )
  ).toEqual({
    organizationId: 'org',
    userId: 'user',
    targetType: 'column',
    columnIds: ['a', 'b'],
    jobType: 'table_execution',
    onlyEmpty: true,
    rowIds: ['r1'],
    statusIn: ['failed'],
  });
  expect(
    columnRunBody({ columnIds: ['a'], rowIds: [], onlyEmpty: false }, 'o', 'u')
  ).not.toHaveProperty('rowIds');
});

test('runBlockedReason explains a disabled Run', () => {
  expect(runBlockedReason(true, false)).toBeNull();
  expect(runBlockedReason(false, false)).toBe('Add an enrichment column to run');
  expect(runBlockedReason(true, true)).toBe('Fix broken column mappings to run');
});

test('deleteRowsLabel pluralises', () => {
  expect(deleteRowsLabel(1)).toBe('Delete 1 row');
  expect(deleteRowsLabel(3)).toBe('Delete 3 rows');
});

describe('runJobId', () => {
  it('reads the job of a single-batch run from the backend shape', () => {
    expect(runJobId({ data: [{ jobId: 'j1', rowCount: 3 }] })).toBe('j1');
  });
  it('tracks no single job when the run was split into batches', () => {
    expect(runJobId({ data: [{ jobId: 'j1' }, { jobId: 'j2' }] })).toBeUndefined();
  });
  it('handles a missing body', () => {
    expect(runJobId(undefined)).toBeUndefined();
    expect(runJobIds(undefined)).toEqual([]);
  });
  it('lists every batch of a split run', () => {
    expect(runJobIds({ data: [{ jobId: 'j1' }, { jobId: 'j2' }] })).toEqual(['j1', 'j2']);
  });
});

describe('columnFill', () => {
  it('turns empty and failed counts into rounded-down percentages', () => {
    expect(columnFill({ empty: 20, failed: 5 }, 100)).toEqual({ filled: 80, failed: 5 });
    expect(columnFill({ empty: 100, failed: 100 }, 100)).toEqual({ filled: 0, failed: 100 });
  });
  it('returns null without stats or rows', () => {
    expect(columnFill({ empty: 0, failed: 0 }, 0)).toBeNull();
    expect(columnFill(undefined, 100)).toBeNull();
  });
});

describe('showsFillBar', () => {
  it('shows on enrichment and waterfall parent columns', () => {
    expect(showsFillBar({ processorConfig: {} })).toBe(true);
    expect(showsFillBar({ waterfallGroupId: 'g1' })).toBe(true);
    expect(showsFillBar({})).toBe(false);
  });
  it('hides on waterfall provider child columns', () => {
    expect(showsFillBar({ processorConfig: {}, parentColumnId: 'p', waterfallGroupId: 'g1' })).toBe(false);
    expect(showsFillBar({ parentColumnId: 'p', waterfallGroup: { id: 'g1' } })).toBe(false);
  });
});

describe('descendantColumns and autoCascadeDescendants', () => {
  it('excludes static columns and regular output child columns from descendantColumns', () => {
    const cols = [
      { id: 'src', columnType: 'processor', columnOrder: 1 },
      { id: 'stat', columnType: 'static', columnOrder: 2, dependsOn: ['src'] },
      {
        id: 'child',
        columnType: 'processor',
        columnOrder: 3,
        parentColumnId: 'src',
        waterfallGroupId: null,
        dependsOn: ['src'],
      },
      {
        id: 'prov',
        columnType: 'processor',
        columnOrder: 4,
        parentColumnId: 'wf',
        waterfallGroupId: 'g1',
        dependsOn: ['src'],
      },
      { id: 'down', columnType: 'processor', columnOrder: 5, dependsOn: ['src'] },
    ];
    expect(descendantColumns(['src'], cols).map((c) => c.id)).toEqual(['prov', 'down']);
  });

  it('autoCascadeDescendants includes autoTrigger descendants and pure derived feeding them', () => {
    const cols = [
      { id: 'a', columnType: 'processor', autoTrigger: true, columnOrder: 1 },
      { id: 'dPure', columnType: 'derived', autoTrigger: false, columnOrder: 2, dependsOn: ['a'] },
      { id: 'bAuto', columnType: 'processor', autoTrigger: true, columnOrder: 3, dependsOn: ['dPure'] },
      { id: 'dDead', columnType: 'derived', autoTrigger: false, columnOrder: 4, dependsOn: ['a'] },
      { id: 'cOff', columnType: 'processor', autoTrigger: false, columnOrder: 5, dependsOn: ['dDead'] },
      { id: 'stat', columnType: 'static', autoTrigger: true, columnOrder: 6, dependsOn: ['a'] },
    ];
    expect(autoCascadeDescendants(['a'], cols).map((c) => c.id)).toEqual(['dPure', 'bAuto']);
  });
});

test('columnRunBody forces the rerun when onlyEmpty is false', () => {
  const body = (onlyEmpty: boolean) => columnRunBody({ columnIds: ['a'], onlyEmpty }, 'o', 'u');
  expect(body(false).recomputeFormulas).toBe(true);
  expect(body(false).forceRerun).toBeUndefined();
  expect(body(true)).not.toHaveProperty('recomputeFormulas');
});

test('isPureDerivedColumn is true only for derived columns outside a waterfall', () => {
  expect(isPureDerivedColumn({ columnType: 'derived' })).toBe(true);
  expect(isPureDerivedColumn({ type: 'derived' })).toBe(true);
  expect(isPureDerivedColumn({ columnType: 'derived', waterfallGroupId: 'g' })).toBe(false);
  expect(isPureDerivedColumn({ columnType: 'derived', waterfallGroupId: 'g', parentColumnId: 'p' })).toBe(true);
  expect(isPureDerivedColumn({ columnType: 'processor' })).toBe(false);
});

describe('isFreeFormulaRun', () => {
  const autoCfg = { run_settings: { auto_trigger: true } };
  it('is true for a plain formula', () => {
    expect(isFreeFormulaRun({ id: 'f', columnType: 'derived' })).toBe(true);
  });
  it('is false for a waterfall parent', () => {
    expect(
      isFreeFormulaRun({ id: 'w', columnType: 'derived', waterfallGroupId: 'g' })
    ).toBe(false);
  });
  it('is false for an auto-trigger formula with a later column', () => {
    const f = { id: 'f', columnType: 'derived', columnOrder: 1, derivedConfig: autoCfg };
    const later = { id: 'p', columnType: 'processor', columnOrder: 2, autoTrigger: true, dependsOn: ['f'] };
    expect(isFreeFormulaRun(f, [f, later])).toBe(false);
  });
  it('is false when a paid dependent sits at a lower columnOrder', () => {
    const f = { id: 'f', columnType: 'derived', columnOrder: 5, derivedConfig: autoCfg };
    const paid = { id: 'p', columnType: 'processor', columnOrder: 1, autoTrigger: true, dependsOn: ['f'] };
    expect(isFreeFormulaRun(f, [paid, f])).toBe(false);
  });
  it('is true for an auto-trigger formula followed by an unrelated paid column', () => {
    const f = { id: 'f', columnType: 'derived', columnOrder: 1, derivedConfig: autoCfg };
    const paid = { id: 'p', columnType: 'processor', columnOrder: 2, autoTrigger: true };
    expect(isFreeFormulaRun(f, [f, paid])).toBe(true);
  });
  it('is true when the only descendant is another pure formula', () => {
    const f = { id: 'f', columnType: 'derived', columnOrder: 1, derivedConfig: autoCfg };
    const g = { id: 'g', columnType: 'derived', columnOrder: 2, autoTrigger: true, dependsOn: ['f'] };
    expect(isFreeFormulaRun(f, [f, g])).toBe(true);
  });
  it('is true for an auto-trigger formula with nothing after it', () => {
    const f = { id: 'f', columnType: 'derived', columnOrder: 2, derivedConfig: autoCfg };
    const earlier = { id: 'p', columnType: 'processor', columnOrder: 1 };
    expect(isFreeFormulaRun(f, [earlier, f])).toBe(true);
  });
});

test('runStartFailure on hosted never asks for a RichAPI key', () => {
  expect(
    runStartFailure({ status: 409, code: 'RICHAPI_NOT_CONNECTED' }, false)
  ).toEqual({ kind: 'other', message: 'The run did not start.' });
});
