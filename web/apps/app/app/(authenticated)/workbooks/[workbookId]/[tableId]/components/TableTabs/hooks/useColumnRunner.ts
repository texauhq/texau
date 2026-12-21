import type { TableColumn, TableRowData } from "@/services/types";
import { useConnectRichApi } from "@/components/v3/ConnectRichApiContext";
import { useBillingEnabled, useCapabilities } from "@/providers/CapabilitiesProvider";
import {
  columnAutoTriggers,
  columnsForManualRun,
  isFreeFormulaRun,
  runJobIds,
  runStartFailure,
  type RunTableResult,
} from "@/lib/runPlan";
import { isRichApiNotConnected } from "@/lib/richapi";
import { toast } from "@repo/design-system/components/ui/sonner";
import { useCallback, useMemo, useRef, useState } from "react";

type RunMode = "first-10" | "all";
export type RunColumnOptions = { onlyEmpty?: boolean };

type LowCreditsDialogInfo = {
  estimatedCost: number;
  availableCredits: number;
  rowCount: number;
  perRowEstimate: number;
};

type CreditsLike = { availableCredits?: number } | null | undefined;

type UserLike =
  | {
      id?: string | null;
    }
  | null
  | undefined;

type ActiveWorkspaceLike =
  | {
      id?: string | null;
      orgId?: string | null;
    }
  | null
  | undefined;

type RunTableFn = (tableId: string, runData: Record<string, unknown>) => Promise<RunTableResult | undefined>;

/**
 * Runs columns one after another. Stops at the first column that does not start (low-credits
 * prompt, failure), and skips columns after an auto-trigger column because that run cascades
 * into them. Returns the ids that started.
 */
export async function runColumnsInOrder(
  columns: readonly TableColumn[],
  run: (columnId: string) => Promise<boolean | void>
): Promise<string[]> {
  const started: string[] = [];
  let cascading = false;
  for (const column of columns) {
    if (cascading) continue;
    if ((await run(column.id)) === false) break;
    started.push(column.id);
    if (columnAutoTriggers(column)) cascading = true;
  }
  return started;
}

export function useColumnRunner(args: {
  tableId: string;
  apiColumns: TableColumn[];
  data: TableRowData[];
  tableRowCount?: number;
  credits: CreditsLike;
  user: UserLike;
  activeWorkspace?: ActiveWorkspaceLike;
  isAuthReady: boolean;
  runTable: RunTableFn;
  onPollTableRows?: (pollInterval: number, targetType: string, targetIds: string[], jobId?: string | string[]) => void;
  onInvalidateRunCache?: () => void;
  creditCostEstimate?: number | string;
}) {
  const {
    tableId,
    apiColumns,
    data,
    tableRowCount,
    credits,
    user,
    activeWorkspace,
    isAuthReady,
    runTable,
    onPollTableRows,
    onInvalidateRunCache,
    creditCostEstimate,
  } = args;
  const billing = useBillingEnabled();
  const { richApiRequired } = useCapabilities();
  const { openConnectRichApi } = useConnectRichApi();
  const onInvalidateRunCacheRef = useRef(onInvalidateRunCache);
  onInvalidateRunCacheRef.current = onInvalidateRunCache;
  const invalidateRunTags = useCallback(() => {
    onInvalidateRunCacheRef.current?.();
  }, []);

  const toastRichApi = useCallback(
    (error: unknown) => {
      if (!isRichApiNotConnected(error)) return false;
      const failure = runStartFailure(error, richApiRequired);
      if (failure.kind !== "richapi") {
        // TexAu Cloud uses no RichAPI key, so it says only that the run did not start.
        if (failure.kind === "other") toast.error(failure.message);
        return true;
      }
      // The backend refuses before any cell is written, so open the key dialog
      // instead of leaving a toast as the only sign the click did anything.
      toast.error(failure.message);
      openConnectRichApi();
      return true;
    },
    [openConnectRichApi, richApiRequired]
  );

  const pendingRunRef = useRef<(() => Promise<void>) | null>(null);
  const [isLowCreditsDialogOpen, setIsLowCreditsDialogOpen] = useState(false);
  const [lowCreditsDialogInfo, setLowCreditsDialogInfo] = useState<LowCreditsDialogInfo | null>(null);

  const orgId = activeWorkspace?.orgId ?? null;
  const userId = user?.id ?? null;

  const availableCredits = credits?.availableCredits ?? Number.POSITIVE_INFINITY;

  const checkCredits = useCallback((perUnit: number, available: number) => {
    if (perUnit <= 0) return true;
    if (!Number.isFinite(available)) return true;
    return available >= perUnit;
  }, []);

  const runColumn = useCallback(
    async (mode: RunMode, columnId: string, options?: RunColumnOptions): Promise<boolean> => {
      if (!isAuthReady || !tableId) return false;
      if (!orgId || !userId) return false;

      const column = apiColumns.find((col) => col.id === columnId);
      if (!column) return false;

      const columnName = column?.displayName || column?.columnName || "column";
      const wantOnlyEmpty = options?.onlyEmpty ?? true;
      const columnType = column.columnType || column.type;
      const isWaterfallParent =
        Boolean(column.waterfallGroupId ?? column.waterfallGroup?.id) && !column.parentColumnId;
      const isFreeFormula = isFreeFormulaRun(column, apiColumns);
      const isAutoTriggerWithLater =
        columnAutoTriggers(column) &&
        columnsForManualRun(
          [{ id: column.id, autoTrigger: true, columnOrder: column.columnOrder }],
          apiColumns
        ).length === 0;
      const isRunnableSingle =
        columnType === "processor" || columnType === "derived" || columnType === "out";

      try {
        // Prefer column-specific per-row credits (processor columns) over table-level estimate.
        const perRowEstimateRaw = isFreeFormula ? 0 : (column?.credits ?? creditCostEstimate ?? 0);
        const perRowEstimate = typeof perRowEstimateRaw === "string" ? Number(perRowEstimateRaw) : perRowEstimateRaw;
        const safePerRowEstimate = Number.isFinite(perRowEstimate) ? perRowEstimate : 0;

        // For full-table runs, data is paginated in UI; use metadata row count when backend targets all rows.
        const shouldSendRowIds =
          mode === "first-10" || (data.length <= 10 && (tableRowCount ?? data.length) <= data.length);
        const rowsToRunForEstimate =
          mode === "first-10"
            ? Math.min(10, data.length)
            : shouldSendRowIds
              ? data.length
              : Math.max(tableRowCount ?? 0, data.length);

        const estimatedCost = safePerRowEstimate * rowsToRunForEstimate;
        const safeAvailableCredits = Number.isFinite(availableCredits) ? availableCredits : 0;

        if (!checkCredits(safePerRowEstimate, safeAvailableCredits)) {
          toast.warning(
            `Not enough credits — 1 row costs ~${safePerRowEstimate} credits but you only have ${safeAvailableCredits}.`
          );
          return false;
        }

        // The run cannot skip filled cells for these columns, so say so before billing every row.
        if (
          wantOnlyEmpty &&
          !isFreeFormula &&
          (isWaterfallParent || isAutoTriggerWithLater) &&
          typeof window !== "undefined" &&
          !window.confirm(
            `"${columnName}" cannot run only the empty cells. This runs every row, including rows that already have a value, and uses credits for each. Continue?`
          )
        ) {
          return false;
        }

        const executeRun = async (partialRun: boolean) => {
          const runData: Record<string, unknown> = {
            organizationId: orgId,
            userId,
            targetType: "column",
            columnIds: [columnId],
            jobType: "table_execution",
            partialRun: partialRun ? true : undefined,
          };

          if (wantOnlyEmpty && isRunnableSingle && !isWaterfallParent && !isAutoTriggerWithLater && !isFreeFormula) {
            runData.onlyEmpty = true;
          } else if (!wantOnlyEmpty || isFreeFormula) {
            runData.onlyEmpty = false;
          }

          // The workflow skips formula cells whose input hash is unchanged unless recomputeFormulas
          // is set. Free formulas always set it (backend onlyEmpty would drop filled cells), and so
          // does any explicit rerun (onlyEmpty false). Manual edits are kept either way.
          if (isFreeFormula || !wantOnlyEmpty) {
            runData.recomputeFormulas = true;
          }

          if (shouldSendRowIds) {
            const rowsToRun = mode === "first-10" ? Math.min(10, data.length) : data.length;
            const rowIds = data.slice(0, rowsToRun).map((row) => row.id);
            if (rowIds.length > 0) {
              runData.rowIds = rowIds;
            }
          }

          const response = await runTable(tableId, runData);
          invalidateRunTags();
          const rowText = mode === "first-10" ? "first 10 rows" : "all rows";
          toast.success(`${wantOnlyEmpty ? "Running" : "Rerunning"} column: ${columnName} for ${rowText}...`);

          if (onPollTableRows) {
            const jobIds = runJobIds(response);
            onPollTableRows(2000, "jobColumn", [columnId], jobIds);
          }
        };

        if (billing && estimatedCost > safeAvailableCredits) {
          pendingRunRef.current = async () => {
            await executeRun(true);
          };
          setLowCreditsDialogInfo({
            estimatedCost,
            availableCredits: safeAvailableCredits,
            rowCount: rowsToRunForEstimate,
            perRowEstimate: safePerRowEstimate,
          });
          setIsLowCreditsDialogOpen(true);
          return false;
        }

        await executeRun(false);
        return true;
      } catch (error) {
        if (!toastRichApi(error)) {
          const message =
            typeof (error as { message?: unknown })?.message === "string"
              ? (error as { message: string }).message
              : "";
          if (message.toLowerCase().includes("no cells match the run filter")) {
            toast.info(`All cells in ${columnName} already have values. Use "Rerun column" to run again.`);
          } else {
            const failure = runStartFailure(error);
            if (failure.kind === "running") {
              toast.info(failure.message);
            } else {
              const fallback = "message" in failure ? failure.message : "Not enough credits.";
              toast.error(message || fallback);
            }
            console.error("Failed to run column:", error);
          }
        }
        return false;
      }
    },
    [
      apiColumns,
      availableCredits,
      checkCredits,
      creditCostEstimate,
      data,
      invalidateRunTags,
      isAuthReady,
      onPollTableRows,
      orgId,
      runTable,
      tableId,
      tableRowCount,
      toastRichApi,
      userId,
      billing,
    ]
  );

  const runRow = useCallback(
    async (rowId: string) => {
      if (!isAuthReady || !tableId) return;
      if (!orgId || !userId) return;

      const perRowEstimateRaw = creditCostEstimate ?? 0;
      const perRowEstimate = typeof perRowEstimateRaw === "string" ? Number(perRowEstimateRaw) : perRowEstimateRaw;
      const safePerRowEstimate = Number.isFinite(perRowEstimate) ? perRowEstimate : 0;

      const safeAvailableCredits = Number.isFinite(availableCredits) ? availableCredits : 0;
      if (billing && safePerRowEstimate > safeAvailableCredits) {
        toast.warning(
          `Not enough credits — this run requires ~${safePerRowEstimate} credit(s), but you only have ${safeAvailableCredits} available.`
        );
        return;
      }

      try {
        const runData = {
          organizationId: orgId,
          userId,
          targetType: "row",
          rowIds: [rowId],
          jobType: "table_execution",
        };
        const response = await runTable(tableId, runData);
        invalidateRunTags();
        toast.success("Running 1 row...");
        if (onPollTableRows) {
          onPollTableRows(2000, "row", [rowId], runJobIds(response));
        }
      } catch (error) {
        if (!toastRichApi(error)) {
          console.error("Failed to run row:", error);
        }
      }
    },
    [availableCredits, billing, creditCostEstimate, invalidateRunTags, isAuthReady, onPollTableRows, orgId, runTable, tableId, toastRichApi, userId]
  );

  const runCell = useCallback(
    async (rowId: string, columnId: string): Promise<boolean> => {
      if (!isAuthReady || !tableId) return false;
      if (!orgId || !userId) return false;

      // For a single-cell run, credits should be derived from the target column (no table-level fallback).
      const targetColumn = apiColumns.find((col) => col.id === columnId);
      const perCellEstimateRaw = targetColumn?.credits ?? 0;
      const perCellEstimate = typeof perCellEstimateRaw === "string" ? Number(perCellEstimateRaw) : perCellEstimateRaw;
      const safePerCellEstimate = Number.isFinite(perCellEstimate) ? perCellEstimate : 0;

      const safeAvailableCredits = Number.isFinite(availableCredits) ? availableCredits : 0;
      if (billing && safePerCellEstimate > safeAvailableCredits) {
        toast.warning(
          `Not enough credits — this run requires ~${safePerCellEstimate} credit(s), but you only have ${safeAvailableCredits} available.`
        );
        return false;
      }

      try {
        const runData = {
          organizationId: orgId,
          userId,
          targetType: "cell",
          rowIds: [rowId],
          columnIds: [columnId],
          jobType: "table_execution",
          recomputeFormulas: true,
        };
        const response = await runTable(tableId, runData);
        invalidateRunTags();
        toast.success("Running cell...");
        if (onPollTableRows) {
          onPollTableRows(2000, "row", [rowId], runJobIds(response));
        }
        return true;
      } catch (error) {
        if (!toastRichApi(error)) {
          console.error("Failed to run cell:", error);
        }
        return false;
      }
    },
    [apiColumns, availableCredits, billing, invalidateRunTags, isAuthReady, onPollTableRows, orgId, runTable, tableId, toastRichApi, userId]
  );

  const lowCreditsDialog = useMemo(
    () => ({
      isOpen: isLowCreditsDialogOpen,
      info: lowCreditsDialogInfo,
      onConfirm: async () => {
        try {
          await pendingRunRef.current?.();
        } finally {
          pendingRunRef.current = null;
          setLowCreditsDialogInfo(null);
          setIsLowCreditsDialogOpen(false);
        }
      },
      onOpenChange: (open: boolean) => {
        setIsLowCreditsDialogOpen(open);
        if (!open) {
          pendingRunRef.current = null;
          setLowCreditsDialogInfo(null);
        }
      },
    }),
    [isLowCreditsDialogOpen, lowCreditsDialogInfo]
  );

  return { runColumn, runRow, runCell, lowCreditsDialog };
}

