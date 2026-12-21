'use client';

import { useState, useCallback, useRef, useEffect } from 'react';
import type { TableColumn, TableRowData } from '@/services/types';

interface UseTableSimulationOptions {
    columns: TableColumn[];
    currentData: TableRowData[];
    previewData: TableRowData[]; // Full preview data with all columns filled
    onDataUpdate: (data: TableRowData[]) => void;
    onComplete: () => void;
    /** Called when a new simulation column becomes active */
    onColumnActivated?: (columnId: string) => void;
}

interface UseTableSimulationReturn {
    isSimulating: boolean;
    startSimulation: () => void;
    stopSimulation: () => void;
}

/**
 * Hook to manage table simulation state and execution
 * Simulates filling processor columns column-by-column with 500ms delays
 */
export function useTableSimulation({
    columns,
    currentData,
    previewData,
    onDataUpdate,
    onComplete,
    onColumnActivated,
}: UseTableSimulationOptions): UseTableSimulationReturn {
    const [isSimulating, setIsSimulating] = useState(false);
    const simulationTimeoutRef = useRef<NodeJS.Timeout | null>(null);
    const currentColumnIndexRef = useRef<number>(0);
    const dataRef = useRef<TableRowData[]>(currentData);

    // Keep dataRef in sync with currentData
    dataRef.current = currentData;

    // All non-input columns in left-to-right visual order.
    // Use columnOrder when available; undefined falls back to 0.
    const simulationColumns = columns
        .filter((col) => !(col.columnName ?? col.name ?? '').startsWith('input_'))
        .sort((a, b) => (a.columnOrder ?? 0) - (b.columnOrder ?? 0));

    /**
     * Update data with new values
     */
    const updateData = useCallback(
        (updater: (data: TableRowData[]) => TableRowData[]) => {
            const updatedData = updater(dataRef.current);
            dataRef.current = updatedData;
            onDataUpdate(updatedData);
        },
        [onDataUpdate]
    );

    /**
     * Start the simulation
     */
    const startSimulation = useCallback(() => {
        if (isSimulating || simulationColumns.length === 0) return;

        setIsSimulating(true);
        currentColumnIndexRef.current = 0;

        // Process columns one by one
        const processNextColumn = () => {
            if (currentColumnIndexRef.current >= simulationColumns.length) {
                // All columns processed
                // Safety sweep: ensure no processor cell remains in "processing" state.
                updateData((prevData) => {
                    return prevData.map((row) => {
                        const updatedRow = { ...row };

                        // Broader sweep: clear any remaining "processing" statuses on row cells.
                        // SerialCell determines "isRowProcessing" by scanning the row for any cell with status === 'processing',
                        // so we must guarantee we clear it even if some column is missing from processorColumns.
                        for (const [key, cell] of Object.entries(updatedRow as any)) {
                            if (
                                cell &&
                                typeof cell === 'object' &&
                                'status' in cell &&
                                (cell as any).status === 'processing'
                            ) {
                                (updatedRow as any)[key] = {
                                    ...(cell as any),
                                    value: (cell as any).value ?? null,
                                    status: 'completed',
                                    userErrorMessage: (cell as any).userErrorMessage ?? null,
                                };
                            }
                        }

                        return updatedRow;
                    });
                });
                setIsSimulating(false);
                onComplete();
                return;
            }

            const currentColumn = simulationColumns[currentColumnIndexRef.current];
            const columnId = currentColumn.id;
            const isStaticColumn = (currentColumn.columnType ?? currentColumn.type) === 'static';

            // Let parent (tutorial page) scroll the grid horizontally for this column.
            onColumnActivated?.(columnId);

            if (isStaticColumn) {
                // Fill static columns instantly (no processing badge)
                updateData((prevData) => {
                    return prevData.map((row) => {
                        const previewRow = previewData.find((pRow) => pRow.id === row.id);

                        const previewCellData = previewRow ? (previewRow as any)[columnId] : undefined;
                        const value =
                            previewCellData && typeof previewCellData === 'object' && 'value' in previewCellData
                                ? (previewCellData as any).value
                                : previewCellData !== undefined
                                    ? previewCellData
                                    : null;

                        return {
                            ...row,
                            [columnId]: {
                                value,
                                status: 'completed',
                                userErrorMessage: null,
                            },
                        };
                    });
                });

                simulationTimeoutRef.current = setTimeout(() => {
                    currentColumnIndexRef.current++;
                    processNextColumn();
                }, 0);

                return;
            }

            // Processor columns: set processing status, then fill after 500ms.
            updateData((prevData) => {
                return prevData.map((row) => {
                    const updatedRow = { ...row };
                    const currentCell = row[columnId];

                    if (currentCell && typeof currentCell === 'object' && 'status' in currentCell) {
                        updatedRow[columnId] = {
                            ...currentCell,
                            status: 'processing',
                        };
                    } else {
                        updatedRow[columnId] = {
                            value: null,
                            status: 'processing',
                            userErrorMessage: null,
                        };
                    }

                    return updatedRow;
                });
            });

            simulationTimeoutRef.current = setTimeout(() => {
                updateData((prevData) => {
                    return prevData.map((row) => {
                        const previewRow = previewData.find((pRow) => pRow.id === row.id);

                        const previewCellData = previewRow ? (previewRow as any)[columnId] : undefined;

                        const value =
                            previewCellData && typeof previewCellData === 'object' && 'value' in previewCellData
                                ? (previewCellData as any).value
                                : previewCellData !== undefined
                                    ? previewCellData
                                    : null;

                        return {
                            ...row,
                            [columnId]: {
                                value,
                                status: 'completed',
                                userErrorMessage: null,
                            },
                        };
                    });
                });

                // Move to next column
                currentColumnIndexRef.current++;
                processNextColumn();
            }, 500);
        };

        // Start processing
        processNextColumn();
    }, [
        isSimulating,
        simulationColumns,
        previewData,
        updateData,
        onComplete,
        onColumnActivated,
    ]);

    /**
     * Stop the simulation
     */
    const stopSimulation = useCallback(() => {
        if (simulationTimeoutRef.current) {
            clearTimeout(simulationTimeoutRef.current);
            simulationTimeoutRef.current = null;
        }
        setIsSimulating(false);
        currentColumnIndexRef.current = 0;
    }, []);

    // Cleanup on unmount
    useEffect(() => {
        return () => {
            if (simulationTimeoutRef.current) {
                clearTimeout(simulationTimeoutRef.current);
            }
        };
    }, []);

    return {
        isSimulating,
        startSimulation,
        stopSimulation,
    };
}

