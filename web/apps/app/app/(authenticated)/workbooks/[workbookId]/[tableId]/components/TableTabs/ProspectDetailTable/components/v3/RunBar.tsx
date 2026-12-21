'use client';

import {
  activeColumnIds,
  activeJobId,
  columnRunName,
  finishedBarLine,
  liveBarLine,
  restoredProgress,
  retryFailedLabel,
  runCounts,
  tableProgress,
  type ActiveJobsState,
  type LiveRunColumn,
  type RunFinished,
} from '@/lib/runSummary';
import { useActiveJobsQuery } from '@/store/api/runApi';
import { Button } from '@repo/design-system/components/ui/button';
import { Progress } from '@repo/design-system/components/ui/progress';
import { RotateCcw, Square, X } from 'lucide-react';
import Link from 'next/link';
import { createContext, useContext, useEffect, useMemo } from 'react';

export type RunBarColumn = LiveRunColumn;

export type FinishedRun = {
  run: RunFinished;
  /** The way to more credits, set only when the run stopped on the balance. */
  link: { label: string; href: string } | null;
};

type RunBarActions = {
  /** With a jobId, stop only that job. Without one, stop every job on the table. */
  onStop: (jobId?: string) => void;
  hosted?: boolean;
  reconnecting?: boolean;
  tableId?: string;
  finished?: FinishedRun[];
  onRetry?: (columnId: string) => void;
  onShowFailed?: (columnId: string) => void;
  onDismiss?: () => void;
};

export type RunProgressValue = RunBarActions & {
  columns: RunBarColumn[];
  names: Record<string, string>;
  jobs: ActiveJobsState;
  /** Column ids that already finished. A stale active-jobs body must not put them back. */
  settledIds?: string[];
  /** Job ids that already finished or were stopped. A stale active-jobs body must not put them back. */
  settledJobIds?: string[];
  /** Registers restored active jobs into REST fallback polling so missed SSE events reconcile. */
  onRegisterActiveJobs?: (jobs: { jobId?: string; columnIds?: string[] }[]) => void;
};

export const RunProgressContext = createContext<RunProgressValue | null>(null);

function runningCellCount(columns: { done: number; total: number }[]): number {
  let running = 0;
  for (const column of columns) {
    if (column.total <= 0) continue;
    running += Math.max(0, column.total - column.done);
  }
  return running;
}

function units(value: number): string {
  const word = 'credit';
  return `${value.toLocaleString('en-US')} ${value === 1 ? word : `${word}s`}`;
}


const BAR =
  'flex h-9 min-h-9 flex-nowrap items-center gap-x-3 overflow-hidden border-b border-border px-3 py-1 text-sm';

function LiveBar({
  columns,
  onStop,
  hosted = false,
  reconnecting = false,
}: RunBarActions & { columns: RunBarColumn[] }) {
  const one = columns.length === 1;
  // One column with a known job stops only that run. Otherwise Stop all cancels every job on the table.
  const jobId = one ? columns[0].jobId : undefined;
  const spent = columns.reduce((sum, column) => sum + (column.spent ?? 0), 0);
  const table = tableProgress(columns);
  const knownTotal = columns.every((column) => column.total > 0);
  const phase = reconnecting ? 'Reconnecting' : knownTotal ? 'Live' : 'In progress';
  const single = one ? columns[0] : undefined;
  const singleLine = single ? liveBarLine(single) : null;
  const multiSummaryTitle = columns
    .map((column) => liveBarLine(column) ?? column.name)
    .join(' • ');

  return (
    <div role="status" aria-label="Run progress" className={BAR}>
      <span className="flex shrink-0 items-center gap-1.5 font-medium">
        <span
          aria-hidden="true"
          className="size-2 motion-safe:animate-pulse rounded-full bg-running"
        />
        {phase}
      </span>
      {single ? (
        <span className="flex min-w-0 items-center gap-2 overflow-hidden">
          <span className="flex min-w-0 items-center gap-1.5 font-medium">
            <span aria-hidden="true" className="size-1.5 shrink-0 rounded-full bg-running" />
            <span className="truncate">Running {single.name}</span>
          </span>
          {singleLine ? <span className="min-w-0 truncate tabular-nums" title={singleLine}>{singleLine}</span> : null}
          {single.kind ? (
            <span className="hidden truncate text-muted-foreground md:inline">
              {runCounts({
                kind: single.kind,
                found: single.found ?? 0,
                noMatch: single.noMatch ?? 0,
                failed: single.failed ?? 0,
              })}
            </span>
          ) : null}
        </span>
      ) : (
        <span
          className="flex min-w-0 items-center gap-2 overflow-hidden"
          title={multiSummaryTitle}
        >
          <span className="flex min-w-0 items-center gap-1.5 font-medium">
            <span aria-hidden="true" className="size-1.5 shrink-0 rounded-full bg-running" />
            <span className="truncate">
              Running {columns.length} {columns.length === 1 ? 'column' : 'columns'}
            </span>
          </span>
          {table.total > 0 ? (
            <span className="shrink-0 text-muted-foreground tabular-nums">
              {table.done.toLocaleString('en-US')} of {table.total.toLocaleString('en-US')}
            </span>
          ) : null}
        </span>
      )}
      {hosted ? <span className="hidden shrink-0 tabular-nums sm:inline">{units(spent)}</span> : null}
      <span className="ml-auto flex shrink-0 items-center gap-2">
        {knownTotal ? (
          <>
            <span className="whitespace-nowrap tabular-nums" title={`${table.percent}% of run completed`}>
              {table.percent}%<span className="sr-only lg:not-sr-only"> of run completed</span>
            </span>
            <Progress aria-hidden="true" value={table.percent} className="hidden h-1 w-24 shrink-0 lg:block" />
          </>
        ) : null}
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className="shrink-0"
          title={jobId ? undefined : 'Stops every run on this table'}
          onClick={() => onStop(jobId)}
        >
          <Square aria-hidden="true" />
          {jobId ? 'Stop' : 'Stop all'}
        </Button>
      </span>
    </div>
  );
}

function FinishedBar({
  finished,
  tableId,
  hosted = false,
  onRetry,
  onShowFailed,
  onDismiss,
}: RunBarActions & { finished: FinishedRun[] }) {
  return (
    <div role="status" aria-label="Run summary" className={`${BAR} overflow-x-auto`}>
      {finished.map(({ run, link }) => {
        const stopped = run.reason !== 'finished';
        return (
          <span
            key={run.columnId}
            className="flex min-w-0 shrink-0 items-center gap-2"
          >
            <span className="flex min-w-0 items-center gap-1.5 font-medium">
              <span
                aria-hidden="true"
                className={`size-1.5 shrink-0 rounded-full ${stopped || run.failed > 0 ? 'bg-warning' : 'bg-success'}`}
              />
              <span className="truncate">
                {run.reason === 'user_stopped' ? 'Canceled' : stopped ? 'Stopped' : run.failed > 0 ? (run.found + run.noMatch > 0 ? 'Completed with failures' : 'Failed') : 'Finished'} {run.column}
              </span>
            </span>
            <span className="whitespace-nowrap">{finishedBarLine(run, hosted)}</span>
            {link ? (
              <Button asChild variant="outline" size="sm" className="shrink-0">
                <Link href={link.href}>{link.label}</Link>
              </Button>
            ) : null}
            <Button asChild variant="ghost" size="sm" className="shrink-0">
              <Link href={tableId ? `/runs?tableId=${tableId}` : "/runs"}>View run log</Link>
            </Button>
            {run.failed > 0 && onRetry ? (
              <Button
                type="button"
                variant="outline"
                size="sm"
                className="shrink-0"
                onClick={() => onRetry(run.columnId)}
              >
                <RotateCcw aria-hidden="true" />
                {retryFailedLabel(run, hosted)}
              </Button>
            ) : null}
            {run.failed > 0 && onShowFailed ? (
              <Button
                type="button"
                variant="ghost"
                size="sm"
                className="shrink-0"
                onClick={() => onShowFailed(run.columnId)}
              >
                Show failed
              </Button>
            ) : null}
          </span>
        );
      })}
      <Button
        type="button"
        variant="ghost"
        size="icon"
        className="ml-auto size-6 shrink-0"
        aria-label="Dismiss run summary"
        onClick={onDismiss}
      >
        <X aria-hidden="true" />
      </Button>
    </div>
  );
}

export function RunBarView({
  columns,
  finished = [],
  ...actions
}: RunBarActions & { columns: RunBarColumn[] }) {
  if (columns.length > 0) return <LiveBar columns={columns} {...actions} />;
  if (finished.length === 0) return null;
  return <FinishedBar finished={finished.some(({ run, link }) => run.failed > 0 || link) ? finished.filter(({ run, link }) => run.failed > 0 || link) : finished.slice(-1)} {...actions} />;
}

/**
 * Restores running columns from jobs/active and shows live counts from the page.
 * Stop on one column sends that column's job id, so other runs keep going. If the
 * job id is unknown, the button says Stop all and cancels every job on the table.
 */
export function RunBar({ tableId }: { tableId: string }) {
  const progress = useContext(RunProgressContext);
  const query = useActiveJobsQuery(tableId, { skip: tableId === '' });
  const onRegisterActiveJobs = progress?.onRegisterActiveJobs;

  useEffect(() => {
    if (!query.isSuccess || query.isFetching || !query.data?.jobs?.length) return;
    onRegisterActiveJobs?.(query.data.jobs);
  }, [onRegisterActiveJobs, query.data, query.isFetching, query.isSuccess]);

  const activeData = useMemo(() => {
    if (!query.data) return undefined;
    const settledJobs = new Set(progress?.settledJobIds ?? []);
    if (settledJobs.size === 0 || !query.data.jobs) return query.data;
    return {
      ...query.data,
      jobs: query.data.jobs.filter((job) => !job.jobId || !settledJobs.has(job.jobId)),
    };
  }, [progress?.settledJobIds, query.data]);

  const columns = useMemo(() => {
    const live = progress?.columns ?? [];
    if (!activeData) return live;
    const seen = new Set(live.map((column) => column.columnId));
    const settled = new Set(progress?.settledIds ?? []);
    const restored = activeColumnIds(activeData)
      .filter((columnId) => !seen.has(columnId) && !settled.has(columnId))
      .map((columnId) => ({
        columnId,
        name: progress?.names[columnId] ?? columnRunName(undefined),
        jobId: activeJobId(activeData, columnId),
        ...(restoredProgress(activeData, columnId) ?? { done: 0, total: 0 }),
      }));
    return [...live, ...restored];
  }, [activeData, progress]);

  useEffect(() => {
    const many = runningCellCount(columns) > 200;
    const roots = document.querySelectorAll('.ag-texau-theme');
    for (const root of roots) root.classList.toggle('many-running', many);
    return () => {
      for (const root of roots) root.classList.remove('many-running');
    };
  }, [columns]);

  return (
    <RunBarView
      columns={columns}
      onStop={progress?.onStop ?? (() => undefined)}
      hosted={progress?.hosted}
      reconnecting={progress?.reconnecting}
      tableId={tableId}
      finished={progress?.finished}
      onRetry={progress?.onRetry}
      onShowFailed={progress?.onShowFailed}
      onDismiss={progress?.onDismiss}
    />
  );
}
