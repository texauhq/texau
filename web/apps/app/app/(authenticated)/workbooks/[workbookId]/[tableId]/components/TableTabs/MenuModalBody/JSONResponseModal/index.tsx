'use client';

import { useCallback, useMemo } from 'react';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@repo/design-system/components/ui/dialog';
import { JSONTreeView } from '../WebhooksModal/JSONTreeView';
import { useWorkspaceTablesApi } from '@/services/workspaceTablesApi';
import type { TableColumn } from '@/services/types';
import { toast } from '@repo/design-system/components/ui/sonner';
import { Button } from '@repo/design-system/components/ui/button';

export interface ResponseSummary {
    value?: string;
    status?: string;
    provider: string;
    credits?: number;
    finishedAt?: string;
    onRerun?: () => void;
}

export interface JSONResponseModalProps {
    summary?: ResponseSummary;
    open: boolean;
    onOpenChange: (open: boolean) => void;
    jsonData: object | null;
    tableId?: string;
    existingColumns?: TableColumn[];
    onColumnCreated?: (createdColumnId?: string) => void;
    makeDerivedColumn?: boolean;
    showExistingMapping?: boolean;
    sourceColumnId?: string;
    sourceColumnOrder?: number;
}

function buildDerivedFormula(jsonPath: string, sourceColumnId?: string): string {
    const normalizedPath = jsonPath.replace(/\[(\d+)\]/g, '.$1').replace(/^\./, '');
    return sourceColumnId ? `{{${sourceColumnId}}}.${normalizedPath}` : jsonPath;
}

export const JSONResponseModal = ({
    open,
    onOpenChange,
    jsonData,
    summary,
    tableId,
    existingColumns = [],
    onColumnCreated,
    makeDerivedColumn = true,
    showExistingMapping = false,
    sourceColumnId,
    sourceColumnOrder,
}: JSONResponseModalProps) => {
    const { createColumn, updateColumn, isAuthReady } = useWorkspaceTablesApi();
    const derivedExistingColumns = useMemo(
        () => existingColumns.filter((col) => col.columnType === 'derived'),
        [existingColumns]
    );

    // Handle creating a new column from JSON path
    const handleAddColumn = useCallback(
        async (jsonPath: string, displayName: string) => {
            if (!tableId || !isAuthReady) {
                toast.error('Unable to create column at this time');
                return;
            }

            try {
                if (makeDerivedColumn) {
                    if (!sourceColumnId) {
                        toast.error('Source column is required to create a derived column');
                        return;
                    }
                    const timestamp = Date.now();
                    const random = Math.floor(Math.random() * 1000);
                    const systemColumnName = `formula_${timestamp}_${random}`;
                    // Convert bracket notation to dot notation for backend: [0] -> .0, then strip leading dot
                    const formula = buildDerivedFormula(jsonPath, sourceColumnId);

                    const response = await createColumn(tableId, {
                        displayName,
                        columnName: systemColumnName,
                        columnType: 'derived',
                        dataType: 'text',
                        ...(sourceColumnOrder != null ? { columnOrder: sourceColumnOrder } : {}),
                        derivedConfig: { formula },
                    });
                    toast.success(`Column "${displayName}" created successfully`);
                    onColumnCreated?.(response.data.id);
                } else {
                    const response = await createColumn(tableId, {
                        columnName: displayName,
                        displayName,
                        dataType: 'text',
                        columnType: 'static',
                        ...(sourceColumnOrder != null ? { columnOrder: sourceColumnOrder } : {}),
                    });
                    toast.success(`Column "${displayName}" created successfully`);
                    onColumnCreated?.(response.data.id);
                }
            } catch (error) {
                console.error('Failed to create column:', error);
                toast.error('Failed to create column');
            }
        },
        [
            tableId,
            isAuthReady,
            createColumn,
            onColumnCreated,
            makeDerivedColumn,
            sourceColumnId,
            sourceColumnOrder,
        ]
    );

    // Handle mapping to an existing column
    const handleMapToExisting = useCallback(async (jsonPath: string, columnName: string) => {
        if (!tableId || !isAuthReady) {
            toast.error('Unable to map column at this time');
            return;
        }

        if (!sourceColumnId) {
            toast.error('Source column is required to map to a derived column');
            return;
        }

        try {
            // Find the column by name
            const column = existingColumns.find(
                (col) =>
                    col.displayName === columnName ||
                    col.columnName === columnName ||
                    col.name === columnName
            );

            if (!column) {
                toast.error('Column not found');
                return;
            }
            if (column.columnType !== 'derived') {
                toast.error('Only derived columns can be mapped to a JSON path');
                return;
            }

            // Update the column with the JSON path mapping
            await updateColumn(tableId, column.id, {
                derivedConfig: {
                    formula: buildDerivedFormula(jsonPath, sourceColumnId),
                },
            } as any); // Type assertion needed as derivedConfig is not in CreateColumnRequest interface yet
            toast.success(`Mapped to column "${columnName}"`);
            onColumnCreated?.();
        } catch (error) {
            console.error('Failed to map column:', error);
            toast.error('Failed to map column');
        }
    }, [tableId, isAuthReady, existingColumns, updateColumn, onColumnCreated, sourceColumnId]);

    return (
        <Dialog open={open} onOpenChange={onOpenChange}>
            <DialogContent
                outsideClose
                aria-describedby={undefined}
                className="flex h-[600px] flex-col gap-0 overflow-hidden p-0 sm:max-w-[800px]"
            >
                <DialogHeader className="shrink-0 border-b border-border px-4 pt-6 pb-4 pr-12">
                    <DialogTitle className="text-lg font-semibold text-foreground">
                        {summary ? 'Result' : 'Response Data'}
                    </DialogTitle>
                </DialogHeader>

                {/* Scrollable content area */}
                <div className="flex-1 min-h-0 overflow-y-auto bg-background w-full p-4">
                    {summary ? (
                        <div className="mb-4 rounded-lg border border-border bg-background p-4" data-testid="response-summary">
                            {summary.value ? (
                                <div className="flex items-center justify-between gap-2">
                                    <p className="min-w-0 break-all text-base text-foreground">{summary.value}</p>
                                    <Button
                                        type="button"
                                        variant="ghost"
                                        size="sm"
                                        className="shrink-0 text-primary"
                                        onClick={() => {
                                            void navigator.clipboard?.writeText(summary.value ?? '');
                                            toast.success('Copied');
                                        }}
                                    >
                                        Copy
                                    </Button>
                                </div>
                            ) : null}
                            <dl className="mt-3 grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-sm">
                                {summary.status ? (<><dt className="text-muted-foreground">Status</dt><dd>{summary.status}</dd></>) : null}
                                <dt className="text-muted-foreground">Provider</dt><dd>{summary.provider}</dd>
                                {summary.credits !== undefined ? (<><dt className="text-muted-foreground">Credits</dt><dd>{summary.credits}</dd></>) : null}
                                {summary.finishedAt ? (<><dt className="text-muted-foreground">Time</dt><dd>{summary.finishedAt}</dd></>) : null}
                            </dl>
                            {summary.onRerun ? (
                                <Button type="button" variant="outline" size="sm" className="mt-3" onClick={summary.onRerun}>
                                    Run again
                                </Button>
                            ) : null}
                        </div>
                    ) : null}
                    {jsonData ? (
                        <details open={!summary}>
                            <summary className="cursor-pointer text-sm text-muted-foreground">Raw response</summary>
                        <JSONTreeView
                            jsonData={jsonData}
                            onAddColumn={tableId ? handleAddColumn : undefined}
                            onMapToExisting={tableId ? handleMapToExisting : undefined}
                            existingColumns={derivedExistingColumns}
                            tableId={tableId}
                            showExistingMapping={showExistingMapping}
                        />
                        </details>
                    ) : (
                        <div className="flex h-full items-center justify-center">
                            <span className="text-sm text-muted-foreground">No data available</span>
                        </div>
                    )}
                </div>
            </DialogContent>
        </Dialog>
    );
};
