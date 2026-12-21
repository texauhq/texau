/**
 * AG Grid Column Header Components
 * 
 * Extracted from agColumnsWithModal.tsx to follow React best practices.
 * These components handle the custom header rendering for AG Grid columns.
 * 
 * Design specs from Figma:
 * - Header height: 34px
 * - Icon tile: 20px, rounded 6px
 * - Text: 12px, font-weight 400
 * - Padding: 16px horizontal, 7px vertical
 */

import type { WorkbookGridContext } from '../AGDataTable';
import type { TableColumn } from '@/services/types';
import { FieldTypeDropdown } from "@repo/design-system/components/ui/DataTable";
import type { IHeaderParams, SortDirection } from 'ag-grid-community';
import { Tooltip, TooltipContent, TooltipTrigger } from '@repo/design-system/components/ui/tooltip';
import { AlertTriangle, ArrowDown, ArrowUp, Loader2 } from "lucide-react";
import React, { memo, useContext, useMemo, useState } from 'react';
import { useParams } from 'next/navigation';
import { useV3 } from '@/providers/V3Provider';
import { useBillingEnabled } from '@/providers/CapabilitiesProvider';
import { columnCreditBadge } from '@/billing/money';
import { columnFill, showsFillBar } from '@/lib/runPlan';
import { useGetColumnStatsQuery } from '@/store/api/runApi';
import { RunProgressContext } from '../ProspectDetailTable/components/v3/RunBar';
import { getHeaderIconInfoForColumn } from './headerIcons';

/**
 * Column color configuration based on column type
 */
export interface ColumnColors {
    headerBg: string;
    headerBorder: string;
    textColor: string;
    iconColor: string;
    dotsColor: string;
}



type Soft = 'yellow' | 'pink' | 'blue' | 'mint' | 'lavender';

/** Complete class strings so Tailwind can see the soft tile utilities. */
const TILE_CLASS: Record<Soft, string> = {
    yellow: 'bg-soft-yellow/60',
    pink: 'bg-soft-pink/60',
    blue: 'bg-soft-blue/60',
    mint: 'bg-soft-mint/60',
    lavender: 'bg-soft-lavender/60',
};

const HEADER_BG: Record<Soft, string> = {
    yellow: 'color-mix(in srgb, var(--soft-yellow) 30%, var(--card))',
    pink: 'color-mix(in srgb, var(--soft-pink) 30%, var(--card))',
    blue: 'color-mix(in srgb, var(--soft-blue) 30%, var(--card))',
    mint: 'color-mix(in srgb, var(--soft-mint) 30%, var(--card))',
    lavender: 'color-mix(in srgb, var(--soft-lavender) 30%, var(--card))',
};

const HEADER_BORDER: Record<Soft, string> = {
    yellow: 'var(--soft-yellow)',
    pink: 'var(--soft-pink)',
    blue: 'var(--soft-blue)',
    mint: 'var(--soft-mint)',
    lavender: 'var(--soft-lavender)',
};

function tint(soft: Soft): ColumnColors {
    return {
        headerBg: HEADER_BG[soft],
        headerBorder: HEADER_BORDER[soft],
        textColor: 'var(--foreground)',
        iconColor: 'var(--foreground)',
        dotsColor: 'var(--foreground)',
    };
}

const mutedColors: ColumnColors = {
    headerBg: 'var(--muted)',
    headerBorder: 'var(--border)',
    textColor: 'var(--muted-foreground)',
    iconColor: 'var(--muted-foreground)',
    dotsColor: 'var(--muted-foreground)',
};

/** Soft token for a column, or null when the header stays on the muted ground. */
function softForColumn(column: TableColumn): Soft | null {
    const columnType = column.columnType || column.type;
    const waterfallParent = Boolean(column.waterfallGroupId ?? column.waterfallGroup?.id) && !column.parentColumnId;
    if (columnType === 'processor' && column.promptId) return 'lavender';
    if (waterfallParent || columnType === 'processor') return 'blue';
    switch (columnType) {
        case 'static':
            return 'yellow';
        case 'datasource':
            return 'pink';
        case 'derived':
            return 'mint';
        case 'out':
            return 'lavender';
        default:
            return null;
    }
}

export const getColumnColors = (column: TableColumn): ColumnColors => {
    const soft = softForColumn(column);
    return soft ? tint(soft) : mutedColors;
};

function iconTileClass(column: TableColumn): string {
    const soft = softForColumn(column);
    const ground = soft ? TILE_CLASS[soft] : 'bg-muted/60';
    return `flex size-5 shrink-0 items-center justify-center rounded-[6px] ${ground}`;
}

interface AGColumnHeaderProps {
    column: TableColumn;
    fieldTypes: Array<{ value: string; label: string; icon?: React.ComponentType | null }>;
    onTypeChange: (type: string, parentAction?: string) => void;
    onModalOpen: (type: string, data?: unknown, element?: HTMLElement) => void;
    /** Callback for renaming column header */
    onRename?: (columnId: string, newName: string) => void;
    /** AG Grid header params for sort functionality */
    agParams?: IHeaderParams;
    /** Callback when column is sorted */
    onSort?: (columnId: string, order: 'asc' | 'desc') => void;
    /** Current sort column ID */
    sortBy?: string;
    /** Current sort order */
    sortOrder?: 'asc' | 'desc';
    /** Total row count for run column options */
    rowCount?: number;
    /** Unfiltered table total; column stats cover the whole table, so the fill bar divides by this */
    fillRowCount?: number;
    /** Credits per row for run column options */
    credits?: number;
    /** Callback for run column actions */
    onRunColumn?: (mode: 'first-10' | 'all', columnId: string, options?: { onlyEmpty?: boolean }) => void;
    /** Whether this column is currently being polled (shows header loading state) */
    isPolling?: boolean;
    /** Whether this column is selected via header multi-select */
    isSelected?: boolean;
    /** Callback for Cmd/Ctrl + click selection */
    onColumnSelect?: (columnId: string, isMulti: boolean) => void;
    /** Callback for header right-click context menu */
    onColumnContextMenu?: (columnId: string, clientX: number, clientY: number) => void;
    /** Whether this column has a broken input mapping (references a deleted column) */
    hasBrokenMapping?: boolean;
}

/**
 * Custom header component for AG Grid columns
 * Displays column icon, name, and type dropdown
 * Supports inline editing of column name on double-click
 * Shows sort indicator when column is sorted
 * Sorting is triggered via dropdown menu, not by clicking the header
 */
export const AGColumnHeader = memo(({
    column,
    fieldTypes,
    onTypeChange,
    onModalOpen,
    onRename,
    agParams,
    onSort,
    sortBy,
    sortOrder,
    rowCount = 0,
    fillRowCount,
    credits = 0,
    onRunColumn,
    isPolling,
    isSelected,
    onColumnSelect,
    onColumnContextMenu,
    hasBrokenMapping,
}: AGColumnHeaderProps) => {
    const v3 = useV3();
    const billing = useBillingEnabled();
    const headerCreditBadge = columnCreditBadge(credits > 0 ? { credits } : null, billing);
    const api = agParams?.api;
    const gridColumn = api?.getColumn(column.id);
    const deferredPins = (api?.getGridOption('context') as WorkbookGridContext | undefined)?.deferredPins;
    const isPinned = Boolean(gridColumn && (gridColumn.getPinned() === 'left' || deferredPins?.has(gridColumn)));
    const colors = getColumnColors(column);
    const columnType = column.columnType || column.type;
    const { icon, title } = getHeaderIconInfoForColumn(column);
    // Waterfall child columns: have parentColumnId and waterfallGroupId - hide menu and disable rename for them
    const hasWaterfallGroup = Boolean(column.waterfallGroupId ?? column.waterfallGroup?.id);
    const isWaterfallChild = Boolean(column.parentColumnId && hasWaterfallGroup);
    const showDropdown = !isWaterfallChild;
    const canRename = !isWaterfallChild;

    const effectiveFieldTypes = useMemo(
        () => hasBrokenMapping
            ? fieldTypes.map(ft => (ft.value === 'runColumn' || ft.value === 'rerunColumn') ? { ...ft, disabled: true } : ft)
            : fieldTypes,
        [fieldTypes, hasBrokenMapping]
    );

    const runProgress = useContext(RunProgressContext);
    const liveColumn = runProgress?.columns.find((item) => item.columnId === column.id);
    const isColumnRunning = Boolean(isPolling || liveColumn || runProgress?.jobs.columnIds.includes(column.id));
    const livePercent =
        liveColumn && liveColumn.total > 0
            ? Math.min(100, Math.max(0, Math.round((liveColumn.done / liveColumn.total) * 100)))
            : null;

    // Fill bar: stats refetch when a run finishes (see ProspectDetailTable), no polling
    const routeTableId = useParams<{ tableId?: string }>().tableId;
    const tableId = typeof routeTableId === 'string' ? routeTableId : '';
    const fillBarShown = showsFillBar(column);
    const { data: stats } = useGetColumnStatsQuery(tableId, { skip: !v3 || !fillBarShown || !tableId });
    const fill = fillBarShown ? columnFill(stats?.columns[column.id], fillRowCount ?? rowCount) : null;

    // Inline editing state
    const [isEditing, setIsEditing] = useState(false);
    const [editValue, setEditValue] = useState(column.displayName || column.name);

    // Determine current sort direction based on props (server-side sorting)
    const currentSortDirection: SortDirection =
        sortBy === column.id ? (sortOrder === 'asc' ? 'asc' : sortOrder === 'desc' ? 'desc' : null) : null;

    // Wrapper for onTypeChange to handle sort actions
    const handleTypeChange = (type: string, parentAction?: string) => {
        // Handle sort actions via server-side API call
        if (type === 'sortAsc' && onSort) {
            onSort(column.id, 'asc');
            return;
        }
        if (type === 'sortDesc' && onSort) {
            onSort(column.id, 'desc');
            return;
        }
        // Handle rename inline instead of opening modal
        if (type === 'renameColumn' && onRename) {
            setEditValue(column.displayName || column.name);
            setIsEditing(true);
            return;
        }
        // Pass other actions to parent handler
        onTypeChange(type, parentAction);
    };

    const inputRef = React.useRef<HTMLInputElement>(null);

    // Focus input when editing starts
    React.useEffect(() => {
        if (isEditing && inputRef.current) {
            inputRef.current.focus();
            inputRef.current.select();
        }
    }, [isEditing]);

    // Handle double-click to start editing (disabled for waterfall child columns)
    const handleDoubleClick = (e: React.MouseEvent) => {
        e.stopPropagation();
        if (canRename && onRename) {
            setEditValue(column.displayName || column.name);
            setIsEditing(true);
        }
    };

    const commitRename = () => {
        if (isEditing && editValue.trim() && editValue !== (column.displayName || column.name)) {
            onRename?.(column.id, editValue.trim());
        }
        setIsEditing(false);
    };

    const handleBlur = (event: React.FocusEvent<HTMLInputElement>) => {
        const input = event.currentTarget;
        const header = input.closest('.ag-header-cell');
        if (header && event.relatedTarget === header) {
            // AG Grid restores focus to the wrapper when displayed columns change.
            queueMicrotask(() => {
                if (input.isConnected && input.ownerDocument.activeElement === header) input.focus();
            });
            return;
        }
        commitRename();
    };

    // Handle key press - Enter to save, Escape to cancel
    const handleKeyDown = (e: React.KeyboardEvent) => {
        if (e.key === 'Enter') {
            e.preventDefault();
            e.stopPropagation();
            commitRename();
        } else if (e.key === 'Escape') {
            e.preventDefault();
            e.stopPropagation();
            setEditValue(column.displayName || column.name);
            setIsEditing(false);
        }
    };

    const handleHeaderClick = (event: React.MouseEvent<HTMLDivElement>) => {
        if (!onColumnSelect) {
            return;
        }
        // Only treat Cmd (Mac) / Ctrl (Windows) clicks as selection gestures
        if (!(event.metaKey || event.ctrlKey)) {
            return;
        }
        event.preventDefault();
        event.stopPropagation();
        onColumnSelect(column.id, true);
    };

    const handleHeaderContextMenu = (event: React.MouseEvent<HTMLDivElement>) => {
        if (!onColumnContextMenu) {
            return;
        }
        event.preventDefault();
        event.stopPropagation();
        onColumnContextMenu(column.id, event.clientX, event.clientY);
    };

    return (
        <div
            className={`group relative flex h-full w-full items-center justify-between gap-2 py-[7px] pr-2 pl-4 ${isColumnRunning && !liveColumn ? 'animate-pulse' : ''}`}
            style={{
                backgroundColor: colors.headerBg,
                borderRight: `1px solid ${colors.headerBorder}`,
                marginRight: '-1px',
                boxShadow: isSelected ? 'inset 0 0 0 2px var(--ring)' : undefined,
            }}
            onClick={handleHeaderClick}
            onContextMenu={handleHeaderContextMenu}
        >
            <div className="flex min-w-0 flex-1 items-center gap-1">
                <span
                    className={iconTileClass(column)}
                    style={{ color: colors.iconColor }}
                    title={title}
                >
                    {isColumnRunning ? (
                        <Loader2 className="size-3 animate-spin" />
                    ) : (
                        icon
                    )}
                </span>
                {isEditing ? (
                    <input
                        ref={inputRef}
                        type="text"
                        data-workflow-inline-edit={editValue.trim() && editValue !== (column.displayName || column.name) ? '' : undefined}
                        value={editValue}
                        onChange={(e) => setEditValue(e.target.value)}
                        onBlur={handleBlur}
                        onKeyDown={handleKeyDown}
                        onClick={(e) => e.stopPropagation()}
                        className="min-w-0 flex-1 rounded border border-primary bg-card px-1 font-normal text-xs leading-[1.45] tracking-[-0.06px] outline-none"
                        style={{ color: colors.textColor }}
                    />
                ) : (
                    <span
                        onDoubleClick={handleDoubleClick}
                        className={`texau-col-name flex-1 cursor-default overflow-hidden truncate rounded px-1 ${v3 ? '' : 'py-0.5'} text-left font-normal text-xs leading-[1.45] tracking-[-0.06px] transition-colors ${canRename ? 'hover:bg-muted' : ''}`}
                        style={{ color: colors.textColor }}
                        title={canRename && onRename ? 'Double-click to rename' : (column.displayName || column.name)}
                    >
                        {column.displayName || column.name}
                    </span>
                )}
                {liveColumn && liveColumn.total > 0 ? (
                    <span
                        data-testid="column-run-progress"
                        className="shrink-0 rounded bg-primary/10 px-1.5 py-0.5 font-medium text-xs text-primary tabular-nums leading-none"
                        title={`${liveColumn.done} of ${liveColumn.total} done (${livePercent ?? 0}%)`}
                    >
                        {liveColumn.done}/{liveColumn.total}
                    </span>
                ) : isColumnRunning ? (
                    <span
                        data-testid="column-run-progress"
                        className="shrink-0 rounded bg-primary/10 px-1.5 py-0.5 font-medium text-xs text-primary leading-none"
                    >
                        Running
                    </span>
                ) : null}
                {headerCreditBadge && headerCreditBadge.kind !== 'free' ? (
                    <span
                        data-testid="column-header-credit-badge"
                        className="shrink-0 rounded-full bg-warning/10 px-1.5 py-0.5 text-xs font-medium text-warning tabular-nums leading-none"
                    >
                        {headerCreditBadge.label}
                    </span>
                ) : null}
                {hasBrokenMapping && (
                    <Tooltip>
                        <TooltipTrigger asChild>
                            <button
                                type="button"
                                aria-label="Broken input mapping"
                                onClick={(e) => e.stopPropagation()}
                                className="flex size-4 shrink-0 cursor-default items-center justify-center"
                            >
                                <AlertTriangle className="size-5 text-destructive" />
                            </button>
                        </TooltipTrigger>
                        <TooltipContent>
                            <p>Input mapping is broken — a referenced column no longer exists. Open Edit Column to remap.</p>
                        </TooltipContent>
                    </Tooltip>
                )}
                {/* Sort indicator */}
                {currentSortDirection && (
                    <span className="flex size-4 shrink-0 items-center justify-center" style={{ color: colors.iconColor }}>
                        {currentSortDirection === 'asc' ? (
                            <ArrowUp className="size-3" />
                        ) : (
                            <ArrowDown className="size-3" />
                        )}
                    </span>
                )}
            </div>
            {isColumnRunning ? (
                livePercent !== null && liveColumn ? (
                    <Tooltip>
                        <TooltipTrigger asChild>
                            <div
                                className="absolute inset-x-0 bottom-0 h-[3px] bg-primary/20"
                                data-testid="fill-bar"
                            >
                                <div
                                    className="h-full bg-primary transition-all duration-300"
                                    style={{ width: `${livePercent}%` }}
                                />
                            </div>
                        </TooltipTrigger>
                        <TooltipContent>{`${liveColumn.done} of ${liveColumn.total} done (${livePercent}%)`}</TooltipContent>
                    </Tooltip>
                ) : (
                    <div
                        className="absolute inset-x-0 bottom-0 h-[3px] bg-primary"
                        data-testid="fill-bar"
                    />
                )
            ) : fill ? (
                <Tooltip>
                    <TooltipTrigger asChild>
                        <div
                            className="absolute inset-x-0 bottom-0 flex h-[3px] bg-muted"
                            data-testid="fill-bar"
                        >
                            <div className="h-full bg-success" style={{ width: `${fill.filled}%` }} />
                            <div className="h-full bg-destructive" style={{ width: `${Math.min(fill.failed, 100 - fill.filled)}%` }} />
                        </div>
                    </TooltipTrigger>
                    <TooltipContent>{`${fill.filled}% filled, ${fill.failed}% failed`}</TooltipContent>
                </Tooltip>
            ) : null}
            {showDropdown && (
                <span className={v3 ? "opacity-0 transition-opacity group-hover:opacity-100 group-focus-within:opacity-100 has-[[data-state=open]]:opacity-100 [@media(hover:none)]:opacity-100" : undefined}>
                <FieldTypeDropdown
                    pinned={isPinned}
                    triggerLabel={`Column options for ${column.displayName || column.name}`}
                    onTogglePin={v3 && api && gridColumn ? () => {
                        deferredPins?.delete(gridColumn);
                        api.applyColumnState({ state: [{ colId: column.id, pinned: isPinned ? null : 'left' }] });
                        api.refreshHeader();
                    } : undefined}
                    fieldTypes={effectiveFieldTypes}
                    type={column.type}
                    onTypeChange={handleTypeChange}
                    onModalOpen={onModalOpen}
                    columnType={columnType}
                    dotsColor={colors.dotsColor}
                    rowCount={rowCount}
                    credits={credits}
                    onRunColumn={onRunColumn && !hasBrokenMapping ? (mode) => onRunColumn(mode, column.id) : undefined}
                />
                </span>
            )}
        </div>
    );
});

AGColumnHeader.displayName = 'AGColumnHeader';
