/**
 * useAgColumnDefs Hook
 *
 * Generates AG Grid column definitions from table columns.
 *
 * Features:
 * - Dynamic column generation based on API column data
 * - Waterfall group column grouping
 * - Custom header and cell renderers
 * - Editable cells for static columns
 */

import { suppressGutterKey } from "../gridKeyAction";
// TODO(refactor): SelectionState is a generic table-selection type but lives in the
// ProspectDetailTable feature module.  Move it to TableTabs/types/selection.ts and
// update AGSerialColumn + agColumnsWithModal imports to eliminate cross-feature coupling.
import type { SelectionState } from "@/app/(authenticated)/workbooks/[workbookId]/[tableId]/components/TableTabs/ProspectDetailTable/hooks/useTableRowOperations";
import { providerLabels, texauService, type TexauService } from "@/lib/cells";
import type { TableColumn, TableRowData } from "@/services/types";
import { FieldTypeDropdown } from "@repo/design-system/components/ui/DataTable";
import type { ColDef, ColGroupDef, ICellRendererParams, IHeaderParams, SuppressMouseEventHandlingParams } from "ag-grid-community";
import { ArrowUpLeft, Link2, Plus, Waypoints } from "lucide-react";
import { columnLinks } from "./columnLinks";
import { type RefObject, useCallback, useMemo, useRef } from "react";
import { isEmailType } from "@/lib/cells";
import { AGCellRenderer, createValueGetter, createValueSetter } from "../AGCellRenderer";
import { parseGridNumber } from "../gridNumber";
import { AGColumnHeader } from "../components/AGColumnHeader";
import { AGGroupHeader } from "../components/AGGroupHeader";
import {
  RowNumberHeader,
  RowNumberCell,
  RowSelectHeader,
  RowSelectCell,
  RowActionsHeader,
  RowActionsCell,
  type SerialHeaderLive,
} from "../components/AGSerialColumn";
import { addColumnTypes, fieldTypes } from "../constants";
import { useBillingSubscription } from "@/store/hooks/useBilling";
import { useBillingEnabled, useCapabilities } from "@/providers/CapabilitiesProvider";
import { useV3 } from "@/providers/V3Provider";

// ---------------------------------------------------------------------------
// Module-level constants — allocated once, never re-created on renders
// ---------------------------------------------------------------------------

const WATERFALL_BUTTON_VALUE = "enrichWithWaterfall";
const TRACE_IN_WORKFLOW = "traceInWorkflow";
const traceInWorkflow = {
  value: TRACE_IN_WORKFLOW,
  modalType: TRACE_IN_WORKFLOW,
  label: "Trace in workflow",
  icon: Waypoints,
};

/** Map lookup for any fieldType by value */
const FIELD_TYPE_BY_VALUE = new Map(fieldTypes.map((ft) => [ft.value, ft]));

/** Base field-type lists (no AI/formula columns — those are injected per-column) */
const fieldTypesForProcessor = fieldTypes.filter(
  (ft) =>
    ft.value !== WATERFALL_BUTTON_VALUE &&
    ft.value !== "editAIColumn" &&
    ft.value !== "editFormulaColumn"
);
const fieldTypesForStaticColumns = fieldTypes.filter(
  (ft) =>
    ft.value !== "runColumn" &&
    ft.value !== "rerunColumn" &&
    ft.value !== WATERFALL_BUTTON_VALUE &&
    ft.value !== "editAIColumn" &&
    ft.value !== "editFormulaColumn"
);

/** Sort-label lookup by data type */
const SORT_LABELS_BY_TYPE: Record<string, { asc: string; desc: string }> = {
  number: { asc: "Sort 1 to 9", desc: "Sort 9 to 1" },
  date: { asc: "Sort Oldest to Newest", desc: "Sort Newest to Oldest" },
  boolean: { asc: "Sort False to True", desc: "Sort True to False" },
};
const DEFAULT_SORT_LABELS = { asc: "Sort A to Z", desc: "Sort Z to A" };

/** Module-level cell-editor configs for static types — no per-render allocation */
const NUMBER_CELL_EDITOR = {
  cellEditor: "agNumberCellEditor",
  cellEditorParams: { showStepperButtons: false },
  valueParser: ({ newValue, oldValue }: { newValue: unknown; oldValue: unknown }) => {
    const parsed = parseGridNumber(newValue);
    return parsed === undefined ? oldValue : parsed;
  },
} as const;

const DATE_CELL_EDITOR = {
  cellEditor: "agDateStringCellEditor",
  cellEditorParams: { min: "1900-01-01", max: "2100-12-31" },
} as const;

const BOOLEAN_CELL_EDITOR = { cellEditor: "agCheckboxCellEditor" } as const;

/** Reused text-editor selector function — stable reference, allocated once */
const TEXT_CELL_EDITOR_SELECTOR = (params: { value?: unknown }) => {
  const raw = params.value;
  const str =
    raw && typeof raw === "object" && "value" in raw
      ? String((raw as { value?: unknown }).value ?? "")
      : String(raw ?? "");
  if (str.length > 23) {
    return {
      component: "agLargeTextCellEditor",
      params: { maxLength: 10000, rows: 10, cols: 50 },
      popup: true,
    };
  }
  return {
    component: "agTextCellEditor",
    params: { maxLength: 10000, useFormatter: true },
  };
};

const DEFAULT_CELL_EDITOR_CONFIG = { cellEditorSelector: TEXT_CELL_EDITOR_SELECTOR } as const;

/** Reusable empty Set to avoid per-render allocations when no columns are selected */
const EMPTY_SET = new Set<string>();

// ---------------------------------------------------------------------------
// Module-level pure helpers
// ---------------------------------------------------------------------------

/** Check if a value is empty (null, undefined, or blank string) */
const isEmpty = (val: unknown): boolean => {
  if (val == null) return true;
  if (typeof val === "string" && val.trim() === "") return true;
  return false;
};

/** Cache of type-aware comparators, lazily populated per data type */
const comparatorCache = new Map<string, ReturnType<typeof buildComparator>>();

type AGComparator = (
  valueA: unknown,
  valueB: unknown,
  _nodeA: unknown,
  _nodeB: unknown,
  isDescending: boolean
) => number;

function buildComparator(dataType: string): AGComparator {
  return (valueA, valueB, _nodeA, _nodeB, isDescending) => {
    const emptyA = isEmpty(valueA);
    const emptyB = isEmpty(valueB);

    if (emptyA && emptyB) return 0;
    if (emptyA) return isDescending ? -1 : 1;
    if (emptyB) return isDescending ? 1 : -1;

    if (dataType === "number") {
      const numA = typeof valueA === "number" ? valueA : Number.parseFloat(String(valueA));
      const numB = typeof valueB === "number" ? valueB : Number.parseFloat(String(valueB));
      const nanA = Number.isNaN(numA);
      const nanB = Number.isNaN(numB);
      if (nanA && nanB) return 0;
      if (nanA) return isDescending ? -1 : 1;
      if (nanB) return isDescending ? 1 : -1;
      return numA - numB;
    }

    if (dataType === "date") {
      const dateA = new Date(String(valueA));
      const dateB = new Date(String(valueB));
      const invalidA = Number.isNaN(dateA.getTime());
      const invalidB = Number.isNaN(dateB.getTime());
      if (invalidA && invalidB) return 0;
      if (invalidA) return isDescending ? -1 : 1;
      if (invalidB) return isDescending ? 1 : -1;
      return dateA.getTime() - dateB.getTime();
    }

    return String(valueA).localeCompare(String(valueB));
  };
}

/** Returns a cached, type-aware comparator for the given data type */
const getComparator = (dataType: string): AGComparator => {
  if (!comparatorCache.has(dataType)) {
    comparatorCache.set(dataType, buildComparator(dataType));
  }
  return comparatorCache.get(dataType)!;
};

/** Returns the cell-editor configuration for a given column */
const resolveCellEditorConfig = (dataType: string, column: TableColumn) => {
  switch (dataType) {
    case "number":
      return NUMBER_CELL_EDITOR;
    case "date":
      return DATE_CELL_EDITOR;
    case "boolean":
      return BOOLEAN_CELL_EDITOR;
    case "select":
    case "dropdown":
      return {
        cellEditor: "agSelectCellEditor",
        cellEditorParams: { values: column.options || [] },
      };
    default:
      return DEFAULT_CELL_EDITOR_CONFIG;
  }
};

/** Parse credit cost estimate to a number */
const parseCreditEstimate = (value: number | string | undefined): number => {
  if (typeof value === "string") return parseFloat(value) || 0;
  return value ?? 0;
};

// ---------------------------------------------------------------------------
// Column-type helpers
// ---------------------------------------------------------------------------

type TableColumnWithHttpEndpoint = TableColumn & {
  processorConfig?: TableColumn["processorConfig"] & {
    http_endpoint?: unknown;
  };
};

const hasHttpEndpoint = (column?: TableColumn): column is TableColumnWithHttpEndpoint => {
  const col = column as TableColumnWithHttpEndpoint | undefined;
  return Boolean(col?.processorConfig?.http_endpoint);
};

interface WaterfallFlags {
  isDerivedColumn: boolean;
  hasWaterfallGroupId: boolean;
  isWaterfallDerivedColumn: boolean;
  isWaterfallChildColumn: boolean;
}

const getWaterfallFlags = (column?: TableColumn): WaterfallFlags => {
  const isDerivedColumn = column?.columnType === "derived";
  const hasWaterfallGroupId = Boolean(column?.waterfallGroupId || column?.waterfallGroup?.id);
  return {
    isDerivedColumn,
    hasWaterfallGroupId,
    isWaterfallDerivedColumn: isDerivedColumn && hasWaterfallGroupId,
    isWaterfallChildColumn: Boolean(
      column?.parentColumnId && (column?.waterfallGroupId ?? column?.waterfallGroup?.id)
    ),
  };
};

/**
 * Helper function to insert an option after a specific field type.
 * Falls back to inserting at the beginning (after button types) if anchor not found.
 */
const insertOptionAfter = (
  baseFieldTypes: typeof fieldTypes,
  option: typeof fieldTypes[number],
  anchorValue: string
): typeof fieldTypes => {
  if (baseFieldTypes.some((ft) => ft.value === option.value)) return baseFieldTypes;

  const anchorIndex = baseFieldTypes.findIndex((ft) => ft.value === anchorValue);
  if (anchorIndex !== -1) {
    return [
      ...baseFieldTypes.slice(0, anchorIndex + 1),
      option,
      ...baseFieldTypes.slice(anchorIndex + 1),
    ];
  }

  const firstNonButtonIndex = baseFieldTypes.findIndex((ft) => !ft.isButton);
  if (firstNonButtonIndex !== -1) {
    return [
      ...baseFieldTypes.slice(0, firstNonButtonIndex),
      option,
      ...baseFieldTypes.slice(firstNonButtonIndex),
    ];
  }

  return [option, ...baseFieldTypes];
};

/** Menu item values that scroll the grid to a column: `scrollToColumn:<columnId>` */
export const SCROLL_TO_COLUMN_PREFIX = "scrollToColumn:";

const getFieldTypesForColumn = (column?: TableColumn, allColumns: TableColumn[] = []): typeof fieldTypes => {
  const isProcessorColumn = column?.columnType === "processor";
  const isStaticColumn = column?.columnType === "static";
  const hasWebhookConfig = Boolean(column?.webhookConfigId);
  const isHttpColumn = hasHttpEndpoint(column);
  const isAIColumn = Boolean(
    column?.processorConfig?.prompt_id || column?.processorConfig?.promptId
  );
  const { isDerivedColumn, isWaterfallDerivedColumn } = getWaterfallFlags(column);

  const isDatasourceWithConfig =
    (column?.columnType === "datasource" || column?.type === "datasource") &&
    Boolean(column?.datasourceConfig);

  // Build the exclusion set in a single pass instead of chained .filter() calls
  const exclude = new Set<string>([
    "editAIColumn",
    "editFormulaColumn",
    "editHttpColumn",
    "editWaterfallColumn",
  ]);

  // Base set: static vs non-static determines whether "runColumn" / "rerunColumn" is shown
  if (isStaticColumn) {
    exclude.add("runColumn");
    exclude.add("rerunColumn");
  }
  if (isDatasourceWithConfig) {
    exclude.add("runColumn");
    exclude.add("rerunColumn");
  }
  if (!hasWebhookConfig) {
    exclude.add("editWebhook");
  }
  if (hasWebhookConfig || isHttpColumn || isAIColumn) {
    exclude.add("editColumn");
  }
  if (isDerivedColumn) {
    exclude.add("editColumn");
  }
  if (isWaterfallDerivedColumn) {
    exclude.add("editFormulaColumn"); // already in base set, but explicit for clarity
  }

  if ((!isStaticColumn && !isProcessorColumn && !isDerivedColumn) || hasWebhookConfig ||
      column?.parentColumnId || column?.waterfallGroupId || column?.waterfallGroup || isHttpColumn) {
    exclude.add("duplicateColumn");
  }

  // Single filter pass
  let result: typeof fieldTypes = (
    isStaticColumn ? fieldTypesForStaticColumns : fieldTypesForProcessor
  ).filter((ft) => !exclude.has(ft.value));

  // Inject per-column action items (O(1) lookups via FIELD_TYPE_BY_VALUE)
  if (hasWebhookConfig) {
    const opt = FIELD_TYPE_BY_VALUE.get("editWebhook");
    if (opt) result = insertOptionAfter(result, opt, "renameColumn");
  }
  if (isHttpColumn) {
    const opt = FIELD_TYPE_BY_VALUE.get("editHttpColumn");
    if (opt) result = insertOptionAfter(result, opt, "renameColumn");
  }
  if (isAIColumn) {
    const opt = FIELD_TYPE_BY_VALUE.get("editAIColumn");
    if (opt) result = insertOptionAfter(result, opt, "renameColumn");
  }
  if (isWaterfallDerivedColumn) {
    const opt = FIELD_TYPE_BY_VALUE.get("editWaterfallColumn");
    if (opt) result = insertOptionAfter(result, opt, "renameColumn");
  } else if (isDerivedColumn) {
    const opt = FIELD_TYPE_BY_VALUE.get("editFormulaColumn");
    if (opt) result = insertOptionAfter(result, opt, "renameColumn");
  }
  // Inject editColumn where appropriate
  const isDatasourceColumn = column?.columnType === "datasource";
  const { isWaterfallChildColumn } = getWaterfallFlags(column);
  const canEdit =
    (isStaticColumn ||
      (isDatasourceColumn && !hasWebhookConfig) ||
      (isProcessorColumn && !isWaterfallChildColumn)) &&
    !isAIColumn &&
    !isDerivedColumn &&
    !isHttpColumn;

  if (canEdit) {
    const opt = FIELD_TYPE_BY_VALUE.get("editColumn");
    if (opt) result = insertOptionAfter(result, opt, "renameColumn");
  }

  if (column) {
    const { parent, usedIn } = columnLinks(column.id, allColumns);
    const label = (c: TableColumn) => c.displayName || c.name;
    const links: typeof fieldTypes = [];
    if (parent) {
      links.push({ value: `${SCROLL_TO_COLUMN_PREFIX}${parent.id}`, label: "Go to parent column", icon: ArrowUpLeft });
    }
    if (usedIn.length > 0) {
      links.push({
        value: "usedIn",
        label: "Used in",
        icon: Link2,
        submenu: usedIn.map((c) => ({ value: `${SCROLL_TO_COLUMN_PREFIX}${c.id}`, label: label(c), icon: Link2 })),
      });
    }
    if (links.length > 0) {
      // before Hide; else before Delete; else at the end
      let at = result.findIndex((ft) => ft.value === "hideColumn");
      if (at === -1) at = result.findIndex((ft) => ft.value === "deleteColumn");
      if (at === -1) at = result.length;
      result = [...result.slice(0, at), ...links, ...result.slice(at)];
    }
  }

  // Apply sort labels using lookup (no inner function)
  const sortLabels = SORT_LABELS_BY_TYPE[column?.dataType || column?.type || ""] ?? DEFAULT_SORT_LABELS;
  result = result.map((ft) => {
    if (ft.value === "sortAsc") return { ...ft, label: sortLabels.asc };
    if (ft.value === "sortDesc") return { ...ft, label: sortLabels.desc };
    return ft;
  });

  return result;
};

export type WorkflowSettingsAction = "editColumn" | "editHttpColumn" | "editWebhook" | "editFormulaColumn" | "editWaterfallColumn";

export function getWorkflowSettingsAction(column: TableColumn, canEditWebhook: boolean): WorkflowSettingsAction | undefined {
  if (getWaterfallFlags(column).isWaterfallChildColumn) return undefined;
  const settings = new Set(getFieldTypesForColumn(column).map(item => item.value));
  if (column.webhookConfigId) return canEditWebhook && settings.has("editWebhook") ? "editWebhook" : undefined;
  if (settings.has("editHttpColumn")) return "editHttpColumn";
  if (settings.has("editWaterfallColumn")) return "editWaterfallColumn";
  if (settings.has("editFormulaColumn")) return "editFormulaColumn";
  if ((settings.has("editColumn") || settings.has("editAIColumn")) &&
      (column.columnType === "static" || column.columnType === "processor" || column.columnType === "datasource")) {
    return "editColumn";
  }
  return undefined;
}

// ---------------------------------------------------------------------------
// Column-orderer helper (used in useMemo, extracted for clarity)
// ---------------------------------------------------------------------------
const byColumnOrder = (a: TableColumn, b: TableColumn) =>
  (a.columnOrder || 0) - (b.columnOrder || 0);

// ---------------------------------------------------------------------------
// Public types
// ---------------------------------------------------------------------------

export interface UseAgColumnDefsOptions {
  /** Whether table has processor columns (enables run button in serial column) */
  hasProcessorColumns: boolean;
  /** Callback when column type is changed */
  onTypeChange: (columnId: string, type: string, parentAction?: string) => void;
  /** Callback to open panel/modal */
  onPanelOpen: (columnId: string | null, type: string, data?: unknown) => void;
  onTraceInWorkflow?: (columnId: string) => void;
  /** Callback when adding a new column */
  onAddColumn: (type: string) => void;
  /** Callback to run a single row */
  onRunRow: (rowId: string) => void;
  /** Flag-on serial control opens the row sheet with the current view order. */
  onOpenRow?: (rowId: string, rowIds: string[]) => void;
  /** Callback to run a single cell */
  onRunCell: (rowId: string, columnId: string) => Promise<boolean> | void;
  /** Callback to rename a column header */
  onRenameColumn?: (columnId: string, newName: string) => void;
  /** Callback to run entire column execution */
  onRunColumn?: (mode: "first-10" | "all", columnId: string, options?: { onlyEmpty?: boolean }) => void;
  /** Callback to open JSON response modal for cells with JSON objects */
  onOpenJsonModal?: (jsonData: object, rowId: string, columnId: string) => void;
  /** Total row count for run column options */
  rowCount?: number;
  /** Unfiltered total for column fill bars */
  fillRowCount?: number;
  /** Number of currently selected rows */
  selectedRowCount?: number;
  /** Whether rows are currently running */
  isRunning?: boolean;
  /** Whether row/column/cell polling is currently active */
  isPolling?: boolean;
  /** Credit cost estimate per row */
  creditCostEstimate?: number | string;
  /** Column IDs currently being polled (for header loading state) */
  pollingColumnIds?: string[];
  /** Callback to run all selected rows */
  onRunSelectedRows?: () => void;
  /** Callback to cancel all table jobs */
  onCancelJobs?: () => void;
  /** Whether the current user can edit cells (false for Viewer role) */
  canEditCells?: boolean;
  /** Callback when column is sorted */
  onSort?: (columnId: string, order: "asc" | "desc") => void;
  /** Current sort column ID */
  sortBy?: string;
  /** Current sort order */
  sortOrder?: "asc" | "desc";
  /** Column IDs currently selected via header multi-select */
  selectedColumnIds?: Set<string>;
  /** Callback when a column header is Cmd/Ctrl+clicked */
  onColumnSelect?: (columnId: string, isMulti: boolean) => void;
  /** Callback when a column header is right-clicked */
  onColumnContextMenu?: (columnId: string, clientX: number, clientY: number) => void;
  /** Virtual selection state ref — drives RowSelectCell checked state and RowSelectHeader checkbox */
  selectionStateRef?: RefObject<SelectionState>;
}

/** Volatile callback shape stored in columnCallbacksRef */
interface ColumnCallbacks {
  onColumnSelect?: (columnId: string, isMulti: boolean) => void;
  onColumnContextMenu?: (columnId: string, clientX: number, clientY: number) => void;
}

// ---------------------------------------------------------------------------
// Broken mapping detection
// ---------------------------------------------------------------------------

const UUID_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

export function hasBrokenInputMapping(column: TableColumn, existingIds: Set<string>): boolean {
  const processorMapping = column.processorConfig?.input_mapping as Record<string, string> | undefined;
  if (processorMapping) {
    const parseInputSchema = (schema: unknown): Array<{ name: string; type: string }> => {
      if (Array.isArray(schema)) return schema as Array<{ name: string; type: string }>;
      if (typeof schema === 'string') {
        try {
          const parsed = JSON.parse(schema) as unknown;
          return Array.isArray(parsed) ? (parsed as Array<{ name: string; type: string }>) : [];
        } catch {
          return [];
        }
      }
      return [];
    };

    const inputSchema = parseInputSchema(column.processorConfig?.input_schema);
    const selectFieldNames = new Set(
      inputSchema
        .filter((field) => field.type === 'select' || field.type === 'multi_select' || field.type === 'dynamic_select')
        .map((field) => field.name) ?? []
    );

    for (const [key, value] of Object.entries(processorMapping)) {
      if (selectFieldNames.has(key) || typeof value !== 'string') continue;
      // Direct fields hold literal text (a cloned Sheets range "Sheet1!A:D"), and the
      // stored input_schema is often empty, so only a UUID-shaped value is a column reference.
      const ref = value.trim().replace(/^\{\{\s*(.*?)\s*\}\}$/, '$1');
      if (UUID_RE.test(ref) && !existingIds.has(ref)) return true;
    }
  }

  return false;
}

/** Returns display names of columns that have broken input mappings */
export function getBrokenMappingColumnNames(columns: TableColumn[]): string[] {
  const existingIds = new Set(columns.map((c) => c.id));
  const names: string[] = [];
  for (const col of columns) {
    if (hasBrokenInputMapping(col, existingIds)) {
      names.push(col.displayName || col.name);
    }
  }
  return names;
}

// ---------------------------------------------------------------------------
// Wrapper components (module-level stable references for AG Grid)
// ---------------------------------------------------------------------------

interface CustomAGColumnHeaderParams extends IHeaderParams {
  tableColumn: TableColumn;
  fieldTypes: typeof fieldTypes;
  onTypeChange: (type: string, parentAction?: string) => void;
  onModalOpen: (type: string, data?: unknown) => void;
  onRename?: (columnId: string, newName: string) => void;
  onSort?: (columnId: string, order: "asc" | "desc") => void;
  sortBy?: string;
  sortOrder?: "asc" | "desc";
  rowCount?: number;
  fillRowCount?: number;
  credits?: number;
  onRunColumn?: (mode: "first-10" | "all", columnId: string, options?: { onlyEmpty?: boolean }) => void;
  hasBrokenMapping?: boolean;
  /**
   * Stable ref whose .current is a Set of column IDs currently being polled.
   * Read at render-time so api.refreshHeader() picks up the latest state without
   * requiring a ColDef rebuild.
   */
  pollingSetRef?: RefObject<Set<string>>;
  /**
   * Stable ref whose .current is a Set of selected column IDs.
   */
  selectedColSetRef?: RefObject<Set<string>>;
  /**
   * Stable ref for volatile callbacks (onColumnSelect, onColumnContextMenu).
   */
  callbacksRef?: RefObject<ColumnCallbacks>;
}

const AGColumnHeaderWrapper = (params: CustomAGColumnHeaderParams) => {
  const colId = params.tableColumn.id;
  // Read volatile values from stable refs so refreshHeader() reflects the latest state
  // without needing to rebuild the entire columnDefs array.
  const isPolling = params.pollingSetRef?.current.has(colId) ?? false;
  const isSelected = params.selectedColSetRef?.current.has(colId) ?? false;
  const onColumnSelect = params.callbacksRef?.current.onColumnSelect;
  const onColumnContextMenu = params.callbacksRef?.current.onColumnContextMenu;
  return (
    <AGColumnHeader
      column={params.tableColumn}
      fieldTypes={params.fieldTypes}
      onTypeChange={params.onTypeChange}
      onModalOpen={params.onModalOpen}
      onRename={params.onRename}
      agParams={params}
      onSort={params.onSort}
      sortBy={params.sortBy}
      sortOrder={params.sortOrder}
      rowCount={params.rowCount}
      fillRowCount={params.fillRowCount}
      credits={params.credits}
      onRunColumn={params.onRunColumn}
      isPolling={isPolling}
      isSelected={isSelected}
      onColumnSelect={onColumnSelect}
      onColumnContextMenu={onColumnContextMenu}
      hasBrokenMapping={params.hasBrokenMapping}
    />
  );
};

interface CustomAGCellRendererParams extends ICellRendererParams {
  outputTableId?: string;
  columnId: string;
  columnType: string;
  dataSemanticType?: string;
  isWaterfallChild: boolean;
  hasBrokenMapping?: boolean;
  onRunCell?: (rowId: string) => Promise<boolean> | void;
  onOpenJsonModal?: (jsonData: object, rowId: string, columnId: string) => void;
  providerLabel?: string;
  keyLabel?: string;
  service?: TexauService;
}

const AGCellRendererWrapper = (params: CustomAGCellRendererParams) => {
  return (
    <AGCellRenderer
      value={params.value}
      data={params.data}
      node={params.node}
      colDef={params.colDef}
      columnId={params.columnId}
      outputTableId={params.outputTableId}
      columnType={params.columnType}
      dataSemanticType={params.dataSemanticType}
      isWaterfallChild={params.isWaterfallChild}
      hasBrokenMapping={params.hasBrokenMapping}
      onRunCell={params.onRunCell}
      onOpenJsonModal={params.onOpenJsonModal}
      providerLabel={params.providerLabel}
      keyLabel={params.keyLabel}
      service={params.service}
    />
  );
};

interface AddColumnHeaderParams extends IHeaderParams {
  onTypeChange: (type: string, parentAction?: string) => void;
  onModalOpen: (type: string, data?: unknown) => void;
  /** Optionally override the default addColumnTypes (e.g. to apply lock state) */
  fieldTypes?: typeof addColumnTypes;
}

const AddColumnHeaderWrapper = (params: AddColumnHeaderParams) => {
  return (
    <div className="flex h-full w-full items-center justify-center py-[7px]">
      <FieldTypeDropdown
        fieldTypes={params.fieldTypes ?? addColumnTypes}
        type="text"
        onTypeChange={params.onTypeChange}
        onModalOpen={params.onModalOpen}
        triggerIcon={Plus}
        triggerLabel="Add column"
      />
    </div>
  );
};

const EmptyCellRenderer = () => null;

// ---------------------------------------------------------------------------
// Hook
// ---------------------------------------------------------------------------

/**
 * Hook to generate AG Grid column definitions from API columns
 */
export const useAgColumnDefs = (
  apiColumns: TableColumn[],
  options: UseAgColumnDefsOptions
): { columnDefs: (ColDef<TableRowData> | ColGroupDef<TableRowData>)[]; brokenMappingColumnNames: string[] } => {
  const v3 = useV3();
  const {
    hasProcessorColumns,
    onTypeChange,
    onPanelOpen,
    onTraceInWorkflow,
    onAddColumn,
    onRunRow,
    onOpenRow,
    onRunCell,
    onRenameColumn,
    onRunColumn,
    onOpenJsonModal,
    rowCount = 0,
    fillRowCount,
    selectedRowCount,
    isRunning,
    isPolling,
    creditCostEstimate,
    onRunSelectedRows,
    onCancelJobs,
    canEditCells = true,
    onSort,
    sortBy,
    sortOrder,
    selectionStateRef,
  } = options;

  // Get billing data to check if HTTP API is enabled
  const { subscription } = useBillingSubscription();
  const billing = useBillingEnabled();
  const { richApiRequired } = useCapabilities();
  const httpApiEnabled = subscription?.entitlements?.httpApiEnabled ?? false;
  const lockHttp = billing && !httpApiEnabled;

  // Apply lock state to addColumnTypes for the "+" menu — short-circuit when enabled
  const addColumnTypesWithLockState = useMemo(
    () =>
      !lockHttp
        ? addColumnTypes
        : addColumnTypes.map((type) =>
          type.value === "httpColumn"
            ? { ...type, locked: true, lockAction: "/settings/billing" }
            : type
        ),
    [lockHttp]
  );

  // Apply lock state to column-specific field types (for submenus like Insert Left/Right)
  const applyLockStateToColumnFieldTypes = useCallback(
    (types: typeof fieldTypes): typeof fieldTypes => {
      if (!lockHttp) return types;
      return types.map((type) =>
        type.submenu
          ? {
            ...type,
            submenu: type.submenu.map((sub) =>
              sub.value === "httpColumn"
                ? { ...sub, locked: true, lockAction: "/settings/billing" }
                : sub
            ),
          }
          : type
      );
    },
    [lockHttp]
  );

  const handlePanelAction = useCallback((columnId: string | null, type: string, data?: unknown) => {
    if (type === TRACE_IN_WORKFLOW) {
      if (v3 && columnId) onTraceInWorkflow?.(columnId);
      return;
    }
    onPanelOpen(columnId, type, data);
  }, [v3, onTraceInWorkflow, onPanelOpen]);

  // ---------------------------------------------------------------------------
  // Per-column handler maps — same reference for same column id across rebuilds
  // (mirrors the runCellHandlerMap pattern for onTypeChange / onModalOpen)
  // ---------------------------------------------------------------------------

  const onTypeChangeRef = useRef(onTypeChange);
  onTypeChangeRef.current = onTypeChange;
  const onPanelOpenRef = useRef(handlePanelAction);
  onPanelOpenRef.current = handlePanelAction;
  const onAddColumnRef = useRef(onAddColumn);
  onAddColumnRef.current = onAddColumn;

  const onRenameColumnRef = useRef(onRenameColumn);
  onRenameColumnRef.current = onRenameColumn;
  const renameColumn = useCallback((columnId: string, name: string) => {
    onRenameColumnRef.current?.(columnId, name);
  }, []);
  const canRenameColumn = Boolean(onRenameColumn);
  const canTraceWorkflow = v3 && Boolean(onTraceInWorkflow);

  const typeChangeHandlerMap = useMemo(() => {
    const map = new Map<string, (type: string, parentAction?: string) => void>();
    for (const col of apiColumns) {
      const colId = col.id;
      map.set(colId, (type, parentAction) => onTypeChangeRef.current(colId, type, parentAction));
    }
    // null key for the "add column" header
    map.set("__add__", (type) => onAddColumnRef.current(type));
    return map;
  }, [apiColumns]);

  const panelOpenHandlerMap = useMemo(() => {
    const map = new Map<string | null, (type: string, data?: unknown) => void>();
    for (const col of apiColumns) {
      const colId = col.id;
      map.set(colId, (type, data) => onPanelOpenRef.current(colId, type, data));
    }
    map.set(null, (type, data) => onPanelOpenRef.current(null, type, data));
    return map;
  }, [apiColumns]);

  // ---------------------------------------------------------------------------
  // Stable mutable refs for volatile props
  // These refs let us update frequently-changing values without triggering a
  // columnDefs rebuild. A targeted api.refreshHeader() / api.refreshCells()
  // call from the parent is sufficient.
  // ---------------------------------------------------------------------------

  const creditCostEstimateNum = parseCreditEstimate(creditCostEstimate);

  /** Names of columns with broken input mappings — memoized and recomputed when `apiColumns` changes (O(n)) */
  const brokenMappingColumnNames = useMemo(() => getBrokenMappingColumnNames(apiColumns), [apiColumns]);

  /** Volatile Serial-header state; updated every render, never changes identity */
  const serialLiveRef = useRef<SerialHeaderLive>({
    selectedRowCount: selectedRowCount ?? 0,
    isRunning: isRunning ?? false,
    isPolling: isPolling ?? false,
    creditCostEstimate: creditCostEstimateNum,
    onRunSelectedRows,
    onCancelJobs,
    brokenMappingColumnNames,
  });
  serialLiveRef.current = {
    selectedRowCount: selectedRowCount ?? 0,
    isRunning: isRunning ?? false,
    isPolling: isPolling ?? false,
    creditCostEstimate: creditCostEstimateNum,
    onRunSelectedRows,
    onCancelJobs,
    brokenMappingColumnNames,
  };

  /** Set of column IDs currently being polled; rebuilt each render (O(n), n is small) */
  const pollingSetRef = useRef<Set<string>>(new Set(options.pollingColumnIds ?? []));
  pollingSetRef.current = new Set(options.pollingColumnIds ?? []);

  /** Set of selected column IDs for header highlight */
  const selectedColSetRef = useRef<Set<string>>(options.selectedColumnIds ?? EMPTY_SET);
  selectedColSetRef.current = options.selectedColumnIds ?? EMPTY_SET;

  /** Volatile callback refs so identity changes in parent don't rebuild columnDefs */
  const columnCallbacksRef = useRef<ColumnCallbacks>({
    onColumnSelect: options.onColumnSelect,
    onColumnContextMenu: options.onColumnContextMenu,
  });
  columnCallbacksRef.current = {
    onColumnSelect: options.onColumnSelect,
    onColumnContextMenu: options.onColumnContextMenu,
  };

  /** Stable ref so onRunCell identity changes don't rebuild columnDefs or remount cells */
  const onRunCellRef = useRef(onRunCell);
  onRunCellRef.current = onRunCell;

  /** Per-column run-cell handlers — only rebuilt when apiColumns changes */
  const runCellHandlerMap = useMemo(() => {
    const map = new Map<string, (rowId: string) => Promise<boolean> | void>();
    for (const col of apiColumns) {
      const colType = col.columnType || col.type;
      if (colType === "processor" || colType === "derived" || colType === "out") {
        const colId = col.id;
        map.set(colId, (rowId) => onRunCellRef.current(rowId, colId));
      }
    }
    return map;
  }, [apiColumns]);

  // ---------------------------------------------------------------------------
  // Build column definitions
  // ---------------------------------------------------------------------------

  const columnDefs = useMemo(() => {
    const dynamicColumns: (ColDef<TableRowData> | ColGroupDef<TableRowData>)[] = [];

    // Single O(n) pass: sort columns and build the waterfall group map simultaneously
    const sortedColumns = [...apiColumns].sort(byColumnOrder);
    const existingColumnIds = new Set(sortedColumns.map((c) => c.id));
    const groupColumnsById = new Map<string, TableColumn[]>();
    let hasWaterfallGroups = false;

    for (const col of sortedColumns) {
      const gid = col.waterfallGroup?.id;
      if (!gid) continue;
      hasWaterfallGroups = true;
      const list = groupColumnsById.get(gid);
      if (list) list.push(col);
      else groupColumnsById.set(gid, [col]);
    }

    // Reserve room from the results total so scrolling never changes the gutter width.
    const rowNumberWidth = Math.max(40, 8 + String(rowCount).length * 8);
    const gutterColumnDefaults: Partial<ColDef<TableRowData>> = {
      pinned: "left",
      lockPinned: true,
      sortable: false,
      resizable: false,
      lockPosition: true,
      suppressPaste: true,
      suppressFillHandle: true,
      cellClass: "texau-gutter-cell",
      headerClass: "texau-gutter-header",
      suppressHeaderKeyboardEvent: ({ event }) => suppressGutterKey(event),
    };

    const rowNumberColDef: ColDef<TableRowData> = {
      ...gutterColumnDefaults,
      headerName: "#",
      field: "rowNumber",
      width: rowNumberWidth,
      minWidth: rowNumberWidth,
      maxWidth: rowNumberWidth,
      headerComponent: RowNumberHeader,
      cellRenderer: RowNumberCell,
    };

    const buttonMouseHandling = {
      suppressMouseEventHandling: ({ event }: SuppressMouseEventHandlingParams<TableRowData>) =>
        Boolean((event.target as HTMLElement | null)?.closest?.("button")),
    };

    const rowSelectColDef: ColDef<TableRowData> = {
      ...gutterColumnDefaults,
      headerName: "",
      field: "rowSelect",
      width: 36,
      minWidth: 36,
      maxWidth: 36,
      headerComponent: RowSelectHeader,
      headerComponentParams: {
        selectionStateRef,
      },
      cellRenderer: RowSelectCell,
      cellRendererParams: {
        ...buttonMouseHandling,
        selectionStateRef,
      },
    };

    const rowActionsColDef: ColDef<TableRowData> = {
      ...gutterColumnDefaults,
      headerName: "",
      field: "rowActions",
      width: 84,
      minWidth: 84,
      maxWidth: 84,
      headerComponent: RowActionsHeader,
      headerComponentParams: {
        liveRef: serialLiveRef,
        hasProcessorColumns,
      },
      cellRenderer: RowActionsCell,
      cellRendererParams: {
        ...buttonMouseHandling,
        hasProcessorColumns,
        creditCostEstimate,
        onRunRow,
        onOpenRow,
        hasBrokenMappings: brokenMappingColumnNames.length > 0,
      },
    };

    if (hasWaterfallGroups) {
      dynamicColumns.push({
        headerName: "",
        headerClass: "texau-empty-col-group texau-gutter-group",
        children: [rowNumberColDef, rowSelectColDef, rowActionsColDef],
      } as ColGroupDef<TableRowData>);
    } else {
      dynamicColumns.push(rowNumberColDef, rowSelectColDef, rowActionsColDef);
    }

    // Helper: build a single ColDef for a column
    const createColumnDef = (column: TableColumn): ColDef<TableRowData> => {
      const options = getFieldTypesForColumn(column, apiColumns);
      const fieldTypes = canEditCells ? options : options.filter(item => item.value !== "duplicateColumn");
      const columnMenu = canTraceWorkflow ? [...fieldTypes, traceInWorkflow] : fieldTypes;
      const columnType = column.columnType || column.type;
      const target = Object.values(column.processorConfig?.output_mapping ?? {}).find(
        (mapping: unknown): mapping is { tableInstanceId: string } =>
          mapping !== null && typeof mapping === "object" && "tableInstanceId" in mapping &&
          typeof mapping.tableInstanceId === "string" && mapping.tableInstanceId !== ""
      );
      const dataType = column.dataType || column.type || "text";
      const { isWaterfallChildColumn } = getWaterfallFlags(column);
      const isBrokenMapping = hasBrokenInputMapping(column, existingColumnIds);
      const { provider, key: keyLabel } = providerLabels(column.action, richApiRequired);

      return {
        field: column.id,
        headerName: column.displayName || column.name,
        ...(v3 ? { width: 200, minWidth: 120 } : {}),
        cellClassRules: { "texau-num": () => dataType === "number" },
        sortable: false,
        resizable: true,
        filter: true,
        headerClass: "ag-header-colored",
        editable: canEditCells,
        valueGetter: createValueGetter(column.id, column.dataType === "number" ? null : ""),
        valueSetter: createValueSetter(column.id, { email: isEmailType(column.dataSemanticType), number: column.dataType === "number" }),
        ...resolveCellEditorConfig(dataType, column),
        comparator: getComparator(dataType),
        headerComponent: AGColumnHeaderWrapper,
        headerComponentParams: {
          tableColumn: column,
          fieldTypes: applyLockStateToColumnFieldTypes(columnMenu),
          onTypeChange: typeChangeHandlerMap.get(column.id),
          onModalOpen: panelOpenHandlerMap.get(column.id),
          onRename: canRenameColumn ? renameColumn : undefined,
          onSort,
          sortBy,
          sortOrder,
          rowCount,
          fillRowCount,
          credits: column.credits || 0,
          onRunColumn: isBrokenMapping ? undefined : onRunColumn,
          pollingSetRef,
          selectedColSetRef,
          callbacksRef: columnCallbacksRef,
          hasBrokenMapping: isBrokenMapping,
        },
        cellRenderer: AGCellRendererWrapper,
        cellRendererParams: {
          columnId: column.id,
          columnType,
          outputTableId: columnType === "processor" ? target?.tableInstanceId : undefined,
          dataType,
          dataSemanticType: column.dataSemanticType,
          isWaterfallChild: isWaterfallChildColumn,
          hasBrokenMapping: isBrokenMapping,
          onRunCell:
            columnType === "processor" || columnType === "derived" || columnType === "out"
              ? runCellHandlerMap.get(column.id)
              : undefined,
          onOpenJsonModal,
          providerLabel: provider,
          keyLabel,
          service: texauService(column, apiColumns, richApiRequired) ?? undefined,
        },
      };
    };

    // Main column loop — O(n) with O(1) group lookups
    const processedGroups = new Set<string>();

    for (const column of sortedColumns) {
      const groupId = column.waterfallGroup?.id;

      if (!groupId) {
        const colDef = createColumnDef(column);
        // T9: keep the first data column in view next to the row number. Session-only; no backend pin field.
        if (v3 && column === sortedColumns[0]) colDef.initialPinned = "left";
        if (hasWaterfallGroups) {
          dynamicColumns.push({
            headerName: "",
            headerClass: "texau-empty-col-group",
            children: [colDef],
          } as ColGroupDef<TableRowData>);
        } else {
          dynamicColumns.push(colDef);
        }
        continue;
      }

      if (processedGroups.has(groupId)) continue;

      const groupColumns = groupColumnsById.get(groupId) ?? [];
      const sortedGroupColumns = [...groupColumns].sort((a, b) => {
        if (a.columnType === "derived" && b.columnType !== "derived") return -1;
        if (a.columnType !== "derived" && b.columnType === "derived") return 1;
        return (a.columnOrder || 0) - (b.columnOrder || 0);
      });

      const children: ColDef<TableRowData>[] = sortedGroupColumns.map((col) => {
        const colDef = createColumnDef(col);
        if (col.columnType !== "derived") colDef.columnGroupShow = "open";
        return colDef;
      });

      const groupHasBrokenMapping = sortedGroupColumns.some((col) =>
        hasBrokenInputMapping(col, existingColumnIds)
      );

      const groupName =
        groupColumns[0]?.waterfallGroup?.name ||
        groupColumns[0]?.waterfallGroup?.displayName ||
        `Group ${groupId}`;

      dynamicColumns.push({
        headerName: groupName,
        groupId,
        marryChildren: true,
        headerClass: "texau-waterfall-col-group",
        headerGroupComponent: AGGroupHeader,
        headerGroupComponentParams: {
          hasBrokenMapping: groupHasBrokenMapping,
        },
        children,
      } as ColGroupDef<TableRowData>);

      processedGroups.add(groupId);
    }

    // Add column button at the end
    const actionsColumnDef: ColDef<TableRowData> = {
      headerName: "",
      field: "actions",
      width: 50,
      minWidth: 50,
      sortable: false,
      resizable: false,
      headerComponent: AddColumnHeaderWrapper,
      headerComponentParams: {
        fieldTypes: addColumnTypesWithLockState,
        onTypeChange: typeChangeHandlerMap.get("__add__"),
        onModalOpen: panelOpenHandlerMap.get(null),
      },
      cellRenderer: EmptyCellRenderer,
    };

    if (hasWaterfallGroups) {
      dynamicColumns.push({
        headerName: "",
        headerClass: "texau-empty-col-group",
        children: [actionsColumnDef],
      } as ColGroupDef<TableRowData>);
    } else {
      dynamicColumns.push(actionsColumnDef);
    }

    return dynamicColumns;
    // NOTE: selectionStateRef is intentionally omitted from deps.
    // It is created with useRef({...}) in useTableRowOperations and its object
    // identity is stable for the component's lifetime — the ref is never replaced,
    // only .current is mutated.  Adding it would be harmless but meaningless.
  }, [
    apiColumns,
    hasProcessorColumns,
    v3,
    canTraceWorkflow,
    onRunRow,
    onOpenRow,
    typeChangeHandlerMap,
    panelOpenHandlerMap,
    runCellHandlerMap,
    canRenameColumn,
    renameColumn,
    onOpenJsonModal,
    canEditCells,
    onSort,
    sortBy,
    sortOrder,
    rowCount,
    fillRowCount,
    addColumnTypesWithLockState,
    applyLockStateToColumnFieldTypes,
    richApiRequired,
  ]);

  return { columnDefs, brokenMappingColumnNames };
};
