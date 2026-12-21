import type { RunEstimate } from '@/store/api/runApi';
import { isRichApiNotConnected, RICHAPI_MESSAGE } from './richapi';

export const SCHEDULE_RUNNING_REASON = 'Wait for the current run to finish';

export function runBlockedReason(
  hasProcessorColumns: boolean,
  hasBrokenMappings: boolean
): string | null {
  if (hasBrokenMappings) return 'Fix broken column mappings to run';
  if (!hasProcessorColumns) return 'Add an enrichment column to run';
  return null;
}

export function deleteRowsLabel(n: number): string {
  return n === 1 ? 'Delete 1 row' : `Delete ${n} rows`;
}

export function runLabel(columns: { name: string }[], rows: number): string {
  if (columns.length === 0 || rows === 0) {
    return 'Run';
  }
  return `Run ${plural(rows, 'row')}`;
}

export function errorStatus(error: unknown): number | null {
  if (typeof error === 'object' && error !== null && 'status' in error) {
    return typeof error.status === 'number' ? error.status : null;
  }
  return null;
}

export const ESTIMATE_RETRY =
  'We could not check the cost of this run. Nothing ran. Try again.';

// A 404 means the estimate route is not deployed. The backend decides the charge.
export function estimateGate(
  error: unknown
): { ok: true } | { ok: false; message: string } {
  if (errorStatus(error) === 404) {
    return { ok: true };
  }
  return { ok: false, message: ESTIMATE_RETRY };
}

export type RunStartFailure =
  | { kind: 'balance' }
  | { kind: 'running'; message: string }
  | { kind: 'richapi'; message: string }
  | { kind: 'other'; message: string };

/** richApiRequired is false on TexAu Cloud, where no run asks for a RichAPI key. */
export function runStartFailure(
  error: unknown,
  richApiRequired = true
): RunStartFailure {
  if (isRichApiNotConnected(error)) {
    return richApiRequired
      ? { kind: 'richapi', message: RICHAPI_MESSAGE }
      : { kind: 'other', message: 'The run did not start.' };
  }
  const status = errorStatus(error);
  if (status === 402) {
    return { kind: 'balance' };
  }
  if (status === 409) {
    return { kind: 'running', message: 'These cells are already running. Wait for the current run to finish.' };
  }
  return { kind: 'other', message: 'The run did not start.' };
}

/** POST /tables/:id/run answers { data: [{ jobId, rowCount }] }, one entry per job batch. */
export type RunTableResult = {
  data?: { jobId?: string; rowCount?: number }[];
};

/** Every job the run was split into. */
export function runJobIds(result: RunTableResult | undefined): string[] {
  const jobs = result?.data;
  if (!Array.isArray(jobs)) return [];
  return jobs.flatMap((job) => (job?.jobId ? [job.jobId] : []));
}

/**
 * The job to track for a column run: its only job. A run split into several batches returns
 * undefined, and the column clears on the SSE events of its jobs instead.
 */
export function runJobId(result: RunTableResult | undefined): string | undefined {
  const ids = runJobIds(result);
  return ids.length === 1 ? ids[0] : undefined;
}

export function plural(count: number, word: string): string {
  return `${count.toLocaleString('en-US')} ${count === 1 ? word : `${word}s`}`;
}

export function runTitle(columns: { name: string }[]): string {
  if (columns.length < 3) {
    return `Run ${columns.map((column) => column.name).join(' and ')}?`;
  }
  return `Run ${columns.length} columns?`;
}

export function runTooltip(columns: { name: string }[], rows: number): string {
  return `${runTitle(columns)} on ${plural(rows, 'row')}`;
}

export function sumEstimates(estimates: RunEstimate[]): RunEstimate {
  const credits = new Map<string, number>();
  const total: RunEstimate = {
    willRun: 0,
    skipped: 0,
    credits: 0,
    lookups: [],
    aiUsd: 0,
  };
  for (const estimate of estimates) {
    total.willRun += estimate.willRun;
    total.skipped += estimate.skipped;
    total.credits += estimate.credits;
    total.aiUsd += estimate.aiUsd;
    for (const lookup of estimate.lookups) {
      credits.set(
        lookup.provider,
        (credits.get(lookup.provider) ?? 0) + lookup.credits
      );
    }
  }
  total.lookups = [...credits].map(([provider, amount]) => ({
    provider,
    credits: amount,
  }));
  return total;
}

export function runningLabel(
  columns: { done: number; total: number }[]
): string {
  const known = columns.filter((column) => column.total > 0);
  if (known.length === 0) {
    return 'Running';
  }
  const left = known.reduce(
    (sum, column) => sum + Math.max(column.total - column.done, 0),
    0
  );
  return `Running, ${plural(left, 'cell')} left`;
}

/** A formula column outside a waterfall. It costs no credits, so a run can always recompute it. */
export function isPureDerivedColumn(column: {
  columnType?: string;
  type?: string;
  waterfallGroupId?: string | null;
  waterfallGroup?: { id?: string } | null;
  parentColumnId?: string | null;
}): boolean {
  const isWaterfallParent =
    Boolean(column.waterfallGroupId ?? column.waterfallGroup?.id) && !column.parentColumnId;
  return (column.columnType || column.type) === 'derived' && !isWaterfallParent;
}

/**
 * A formula run that bills nothing: a pure formula whose auto-trigger cascade (by dependency)
 * reaches only other formulas. A formula that cascades to billed columns needs the run estimate.
 */
export function isFreeFormulaRun(
  column: Parameters<typeof isPureDerivedColumn>[0] &
    Parameters<typeof columnAutoTriggers>[0] & {
      id: string;
    },
  allColumns?: readonly ManualRunLaterColumn[]
): boolean {
  if (!isPureDerivedColumn(column)) {
    return false;
  }
  if (!columnAutoTriggers(column)) {
    return true;
  }
  return autoCascadeDescendants([column.id], allColumns ?? []).every(
    isPureDerivedColumn
  );
}

type ColumnRunRequest = {
  columnIds: string[];
  rowIds?: string[];
  onlyEmpty: boolean;
  statusIn?: Array<'failed'>;
  runDownstream?: boolean;
};

/**
 * One run body per column. The backend takes onlyEmpty/statusIn only on a
 * one-column run, because it filters rows, not cells.
 */
type ManualRunColumn = {
  id: string;
  autoTrigger?: boolean;
  columnOrder?: number;
  dependsOn?: string[];
};

/** A table column the later-check can see, including ones the popover hides. */
export type ManualRunLaterColumn = {
  id: string;
  columnType?: string;
  type?: string;
  displayName?: string;
  columnName?: string;
  name?: string;
  columnOrder?: number;
  parentColumnId?: string | null;
  waterfallGroupId?: string | null;
  processorConfig?: unknown;
  derivedConfig?: unknown;
  datasourceConfig?: unknown;
  outConfig?: unknown;
  dependsOn?: string[];
};

/**
 * A column-level run executes this column. Static columns are skipped.
 * A regular child (a parent, and no waterfall group) is filled by its parent.
 * A datasource executes. A missing type counts as executing.
 */
function columnLevelRunWouldExecute(
  column: Pick<
    ManualRunLaterColumn,
    'columnType' | 'type' | 'parentColumnId' | 'waterfallGroupId'
  >
): boolean {
  const columnType = column.columnType || column.type;
  if (columnType === 'static') {
    return false;
  }
  const parent = column.parentColumnId;
  const group = column.waterfallGroupId;
  if (parent != null && parent !== '' && (group == null || group === '')) {
    return false;
  }
  return true;
}

/**
 * An equal columnOrder is later, so a tie fails closed. When either order is
 * missing, the list index decides, and a higher index is later.
 */
function orderIsLater(
  order: number | undefined,
  index: number,
  otherOrder: number | undefined,
  otherIndex: number
): boolean {
  if (order != null && otherOrder != null) {
    return otherOrder >= order;
  }
  const left = order ?? index;
  const right = otherOrder ?? otherIndex;
  return right > left || (right === left && otherIndex > index);
}

/**
 * Auto-trigger columns run later columns on their own. Leave one out of a
 * manual onlyEmpty run when a later column would execute with it. Pass the
 * full column list so a datasource counts; otherwise this list is the set.
 * A last or sole auto-trigger column stays, because nothing after it would
 * be billed.
 */
export function columnsForManualRun<T extends ManualRunColumn>(
  columns: readonly T[],
  allColumns?: readonly ManualRunLaterColumn[]
): T[] {
  const source = allColumns ?? columns;
  return columns.filter((column) => {
    if (!column.autoTrigger) {
      return true;
    }
    const selfIndex = source.findIndex((other) => other.id === column.id);
    const index = selfIndex >= 0 ? selfIndex : 0;
    return !source.some((other, otherIndex) => {
      if (otherIndex === selfIndex) {
        return false;
      }
      if (allColumns != null) {
        const laterCol = allColumns[otherIndex];
        if (laterCol && !columnLevelRunWouldExecute(laterCol)) {
          return false;
        }
      }
      return orderIsLater(
        column.columnOrder,
        index,
        other.columnOrder,
        otherIndex
      );
    });
  });
}

function configAutoTriggers(config: unknown): boolean {
  if (!config || typeof config !== 'object') {
    return false;
  }
  const settings = (config as { run_settings?: { auto_trigger?: unknown } })
    .run_settings;
  return settings?.auto_trigger === true;
}

export function columnAutoTriggers(column: {
  processorConfig?: unknown;
  derivedConfig?: unknown;
  outConfig?: unknown;
}): boolean {
  return (
    configAutoTriggers(column.processorConfig) ||
    configAutoTriggers(column.derivedConfig) ||
    configAutoTriggers(column.outConfig)
  );
}

const UUID_REF_RE = /\{\{([^{}]+)\}\}/g;
const UUID_EXACT_RE =
  /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

function extractRefsFromValue(value: unknown, out: Set<string>) {
  if (typeof value !== 'string') return;
  let matched = false;
  for (const m of value.matchAll(UUID_REF_RE)) {
    matched = true;
    const raw = (m[1] ?? '').trim().replace(/\?$/, '').trim();
    if (UUID_EXACT_RE.test(raw)) {
      out.add(raw);
    }
  }
  if (!matched && UUID_EXACT_RE.test(value.trim())) {
    out.add(value.trim());
  }
}

export function extractColumnDependencies(column: {
  id?: string;
  dependsOn?: string[];
  processorConfig?: unknown;
  derivedConfig?: unknown;
  datasourceConfig?: unknown;
  outConfig?: unknown;
}): string[] {
  const deps = new Set<string>(column.dependsOn ?? []);
  const configs = [
    column.processorConfig,
    column.derivedConfig,
    column.datasourceConfig,
    column.outConfig,
  ];
  for (const cfg of configs) {
    if (!cfg || typeof cfg !== 'object') continue;
    const obj = cfg as Record<string, unknown>;
    const rs = obj.run_settings;
    if (rs && typeof rs === 'object') {
      const dependsOn = (rs as { depends_on?: unknown }).depends_on;
      if (Array.isArray(dependsOn)) {
        for (const id of dependsOn) {
          if (typeof id === 'string' && id !== '') deps.add(id);
        }
      }
    }
    if (typeof obj.formula === 'string') {
      extractRefsFromValue(obj.formula, deps);
    }
    if (obj.input_mapping && typeof obj.input_mapping === 'object') {
      for (const val of Object.values(obj.input_mapping as Record<string, unknown>)) {
        extractRefsFromValue(val, deps);
      }
    }
  }
  if (column.id) {
    deps.delete(column.id);
  }
  return [...deps];
}

/**
 * Excludes static columns and regular output children (parentColumnId without a waterfall group),
 * matching backend columnLevelRunExecutes.
 */
function isExcludedAutoOrDownstreamColumn(column: {
  columnType?: string;
  type?: string;
  parentColumnId?: string | null;
  waterfallGroupId?: string | null;
}): boolean {
  return !columnLevelRunWouldExecute(column);
}

/**
 * Returns all transitive runnable descendant columns of `selectedIds` in `allColumns`
 * (excluding `selectedIds`, static columns, and regular output child columns), ordered by
 * `columnOrder` ascending.
 */
export function descendantColumns<
  T extends {
    id: string;
    columnType?: string;
    type?: string;
    parentColumnId?: string | null;
    waterfallGroupId?: string | null;
    columnOrder?: number;
    dependsOn?: string[];
    processorConfig?: unknown;
    derivedConfig?: unknown;
    datasourceConfig?: unknown;
    outConfig?: unknown;
  },
>(selectedIds: readonly string[], allColumns: readonly T[]): T[] {
  if (selectedIds.length === 0) return [];
  const dependents = new Map<string, string[]>();
  for (const col of allColumns) {
    for (const depId of extractColumnDependencies(col)) {
      const list = dependents.get(depId) ?? [];
      list.push(col.id);
      dependents.set(depId, list);
    }
  }
  const seed = new Set(selectedIds);
  const visited = new Set<string>(selectedIds);
  const queue = [...selectedIds];
  while (queue.length > 0) {
    const curr = queue.shift()!;
    for (const nextId of dependents.get(curr) ?? []) {
      if (!visited.has(nextId)) {
        visited.add(nextId);
        queue.push(nextId);
      }
    }
  }
  return allColumns
    .filter(
      (col) =>
        visited.has(col.id) &&
        !seed.has(col.id) &&
        !isExcludedAutoOrDownstreamColumn(col)
    )
    .slice()
    .sort((a, b) => (a.columnOrder ?? 0) - (b.columnOrder ?? 0));
}

function isPureDerivedPreviewColumn(column: {
  columnType?: string;
  type?: string;
  waterfallGroupId?: string | null;
}): boolean {
  const columnType = column.columnType || column.type;
  return (
    columnType === 'derived' &&
    (column.waterfallGroupId == null || column.waterfallGroupId === '')
  );
}

/**
 * Returns descendants fired in auto-cascade mode (single-column auto_trigger with
 * runDownstream=false): autoTrigger descendants plus pure derived columns transitively
 * feeding them, excluding static columns and regular output child columns.
 */
export function autoCascadeDescendants<
  T extends {
    id: string;
    autoTrigger?: boolean;
    columnType?: string;
    type?: string;
    parentColumnId?: string | null;
    waterfallGroupId?: string | null;
    columnOrder?: number;
    dependsOn?: string[];
    processorConfig?: unknown;
    derivedConfig?: unknown;
    datasourceConfig?: unknown;
    outConfig?: unknown;
  },
>(selectedIds: readonly string[], allColumns: readonly T[]): T[] {
  if (selectedIds.length === 0) return [];
  const byId = new Map<string, T>();
  const depsOf = new Map<string, string[]>();
  const dependents = new Map<string, string[]>();

  for (const col of allColumns) {
    byId.set(col.id, col);
    const deps = extractColumnDependencies(col);
    depsOf.set(col.id, deps);
    for (const depId of deps) {
      const list = dependents.get(depId) ?? [];
      list.push(col.id);
      dependents.set(depId, list);
    }
  }

  const seed = new Set(selectedIds);
  const forwardReach = new Set<string>();
  const visited = new Set<string>(selectedIds);
  const queue = [...selectedIds];

  while (queue.length > 0) {
    const curr = queue.shift()!;
    for (const nextId of dependents.get(curr) ?? []) {
      if (visited.has(nextId)) continue;
      const nc = byId.get(nextId);
      if (!nc || isExcludedAutoOrDownstreamColumn(nc)) continue;
      const isAuto = nc.autoTrigger ?? columnAutoTriggers(nc);
      if (!isAuto && !isPureDerivedPreviewColumn(nc)) continue;
      visited.add(nextId);
      forwardReach.add(nextId);
      queue.push(nextId);
    }
  }

  const kept = new Set<string>();
  for (const id of forwardReach) {
    const c = byId.get(id);
    if (c && (c.autoTrigger ?? columnAutoTriggers(c))) {
      kept.add(id);
    }
  }

  let changed = true;
  while (changed) {
    changed = false;
    for (const id of kept) {
      for (const depId of depsOf.get(id) ?? []) {
        if (forwardReach.has(depId) && !kept.has(depId)) {
          const dc = byId.get(depId);
          if (dc && isPureDerivedPreviewColumn(dc)) {
            kept.add(depId);
            changed = true;
          }
        }
      }
    }
  }

  return allColumns
    .filter((col) => kept.has(col.id) && !seed.has(col.id))
    .slice()
    .sort((a, b) => (a.columnOrder ?? 0) - (b.columnOrder ?? 0));
}

export function runPopoverColumns(
  columns: ReadonlyArray<{
    id: string;
    columnType?: string;
    type?: string;
    displayName?: string;
    columnName?: string;
    name?: string;
    columnOrder?: number;
    processorConfig?: unknown;
    derivedConfig?: unknown;
    datasourceConfig?: unknown;
    outConfig?: unknown;
    dependsOn?: string[];
    waterfallGroupId?: string | null;
    parentColumnId?: string | null;
  }>
): Array<{
  id: string;
  name: string;
  autoTrigger: boolean;
  columnOrder?: number;
  dependsOn?: string[];
  waterfallGroupId?: string;
  parentColumnId?: string;
}> {
  return columns
    .filter((column) => {
      const columnType = column.columnType || column.type;
      return (
        columnType === 'processor' ||
        columnType === 'derived' ||
        columnType === 'out'
      );
    })
    .map((column) => {
      const deps = extractColumnDependencies(column);
      return {
        id: column.id,
        name: column.displayName || column.columnName || column.name || '',
        autoTrigger: columnAutoTriggers(column),
        columnOrder: column.columnOrder,
        ...(deps.length > 0 ? { dependsOn: deps } : {}),
        // RunPopover needs these to spot a waterfall parent, which rejects onlyEmpty.
        ...(column.waterfallGroupId ? { waterfallGroupId: column.waterfallGroupId } : {}),
        ...(column.parentColumnId ? { parentColumnId: column.parentColumnId } : {}),
      };
    });
}

/**
 * One run for every chosen column. The workflow runs them in table order in each row,
 * so a column never starts before the columns it reads from finish in that row.
 */
export function columnRunBody(
  request: ColumnRunRequest,
  organizationId: string,
  userId: string
): Record<string, unknown> {
  const body: Record<string, unknown> = {
    organizationId,
    userId,
    targetType: 'column',
    columnIds: request.columnIds,
    jobType: 'table_execution',
    onlyEmpty: request.onlyEmpty,
  };
  // The workflow skips formula cells with unchanged input; an explicit rerun recomputes them.
  if (!request.onlyEmpty) {
    body.recomputeFormulas = true;
  }
  if (request.rowIds && request.rowIds.length > 0) {
    body.rowIds = request.rowIds;
  }
  if (request.statusIn) {
    body.statusIn = request.statusIn;
  }
  if (request.runDownstream) {
    body.runDownstream = true;
  }
  return body;
}

export type ColumnStat = { empty: number; failed: number };

/** Percentages (rounded down) of filled and failed cells; filled = rows - empty (empty includes failed); null when there is nothing to show. */
export function columnFill(
  stat: ColumnStat | undefined,
  rowCount: number
): { filled: number; failed: number } | null {
  if (!stat || rowCount <= 0) return null;
  // empty already includes failed cells (a failed cell has no value)
  const pct = (n: number) => Math.min(100, Math.max(0, Math.floor((n / rowCount) * 100)));
  return { filled: pct(rowCount - stat.empty), failed: pct(stat.failed) };
}

/** Enrichment columns and waterfall parents get a fill bar; waterfall provider children do not. */
export function showsFillBar(c: {
  processorConfig?: unknown;
  waterfallGroupId?: string | null;
  waterfallGroup?: { id?: string } | null;
  parentColumnId?: string | null;
}): boolean {
  const isChild = Boolean(c.parentColumnId && (c.waterfallGroupId ?? c.waterfallGroup?.id));
  return Boolean(c.processorConfig || c.waterfallGroupId || c.waterfallGroup) && !isChild;
}
