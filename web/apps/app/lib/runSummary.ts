import type { CellData, JobProgressEvent } from '@/services/types';
import type { CreditsExit } from '@/billing/creditsExit';
import { type SpendAction, spendCheck } from '@/billing/money';
import { type Pricing } from '@/lib/money';

export type RunResult = {
    column: string;
    kind: 'lookup' | 'ai' | 'verify';
    found: number;
    noMatch: number;
    failed: number;
    spent: number;
    reason: 'finished' | 'user_stopped' | 'out_of_balance' | 'interrupted';
    notRun: number;
};

export type ActiveJobsState = {
    status: 'success' | 'loading' | 'error';
    columnIds: string[];
};

function n(value: number): string {
    return value.toLocaleString('en-US');
}

function noun(value: number, one: string, many: string): string {
    return value === 1 ? one : many;
}

/** skipped: rows a dependency or run condition skipped. Shown only when above 0. */
export function runCounts(result: Pick<RunResult, 'kind' | 'found' | 'noMatch' | 'failed'> & { skipped?: number }): string {
    const verb = result.kind === 'ai' ? 'written' : result.kind === 'verify' ? 'checked' : 'found';
    const skipped = result.skipped ? `, ${n(result.skipped)} skipped` : '';
    return `${n(result.found)} ${verb}, ${n(result.noMatch)} no match, ${n(result.failed)} failed${skipped}`;
}

function finishedHead(result: RunResult): string {
    return `${result.column} finished. ${runCounts({ ...result, skipped: result.notRun })}.`;
}

function creditWord(value: number): string {
    return noun(value, 'credit', 'credits');
}

/**
 * One sentence for the end of a column run.
 * Hosted only changes the charge sentence on a finished run.
 * Runs spend credits. An interrupted run ignores hosted.
 */
export function runSummary(result: RunResult, hosted: boolean): string {
    if (result.reason === 'user_stopped') {
        const ran = result.found + result.noMatch + result.failed;
        return `Stopped ${result.column}. ${n(ran)} ${noun(ran, 'row', 'rows')} ran and keep their values. ${n(result.notRun)} ${noun(result.notRun, 'row', 'rows')} did not run and cost nothing.`;
    }

    if (result.reason === 'out_of_balance') {
        return `${result.column} stopped. Out of TexAu credits. ${n(result.notRun)} ${noun(result.notRun, 'cell', 'cells')} did not run and were not charged.`;
    }

    if (result.reason === 'interrupted') {
        return `Run interrupted. Not charged. ${n(result.notRun)} ${noun(result.notRun, 'cell', 'cells')} did not run.`;
    }

    const head = finishedHead(result);
    if (!hosted) return head;
    if (result.spent === 0) return `${head} No TexAu charge.`;
    return `${head} Spent ${n(result.spent)} ${noun(result.spent, 'credit', 'credits')}.`;
}

/**
 * A processing or queued cell is interrupted only after active jobs succeed
 * and that column is not in the list. Loading and error keep the cell's own state.
 * Queued uses the same rule as processing.
 */
export function isInterrupted(cell: CellData, jobs: ActiveJobsState): boolean {
    if (jobs.status !== 'success') return false;
    if (cell.status !== 'processing' && cell.status !== 'queued') return false;
    const columnId = (cell as CellData & { columnId?: string }).columnId;
    if (!columnId) return true;
    return !jobs.columnIds.includes(columnId);
}

/** A stuck cell keeps its own status until active jobs succeed and omit its column. */
export function cellForRun(cell: CellData, columnId: string, jobs: ActiveJobsState): CellData {
    const marked = { ...cell, columnId } as CellData;
    if (!isInterrupted(marked, jobs)) return cell;
    return { ...cell, status: 'failed', errorCode: 'interrupted' };
}

export type ActiveJobColumnProgress = {
    done: number;
    total: number;
    found?: number;
    noMatch?: number;
    failed?: number;
    notRun?: number;
};

type ActiveJobsBody = {
    jobs?: {
        jobId?: string;
        columnIds?: string[];
        total?: unknown;
        done?: unknown;
        columns?: Record<string, ActiveJobColumnProgress>;
    }[];
    columnIds?: string[];
};

/** The jobs/active body is unset. Read column ids from either place the draft allows. */
export function activeColumnIds(body: ActiveJobsBody | undefined): string[] {
    if (!body) return [];
    const ids = [
        ...(body.columnIds ?? []),
        ...(body.jobs ?? []).flatMap((job) => job.columnIds ?? []),
    ];
    return [...new Set(ids)];
}

/** The id of the active job that computes this column, if jobs/active sent one. */
export function activeJobId(body: ActiveJobsBody | undefined, columnId: string): string | undefined {
    return body?.jobs?.find((job) => job.columnIds?.includes(columnId))?.jobId;
}

export type RunFinished = RunResult & { columnId: string };

/**
 * Counts for a column restored from jobs/active. Reads per-column counts from `job.columns[columnId]`
 * when available (including multi-column runs), or falls back to single-column job totals.
 * Multi-column jobs without a `columns` breakdown return null.
 */
export function restoredProgress(
    body: ActiveJobsBody | undefined,
    columnId: string
): { done: number; total: number; found?: number; noMatch?: number; failed?: number } | null {
    const jobs = body?.jobs;
    if (!Array.isArray(jobs)) return null;

    let done = 0;
    let total = 0;
    let found = 0;
    let noMatch = 0;
    let failed = 0;
    let hasCounts = false;
    let hasBreakdown = false;

    for (const job of jobs) {
        const colProg = job.columns?.[columnId];
        if (colProg && typeof colProg.total === 'number' && typeof colProg.done === 'number' && colProg.total > 0) {
            done += colProg.done;
            total += colProg.total;
            hasCounts = true;
            if (typeof colProg.found === 'number') {
                found += colProg.found;
                hasBreakdown = true;
            }
            if (typeof colProg.noMatch === 'number') {
                noMatch += colProg.noMatch;
                hasBreakdown = true;
            }
            if (typeof colProg.failed === 'number') {
                failed += colProg.failed;
                hasBreakdown = true;
            }
            continue;
        }
        if (
            job.columnIds?.length === 1 &&
            job.columnIds[0] === columnId &&
            typeof job.total === 'number' &&
            typeof job.done === 'number' &&
            job.total > 0
        ) {
            done += job.done;
            total += job.total;
            hasCounts = true;
        }
    }

    if (!hasCounts || total <= 0) return null;
    return hasBreakdown ? { done, total, found, noMatch, failed } : { done, total };
}

export type LiveRunColumn = {
    columnId: string;
    /** The job that computes this column. Stop sends it so only this run stops. */
    jobId?: string;
    name: string;
    done: number;
    total: number;
    kind?: RunResult['kind'];
    found?: number;
    noMatch?: number;
    failed?: number;
    spent?: number;
};

/** "Email: 3 of 240", or null when the total is unknown. */
export function liveBarLine(column: LiveRunColumn): string | null {
    if (column.total <= 0) return null;
    const found = column.found === undefined ? '' : `, ${n(column.found)} found`;
    return `${column.name}: ${n(column.done)} of ${n(column.total)}${found}`;
}

/**
 * Table-wide progress. `done` on each column is already the settled rows
 * (found, no match, and failed), so those fields are not added again.
 * percent is floor(done / total * 100), 0 when total is 0, and never above 100.
 */
export function tableProgress(columns: LiveRunColumn[]): { done: number; total: number; percent: number } {
    let done = 0;
    let total = 0;
    for (const column of columns) {
        done += column.done;
        total += column.total;
    }
    if (total <= 0) return { done, total, percent: 0 };
    return { done, total, percent: Math.min(100, Math.floor((done / total) * 100)) };
}

/** The counts after the Finished or Stopped pill. */
export function finishedBarLine(result: RunFinished, hosted: boolean): string {
    const ran = result.found + result.noMatch + result.failed;
    const head = result.reason === 'finished' ? '' : `${n(ran)} of ${n(ran + result.notRun)} done, `;
    const charge = hosted ? `. ${n(result.spent)} ${creditWord(result.spent)}` : '';
    // A finished run's notRun is rows that dependencies or conditions skipped.
    const skipped = result.reason === 'finished' ? result.notRun : 0;
    return `${head}${runCounts({ ...result, skipped })}${charge}`;
}

/**
 * A lookup charges at most one credit per cell, on a match. AI and verify costs
 * are not known on the client, so their label has no amount.
 */
export function retryFailedLabel(result: RunFinished, hosted: boolean): string {
    const head = `Retry ${n(result.failed)} failed`;
    if (!hosted || result.kind !== 'lookup') return head;
    return `${head}, up to ${n(result.failed)} ${creditWord(result.failed)}`;
}

const TERMINAL_REASONS = new Set(['finished', 'user_stopped', 'out_of_balance', 'interrupted']);

function asKind(kind: string): RunResult['kind'] {
    if (kind === 'ai' || kind === 'verify') return kind;
    return 'lookup';
}

export function columnRunName(
    column: { displayName?: string; columnName?: string; name?: string } | undefined
): string {
    return column?.displayName || column?.columnName || column?.name || 'Column';
}

export function applyJobProgress(
    columns: LiveRunColumn[],
    event: JobProgressEvent,
    name: string
): { columns: LiveRunColumn[]; finished: RunFinished | null } {
    const reason = event.reason;
    const terminal =
        typeof reason === 'string' &&
        TERMINAL_REASONS.has(reason) &&
        (reason === 'finished' || reason === 'user_stopped' || reason === 'out_of_balance' || reason === 'interrupted');
    if (terminal) {
        return {
            columns: columns.filter((column) => column.columnId !== event.columnId),
            finished: {
                columnId: event.columnId,
                column: name,
                kind: asKind(event.kind),
                found: event.found,
                noMatch: event.noMatch,
                failed: event.failed,
                spent: event.spent,
                reason,
                notRun: event.notRun,
            },
        };
    }
    const next: LiveRunColumn = {
        columnId: event.columnId,
        jobId: event.jobId,
        name,
        done: event.done,
        total: event.total,
        kind: asKind(event.kind),
        found: event.found,
        noMatch: event.noMatch,
        failed: event.failed,
        spent: event.spent,
    };
    const index = columns.findIndex((column) => column.columnId === event.columnId);
    if (index === -1) return { columns: [...columns, next], finished: null };
    const previous = columns[index];
    if (previous.jobId === event.jobId && previous.done > event.done) return { columns, finished: null };
    const copy = columns.slice();
    copy[index] = next;
    return { columns: copy, finished: null };
}

export type RunEndNotice = {
    message: string;
    showFailed: boolean;
    link: SpendAction;
};

/**
 * The end toast. Show failed appears for any failed count above zero.
 * The balance link is the spendCheck action for a one-unit shortfall.
 * An open-source workspace gets no link, because spendCheck does not block there.
 */
export function runEndNotice(
    result: RunResult,
    hosted: boolean,
    pricing: Pricing,
    exit: CreditsExit | null
): RunEndNotice {
    const probe = spendCheck(1, 0, pricing, hosted, exit);
    return {
        message: runSummary(result, hosted),
        showFailed: result.failed > 0,
        link: result.reason === 'out_of_balance' && probe.ok === false ? probe.action : null,
    };
}

/** Flag-on serial header omits the local credit parenthetical. */
export function serialRunTitle(rowCount: number, totalCredits: number, v3: boolean): string {
    if (v3 || totalCredits <= 0) return `Run ${rowCount} rows`;
    return `Run ${rowCount} rows (${totalCredits} credits)`;
}
