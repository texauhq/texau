import { type RefObject, useCallback, useContext, useEffect, useLayoutEffect, useRef, useState } from "react";
import { useParams } from "next/navigation";
import type { RunScope } from "./v3/RunPopover";
import { deleteRowsLabel, plural, runBlockedReason, runLabel, runningLabel, runTooltip, SCHEDULE_RUNNING_REASON } from "@/lib/runPlan";
import type { RowSelection, TableColumn } from "@/services/types";
import { useRole } from "@/hooks/useRole";
import { useV3 } from "@/providers/V3Provider";
import { cn } from "@repo/design-system/lib/utils";
import { Button } from "@repo/design-system/components/ui/button";
import { Badge } from "@repo/design-system/components/ui/badge";
import { Input } from "@repo/design-system/components/ui/input";
import { Tooltip, TooltipContent, TooltipTrigger } from "@repo/design-system/components/ui/tooltip";
import { Calendar, Coins, Columns, Filter, Loader2, Play, RefreshCw, Trash2, X, Zap } from "lucide-react";
import { useProspectDetailTableContext } from "../context/ProspectDetailTableContext";
import { BlockedTip } from "./BlockedTip";
import { columnsLabel, filterButtonState, isConditionComplete, toolbarMode, type ToolbarMode } from "../toolbarLogic";
import { SavedViewsMenu } from "./SavedViewsMenu";
import { SaveViewDialog } from "./SaveViewDialog";
import { RunProgressContext } from "./v3/RunBar";
import { RunPopover } from "./v3/RunPopover";
import { ToolbarMore } from "./v3/ToolbarMore";

/** Filter and Columns sit quiet: no border, ring only for keyboard focus; active adds the accent fill. */
const QUIET_BUTTON = "border-0 focus:ring-0 focus-visible:ring-[3px] focus-visible:ring-ring/50";
const ACTIVE_BUTTON = "bg-accent text-accent-foreground";

function useToolbarMode(): [RefObject<HTMLDivElement | null>, ToolbarMode] {
    const ref = useRef<HTMLDivElement>(null);
    const [mode, setMode] = useState<ToolbarMode>("full");
    useLayoutEffect(() => {
        const el = ref.current;
        if (!el || typeof ResizeObserver !== "function") return;
        setMode(toolbarMode(el.clientWidth));
        const observer = new ResizeObserver(([entry]) => {
            if (entry) setMode(toolbarMode((entry.target as HTMLElement).clientWidth));
        });
        observer.observe(el);
        return () => observer.disconnect();
    }, []);
    return [ref, mode];
}

export type V3RunControls = {
    columns: { id: string; name: string }[];
    laterColumns?: readonly TableColumn[];
    selectedRowIds: string[];
    /** Checked count across every page. Falls back to selectedRowIds.length when omitted. */
    selectedRowCount?: number;
    /** Present when select-all is active. The popover sends this instead of row ids. */
    selection?: RowSelection | null;
    firstRowIds?: string[];
    rowCount: number;
    open: boolean;
    columnId?: string;
    initialScope?: RunScope;
    onOpenChange: (open: boolean) => void;
    confirmRun?: (execute: () => void) => void;
    onRan?: (columnIds: string[], jobId: string | string[] | undefined, willRun: number) => void;
};

export interface SearchFilterToolbarProps {
    onRunTable?: () => void;
    onRunSelectedRows: () => void;
    selectedRowCount: number;
    isRunning: boolean;
    hasProcessorColumns: boolean;
    hasBrokenMappings: boolean;
    creditCostEstimate?: number | string;
    totalRowCount?: number;
    hasExistingSchedule: boolean;
    onViewSchedule?: () => void;
    onSetupScheduler: () => void;
    isActionsOpen: boolean;
    onActionsOpenChange: (open: boolean) => void;
    onDeleteSelectedRows: () => void;
    /** Select-all is on. The row-count sentence names every matching row, not the loaded page. */
    selectAllActive?: boolean;
    hasExclusions?: boolean;
    appliedSearch?: string;
    onEditWebhook?: () => void;
    /** Flag-on phone More menu: Add column and Export visible rows. */
    onAddColumn?: () => void;
    onExportCsv?: () => void;
    onExportAsTemplate?: () => void;
    onHubSpotSync?: () => void;
    v3Run?: V3RunControls;
}

export const SearchFilterToolbar = ({
    onRunTable,
    onRunSelectedRows,
    selectedRowCount,
    isRunning,
    hasProcessorColumns,
    hasBrokenMappings,
    creditCostEstimate,
    totalRowCount = 0,
    hasExistingSchedule,
    onViewSchedule,
    onSetupScheduler,
    isActionsOpen,
    onActionsOpenChange,
    onDeleteSelectedRows,
    selectAllActive = false,
    hasExclusions = false,
    appliedSearch = "",
    onEditWebhook,
    onAddColumn,
    onExportCsv,
    onExportAsTemplate,
    onHubSpotSync,
    v3Run,
}: SearchFilterToolbarProps) => {
    const v3 = useV3();
    const { workbookId } = useParams<{ workbookId?: string }>() ?? {};
    const [rootRef, mode] = useToolbarMode();
    const { can, deny } = useRole();
    const [viewsMenuOpen, setViewsMenuOpen] = useState(false);
    const compact = v3 && (mode === "compact" || (mode === "tight" && selectedRowCount > 0));
    const tight = v3 && mode === "tight";
    const liveRunColumns = useContext(RunProgressContext)?.columns ?? [];
    const hasSelectedRows = selectedRowCount > 0;
    const parsedCreditCost = Number.parseFloat(String(creditCostEstimate ?? ''));
    const creditCostPerRow = Number.isFinite(parsedCreditCost) ? parsedCreditCost : 0;
    const runCreditCost = creditCostPerRow * (hasSelectedRows ? selectedRowCount : totalRowCount);
    const {
        state: {
            searchValue,
            isFilterPopoverOpen,
            filterConditions,
            filterOperator,
            tableColumns,
            tableId,
            isColumnsOpen,
            visibleColumnsCount,
            totalColumnsCount,
            isCsvExporting,
            csvExportProgress,
            views,
            activeViewId,
            canSaveNewView,
            canManageViews,
            isSaveDialogOpen,
            saveDialogMode,
            viewBeingRenamed,
            isSavingView,
        },
        actions: {
            onSearchValueChange,
            onSearch,
            onFilterPopoverOpenChange,
            onFilterChange,
            onToggleColumns,
            onApplyView,
            onApplyConditions,
            onClearActiveView,
            onOpenSaveViewDialog,
            onOpenRenameViewDialog,
            onCloseSaveViewDialog,
            onSaveView,
            onDeleteView,
        },
    } = useProspectDetailTableContext();

    const activeRuleCount = filterConditions.filter(isConditionComplete).length;
    const filterButton = filterButtonState(isFilterPopoverOpen, activeRuleCount);
    const searchDebounceTimeoutRef = useRef<ReturnType<typeof setTimeout> | null>(null);
    const onSearchRef = useRef(onSearch);
    // Tracks the last value actually sent to the API so we never re-issue an identical
    // search (e.g. the debounce firing after an Enter that already searched, or repeated Enters).
    const lastSearchedValueRef = useRef<string | null>('');

    // Runs the search only when the value differs from what was last sent to the API.
    const runSearch = useCallback((value: string) => {
        if (lastSearchedValueRef.current === value) return;
        lastSearchedValueRef.current = value;
        void Promise.resolve(onSearchRef.current(value)).then((searched) => {
            if (searched === false && lastSearchedValueRef.current === value) lastSearchedValueRef.current = null;
        });
    }, []);

    useEffect(() => {
        onSearchRef.current = onSearch;
    }, [onSearch]);

    useEffect(() => {
        if (searchDebounceTimeoutRef.current) {
            clearTimeout(searchDebounceTimeoutRef.current);
            searchDebounceTimeoutRef.current = null;
        }

        if (searchValue === '') {
            runSearch('');
            return;
        }

        searchDebounceTimeoutRef.current = setTimeout(() => {
            runSearch(searchValue);
            searchDebounceTimeoutRef.current = null;
        }, 350);

        return () => {
            if (searchDebounceTimeoutRef.current) {
                clearTimeout(searchDebounceTimeoutRef.current);
                searchDebounceTimeoutRef.current = null;
            }
        };
    }, [searchValue, runSearch]);

    const openSchedule = () => {
        if (isRunning) return;
        if (hasExistingSchedule && onViewSchedule) onViewSchedule();
        else onSetupScheduler();
    };

    const requestSchedule = () => {
        if (!can('admin')) {
            deny('admin');
            return;
        }
        openSchedule();
    };

    const requestDeleteRows = () => {
        if (!can('member')) {
            deny('member');
            return;
        }
        onDeleteSelectedRows();
    };

    const requestActions = useCallback(() => {
        if (!can('member')) {
            deny('member');
            return;
        }
        onActionsOpenChange(true);
        requestAnimationFrame(() => {
            const input = document.querySelector<HTMLInputElement>('[data-tour="actions-search-input"]');
            input?.focus({ preventScroll: true });
        });
    }, [can, deny, onActionsOpenChange]);

    useEffect(() => {
        const onKeyDown = (event: KeyboardEvent) => {
            if (event.defaultPrevented || event.ctrlKey || event.metaKey || event.altKey || event.key !== ']') {
                return;
            }
            const target = event.target instanceof HTMLElement ? event.target : null;
            if (
                target &&
                (target.tagName === 'INPUT' ||
                    target.tagName === 'TEXTAREA' ||
                    target.tagName === 'SELECT' ||
                    target.isContentEditable ||
                    target.closest('[contenteditable="true"], [role="textbox"], .ag-cell-inline-editing'))
            ) {
                return;
            }
            event.preventDefault();
            requestActions();
        };
        window.addEventListener('keydown', onKeyDown);
        return () => window.removeEventListener('keydown', onKeyDown);
    }, [requestActions]);

    const blockedReason = runBlockedReason(hasProcessorColumns, hasBrokenMappings);
    const runBusy = v3Run ? isRunning || liveRunColumns.length > 0 : isRunning;
    const runButton = v3Run ? (
        <Button
            variant="default"
            size="sm"
            className={cn("shrink overflow-hidden", compact ? "max-w-28" : "max-w-[200px]")}
            title={runTooltip(v3Run.columns, v3Run.rowCount)}
            data-tour="run-table-btn"
            disabled={isRunning || blockedReason !== null}
        >
            {runBusy ? (
                <>
                    <Loader2 className="animate-spin" />
                    <span className="min-w-0 truncate">{runningLabel(liveRunColumns)}</span>
                </>
            ) : (
                <>
                    <Play />
                    <span className="min-w-0 truncate">{runLabel(v3Run.columns, v3Run.rowCount)}</span>
                </>
            )}
        </Button>
    ) : null;

    const legacyRunButton = (
        <Button
            variant="default"
            data-tour="run-table-btn"
            onClick={hasSelectedRows ? onRunSelectedRows : onRunTable}
            disabled={isRunning || blockedReason !== null}
        >
            {isRunning ? (
                <>
                    <Loader2 className="animate-spin" />
                    Running…
                </>
            ) : (
                <>
                    <Play />
                    {hasSelectedRows ? `Run ${selectedRowCount} ${selectedRowCount === 1 ? 'row' : 'rows'}` : 'Run'}
                </>
            )}
        </Button>
    );

    const selectionLabel = `${hasExclusions || selectedRowCount === 1 ? '' : 'All '}${plural(selectedRowCount, 'matching row')} selected`;
    const compactSelection = compact && hasSelectedRows;
    return (
        <>
            <div ref={rootRef} className={cn('flex items-center justify-between gap-2 border-b border-border px-4', v3 && !compactSelection ? 'h-11 flex-nowrap' : 'min-h-11 flex-wrap', compactSelection && 'gap-y-0 py-1.5')}>
            <div className='-mx-1 -my-1 flex min-w-0 flex-1 items-center gap-2 overflow-hidden px-1 py-1'>
            <SavedViewsMenu
                views={views}
                activeViewId={activeViewId}
                canSaveNewView={canSaveNewView}
                hasActiveFilters={filterConditions.length > 0}
                canManageViews={canManageViews}
                columns={tableColumns}
                filterConditions={filterConditions}
                filterOperator={filterOperator}
                onApplyConditions={onApplyConditions}
                onClearActiveView={onClearActiveView}
                onApply={onApplyView}
                onSaveCurrent={onOpenSaveViewDialog}
                onRename={onOpenRenameViewDialog}
                onDelete={onDeleteView}
                menuOpen={viewsMenuOpen}
                onMenuOpenChange={setViewsMenuOpen}
                hideTrigger={compact}
            />
                <div className={cn('relative', compact ? 'min-w-[4.5rem] max-w-64 flex-1' : tight ? 'min-w-[4.5rem] w-36' : 'min-w-[4.5rem] w-64')}>
                <Input
                    type="text"
                    icon="Search"
                    placeholder={compact ? "Search" : "Search rows"}
                    aria-label="Search rows"
                    aria-describedby="search-rows-hint"
                    value={searchValue}
                    onChange={(e) => {
                        const value = e.target.value;
                        onSearchValueChange(value);
                    }}
                    onKeyDown={(e) => {
                        if (e.key !== 'Enter') return;

                        if (searchDebounceTimeoutRef.current) {
                            clearTimeout(searchDebounceTimeoutRef.current);
                            searchDebounceTimeoutRef.current = null;
                        }

                        runSearch(searchValue);
                    }}
                    inputClassName={cn('h-8 pl-9', searchValue ? 'pr-8' : 'pr-2')}
                />
                <span id="search-rows-hint" className="sr-only">
                    Search is case-insensitive, matches partial text, and searches across all columns.
                </span>
                {searchValue && (
                    <Button
                        type="button"
                        variant="ghost"
                        size="icon-sm"
                        onClick={() => onSearchValueChange('')}
                        aria-label="Clear search"
                        className="absolute right-1.5 top-1/2 size-6 -translate-y-1/2"
                    >
                        <X className="h-4 w-4" />
                    </Button>
                )}
            </div>
            {!compactSelection && (selectAllActive || (v3 && mode === "full")) && (
                <span className="min-w-0 truncate text-sm text-muted-foreground tabular-nums" title={hasExclusions ? 'Selected matching rows after exclusions' : selectAllActive ? 'All matching rows are selected' : undefined}>
                    {selectAllActive
                        ? selectionLabel
                        : appliedSearch || filterConditions.length > 0
                            ? plural(totalRowCount, "matching row")
                            : plural(totalRowCount, "row")}
                </span>
            )}
            <Button
                variant="ghost"
                size="sm"
                aria-pressed={filterButton.pressed}
                className={cn(QUIET_BUTTON, filterButton.active && ACTIVE_BUTTON, compact && 'hidden')}
                title="Filter table data"
                onClick={() => onFilterPopoverOpenChange(!isFilterPopoverOpen)}
            >
                <Filter />
                {filterButton.label}
            </Button>
            <Button
                variant="ghost"
                size="sm"
                aria-pressed={isColumnsOpen}
                className={cn(QUIET_BUTTON, isColumnsOpen && ACTIVE_BUTTON, compact && 'hidden')}
                title="Manage columns"
                onClick={onToggleColumns}
            >
                <Columns />
                Columns
                {visibleColumnsCount < totalColumnsCount ? (
                    <Badge variant="primary-subtle">{columnsLabel(visibleColumnsCount, totalColumnsCount)}</Badge>
                ) : (
                    <span className="text-muted-foreground tabular-nums">{columnsLabel(visibleColumnsCount, totalColumnsCount)}</span>
                )}
            </Button>
            {isCsvExporting && (
                <Badge variant="primary-subtle" className="gap-1.5">
                    <Loader2 className="animate-spin" />
                    Exporting CSV{csvExportProgress !== null ? ` (${csvExportProgress}%)` : '…'}
                </Badge>
            )}
            </div>

            <div className="ml-auto flex shrink-0 items-center gap-2 [&>*]:shrink-0">
                {hasSelectedRows && !compact && (
                    <Button variant="destructive-outline" size="sm" onClick={requestDeleteRows}>
                        <Trash2 />
                        {deleteRowsLabel(selectedRowCount)}
                    </Button>
                )}
                {compact || tight ? (
                    <ToolbarMore
                        selectedRowCount={selectedRowCount}
                        workbookId={workbookId}
                        onFilter={() => onFilterPopoverOpenChange(true)}
                        onColumns={onToggleColumns}
                        onViews={() => setViewsMenuOpen(true)}
                        onAddColumn={onAddColumn}
                        onExport={onExportCsv}
                        onExportAsTemplate={onExportAsTemplate}
                        onDeleteRows={requestDeleteRows}
                        onSchedule={openSchedule}
                        onActions={requestActions}
                        onEditSchedule={openSchedule}
                        onEditWebhook={onEditWebhook}
                        onHubSpotSync={onHubSpotSync}
                    />
                ) : null}
                {(onRunTable || hasSelectedRows) && (
                    v3 && v3Run ? (
                        <RunPopover
                            tableId={tableId}
                            columns={v3Run.columns}
                            laterColumns={v3Run.laterColumns}
                            selectedRowIds={v3Run.selectedRowIds}
                            selectedRowCount={v3Run.selectedRowCount}
                            selection={v3Run.selection}
                            firstRowIds={v3Run.firstRowIds}
                            rowCount={v3Run.rowCount}
                            initialColumnIds={v3Run.columnId ? [v3Run.columnId] : undefined}
                            initialScope={v3Run.initialScope}
                            open={v3Run.open}
                            onOpenChange={v3Run.onOpenChange}
                            confirmRun={v3Run.confirmRun}
                            onRan={v3Run.onRan}
                        >
                            {blockedReason ? (
                                <BlockedTip reason={blockedReason}>{runButton}</BlockedTip>
                            ) : (
                                runButton
                            )}
                        </RunPopover>
                    ) : (
                    blockedReason ? (
                        <BlockedTip reason={blockedReason}>{legacyRunButton}</BlockedTip>
                    ) : (
                    <Tooltip>
                        <TooltipTrigger asChild>{legacyRunButton}</TooltipTrigger>
                        <TooltipContent side="bottom" className="bg-success/10 text-success border border-success/24">
                            <div className="flex flex-col gap-0.5">
                                <span className="flex items-center gap-1.5 font-medium">
                                    <Coins className="h-3.5 w-3.5" />
                                    {creditCostPerRow > 0 ? `${runCreditCost} credits` : 'Free'}
                                </span>
                                {creditCostPerRow > 0 && (
                                    <span className="text-success text-xs">
                                        {creditCostPerRow} × {hasSelectedRows ? selectedRowCount : totalRowCount} {hasSelectedRows ? 'selected' : 'total'} {(hasSelectedRows ? selectedRowCount : totalRowCount) === 1 ? 'row' : 'rows'}
                                    </span>
                                )}
                            </div>
                        </TooltipContent>
                    </Tooltip>
                    )
                    )
                )}

                {!compact && !tight ? (
                    isRunning ? (
                        <BlockedTip reason={SCHEDULE_RUNNING_REASON}>
                            <Button variant="outline" size="sm" disabled>
                                <Calendar />
                                Schedule
                            </Button>
                        </BlockedTip>
                    ) : (
                        <Button variant="outline" size="sm" onClick={requestSchedule}>
                            <Calendar />
                            Schedule
                        </Button>
                    )
                ) : null}

                {!compact && !tight && onHubSpotSync ? (
                    <Button
                        variant="outline"
                        size="sm"
                        onClick={() => {
                            if (!can('admin')) {
                                deny('admin');
                                return;
                            }
                            onHubSpotSync();
                        }}
                    >
                        <RefreshCw />
                        CRM Sync
                    </Button>
                ) : null}

                {!compact && (
                    <Button
                        variant={isActionsOpen ? 'secondary' : 'outline'}
                        onClick={requestActions}
                        aria-pressed={isActionsOpen}
                        size="sm"
                        data-tour="add-enrichment-btn"
                    >
                        <Zap />
                        Actions
                    </Button>
                )}
            </div>
            {compactSelection && (
                <p className="basis-full pt-1 text-xs text-muted-foreground tabular-nums">
                    {selectAllActive ? selectionLabel : `${plural(selectedRowCount, 'row')} selected`}
                </p>
            )}
        </div>
        <SaveViewDialog
            open={isSaveDialogOpen}
            mode={saveDialogMode}
            initialName={saveDialogMode === 'rename' ? (viewBeingRenamed?.name ?? '') : ''}
            isSaving={isSavingView}
            onOpenChange={onCloseSaveViewDialog}
            onSave={onSaveView}
        />
        </>
    );
};
