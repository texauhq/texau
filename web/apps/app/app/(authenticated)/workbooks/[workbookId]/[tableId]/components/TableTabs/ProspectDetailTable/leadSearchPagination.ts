import { LEAD_SEARCH_ACTION_ID } from "@/constants/actions";
import type { TableColumn } from "@/services/types";

export const LEAD_SEARCH_PAGE_SIZE = 25;
export const LEAD_SEARCH_MAX_LIMIT = 1000;

/**
 * Finds the table's AI Ark / Lead Search datasource column, if any.
 * Matches only by the known action ID or actionKey/actionName (`texau-lead-search`).
 * A `limit` input is not a signal: many other actions take one, and "Load more leads"
 * would re-run such a column on every row.
 */
export function findLeadSearchDatasourceColumn(columns: TableColumn[] | undefined): TableColumn | null {
    if (!columns?.length) return null;
    for (const col of columns) {
        if (col.columnType !== "datasource" && col.type !== "datasource") continue;
        const actionId = col.actionId ?? col.datasourceConfig?.action_id;
        const actionKey = col.action?.actionKey ?? col.action?.actionName;
        if (actionId === LEAD_SEARCH_ACTION_ID || actionKey === "texau-lead-search") {
            return col;
        }
    }
    return null;
}

/**
 * Reads the current `limit` from a datasource column's `input_mapping`, falling
 * back to `LEAD_SEARCH_PAGE_SIZE` (25) when unset or non-numeric.
 */
export function getDatasourceLimit(column: TableColumn): number {
    const raw = column.datasourceConfig?.input_mapping?.limit;
    const unwrapped = raw && typeof raw === "object" && "static" in raw ? raw.static : raw;
    const parsed = Number(unwrapped);
    return Number.isFinite(parsed) && parsed > 0 ? Math.floor(parsed) : LEAD_SEARCH_PAGE_SIZE;
}

/**
 * Computes the next `limit` when the user clicks "Load more leads", stepping by
 * `LEAD_SEARCH_PAGE_SIZE` (25) above the higher of the current limit and current row count,
 * capped at `LEAD_SEARCH_MAX_LIMIT` (1000).
 */
export function getNextLeadSearchLimit(currentLimit: number, currentRowCount: number): number {
    const base = Math.max(currentLimit, currentRowCount);
    return Math.min(LEAD_SEARCH_MAX_LIMIT, base + LEAD_SEARCH_PAGE_SIZE);
}

/**
 * Clones a datasource column's config with an updated `limit` while preserving
 * every existing search filter, output mapping, and run setting.
 */
export function buildLoadMoreDatasourceConfig(column: TableColumn, nextLimit: number): Record<string, any> {
    const existing = column.datasourceConfig ?? {};
    const existingInputs = existing.input_mapping && typeof existing.input_mapping === "object"
        ? { ...existing.input_mapping }
        : {};
    const rawLimit = existingInputs.limit;
    const nextLimitValue =
        rawLimit && typeof rawLimit === "object" && "static" in rawLimit
            ? { ...rawLimit, static: String(nextLimit) }
            : String(nextLimit);

    return {
        ...existing,
        action_id: existing.action_id || column.actionId || LEAD_SEARCH_ACTION_ID,
        input_mapping: {
            ...existingInputs,
            limit: nextLimitValue,
        },
    };
}
