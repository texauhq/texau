'use client';

import React, { useCallback, useMemo } from 'react';
import type { TableColumn, TableRowData } from '@/services/types';
import { AgColumnsWithModal } from '@/app/(authenticated)/workbooks/[workbookId]/[tableId]/components/TableTabs/agColumnsWithModal';
import { CSVImportFlow } from '@/app/(authenticated)/workbooks/[workbookId]/[tableId]/components/TableTabs/CSVImport';
import { useWorkspaceTablesApi } from '@/services/workspaceTablesApi';

interface TutorialTableProps {
    columns: TableColumn[];
    tableId: string;
    data: TableRowData[];
    onCellUpdate: (rowId: string, columnId: string, value: any) => Promise<void>;
    onRowUpdate: (updatedRow: TableRowData) => void;
    onImportComplete: (importRequest?: any) => Promise<void>;
    workspaceId: string;
    isImportModalOpen?: boolean;
    onImportModalOpenChange?: (open: boolean) => void;
    isSimulating?: boolean;
    /** When set, auto-scrolls the grid horizontally to this column */
    scrollToColumnId?: string | null;
}

export function TutorialTable({
    columns,
    tableId,
    data,
    onCellUpdate,
    onRowUpdate,
    onImportComplete,
    workspaceId,
    isImportModalOpen = false,
    onImportModalOpenChange,
    isSimulating = false,
    scrollToColumnId = null,
}: TutorialTableProps) {
    const { uploadImportFile } = useWorkspaceTablesApi();
    const [localImportModalOpen, setLocalImportModalOpen] = React.useState(false);
    
    const modalOpen = onImportModalOpenChange ? isImportModalOpen : localImportModalOpen;
    const setModalOpen = onImportModalOpenChange || setLocalImportModalOpen;

    // Disable cell updates during simulation
    const handleCellUpdate = useCallback(async (rowId: string, columnId: string, value: any) => {
        if (isSimulating) {
            return; // Don't allow edits during simulation
        }
        await onCellUpdate(rowId, columnId, value);
    }, [isSimulating, onCellUpdate]);

    const hasProcessorColumns = useMemo(() => {
        return columns.some(col => (col.columnType || col.type) === "processor") || false;
    }, [columns]);

    const handleColumnsChange = async (newColumns: TableColumn[]) => {
        // Columns changed - could update state if needed
    };

    const handlePollTableRows = useCallback((_pollInterval: number, targetType: string, targetIds: string[]) => {
        // Polling handled by parent component
    }, []);

    const handleRowSelectionChange = useCallback((_rowIds: string[]) => {
        // Row selection not needed for tutorial
    }, []);

    const handleScroll = useCallback(async (_scrollTop: number, _scrollHeight: number, _clientHeight: number) => {
        // Scroll handling not needed for tutorial (limited rows)
    }, []);


    if (columns.length === 0) {
        return (
            <div className="flex items-center justify-center h-full">
                <p className="text-muted-foreground">No columns available</p>
            </div>
        );
    }

    if (data.length === 0) {
        return (
            <div className="flex items-center justify-center h-full">
                <p className="text-muted-foreground">No data available</p>
            </div>
        );
    }

    return (
        <div className="flex flex-col h-full w-full">
            <div className="flex-1 min-h-0 overflow-hidden w-full h-full">
                <AgColumnsWithModal
                    columns={columns}
                    tableId={tableId}
                    data={data}
                    hasProcessorColumns={hasProcessorColumns}
                    onCellUpdate={handleCellUpdate}
                    onRowUpdate={onRowUpdate}
                    onColumnsChange={handleColumnsChange}
                    onColumnsRefetch={() => {}}
                    onPollTableRows={handlePollTableRows}
                    onRowSelectionChange={handleRowSelectionChange}
                    onScroll={handleScroll}
                    scrollToColumnId={scrollToColumnId}
                    canEditCells={false}
                />
            </div>

            <CSVImportFlow
                open={modalOpen}
                onOpenChange={setModalOpen}
                onFileUpload={uploadImportFile}
                onImportComplete={onImportComplete}
                existingColumns={columns}
                workspaceId={workspaceId}
                tableId={tableId}
            />
        </div>
    );
}

