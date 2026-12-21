'use client';

import { useRole } from '@/hooks/useRole';
import { useMoney } from '@/hooks/useMoney';
import type { CreditsExit } from '@/billing/creditsExit';
import { chargeLines, columnCreditBadge, spendCheck, spendToast } from '@/billing/money';
import { type Pricing } from '@/lib/money';
import { useBillingEnabled, useCapabilities } from '@/providers/CapabilitiesProvider';
import {
  autoCascadeDescendants,
  columnAutoTriggers,
  columnRunBody,
  columnsForManualRun,
  descendantColumns,
  ESTIMATE_RETRY,
  extractColumnDependencies,
  type ManualRunLaterColumn,
  errorStatus,
  plural,
  runJobIds,
  runLabel,
  runStartFailure,
  runTitle,
  sumEstimates,
} from '@/lib/runPlan';
import { useConnectRichApi } from '@/components/v3/ConnectRichApiContext';
import { newIdempotencyKey } from '@/lib/idempotency';
import type { RowSelection } from '@/services/types';
import type { RunEstimate } from '@/store/api/runApi';
import {
  blockOversizedSelection,
  EXCLUDED_ROW_LIMIT,
} from '../../hooks/useTableRowOperations';
import {
  useRunEstimateMutation,
  useRunTableMutation,
} from '@/store/api/runApi';
import { useUser } from '@/store/hooks/useUser';
import { useActiveWorkspace } from '@/hooks/useActiveWorkspace';
import { Button } from '@repo/design-system/components/ui/button';
import { Checkbox } from '@repo/design-system/components/ui/checkbox';
import {
  RadioGroup,
  RadioGroupItem,
} from '@repo/design-system/components/ui/radio-group';
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@repo/design-system/components/ui/popover';
import { toast } from '@repo/design-system/components/ui/sonner';
import { useRouter } from 'next/navigation';
import {
  useCallback,
  useEffect, useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
} from 'react';

export type RunColumnChoice = {
  id: string;
  name: string;
  autoTrigger?: boolean;
  columnType?: string;
  type?: string;
  parentColumnId?: string | null;
  waterfallGroupId?: string | null;
  columnOrder?: number;
  dependsOn?: string[];
};

/** The parent column of a waterfall. The backend rejects onlyEmpty for it. */
const isWaterfallParent = (column: { waterfallGroupId?: string | null; parentColumnId?: string | null }) =>
  Boolean(column.waterfallGroupId) && !column.parentColumnId;

export type RunRequest = {
  columnIds: string[];
  rowIds?: string[];
  onlyEmpty: boolean;
  statusIn?: Array<'failed'>;
  runDownstream?: boolean;
};

export type RunScope = 'empty' | 'first10' | 'all';
export type RunDraft = {
  retryFailed: boolean;
  scope: RunScope;
  runDownstream?: boolean;
};

const FIRST_ROWS = 10;

type RunPopoverViewProps = {
  columns: RunColumnChoice[];
  selectedRowIds: string[];
  /** Checked count across every page. Falls back to selectedRowIds.length. */
  selectedRowCount?: number;
  /** Select-all selection. When mode is all, the run omits rowIds. */
  selection?: RowSelection | null;
  /** Per-column estimates. Null when the estimate route is missing. */
  estimates: Record<string, RunEstimate> | null;
  failedCount?: number;
  estimateError?: string | null;
  pricing: Pricing;
  left: number | null;
  /** What the user can do when credits are short (useMoney). */
  creditsExit?: CreditsExit | null;
  hosted: boolean;
  rowCount?: number;
  estimating?: boolean;
  starting?: boolean;
  initialColumnIds?: string[];
  initialScope?: RunScope;
  waterfall?: boolean;
  /** Auto-trigger columns left out of this manual run. */
  omittedColumns?: RunColumnChoice[];
  /** Ticked columns whose cost check failed. They are left out of the run. */
  uncheckedColumnIds?: string[];
  onDraftChange?: (draft: RunDraft) => void;
  firstRowIds?: string[];
  onRetryEstimate?: () => void;
  onCancel?: () => void;
  onRun: (body: RunRequest) => void;
  allColumnsForPreview?: RunColumnChoice[];
};

function computePreviewDescendants(
  runDownstream: boolean,
  tickedColumns: RunColumnChoice[],
  transitiveDescendants: RunColumnChoice[],
  previewSource: RunColumnChoice[],
  ticked: Set<string>
): RunColumnChoice[] {
  if (runDownstream) {
    return transitiveDescendants;
  }
  if (tickedColumns.length === 1 && tickedColumns[0]?.autoTrigger) {
    return autoCascadeDescendants(
      [tickedColumns[0].id],
      previewSource
    ).filter((column) => !ticked.has(column.id));
  }
  return [];
}

export function RunPopoverView({
  columns,
  selectedRowIds,
  selectedRowCount,
  selection = null,
  estimates,
  failedCount = 0,
  estimateError = null,
  pricing,
  left,
  creditsExit = null,
  hosted,
  rowCount = 0,
  estimating = false,
  starting = false,
  initialColumnIds,
  initialScope = 'empty',
  waterfall,
  omittedColumns = [],
  uncheckedColumnIds = [],
  onDraftChange,
  firstRowIds = [],
  onRetryEstimate,
  onCancel,
  onRun,
  allColumnsForPreview,
}: RunPopoverViewProps) {
  const [ticked, setTicked] = useState<Set<string>>(() => {
    const ids = initialColumnIds ?? columns.map((column) => column.id);
    return new Set(ids);
  });
  const [retryFailed, setRetryFailed] = useState(false);
  const [scope, setScope] = useState<RunScope>(initialScope);
  const [runDownstream, setRunDownstream] = useState(false);

  useEffect(() => {
    onDraftChange?.({ retryFailed, scope, runDownstream });
  }, [onDraftChange, retryFailed, runDownstream, scope]);

  const tickedColumns = columns.filter((column) => ticked.has(column.id));
  const selectedCount = selectedRowCount ?? selectedRowIds.length;
  const selected = selectedCount > 0;
  const firstScope = !selected && scope === 'first10';
  const showFirst = !selected && ((rowCount > FIRST_ROWS && firstRowIds.length === FIRST_ROWS) || firstScope);
  const scopeRows = selected
    ? selectedCount
    : firstScope
      ? firstRowIds.length
      : rowCount;
  const total = estimates
    ? sumEstimates(
        tickedColumns.flatMap((column) => {
          const estimate = estimates[column.id];
          return estimate ? [estimate] : [];
        })
      )
    : null;
  const runnable = estimates
    ? tickedColumns.filter((column) => (estimates[column.id]?.willRun ?? 0) > 0)
    : tickedColumns;
  const previewSource = allColumnsForPreview ?? columns;
  const tickedIds = tickedColumns.map((column) => column.id);
  const transitiveDescendants = descendantColumns(tickedIds, previewSource).filter(
    (column) => !ticked.has(column.id)
  );
  const showDownstreamToggle =
    (runnable.length === 1 && transitiveDescendants.length > 0) || runDownstream;
  const previewDescendants = computePreviewDescendants(
    runDownstream,
    tickedColumns,
    transitiveDescendants,
    previewSource,
    ticked
  );
  const rows = total ? total.willRun : scopeRows;
  const label = estimating ? 'Checking the run' : runLabel(runnable, rows);
  const blocked = runnable.length === 0 || scopeRows === 0 || rows === 0 || estimateError !== null;
  const check = spendCheck(total?.credits ?? 0, left, pricing, hosted, creditsExit);
  const cost = total ? chargeLines(total, left, hosted).join(' ') : null;

  function toggle(id: string, checked: boolean) {
    setTicked((current) => {
      const next = new Set(current);
      if (checked) {
        next.add(id);
      } else {
        next.delete(id);
      }
      return next;
    });
  }

  const selectedWaterfall = tickedColumns.some(isWaterfallParent);

  function start() {
    if (estimating || blocked || !check.ok) {
      return;
    }
    const body: RunRequest = {
      columnIds: runnable.map((column) => column.id),
      onlyEmpty: runDownstream || selectedWaterfall ? false : scope !== 'all',
    };
    if (runDownstream) {
      body.runDownstream = true;
    }
    if (selected && selection?.mode !== 'all') {
      body.rowIds = selection?.mode === 'ids' ? selection.rowIds : selectedRowIds;
    } else if (firstScope) {
      body.rowIds = firstRowIds;
    }
    if (retryFailed) {
      body.statusIn = ['failed'];
    }
    onRun(body);
  }

  return (
    <div className="flex flex-col gap-3">
      <h2 className="text-sm font-semibold">{runTitle(columns)}</h2>
      <p className="text-xs text-muted-foreground">
        {scope === 'all'
          ? 'Running fills every cell of the ticked columns, including ones that already have a value.'
          : 'Running fills the empty cells of the ticked columns. Cells that already have a value are skipped' +
            (hosted ? ' and cost nothing' : '') +
            '.'}
        {hosted ? ' Check the cost below, then start.' : ' Check the numbers below, then start.'}
      </p>
      <fieldset className="flex flex-col gap-1">
        <legend className="text-xs text-muted-foreground">Columns</legend>
        {columns.map((column) => {
          const estimate = estimates?.[column.id];
          const toRun = estimate?.willRun;
          const badge = columnCreditBadge(estimate, hosted);
          return (
            <label key={column.id} className="flex items-center gap-2 text-sm">
              <Checkbox
                aria-label={column.name}
                checked={ticked.has(column.id)}
                onCheckedChange={(value) => toggle(column.id, value === true)}
              />
              <span className="grow">{column.name}</span>
              {badge ? (
                <span
                  data-testid={`run-column-credit-badge-${column.id}`}
                  className={
                    badge.kind === 'paid'
                      ? 'rounded-full bg-warning/10 px-2 py-0.5 text-xs font-medium text-warning tabular-nums'
                      : 'rounded-full bg-success/10 px-2 py-0.5 text-xs font-medium text-success tabular-nums'
                  }
                >
                  {badge.label}
                </span>
              ) : null}
              {toRun === undefined ? null : (
                <span className="text-xs text-muted-foreground tabular-nums">
                  {toRun.toLocaleString('en-US')} to run
                </span>
              )}
            </label>
          );
        })}
        {omittedColumns.map((column) => (
          <p key={column.id} className="text-xs text-muted-foreground">
            {column.name} runs by itself when its inputs change
          </p>
        ))}
        {showDownstreamToggle ? (
          <label className="flex items-center gap-2 text-sm pt-1">
            <Checkbox
              aria-label="Also run downstream columns"
              checked={runDownstream}
              onCheckedChange={(value) => setRunDownstream(value === true)}
            />
            <span>
              Also run downstream columns ({transitiveDescendants.length})
            </span>
          </label>
        ) : null}
        {previewDescendants.length > 0 ? (
          <p
            data-testid="downstream-descendants-preview"
            className="text-xs text-muted-foreground"
          >
            Includes downstream:{' '}
            {previewDescendants.map((column) => column.name).join(', ')}
          </p>
        ) : null}
        {columns
          .filter((column) => uncheckedColumnIds.includes(column.id))
          .map((column) => (
            <p
              key={`${column.id}-unchecked`}
              className="text-xs text-muted-foreground"
            >
              {column.name} could not be checked and will not run.
            </p>
          ))}
      </fieldset>
      <fieldset className="flex flex-col gap-1">
        <legend className="text-xs text-muted-foreground">What to run</legend>
          {waterfall || selectedWaterfall ? <p>Waterfalls run all rows, including filled cells.</p> : (
          <RadioGroup
            aria-label="What to run"
            value={scope}
            onValueChange={(value) => setScope(value as RunScope)}
            className="gap-1 pt-1"
          >
            <label className="flex items-center gap-2 text-sm">
              <RadioGroupItem value="empty" />
              <span>Empty cells</span>
            </label>
            {showFirst ? (
              <label className="flex items-center gap-2 text-sm">
                <RadioGroupItem value="first10" />
                <span>{firstScope && firstRowIds.length < FIRST_ROWS ? plural(firstRowIds.length, "available row") : `First ${FIRST_ROWS} rows`}</span>
              </label>
            ) : null}
            <label className="flex items-center gap-2 text-sm">
              <RadioGroupItem value="all" />
              <span>All rows, run filled cells again</span>
            </label>
            {scope === 'all' ? (
              <p className="pl-6 text-xs text-muted-foreground">
                Cells that have a value run again{hosted ? ' and are charged again' : ''}.
              </p>
            ) : null}
          </RadioGroup>
          )}
        {!waterfall && !selectedWaterfall && failedCount > 0 ? (
          <label className="flex items-center gap-2 text-sm">
            <Checkbox
              aria-label={`Also retry ${plural(failedCount, 'failed cell')}`}
              checked={retryFailed}
              onCheckedChange={(value) => setRetryFailed(value === true)}
            />
            <span>Also retry {plural(failedCount, 'failed cell')}</span>
          </label>
        ) : null}
      </fieldset>
      <dl className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1 text-sm">
        <dt className="text-muted-foreground">Rows</dt>
        <dd className="tabular-nums">
          {selected
            ? plural(selectedCount, 'selected row')
            : selection?.mode === 'all' && !firstScope
              ? plural(scopeRows, 'matching row')
              : scopeRows.toLocaleString('en-US')}
        </dd>
        {total ? (
          <>
            <dt className="text-muted-foreground">Already filled</dt>
            <dd className="tabular-nums">
              {plural(total.skipped, 'cell')} skipped{hosted ? '. Not charged.' : '.'}
            </dd>
            <dt className="text-muted-foreground">Will run</dt>
            <dd className="tabular-nums">
              {plural(total.willRun, 'cell')}
              {/* The estimate has no row count; rows equal cells for one column only. */}
              {runnable.length === 1
                ? ` in ${plural(total.willRun, 'row')}`
                : ''}
            </dd>
          </>
        ) : null}
        {cost ? (
          <>
            <dt className="text-muted-foreground">Cost</dt>
            <dd className="tabular-nums">{cost}</dd>
          </>
        ) : null}
      </dl>
      {estimateError ? (
        <p className="text-sm">
          {estimateError}{' '}
          <Button
            type="button"
            size="sm"
            variant="ghost"
            onClick={onRetryEstimate}
          >
            Try again
          </Button>
        </p>
      ) : null}
      {!estimating && !estimateError && blocked ? (
        <p className="text-sm text-muted-foreground">
          {tickedColumns.length === 0
            ? 'Select at least one column.'
            : 'No cells match this run.'}
        </p>
      ) : null}
      {!check.ok ? (
        <p className="text-sm">
          {check.message}{' '}
          {check.action ? <a href={check.action.href}>{check.action.label}</a> : null}
        </p>
      ) : null}
      <div className="flex min-w-0 justify-end gap-2">
        <Button type="button" size="sm" variant="ghost" onClick={onCancel}>
          Cancel
        </Button>
        <Button
          type="button"
          size="sm"
          className="min-w-0 max-w-full shrink overflow-hidden"
          disabled={estimating || starting || blocked}
          onClick={start}
        >
          <span className="min-w-0 truncate">{label}</span>
        </Button>
      </div>
    </div>
  );
}

type RunPopoverProps = {
  tableId: string;
  columns: RunColumnChoice[];
  /** Every table column. The later-check uses this, not only the popover list. */
  laterColumns?: readonly ManualRunLaterColumn[];
  selectedRowIds: string[];
  selectedRowCount?: number;
  selection?: RowSelection | null;
  firstRowIds?: string[];
  rowCount: number;
  initialColumnIds?: string[];
  initialScope?: RunScope;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  confirmRun?: (execute: () => void) => void;
  onRan?: (
    columnIds: string[],
    jobId: string | string[] | undefined,
    willRun: number
  ) => void;
  children: ReactNode;
};

type EstimateState = {
  estimates: Record<string, RunEstimate> | null;
  failedCount: number;
  error: string | null;
  uncheckedColumnIds: string[];
};

const NO_ESTIMATE: EstimateState = {
  estimates: null,
  failedCount: 0,
  error: null,
  uncheckedColumnIds: [],
};

export function RunPopover({
  tableId,
  columns,
  laterColumns,
  selectedRowIds,
  selectedRowCount,
  selection = null,
  firstRowIds,
  rowCount,
  initialColumnIds,
  initialScope: requestedScope,
  open,
  onOpenChange,
  confirmRun,
  onRan,
  children,
}: RunPopoverProps) {
  const { pricing, left, creditsExit } = useMoney();
  const billing = useBillingEnabled();
  const { richApiRequired } = useCapabilities();
  const router = useRouter();
  const { openConnectRichApi } = useConnectRichApi();
  const { can, deny } = useRole();
  const { user } = useUser();
  const activeWorkspace = useActiveWorkspace();
  const [estimateRun] = useRunEstimateMutation();
  const [runTable] = useRunTableMutation();
  const [state, setState] = useState<EstimateState>(NO_ESTIMATE);
  const [estimating, setEstimating] = useState(false);
  const [starting, setStarting] = useState(false);
  const [draft, setDraft] = useState<RunDraft>({ retryFailed: false, scope: 'empty', runDownstream: false });
  const requestId = useRef(0);
  // Waterfall parents reject onlyEmpty. Show the full scope before confirmation.
  const waterfall = columns.some(column => initialColumnIds?.includes(column.id) && laterColumns?.some(later => later.id === column.id && isWaterfallParent(later)));
  const initialScope = waterfall ? 'all' : requestedScope;
  const pin = `${(initialColumnIds ?? []).join(',')}|${initialScope ?? ''}`;
  const [prevSync, setPrevSync] = useState({ open: false, pin });
  if (open !== prevSync.open || (open && pin !== prevSync.pin)) {
    setPrevSync({ open, pin });
    if (open) {
      setDraft({ retryFailed: false, scope: initialScope ?? 'empty', runDownstream: false });
    }
  }
  // Only a run with a cell filter must drop auto-trigger columns that bill later columns.
  const hasCellFilter = draft.scope !== 'all' || draft.retryFailed;
  const manualColumns = hasCellFilter ? columnsForManualRun(columns, laterColumns) : columns;
  const omittedColumns = columns.filter(
    (column) => !manualColumns.some((kept) => kept.id === column.id)
  );
  const allColumnsForPreview: RunColumnChoice[] | undefined = laterColumns
    ? laterColumns.map((col) => ({
        id: col.id,
        name: col.displayName || col.columnName || col.name || col.id,
        autoTrigger: columnAutoTriggers(col),
        columnType: col.columnType || col.type,
        parentColumnId: col.parentColumnId,
        waterfallGroupId: col.waterfallGroupId,
        columnOrder: col.columnOrder,
        dependsOn: extractColumnDependencies(col),
      }))
    : undefined;
  const columnKey = manualColumns.map((column) => column.id).join('\n');
  const rowKey = selectedRowIds.join('\n');
  const firstTen = draft.scope === 'first10' && !selectedRowCount;
  const selectionKey = selection?.mode === 'all' && !firstTen ? JSON.stringify(selection) : '';
  const firstKey = firstTen ? (firstRowIds ?? []).join('\n') : '';

  const estimate = useCallback(
    ({ retryFailed, scope, runDownstream }: RunDraft) => {
      const columnIds = columnKey === '' ? [] : columnKey.split('\n');
      const selectedWaterfall = columnIds.some(id => laterColumns?.some(column => column.id === id && isWaterfallParent(column)));
      const parsedSelection: RowSelection | undefined = selectionKey
        ? (JSON.parse(selectionKey) as RowSelection)
        : undefined;
      const rowIds = parsedSelection
        ? undefined
        : rowKey !== ''
          ? rowKey.split('\n')
          : scope === 'first10' && firstKey !== ''
            ? firstKey.split('\n')
            : undefined;
      const id = ++requestId.current;
      if (
        rowCount === 0 || (firstTen && !firstKey) || columnIds.length === 0 ||
        (parsedSelection?.mode === 'all' &&
          parsedSelection.excludedRowIds.length > EXCLUDED_ROW_LIMIT)
      ) {
        setState(NO_ESTIMATE);
        setEstimating(false);
        return;
      }
      setEstimating(true);
      // One estimate per column gives the "N to run" counts; the total is their sum.
      // One column's failure must not throw away the others.
      const perColumn = Promise.allSettled(
        columnIds.map((columnId) =>
          estimateRun({
            tableId,
            columnIds: [columnId],
            rowIds,
            selection: parsedSelection,
            onlyEmpty: runDownstream || selectedWaterfall ? false : scope !== 'all',
            statusIn: retryFailed ? ['failed'] : undefined,
            runDownstream: runDownstream ? true : undefined,
          }).unwrap()
        )
      );
      // The backend takes a cell filter only on a one-column run, so count failed cells per column.
      const failed = Promise.allSettled(
        columnIds.map((columnId) =>
          estimateRun({
            tableId,
            columnIds: [columnId],
            rowIds,
            selection: parsedSelection,
            onlyEmpty: false,
            statusIn: ['failed'],
          })
            .unwrap()
            .then((result) => result.willRun)
        )
      ).then((results) =>
        results.reduce(
          (sum, r) => (r.status === 'fulfilled' ? sum + r.value : sum),
          0
        )
      );
      Promise.all([perColumn, failed])
        .then(([settled, failedCount]) => {
          if (requestId.current !== id) {
            return;
          }
          const estimates: Record<string, RunEstimate> = {};
          const uncheckedColumnIds: string[] = [];
          let sawSuccess = false;
          let sawBlockingFailure = false;
          columnIds.forEach((columnId, index) => {
            const result = settled[index];
            if (!result || result.status === 'rejected') {
              // 404 means the route is missing. Any other miss drops that column.
              if (!result || errorStatus(result.reason) !== 404) {
                sawBlockingFailure = true;
                uncheckedColumnIds.push(columnId);
              }
              return;
            }
            sawSuccess = true;
            estimates[columnId] = result.value;
          });
          if (sawSuccess) {
            setState({
              estimates,
              failedCount,
              error: null,
              uncheckedColumnIds,
            });
            return;
          }
          // A 404 means the estimate route is not deployed. The backend decides.
          setState(
            sawBlockingFailure
              ? { ...NO_ESTIMATE, error: ESTIMATE_RETRY }
              : NO_ESTIMATE
          );
        })
        .finally(() => {
          if (requestId.current === id) {
            setEstimating(false);
          }
        });
    },
    [columnKey, estimateRun, firstKey, firstTen, laterColumns, rowCount, rowKey, selectionKey, tableId]
  );

  useLayoutEffect(() => {
    if (open) {
      estimate(draft);
    } else {
      setDraft((d) =>
        !d.retryFailed && !d.runDownstream && d.scope === 'empty'
          ? d
          : { retryFailed: false, scope: 'empty', runDownstream: false }
      );
    }
  }, [draft, estimate, open]);

  function onRun(request: RunRequest) {
    if (blockOversizedSelection(selection)) {
      return;
    }
    if (!can('member')) {
      deny('member');
      return;
    }
    const orgId = activeWorkspace?.orgId;
    const userId = user?.id;
    if (!orgId || !userId) {
      toast.error('The run could not start. Reload the page and try again.');
      return;
    }
    const willRunOf = (ids: string[]) =>
      state.estimates
        ? sumEstimates(ids.flatMap((id) => state.estimates?.[id] ?? [])).willRun
        : rowCount;
    // One run for all chosen columns: the workflow runs them in table order in each row,
    // so a column reads what the columns before it wrote. It starts or fails as a whole.
    const execute = (
      columnIds: string[] = request.columnIds,
      idempotencyKey = newIdempotencyKey()
    ) => {
      setStarting(true);
      const body = columnRunBody({ ...request, columnIds }, orgId, userId);
      if (selection?.mode === 'all' && !request.rowIds) {
        body.selection = selection;
      }
      Promise.allSettled([
        runTable({ tableId, body, idempotencyKey }).unwrap(),
      ]).then((results) => {
        setStarting(false);
        const result = results[0];
        const ok = result?.status === 'fulfilled';
        const started = ok ? columnIds : [];
        const failed = ok ? [] : columnIds;
        if (ok) {
          onRan?.(started, runJobIds(result.value), willRunOf(started));
        }
        if (failed.length === 0) {
          onOpenChange(false);
          return;
        }
        const rejected = results.find((r) => r.status === 'rejected');
        const failure = runStartFailure(
          rejected?.status === 'rejected' ? rejected.reason : undefined,
          richApiRequired
        );
        if (failure.kind === 'balance') {
          const balance = spendCheck(1, 0, pricing, true, creditsExit);
          if (!balance.ok) {
            toast.error(balance.message, spendToast(balance.action, router.push));
          }
          return;
        }
        if (failure.kind === 'running') {
          // runTable invalidates the 'Run' tag on failure too, so jobs/active refetches.
          onOpenChange(false);
          toast.info(failure.message);
          return;
        }
        if (failure.kind === 'richapi') {
          if (started.length > 0) {
            onOpenChange(false);
          }
          toast.error(failure.message);
          openConnectRichApi(() => execute(failed, idempotencyKey));
          return;
        }
        if (started.length > 0) {
          onOpenChange(false);
        }
        toast.error(failure.message, {
          action: {
            label: 'Retry',
            onClick: () => execute(failed, idempotencyKey),
          },
        });
      });
    };
    if (confirmRun) {
      let confirmed = false;
      confirmRun(() => {
        if (confirmed) return;
        confirmed = true;
        execute();
      });
      return;
    }
    execute();
  }

  return (
    <Popover open={open} onOpenChange={onOpenChange}>
      <PopoverTrigger asChild>{children}</PopoverTrigger>
      <PopoverContent align="end" className="w-[min(400px,calc(100vw-24px))] max-h-[var(--radix-popover-content-available-height)] overflow-y-auto">
        {open ? (
          <RunPopoverView
            key={pin}
            columns={manualColumns}
            selectedRowIds={selectedRowIds}
            selectedRowCount={selectedRowCount}
            selection={selection}
            firstRowIds={firstRowIds}
            estimates={state.estimates}
            failedCount={state.failedCount}
            estimateError={state.error}
            pricing={pricing}
            left={left}
            creditsExit={creditsExit}
            hosted={billing}
            rowCount={rowCount}
            estimating={estimating}
            starting={starting}
            initialColumnIds={initialColumnIds}
            initialScope={initialScope}
            waterfall={waterfall}
            omittedColumns={omittedColumns}
            uncheckedColumnIds={state.uncheckedColumnIds}
            allColumnsForPreview={allColumnsForPreview}
            onDraftChange={setDraft}
            onRetryEstimate={() => estimate(draft)}
            onCancel={() => onOpenChange(false)}
            onRun={onRun}
          />
        ) : null}
      </PopoverContent>
    </Popover>
  );
}
