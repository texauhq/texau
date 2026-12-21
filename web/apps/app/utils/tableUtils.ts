import type { TableColumn } from '@/services/types';

/**
 * Returns table columns that are available for selection in action/processor flows.
 * Excludes: datasource, out, and processor columns without prompt_id in processorConfig.
 */
export function getAvailableTableColumns(tableColumns: TableColumn[]): TableColumn[] {
    return tableColumns.filter((col) => {
        const type = col.columnType;
        if (type === 'datasource' || type === 'out') return false;
        if (type === 'processor') {
            return (
                typeof col.processorConfig === 'object' &&
                col.processorConfig !== null &&
                'prompt_id' in col.processorConfig
            );
        }
        return true;
    });
}
