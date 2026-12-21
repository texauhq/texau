import { hasHostedSource } from '@/lib/buildOutput';
import { expect, test } from 'vitest';
import { TOP_UP_HREF } from '@/billing/money';
import { LEGACY_PRICING, type Pricing } from '@/lib/money';
import type { CellData, JobProgressEvent } from '@/services/types';
import {
  activeColumnIds,
  applyJobProgress,
  finishedBarLine,
  liveBarLine,
  restoredProgress,
  retryFailedLabel,
  runCounts,
  cellForRun,
  columnRunName,
  isInterrupted,
  runEndNotice,
  runSummary,
  serialRunTitle,
  tableProgress,
  type RunFinished,
} from './runSummary';

const V3_PRICING: Pricing = {
  model: 'v3',
  plan: 'free',
  limits: { workbooks: 3, rowsPerWorkbook: 1000, actionsPerMonth: 1000, columns: 100 },
  carryOverDays: 30,
};

test('runSummary names the outcome and the charge', () => {
  const r = {
    column: 'Email',
    kind: 'lookup',
    found: 180,
    noMatch: 25,
    failed: 2,
    spent: 180,
    reason: 'finished',
    notRun: 0,
  } as const;

  expect(runSummary(r, true)).toBe(
    'Email finished. 180 found, 25 no match, 2 failed. Spent 180 credits.'
  );
  expect(runSummary(r, false)).toBe(
    'Email finished. 180 found, 25 no match, 2 failed.'
  );
  expect(runSummary({ ...r, kind: 'ai' }, false)).toBe(
    'Email finished. 180 written, 25 no match, 2 failed.'
  );
  expect(runSummary({ ...r, kind: 'verify' }, false)).toBe(
    'Email finished. 180 checked, 25 no match, 2 failed.'
  );
  expect(runSummary({ ...r, spent: 1 }, true)).toMatch(/Spent 1 credit\.$/);
  expect(runSummary({ ...r, reason: 'user_stopped', notRun: 40 }, true)).toBe(
    'Stopped Email. 207 rows ran and keep their values. 40 rows did not run and cost nothing.'
  );
  expect(runSummary({ ...r, reason: 'out_of_balance', notRun: 40 }, true)).toBe(
    'Email stopped. Out of TexAu credits. 40 cells did not run and were not charged.'
  );
  expect(runSummary({ ...r, reason: 'interrupted', notRun: 40 }, true)).toBe(
    'Run interrupted. Not charged. 40 cells did not run.'
  );
  expect(runSummary({ ...r, reason: 'interrupted', notRun: 1 }, true)).toBe(
    'Run interrupted. Not charged. 1 cell did not run.'
  );
  expect(runSummary({ ...r, spent: 0 }, true)).toBe(
    'Email finished. 180 found, 25 no match, 2 failed. No TexAu charge.'
  );
});

test('isInterrupted only after a successful active-jobs response', () => {
  const c = {
    status: 'processing',
    columnId: 'col1',
    value: null,
    userErrorMessage: null,
    validationError: null,
    waterfallSuccessfulProviderId: null,
  } as CellData;

  expect(isInterrupted(c, { status: 'success', columnIds: [] })).toBe(true);
  expect(isInterrupted(c, { status: 'success', columnIds: ['col1'] })).toBe(false);
  expect(isInterrupted(c, { status: 'loading', columnIds: [] })).toBe(false);
  expect(isInterrupted(c, { status: 'error', columnIds: [] })).toBe(false);
  expect(isInterrupted({ ...c, status: 'completed' }, { status: 'success', columnIds: [] })).toBe(
    false
  );
  expect(isInterrupted({ ...c, status: 'queued' }, { status: 'success', columnIds: [] })).toBe(true);
});

test('cellForRun marks a stuck cell interrupted only after active jobs succeed', () => {
  const cell = {
    value: null,
    status: 'processing',
    userErrorMessage: null,
    validationError: null,
    waterfallSuccessfulProviderId: null,
  } as CellData;

  const stuck = cellForRun(cell, 'col1', { status: 'success', columnIds: [] });
  expect(stuck.status).toBe('failed');
  expect(stuck.errorCode).toBe('interrupted');
  expect(cellForRun(cell, 'col1', { status: 'success', columnIds: ['col1'] })).toBe(cell);
  expect(cellForRun(cell, 'col1', { status: 'loading', columnIds: [] })).toBe(cell);
  expect(cellForRun({ ...cell, status: 'queued' }, 'col1', { status: 'error', columnIds: [] }).status).toBe(
    'queued'
  );
});

test('activeColumnIds reads both shapes of the unset jobs body', () => {
  expect(activeColumnIds(undefined)).toEqual([]);
  expect(activeColumnIds({ columnIds: ['a'] })).toEqual(['a']);
  expect(activeColumnIds({ jobs: [{ columnIds: ['b', 'a'] }] })).toEqual(['b', 'a']);
  expect(activeColumnIds({ columnIds: ['a'], jobs: [{ columnIds: ['a', 'c'] }] })).toEqual(['a', 'c']);
});

test.runIf(hasHostedSource)('runEndNotice adds Show failed and the balance link', () => {
  const finished = {
    column: 'Email',
    kind: 'lookup' as const,
    found: 1,
    noMatch: 0,
    failed: 2,
    spent: 1,
    reason: 'finished' as const,
    notRun: 0,
  };
  const done = runEndNotice(finished, true, LEGACY_PRICING, 'buy_credits');
  expect(done.showFailed).toBe(true);
  expect(done.link).toBeNull();
  expect(done.message).toContain('Spent 1 credit.');

  const empty = runEndNotice(
    { ...finished, failed: 0, reason: 'out_of_balance', notRun: 4 },
    true,
    LEGACY_PRICING,
    'buy_credits'
  );
  expect(empty.showFailed).toBe(false);
  expect(empty.link).toEqual({ label: 'Buy credits', href: TOP_UP_HREF });

  const v3 = runEndNotice(
    { ...finished, failed: 0, reason: 'out_of_balance', notRun: 4 },
    true,
    V3_PRICING,
    'buy_credits'
  );
  expect(v3.link).toEqual({ label: 'Buy credits', href: TOP_UP_HREF });

  const open = runEndNotice(
    { ...finished, failed: 0, reason: 'out_of_balance', notRun: 4 },
    false,
    LEGACY_PRICING,
    'buy_credits'
  );
  expect(open.link).toBeNull();

  const admin = runEndNotice(
    { ...finished, failed: 0, reason: 'out_of_balance', notRun: 4 },
    true,
    LEGACY_PRICING,
    'ask_owner'
  );
  expect(admin.link).toBeNull();
});

test('applyJobProgress stores a live count and drops a finished column', () => {
  const event: JobProgressEvent = {
    jobId: 'job-1',
    columnId: 'col-email',
    kind: 'lookup',
    total: 10,
    done: 3,
    found: 3,
    noMatch: 0,
    failed: 0,
    notRun: 7,
    spent: 0,
  };
  const live = applyJobProgress([], event, 'Email');
  expect(live.finished).toBeNull();
  expect(live.columns).toEqual([
    { columnId: 'col-email', jobId: 'job-1', name: 'Email', done: 3, total: 10, kind: 'lookup', found: 3, noMatch: 0, failed: 0, spent: 0 },
  ]);

  const oddReason: { reason: string } = { reason: 'later' };
  const oddEvent = { ...event, ...oddReason } as unknown as JobProgressEvent;
  const odd = applyJobProgress(live.columns, oddEvent, 'Email');
  expect(odd.finished).toBeNull();
  expect(odd.columns).toEqual(live.columns);

  const done = applyJobProgress(
    live.columns,
    { ...event, done: 10, found: 8, failed: 1, notRun: 0, reason: 'finished' },
    'Email'
  );
  expect(done.columns).toEqual([]);
  expect(done.finished).toMatchObject({ columnId: 'col-email', column: 'Email', reason: 'finished', found: 8 });
});

test('columnRunName prefers the display name', () => {
  expect(columnRunName({ displayName: 'Work email', columnName: 'email', name: 'email' })).toBe('Work email');
  expect(columnRunName(undefined)).toBe('Column');
});

test('serialRunTitle drops the credit count on the design flag', () => {
  expect(serialRunTitle(3, 12, false)).toBe('Run 3 rows (12 credits)');
  expect(serialRunTitle(3, 12, true)).toBe('Run 3 rows');
  expect(serialRunTitle(3, 0, false)).toBe('Run 3 rows');
});

test('runCounts uses the verb for the column kind', () => {
  expect(runCounts({ kind: 'lookup', found: 1200, noMatch: 3, failed: 1 })).toBe('1,200 found, 3 no match, 1 failed');
  expect(runCounts({ kind: 'ai', found: 2, noMatch: 0, failed: 0 })).toBe('2 written, 0 no match, 0 failed');
  expect(runCounts({ kind: 'lookup', found: 1, noMatch: 0, failed: 0, skipped: 4 })).toBe('1 found, 0 no match, 0 failed, 4 skipped');
});

test('tableProgress is floor(sum of done / sum of total * 100), 0 when total is 0, capped at 100, and counts each settled row once', () => {
  // 10 + 5 settled rows over 20 + 20. floor(15 / 40 * 100) = 37.
  // found, no match, and failed are the same settled rows already in done.
  expect(
    tableProgress([
      { columnId: 'a', name: 'Email', done: 10, total: 20, found: 8, noMatch: 1, failed: 1 },
      { columnId: 'b', name: 'Phone', done: 5, total: 20, found: 5, noMatch: 0, failed: 0 },
    ])
  ).toEqual({ done: 15, total: 40, percent: 37 });

  expect(tableProgress([{ columnId: 'a', name: 'Email', done: 0, total: 0 }])).toEqual({
    done: 0,
    total: 0,
    percent: 0,
  });
  expect(tableProgress([])).toEqual({ done: 0, total: 0, percent: 0 });

  expect(tableProgress([{ columnId: 'a', name: 'Email', done: 30, total: 20 }])).toEqual({
    done: 30,
    total: 20,
    percent: 100,
  });
});

test('liveBarLine hides counts when the total is unknown', () => {
  expect(liveBarLine({ columnId: 'c', name: 'Email', done: 3, total: 240 })).toBe('Email: 3 of 240');
  expect(liveBarLine({ columnId: 'c', name: 'Email', done: 0, total: 0 })).toBeNull();
});

const finishedRun: RunFinished = {
  columnId: 'col-email',
  column: 'Email',
  kind: 'lookup',
  found: 8,
  noMatch: 1,
  failed: 2,
  spent: 8,
  reason: 'finished',
  notRun: 0,
};

test('finishedBarLine adds done counts for a stopped run and the charge when hosted', () => {
  expect(finishedBarLine(finishedRun, false)).toBe('8 found, 1 no match, 2 failed');
  expect(finishedBarLine(finishedRun, true)).toBe('8 found, 1 no match, 2 failed. 8 credits');
  expect(finishedBarLine({ ...finishedRun, notRun: 3 }, false)).toBe('8 found, 1 no match, 2 failed, 3 skipped');
  expect(finishedBarLine({ ...finishedRun, reason: 'user_stopped', notRun: 9, spent: 1 }, true)).toBe(
    '11 of 20 done, 8 found, 1 no match, 2 failed. 1 credit'
  );
});

test('retryFailedLabel shows the most it can cost only for hosted lookups', () => {
  expect(retryFailedLabel(finishedRun, true)).toBe('Retry 2 failed, up to 2 credits');
  expect(retryFailedLabel(finishedRun, false)).toBe('Retry 2 failed');
  expect(retryFailedLabel({ ...finishedRun, kind: 'ai' }, true)).toBe('Retry 2 failed');
});

test('restoredProgress reads counts only from a one-column job', () => {
  const body = {
    jobs: [
      { jobId: 'j1', columnIds: ['col-email'], total: 240, done: 12 },
      { jobId: 'j2', columnIds: ['col-a', 'col-b'], total: 10, done: 1 },
      { jobId: 'j3', columnIds: ['col-c'] },
    ],
  };
  expect(restoredProgress(body, 'col-email')).toEqual({ done: 12, total: 240 });
  expect(restoredProgress(body, 'col-a')).toBeNull();
  expect(restoredProgress(body, 'col-c')).toBeNull();
  expect(restoredProgress(undefined, 'col-c')).toBeNull();
});

test('liveBarLine appends found when known', () => {
  expect(liveBarLine({ columnId: 'c', name: 'Email', done: 3, total: 240, found: 2 })).toBe('Email: 3 of 240, 2 found');
});

test('restoredProgress reads per-column counts from multi-column ActiveJob and computes non-zero percent', () => {
  const body = {
    jobs: [
      {
        jobId: 'j1',
        columnIds: ['col-email', 'col-phone'],
        done: 9,
        total: 20,
        columns: {
          'col-email': { done: 6, total: 10, found: 5, noMatch: 1, failed: 0, notRun: 0 },
          'col-phone': { done: 3, total: 10, found: 2, noMatch: 0, failed: 1, notRun: 0 },
        },
      },
    ],
  };

  const emailProgress = restoredProgress(body, 'col-email');
  const phoneProgress = restoredProgress(body, 'col-phone');
  expect(emailProgress).toMatchObject({ done: 6, total: 10, found: 5, noMatch: 1, failed: 0 });
  expect(phoneProgress).toMatchObject({ done: 3, total: 10, found: 2, noMatch: 0, failed: 1 });

  const overall = tableProgress([
    { columnId: 'col-email', name: 'Email', ...(emailProgress ?? { done: 0, total: 0 }) },
    { columnId: 'col-phone', name: 'Phone', ...(phoneProgress ?? { done: 0, total: 0 }) },
  ]);
  expect(overall).toEqual({ done: 9, total: 20, percent: 45 });
  expect(overall.percent).toBeGreaterThan(0);
});
