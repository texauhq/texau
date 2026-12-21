import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import type { ActiveJobs } from '@/store/api/runApi';
import {
  finishedBarLine,
  retryFailedLabel,
  runCounts,
  type RunFinished,
} from '@/lib/runSummary';
import { RunBar, RunBarView, RunProgressContext } from './RunBar';

const queryState = vi.hoisted(() => ({
  current: {
    isSuccess: true,
    isError: false,
    isLoading: false,
    data: { columnIds: ['col-phone'] } as ActiveJobs | undefined,
  },
}));

vi.mock('@/store/api/runApi', () => ({
  useActiveJobsQuery: () => queryState.current,
}));

afterEach(() => {
  cleanup();
  queryState.current = {
    isSuccess: true,
    isError: false,
    isLoading: false,
    data: { columnIds: ['col-phone'] },
  };
});

test('RunBarView shows a live run with its pill, counts, credits and Stop', () => {
  const onStop = vi.fn();
  const { rerender } = render(
    <RunBarView
      columns={[
        {
          columnId: 'col-email',
          jobId: 'job-email',
          name: 'Email',
          done: 3,
          total: 10,
          kind: 'lookup',
          found: 2,
          noMatch: 1,
          failed: 0,
          spent: 2,
        },
      ]}
      onStop={onStop}
      hosted
    />
  );
  const bar = screen.getByRole('status').textContent ?? '';
  expect(bar).toContain('Live');
  expect(bar).toContain('Running Email');
  expect(bar).toContain('Email: 3 of 10');
  expect(bar).toContain(
    runCounts({ kind: 'lookup', found: 2, noMatch: 1, failed: 0 })
  );
  expect(bar).toContain('2 credits');
  fireEvent.click(screen.getByRole('button', { name: 'Stop' }));
  expect(onStop).toHaveBeenCalledExactlyOnceWith('job-email');

  rerender(<RunBarView columns={[]} onStop={onStop} />);
  expect(screen.queryByRole('status')).toBeNull();
});

test('a live run shows floor(sum of done / sum of total) percent of run completed beside Stop', () => {
  const onStop = vi.fn();
  render(
    <RunBarView
      columns={[
        { columnId: 'a', name: 'Email', done: 10, total: 20 },
        { columnId: 'b', name: 'Phone', done: 5, total: 20 },
      ]}
      onStop={onStop}
    />
  );
  const bar = screen.getByRole('status');
  expect(bar.textContent).toContain('37% of run completed');
  const meter = [...bar.querySelectorAll('[data-slot="progress"]')].find((el) =>
    el.classList.contains('h-1')
  );
  // DS Progress paints the value on the indicator: translateX(-(100 - percent)%).
  expect(meter?.querySelector('[data-slot="progress-indicator"]')?.getAttribute('style')).toContain(
    'translateX(-63%)'
  );
  const stop = screen.getByRole('button', { name: 'Stop all' });
  expect(meter?.compareDocumentPosition(stop)).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
  fireEvent.click(stop);
  expect(onStop).toHaveBeenCalledExactlyOnceWith(undefined);
});

test('RunBarView stays compact and says Stop all for two columns while hiding unknown counts', () => {
  render(
    <RunBarView
      columns={[
        { columnId: 'a', name: 'Email', done: 0, total: 0 },
        { columnId: 'b', name: 'Phone', done: 1, total: 4 },
      ]}
      onStop={() => undefined}
    />
  );
  const statusEl = screen.getByRole('status');
  const bar = statusEl.textContent ?? '';
  expect(statusEl.className).toContain('flex-nowrap');
  expect(bar).not.toContain('0 of 0');
  expect(bar).toContain('Running 2 columns');
  expect(bar).toContain('1 of 4');
  expect(bar).not.toContain('% of run completed');
  expect(screen.getByRole('button', { name: 'Stop all' })).toBeTruthy();
});

test('finished bar offers top up, retry, show failed and dismiss', () => {
  const run: RunFinished = {
    columnId: 'col-email',
    column: 'Email',
    kind: 'lookup',
    found: 5,
    noMatch: 1,
    failed: 2,
    spent: 5,
    reason: 'out_of_balance',
    notRun: 4,
  };
  const onRetry = vi.fn();
  const onShowFailed = vi.fn();
  const onDismiss = vi.fn();
  render(
    <RunBarView
      columns={[]}
      onStop={() => undefined}
      hosted
      finished={[{ run, link: { label: 'Top up', href: '/top-up' } }]}
      onRetry={onRetry}
      onShowFailed={onShowFailed}
      onDismiss={onDismiss}
    />
  );
  const bar = screen.getByRole('status').textContent ?? '';
  expect(bar).toContain('Stopped Email');
  expect(bar).toContain(finishedBarLine(run, true));
  expect(
    screen.getByRole('link', { name: 'Top up' }).getAttribute('href')
  ).toBe('/top-up');
  fireEvent.click(
    screen.getByRole('button', { name: retryFailedLabel(run, true) })
  );
  expect(onRetry).toHaveBeenCalledWith('col-email');
  fireEvent.click(screen.getByRole('button', { name: 'Show failed' }));
  expect(onShowFailed).toHaveBeenCalledWith('col-email');
  fireEvent.click(screen.getByRole('button', { name: 'Dismiss run summary' }));
  expect(onDismiss).toHaveBeenCalledOnce();
});

test('finished bar shows only the newest run, not a pile of old ones', () => {
  const run = (columnId: string, column: string): RunFinished => ({
    columnId,
    column,
    kind: 'lookup',
    found: 1,
    noMatch: 0,
    failed: 0,
    spent: 1,
    reason: 'finished',
    notRun: 0,
  });
  const { rerender } = render(
    <RunBarView
      columns={[]}
      onStop={() => undefined}
      finished={[
        { run: run('col-a', 'Email'), link: null },
        { run: run('col-b', 'Phone'), link: null },
      ]}
    />
  );
  const bar = screen.getByRole('status').textContent ?? '';
  expect(bar).toContain('Finished Phone');
  expect(bar).not.toContain('Finished Email');
  rerender(
    <RunBarView
      columns={[{ columnId: 'col-c', name: 'Company', done: 1, total: 3 }]}
      onStop={() => undefined}
      finished={[{ run: run('col-b', 'Phone'), link: null }]}
    />
  );
  expect(screen.getAllByRole('status')).toHaveLength(1);
  expect(screen.getByRole('status').textContent).toContain('Running Company');
});

test('RunBar restores counts for a one-column job and never shows the raw id', () => {
  queryState.current = {
    ...queryState.current,
    data: {
      jobs: [{ jobId: 'j1', columnIds: ['col-phone'], total: 8, done: 2 }],
    },
  };
  render(
    <RunProgressContext.Provider
      value={{
        columns: [],
        names: { 'col-phone': 'Phone' },
        onStop: () => undefined,
        jobs: { status: 'success', columnIds: [] },
      }}
    >
      <RunBar tableId="table-1" />
    </RunProgressContext.Provider>
  );
  const bar = screen.getByRole('status').textContent ?? '';
  expect(bar).toContain('Phone: 2 of 8');
  expect(bar).toContain('25% of run completed');
  expect(bar).not.toContain('col-phone');
});

test('RunBar aggregates multi-job restore without showing raw ids', () => {
  queryState.current = {
    ...queryState.current,
    data: {
      jobs: [
        { jobId: 'j1', columnIds: ['col-phone'], total: 8, done: 2 },
        { columnIds: ['col-x'] },
      ],
    },
  };
  render(
    <RunProgressContext.Provider
      value={{
        columns: [],
        names: { 'col-phone': 'Phone' },
        onStop: () => undefined,
        jobs: { status: 'success', columnIds: [] },
      }}
    >
      <RunBar tableId="table-1" />
    </RunProgressContext.Provider>
  );
  const bar = screen.getByRole('status').textContent ?? '';
  expect(bar).toContain('Running 2 columns');
  expect(bar).toContain('2 of 8');
  expect(bar).not.toContain('col-x');
});

test('RunBar restores a column from a successful active-jobs response', () => {
  const onStop = vi.fn();
  render(
    <RunProgressContext.Provider
      value={{
        columns: [],
        names: { 'col-phone': 'Phone' },
        onStop,
        jobs: { status: 'success', columnIds: ['col-phone'] },
      }}
    >
      <RunBar tableId="table-1" />
    </RunProgressContext.Provider>
  );
  expect(screen.getByRole('status').textContent).toContain('Phone');
  // No job id in the response: Stop falls back to stopping every run on the table.
  const stop = screen.getByRole('button', { name: 'Stop all' });
  expect(stop.getAttribute('title')).toBe('Stops every run on this table');
  fireEvent.click(stop);
  expect(onStop).toHaveBeenCalledExactlyOnceWith(undefined);
});

test('Stop on a restored column sends the job id from active jobs', () => {
  queryState.current = {
    ...queryState.current,
    data: {
      jobs: [{ jobId: 'j1', columnIds: ['col-phone'], total: 8, done: 2 }],
    },
  };
  const onStop = vi.fn();
  render(
    <RunProgressContext.Provider
      value={{
        columns: [],
        names: { 'col-phone': 'Phone' },
        onStop,
        jobs: { status: 'success', columnIds: ['col-phone'] },
      }}
    >
      <RunBar tableId="table-1" />
    </RunProgressContext.Provider>
  );
  fireEvent.click(screen.getByRole('button', { name: 'Stop' }));
  expect(onStop).toHaveBeenCalledExactlyOnceWith('j1');
});

test('RunBar leaves a settled column off even when active jobs still list it', () => {
  render(
    <RunProgressContext.Provider
      value={{
        columns: [],
        names: { 'col-phone': 'Phone' },
        onStop: () => undefined,
        jobs: { status: 'success', columnIds: ['col-phone'] },
        settledIds: ['col-phone'],
      }}
    >
      <RunBar tableId="table-1" />
    </RunProgressContext.Provider>
  );
  expect(screen.queryByRole('status')).toBeNull();
});

test('RunBar stays hidden while active jobs are still loading', () => {
  queryState.current = {
    isSuccess: false,
    isError: false,
    isLoading: true,
    data: undefined,
  };
  render(<RunBar tableId="table-1" />);
  expect(screen.queryByRole('status')).toBeNull();
});

test('RunBar registers restored jobs via onRegisterActiveJobs and hides settledJobIds', () => {
  const onRegisterActiveJobs = vi.fn();
  const jobs = [
    { jobId: 'j1', columnIds: ['col-phone'], total: 8, done: 4 },
    { jobId: 'j2', columnIds: ['col-email'], total: 10, done: 5 },
  ];
  queryState.current = {
    isSuccess: true,
    isError: false,
    isLoading: false,
    data: { jobs },
  };
  render(
    <RunProgressContext.Provider
      value={{
        columns: [],
        names: { 'col-phone': 'Phone', 'col-email': 'Email' },
        onStop: () => undefined,
        jobs: { status: 'success', columnIds: ['col-phone', 'col-email'] },
        settledJobIds: ['j1'],
        onRegisterActiveJobs,
      }}
    >
      <RunBar tableId="table-1" />
    </RunProgressContext.Provider>
  );
  expect(onRegisterActiveJobs).toHaveBeenCalledWith(jobs);
  const bar = screen.getByRole('status').textContent ?? '';
  expect(bar).toContain('Running Email');
  expect(bar).not.toContain('Phone');
});

test('keeps one summary and the last confirmed count through a disconnected run', () => {
  const columns = [{ columnId: 'col-email', jobId: 'job-email', name: 'Email', done: 2, total: 4 }];
  const { rerender } = render(<RunBarView columns={columns} onStop={() => undefined} />);
  rerender(<RunBarView columns={columns} reconnecting onStop={() => undefined} />);
  expect(screen.getAllByRole('status')).toHaveLength(1);
  expect(screen.getByRole('status').textContent).toContain('Reconnecting');
  expect(screen.getByRole('status').textContent).toContain('2 of 4');
  rerender(<RunBarView columns={[]} finished={[{ link: null, run: {
    columnId: 'col-email', column: 'Email', kind: 'lookup', found: 3, noMatch: 0, failed: 1,
    spent: 0, reason: 'finished', notRun: 0,
  } }]} onStop={() => undefined} />);
  expect(screen.getAllByRole('status')).toHaveLength(1);
  expect(screen.getByRole('status').textContent).toContain('Completed with failures');
  expect(screen.queryByRole('button', { name: /stop/i })).toBeNull();
});

test('keeps actionable failures visible when another column finishes successfully', () => {
  const run: RunFinished = {
    columnId: 'email', column: 'Email', kind: 'lookup', found: 1, noMatch: 0,
    failed: 1, spent: 0, reason: 'finished', notRun: 0,
  };
  render(<RunBarView onStop={vi.fn()} onRetry={vi.fn()} columns={[]} finished={[
    { run, link: null },
    { run: { ...run, columnId: 'phone', column: 'Phone', failed: 0 }, link: null },
  ]} />);
  expect(screen.getAllByRole('status')).toHaveLength(1);
  expect(screen.getByRole('button', { name: /retry 1 failed/i })).toBeTruthy();
});
