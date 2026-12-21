/**
 * @deprecated This adapter is no longer used. 
 * AG Grid now uses native editing with AGCellRenderer for display.
 * See AGCellRenderer.tsx for the new implementation.
 * 
 * EditableCell Adapter for AG Grid (Legacy)
 * 
 * Converts AG Grid cellRenderer params into a React Table CellContext-like object
 * that EditableCell can consume without modification.
 */

import React from 'react';
import { EditableCell } from './EditableCell';
import { TableRowData } from '@/services/types';

/**
 * Mock CellContext object structure that matches React Table's API
 * This allows EditableCell to work with both React Table and AG Grid
 */
interface AdaptedCellContext<T> {
    getValue: () => any;
    row: {
        original: T;
        index: number;
        getIsSelected: () => boolean;
    };
    column?: {
        id: string;
    };
}

/**
 * Creates an adapted cell context from AG Grid cellRenderer params
 */
function createAdaptedCellContext<T extends { id: string }>(
    params: any
): AdaptedCellContext<T> {
    return {
        getValue: () => params.value,
        row: {
            original: params.data as T,
            index: params.rowIndex || 0,
            getIsSelected: () => params.node?.isSelected?.() || false,
        },
        column: {
            id: params.colDef?.field || '',
        },
    };
}

/**
 * AG Grid Cell Renderer component that wraps EditableCell
 * Pass this as the cellRenderer in your AG Grid colDef
 * 
 * @example
 * {
 *   field: 'columnId',
 *   cellRenderer: (params) => <EditableCellRenderer params={params} columnId="columnId" columnType="text" onUpdate={handleUpdate} />
 * }
 */
export function EditableCellRenderer(props: {
    params: any;
    columnId: string;
    columnType: string;
    onUpdate: (rowId: string, columnId: string, value: any) => Promise<void>;
    onRunCell?: (rowId: string, columnId: string) => void;
}) {
    const { params, columnId, columnType, onUpdate, onRunCell } = props;

    // Create adapted context from AG Grid params
    const adaptedContext = React.useMemo(
        () => createAdaptedCellContext<TableRowData>(params),
        [params]
    );

    return (
        <EditableCell
            cell={adaptedContext as any}
            columnId={columnId}
            columnType={columnType}
            onUpdate={onUpdate}
            onRunCell={onRunCell}
        />
    );
}

/**
 * Hook to create a cellRenderer factory for use in AG Grid column definitions
 * 
 * @example
 * const cellRendererFactory = useEditableCellRenderer(handleCellUpdate, handleRunCell);
 * 
 * // In column definition:
 * {
 *   field: 'myColumn',
 *   cellRenderer: (params) => cellRendererFactory(params, 'myColumn', 'text')
 * }
 */
export function useEditableCellRenderer(
    onUpdate: (rowId: string, columnId: string, value: any) => Promise<void>,
    onRunCell?: (rowId: string, columnId: string) => void
) {
    return React.useCallback(
        (params: any, columnId: string, columnType: string) => (
            <EditableCellRenderer
                params={params}
                columnId={columnId}
                columnType={columnType}
                onUpdate={onUpdate}
                onRunCell={onRunCell}
            />
        ),
        [onUpdate, onRunCell]
    );
}
