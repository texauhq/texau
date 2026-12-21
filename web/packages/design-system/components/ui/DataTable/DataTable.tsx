'use client'
import React, { useState, useRef, useEffect, useMemo } from 'react';
import {
    useReactTable,
    getCoreRowModel,
    getSortedRowModel,
    getFilteredRowModel,
    flexRender,
    type SortingState,
    type ColumnFiltersState,
    type RowSelectionState,
} from '@tanstack/react-table';
import { useVirtualizer } from '@tanstack/react-virtual';
import { Button } from '@repo/design-system/components/ui/button';
import { Input } from '@repo/design-system/components/ui/input';
import { Checkbox } from '@repo/design-system/components/ui/checkbox';
import {
    Plus,
    ListFilter
} from 'lucide-react';
import { DataTableProps } from './types';

const DataTable = <T,>({
    data,
    columns,
    onTypeChange,
    onActionClick,
    onFilterClick,
    onSearch,
    onRowSelectionChange,
    rowSelection: controlledRowSelection,
    handleScroll,
    showTabs = false,
    title = "Data Table",
    showSearch = true,
    showFilter = true,
    isRowLoading: externalIsRowLoading,
    heightOffset = 160,
    onRowClick,
}: DataTableProps<T>) => {
    const [sorting, setSorting] = useState<SortingState>([]);
    const [columnFilters, setColumnFilters] = useState<ColumnFiltersState>([]);
    const [globalFilter, setGlobalFilter] = useState('');
    const [internalRowSelection, setInternalRowSelection] = useState<RowSelectionState>({});
    const [loadingRows, setLoadingRows] = useState<Set<string>>(new Set());
    const tableRef = useRef<HTMLTableElement>(null);

    // Use controlled selection if provided, otherwise use internal state
    const rowSelection = controlledRowSelection !== undefined ? controlledRowSelection : internalRowSelection;
    const setRowSelection = controlledRowSelection !== undefined
        ? () => { } // No-op for controlled mode
        : setInternalRowSelection;
    const handleRowSelectionChange = (updaterOrValue: any) => {
        // Get the new selection value
        const newSelection = typeof updaterOrValue === 'function'
            ? updaterOrValue(rowSelection)
            : updaterOrValue;

        // Update state (only if not controlled)
        if (controlledRowSelection === undefined) {
            setRowSelection(newSelection);
        }

        // Get selected rows and call callback with both array and RowSelectionState
        const selectedRows = data.filter((_, index) => newSelection[index]);
        onRowSelectionChange?.(selectedRows, newSelection);
    };


    const isRowLoading = externalIsRowLoading || ((rowId: string) => {
        return loadingRows.has(rowId);
    });

    const table = useReactTable({
        data: data,
        columns,
        defaultColumn: {
            size: 200,
            minSize: 200,
        },
        getCoreRowModel: getCoreRowModel(),
        getSortedRowModel: getSortedRowModel(),
        getFilteredRowModel: getFilteredRowModel(),
        onSortingChange: setSorting,
        onColumnFiltersChange: setColumnFilters,
        onGlobalFilterChange: (value) => {
            setGlobalFilter(value);
            onSearch?.(value);
        },
        onRowSelectionChange: handleRowSelectionChange,
        columnResizeMode: 'onChange',
        enableColumnResizing: true,
        columnResizeDirection: 'ltr',
        state: {
            sorting,
            columnFilters,
            globalFilter,
            rowSelection,
        },
    });

    // Get all rows for rendering
    const rows = table.getRowModel().rows;

    // Get total number of leaf columns (for colSpan calculations)
    const totalLeafColumns = table.getAllLeafColumns().length;

    // Virtualization setup
    const parentRef = useRef<HTMLDivElement>(null);
    const virtualizer = useVirtualizer({
        count: rows.length,
        getScrollElement: () => parentRef.current,
        estimateSize: () => 36, // Estimated row height
        overscan: 5, // Number of items to render outside of the visible area
    });

    // Handle scroll events for pagination
    const handleScrollEvent = React.useCallback(() => {
        if (!parentRef.current || !handleScroll) return;

        const { scrollTop, scrollHeight, clientHeight } = parentRef.current;
        handleScroll(scrollTop, scrollHeight, clientHeight);
    }, [handleScroll, parentRef.current]);
    useEffect(() => {

        handleScrollEvent();
    }, [handleScrollEvent]);




    return (
        <>
            <style jsx>{`
                /* Ensure minimum width for all table cells */
                table.table-fixed {
                    table-layout: fixed;
                }
                
                table.table-fixed th,
                table.table-fixed td {
                    overflow: hidden;
                    text-overflow: ellipsis;
                    white-space: nowrap;
                }
                
                table.table-fixed thead th {
                    max-height: 36px;
                    height: 36px;
                    overflow: hidden;
                    position: relative;
                }
                
                table.table-fixed thead tr {
                    height: 36px;
                    max-height: 36px;
                }
                
                table.table-fixed tbody td {
                    max-height: 36px;
                    height: 36px;
                    overflow: hidden;
                }
                
                table.table-fixed tbody tr {
                    height: 36px;
                    max-height: 36px;
                }
                
                /* Column resize handle styles */
                .resize-handle {
                    position: absolute;
                    right: 0;
                    top: 0;
                    height: 100%;
                    width: 4px;
                    cursor: col-resize;
                    user-select: none;
                    touch-action: none;
                    background: transparent;
                    z-index: 1;
                }
                
                .resize-handle:hover {
                    background-color: rgba(59, 130, 246, 0.5);
                }
                
                .resize-handle.resizing {
                    background-color: rgba(59, 130, 246, 0.8);
                }
                
                /* Row selection styles */
                tr.selected {
                    background-color: rgba(59, 130, 246, 0.1);
                    border-left: 1px solid rgb(59, 130, 246);
                }
                
                tr.selected:hover {
                    background-color: rgba(59, 130, 246, 0.15);
                }
                
                /* Smooth scrolling improvements */
                .smooth-scroll-container {
                    scroll-behavior: smooth;
                    overscroll-behavior: contain;
                    scrollbar-width: thin;
                    scrollbar-color: rgba(156, 163, 175, 0.3) transparent;
                }
                
                .smooth-scroll-container::-webkit-scrollbar {
                    width: 8px;
                }
                
                .smooth-scroll-container::-webkit-scrollbar-track {
                    background: transparent;
                }
                
                .smooth-scroll-container::-webkit-scrollbar-thumb {
                    background-color: rgba(156, 163, 175, 0.3);
                    border-radius: 4px;
                    transition: background-color 0.2s ease;
                }
                
                .smooth-scroll-container::-webkit-scrollbar-thumb:hover {
                    background-color: rgba(156, 163, 175, 0.5);
                }
                
                /* Row loading animation */
                .row-loading {
                    position: relative;
                    overflow: hidden;
                }
                
                .row-loading::before {
                    content: '';
                    position: absolute;
                    top: 0;
                    left: -100%;
                    width: 100%;
                    height: 100%;
                    background: linear-gradient(90deg, transparent, rgba(135, 206, 235, 0.3), transparent);
                    animation: loading-sweep 1.5s ease-in-out infinite;
                    z-index: 1;
                }
                
                @keyframes loading-sweep {
                    0% {
                        left: -100%;
                    }
                    100% {
                        left: 100%;
                    }
                }
                
                /* Cell loading animation - Progress bar effect */
                .cell-loading {
                    position: relative;
                    overflow: hidden;
                }
                
                .cell-loading::before {
                    content: '';
                    position: absolute;
                    top: 0;
                    left: 0;
                    width: 0%;
                    height: 100%;
                    background-color: rgba(135, 206, 235, 0.3);
                    animation: progress-bar-fill 2s ease-out forwards;
                    z-index: 1;
                }
                
                .cell-loading::after {
                    content: '';
                    position: absolute;
                    top: 0;
                    left: 0;
                    width: 100%;
                    height: 100%;
                    background-color: rgba(255, 255, 255, 0.9);
                    opacity: 0;
                    animation: fade-to-white 3s ease-in-out 2s forwards;
                    z-index: 2;
                }
                
                @keyframes progress-bar-fill {
                    0% {
                        width: 0%;
                    }
                    100% {
                        width: 100%;
                    }
                }
                
                @keyframes fade-to-white {
                    0% {
                        opacity: 0;
                    }
                    100% {
                        opacity: 1;
                    }
                }
                
                /* Prevent scroll sticking at boundaries */
                .smooth-scroll-container {
                    -webkit-overflow-scrolling: touch;
                    scroll-padding-top: 20px;
                    scroll-padding-bottom: 20px;
                }
            `}</style>
            <div className="w-full">
                {/* Table Controls */}
                {(showSearch || showFilter) && (
                    <div className="flex items-center border-b-0 bg-muted/20">
                        {showFilter && (
                            <div
                                className='flex items-center justify-center border border-r-0 p-3 h-10'
                                style={{ width: 'auto' }}
                            >
                                <ListFilter className="h-4 w-4" onClick={() => onFilterClick?.()} style={{ cursor: 'pointer' }} />
                            </div>
                        )}
                        {showSearch && (
                            <div className={`flex items-center ${showFilter ? 'flex-1 border' : 'w-full border'} h-10`}>
                                <div className="relative w-full">
                                    <Input
                                        placeholder="Search..."
                                        value={globalFilter ?? ''}
                                        onChange={(event) => table.setGlobalFilter(String(event.target.value))}
                                        className="pr-9 w-full"
                                        icon='Search'
                                        showBorder={false}
                                    />
                                </div>
                            </div>
                        )}
                    </div>
                )}

                {/* Data Table */}
                <div className="w-full border border-t-0 bg-background">
                    <div
                        ref={parentRef}
                        onScroll={handleScrollEvent}
                        className="max-h-[calc(100vh-64px)] overflow-y-auto overflow-x-auto smooth-scroll-container"
                        style={{ height: `calc(100vh - ${heightOffset}px)` }} // Fixed height for virtualization
                    >
                        <table
                            ref={tableRef}
                            className="table-fixed"
                            style={{ width: `${table.getTotalSize()}px` }}
                        >
                            <thead className="sticky top-0 z-10 bg-background">
                                {table.getHeaderGroups().map((headerGroup, groupIndex) => {
                                    // Check if this is a grouped header (has subHeaders) TODO: Might need later
                                    // const hasSubHeaders = headerGroup.headers.some(header => header.subHeaders && header.subHeaders.length > 0);

                                    return (
                                        <tr key={headerGroup.id} className="border-b bg-muted/10" style={{ height: '36px' }}>
                                            {headerGroup.headers.map((header) => {
                                                const colSpan = header.colSpan;
                                                const isGroupHeader = header.subHeaders && header.subHeaders.length > 0;
                                                const isGroupedColumn = (header.column.columnDef.meta as any)?.isGroupedColumn;
                                                const columnType = (header.column.columnDef.meta as any)?.columnType;
                                                // Add blue border on top for grouped columns in the second header row (actual column headers)
                                                const shouldShowBlueBorder = isGroupedColumn && groupIndex === 1;

                                                // Determine background color and border color based on column type
                                                // Only apply column type colors to actual column headers, not group headers
                                                let backgroundColor = '';
                                                let borderColor = '';

                                                // If it's a group header, always use neutral background
                                                if (isGroupHeader) {
                                                    backgroundColor = 'bg-muted/30';
                                                    borderColor = 'border-r-border';
                                                } else {
                                                    // Apply column type colors only to actual column headers
                                                    switch (columnType) {
                                                        case "processor":
                                                            backgroundColor = 'bg-accent';
                                                            borderColor = 'border-r-blue-200';
                                                            break;
                                                        case "datasource":
                                                            backgroundColor = 'bg-pink-100';
                                                            borderColor = 'border-r-pink-200';
                                                            break;
                                                        case "static":
                                                            backgroundColor = 'bg-muted';
                                                            borderColor = 'border-r-yellow-200';
                                                            break;
                                                        case "out":
                                                            backgroundColor = 'bg-accent';
                                                            borderColor = 'border-r-purple-200';
                                                            break;
                                                        case "response_data":
                                                            backgroundColor = 'bg-muted';
                                                            borderColor = 'border-r-gray-100';
                                                            break;
                                                        case "derived":
                                                            backgroundColor = 'bg-success/10';
                                                            borderColor = 'border-r-green-200';
                                                            break;
                                                        default:
                                                            backgroundColor = 'bg-muted/20';
                                                            borderColor = 'border-r-border';
                                                            break;
                                                    }
                                                }

                                                // Check if column can be resized
                                                const canResize = header.column.getCanResize();
                                                const isResizing = header.column.getIsResizing();

                                                return (
                                                    <th
                                                        key={header.id}
                                                        colSpan={colSpan}
                                                        className={`px-3 py-1.5 text-left align-middle font-medium text-muted-foreground border-r ${borderColor} ${backgroundColor} ${shouldShowBlueBorder
                                                            ? 'border-t-2 border-t-blue-500'
                                                            : ''
                                                            }`}
                                                        style={{
                                                            width: header.getSize(),
                                                            minWidth: header.column.columnDef.minSize ? `${header.column.columnDef.minSize}px` : '200px',
                                                            height: '36px',
                                                            maxHeight: '36px',
                                                            overflow: 'hidden',
                                                            position: 'relative'
                                                        }}
                                                    >
                                                        {header.isPlaceholder
                                                            ? null
                                                            : flexRender(
                                                                header.column.columnDef.header,
                                                                header.getContext()
                                                            )}
                                                        {/* Resize handle */}
                                                        {canResize && !header.isPlaceholder && !isGroupHeader && (
                                                            <div
                                                                className={`resize-handle ${isResizing ? 'resizing' : ''}`}
                                                                onMouseDown={header.getResizeHandler()}
                                                                onTouchStart={header.getResizeHandler()}
                                                            />
                                                        )}
                                                    </th>
                                                );
                                            })}
                                        </tr>
                                    );
                                })}
                            </thead>
                            <tbody>
                                {/* Spacer for rows above visible area */}
                                {virtualizer.getVirtualItems().length > 0 && virtualizer.getVirtualItems()[0].start > 0 && (
                                    <tr>
                                        <td colSpan={totalLeafColumns} style={{ height: virtualizer.getVirtualItems()[0].start, padding: 0 }} />
                                    </tr>
                                )}

                                {/* Visible rows */}
                                {virtualizer.getVirtualItems().map((virtualRow) => {
                                    const row = rows[virtualRow.index];

                                    // Skip if row doesn't exist (bounds checking)
                                    if (!row) return null;

                                    const isSelected = row.getIsSelected();
                                    return (
                                        <tr
                                            key={row.id}
                                            className={`border-b hover:bg-muted/30 group ${isSelected ? 'selected' : ''} ${onRowClick ? 'cursor-pointer' : ''}`}
                                            style={{ height: '36px' }}
                                            onClick={(e) => {
                                                if (onRowClick && !(e.target as HTMLElement).closest('button, a, input, [role="button"]')) {
                                                    onRowClick(row);
                                                }
                                            }}
                                        >
                                            {row.getVisibleCells().map((cell) => {
                                                const isLoading = isRowLoading((row?.original as any)?.id);

                                                return (
                                                    <td
                                                        key={cell.id}
                                                        className={`px-3 py-0.5 align-middle border-r ${isLoading ? 'cell-loading' : ''}`}
                                                        style={{
                                                            width: cell.column.getSize(),
                                                            minWidth: cell.column.columnDef.minSize ? `${cell.column.columnDef.minSize}px` : '200px',
                                                            height: '36px',
                                                            maxHeight: '36px',
                                                            overflow: 'hidden'
                                                        }}
                                                    >
                                                        {flexRender(
                                                            cell.column.columnDef.cell,
                                                            cell.getContext()
                                                        )}
                                                    </td>
                                                );
                                            })}

                                        </tr>
                                    );
                                })}

                                {/* Spacer for rows below visible area */}
                                {virtualizer.getVirtualItems().length > 0 && (
                                    <tr>
                                        <td
                                            colSpan={totalLeafColumns}
                                            style={{
                                                height: virtualizer.getTotalSize() -
                                                    (virtualizer.getVirtualItems()[virtualizer.getVirtualItems().length - 1].start +
                                                        virtualizer.getVirtualItems()[virtualizer.getVirtualItems().length - 1].size),
                                                padding: 0
                                            }}
                                        />
                                    </tr>
                                )}
                            </tbody>
                        </table>
                    </div>
                </div>

                {/* Bottom Tabs */}
                {showTabs && (
                    <div className="flex items-center gap-4 px-4 py-2 border-t bg-muted/5">
                        <Button variant="secondary" size="sm" className="gap-2">
                            <div className="w-2 h-2 bg-primary rounded-full" />
                            {title}
                        </Button>
                        <Button variant="ghost" size="sm" className="gap-2 opacity-60">
                            <Plus className="w-3 h-3" />
                            Add tab
                        </Button>
                    </div>
                )}
            </div>
        </>
    );
};

export default React.memo(DataTable);
