'use client';

import React, { useMemo, useCallback, useRef } from 'react';
import { AgGridReact, type AgGridReactProps, type CustomCellRendererProps } from 'ag-grid-react';
import type {
    ColDef,
    GridReadyEvent,
    RowSelectionOptions,
    GridOptions,
    GetRowIdFunc,
    RowClassRules,
} from 'ag-grid-community';
// Use selective module imports instead of AllCommunityModule to reduce bundle size by ~600KB
import {
    ModuleRegistry,
    themeQuartz,
    ClientSideRowModelModule,
    TextEditorModule,
    TextFilterModule,
    QuickFilterModule,
    ColumnAutoSizeModule,
    ValidationModule,
    PaginationModule,
    RenderApiModule,
    RowSelectionModule,
    InfiniteRowModelModule,
} from 'ag-grid-community';
import { cn } from '@repo/design-system/lib/utils';

// Import AG Grid styles
import './ag-grid-theme.css';

// Register only the AG Grid modules we actually need
// This provides significant bundle size reduction vs AllCommunityModule
ModuleRegistry.registerModules([
    ClientSideRowModelModule,
    TextEditorModule,
    TextFilterModule,
    QuickFilterModule,
    ColumnAutoSizeModule,
    ValidationModule,
    PaginationModule,
    RenderApiModule,
    RowSelectionModule,
    InfiniteRowModelModule,
]);

export interface AGDataGridProps<TData = any> extends Partial<Omit<AgGridReactProps<TData>, 'theme'>> {
    /** Row data to display in the grid */
    rowData: TData[];
    /** Column definitions */
    columnDefs: ColDef<TData>[];
    /** Enable row selection */
    enableRowSelection?: boolean;
    /** Row selection mode */
    rowSelectionMode?: 'single' | 'multiple';
    /** Enable pagination */
    enablePagination?: boolean;
    /** Page size for pagination - default 150 for better performance */
    paginationPageSize?: number;
    /** Available page sizes */
    paginationPageSizeSelector?: number[];
    /** Enable sorting */
    enableSorting?: boolean;
    /** Enable filtering */
    enableFiltering?: boolean;
    /** Enable floating filters */
    enableFloatingFilters?: boolean;
    /** Grid height */
    height?: string | number;
    /** Grid theme class name */
    themeClass?: 'quartz' | 'quartz-dark' | 'alpine' | 'alpine-dark' | 'balham' | 'balham-dark';
    /** Callback when grid is ready */
    onGridReady?: (event: GridReadyEvent<TData>) => void;
    /** Callback when row selection changes */
    onRowSelectionChanged?: (selectedRows: TData[]) => void;
    /** Custom row class rules */
    rowClassRules?: RowClassRules<TData>;
    /** Function to get row ID */
    getRowId?: GetRowIdFunc<TData>;
    /** Enable infinite scrolling */
    enableInfiniteScroll?: boolean;
    /** Callback when scroll reaches end */
    onScrollEnd?: () => void;
    /** Loading state */
    loading?: boolean;
    /** Enable column resizing */
    enableColumnResizing?: boolean;
    /** Enable column moving */
    enableColumnMoving?: boolean;
    /** Track if "Select All" is active for selection persistence on pagination */
    isSelectAllActive?: boolean;
    /** Callback when "Select All" state changes */
    onSelectAllChange?: (isSelectAll: boolean) => void;
    /** Custom loading indicator component */
    loadingIndicator?: React.ReactNode;
    /** Additional grid options */
    gridOptions?: GridOptions<TData>;
}

/**
 * AGDataGrid - A wrapper component for AG Grid with sensible defaults and theming
 * 
 * @example
 * ```tsx
 * <AGDataGrid
 *   rowData={data}
 *   columnDefs={columns}
 *   enableRowSelection
 *   enablePagination
 *   onRowSelectionChanged={(rows) => console.log(rows)}
 * />
 * ```
 */
export function AGDataGrid<TData = any>({
    rowData,
    columnDefs,
    enableRowSelection = false,
    rowSelectionMode = 'multiple',
    enablePagination = false,
    paginationPageSize = 150,
    paginationPageSizeSelector = [50, 100, 150, 200],
    enableSorting = true,
    enableFiltering = true,
    enableFloatingFilters = false,
    height = '600px',
    themeClass = 'quartz',
    onGridReady,
    onRowSelectionChanged,
    rowClassRules,
    getRowId,
    enableInfiniteScroll = false,
    onScrollEnd,
    loading = false,
    enableColumnResizing = true,
    enableColumnMoving = true,
    gridOptions = {},
    ...restProps
}: AGDataGridProps<TData>) {
    const gridRef = useRef<AgGridReact<TData>>(null);

    const { rowHeight: rowHeightProp, headerHeight: headerHeightProp, className, ...restGridProps } = restProps;
    const rowHeight = rowHeightProp ?? 40;
    const headerHeight = headerHeightProp ?? 44;

    const themeVariables = useMemo(() => ({
        '--ag-foreground-color': 'var(--foreground)',
        '--ag-background-color': 'var(--background)',
        '--ag-header-foreground-color': 'var(--muted-foreground)',
        '--ag-header-background-color': 'color-mix(in srgb, var(--muted) 8%, transparent)',
        '--ag-odd-row-background-color': 'var(--background)',
        '--ag-row-hover-color': 'color-mix(in srgb, var(--muted) 14%, transparent)',
        '--ag-selected-row-background-color': 'color-mix(in srgb, var(--primary) 8%, transparent)',
        '--ag-border-color': 'var(--border)',
        '--ag-row-border-color': 'color-mix(in srgb, var(--border) 70%, transparent)',
        '--ag-border-radius': '0.75rem',
        '--ag-cell-horizontal-padding': '0.75rem',
        '--ag-cell-vertical-padding': '0.55rem',
        '--ag-header-height': `${headerHeight}px`,
        '--ag-row-height': `${rowHeight}px`,
        '--ag-font-size': '14px',
        '--ag-font-family': 'var(--font-sans)',
        '--ag-header-font-size': '14px',
        '--ag-header-font-weight': '600',
        '--ag-checkbox-checked-color': 'var(--primary)',
        '--ag-checkbox-unchecked-color': 'var(--muted-foreground)',
    }) as React.CSSProperties, [headerHeight, rowHeight]);

    // Default column definition
    const defaultColDef = useMemo<ColDef<TData>>(() => ({
        sortable: enableSorting,
        filter: enableFiltering,
        floatingFilter: enableFloatingFilters,
        resizable: enableColumnResizing,
        flex: 1,
        minWidth: 100,
        ...restProps.defaultColDef,
    }), [enableSorting, enableFiltering, enableFloatingFilters, enableColumnResizing, restProps.defaultColDef]);

    // Row selection configuration
    const rowSelection = useMemo<RowSelectionOptions | undefined>(() => {
        if (!enableRowSelection) return undefined;

        return {
            mode: rowSelectionMode === 'single' ? 'singleRow' : 'multiRow',
            checkboxes: rowSelectionMode === 'multiple',
            headerCheckbox: rowSelectionMode === 'multiple',
            enableClickSelection: true,
        };
    }, [enableRowSelection, rowSelectionMode]);

    // Handle grid ready event
    const handleGridReady = useCallback((event: GridReadyEvent<TData>) => {
        onGridReady?.(event);

        // Auto-size columns on initial load
        event.api.autoSizeAllColumns();
    }, [onGridReady]);

    // Handle row selection change
    const handleSelectionChanged = useCallback(() => {
        if (!onRowSelectionChanged || !gridRef.current) return;

        const selectedRows = gridRef.current.api.getSelectedRows();
        onRowSelectionChanged(selectedRows);
    }, [onRowSelectionChanged]);

    // Handle infinite scroll
    const handleBodyScroll = useCallback((event: any) => {
        if (!enableInfiniteScroll || !onScrollEnd || !gridRef.current) return;

        const api = gridRef.current.api;
        const lastDisplayedRow = api.getLastDisplayedRowIndex();
        const totalRows = api.getDisplayedRowCount();

        // Trigger callback when near end (90% scrolled)
        if (lastDisplayedRow >= totalRows * 0.9) {
            onScrollEnd();
        }
    }, [enableInfiniteScroll, onScrollEnd]);

    // Apply theme
    const gridTheme = useMemo(() => {
        const baseTheme = themeQuartz.withParams({
            fontSize: 14,
            spacing: 4,
            borderRadius: 12,
            headerFontSize: 14,
            headerFontWeight: 600,
        });

        switch (themeClass) {
            case 'quartz':
                return baseTheme;
            case 'quartz-dark':
                return baseTheme.withParams({ accentColor: 'var(--primary)', backgroundColor: 'var(--background)' });
            default:
                return baseTheme;
        }
    }, [themeClass]);

    // Grid style
    const gridStyle = useMemo(() => ({
        height: typeof height === 'number' ? `${height}px` : height,
        width: '100%',
    }), [height]);

    const gridWrapperStyle = useMemo(() => ({
        ...gridStyle,
        ...themeVariables,
    }), [gridStyle, themeVariables]);

    // Merge grid options
    const mergedGridOptions = useMemo<GridOptions<TData>>(() => ({
        ...gridOptions,
        loading,
        suppressMovableColumns: !enableColumnMoving,
        rowSelection,
        pagination: enablePagination,
        paginationPageSize: enablePagination ? paginationPageSize : undefined,
        paginationPageSizeSelector: enablePagination ? paginationPageSizeSelector : undefined,
        getRowId,
        rowClassRules,
        onGridReady: handleGridReady,
        onSelectionChanged: enableRowSelection ? handleSelectionChanged : undefined,
        onBodyScroll: enableInfiniteScroll ? handleBodyScroll : undefined,
    }), [
        gridOptions,
        loading,
        enableColumnMoving,
        rowSelection,
        enablePagination,
        paginationPageSize,
        paginationPageSizeSelector,
        getRowId,
        rowClassRules,
        handleGridReady,
        enableRowSelection,
        handleSelectionChanged,
        enableInfiniteScroll,
        handleBodyScroll,
    ]);

    return (
        <div
            style={gridWrapperStyle}
            className={cn(
                `ag-theme-${themeClass}`,
                'rounded-xl border border-border bg-background shadow-sm overflow-hidden',
                className,
            )}
        >
            <AgGridReact<TData>
                ref={gridRef}
                rowData={rowData}
                columnDefs={columnDefs}
                defaultColDef={defaultColDef}
                theme={gridTheme}
                rowHeight={rowHeight}
                headerHeight={headerHeight}
                {...mergedGridOptions}
                {...restGridProps}
            />
        </div>
    );
}

// Re-export common AG Grid types for convenience
export type { ColDef, GridReadyEvent, CustomCellRendererProps };
export { type CustomCellRendererProps as CellRendererProps };
