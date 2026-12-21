'use client';

import React, { useCallback, useMemo } from 'react';
import type { TableColumn, TableRowData } from '@/services/types';
import { AGDataTable } from '@/app/(authenticated)/workbooks/[workbookId]/[tableId]/components/TableTabs/AGDataTable';
import { AGCellRenderer, createValueGetter } from '@/app/(authenticated)/workbooks/[workbookId]/[tableId]/components/TableTabs/AGCellRenderer';
import { getColumnColors } from '@/app/(authenticated)/workbooks/[workbookId]/[tableId]/components/TableTabs/components/AGColumnHeader';
import { getHeaderIconInfoForColumn } from '@/app/(authenticated)/workbooks/[workbookId]/[tableId]/components/TableTabs/components/headerIcons';
import type { ColDef, IHeaderParams, ICellRendererParams } from 'ag-grid-community';

interface PreviewTableProps {
  columns: TableColumn[];
  data: TableRowData[];
  gridRef: React.Ref<React.ComponentRef<typeof AGDataTable>>;
}

/** Serial # header for preview: same look as main table, no checkbox or run button */
function PreviewSerialHeader() {
  return (
    <div className="flex h-full w-full items-center py-[7px] pr-2 pl-4">
      <span
        className="font-normal text-xs leading-[1.45] tracking-[-0.06px] text-foreground font-sans"
      >
        Serial #
      </span>
    </div>
  );
}

/** Serial # cell for preview: row number only, same font as main table */
function PreviewSerialCell(params: ICellRendererParams<TableRowData>) {
  const rowIndex = params.node?.rowIndex;
  const safeIndex = typeof rowIndex === 'number' && rowIndex >= 0 ? rowIndex + 1 : 0;
  return (
    <div className="flex h-full w-full items-center gap-3 pl-4">
      <span
        className="font-light text-sm leading-[1.2] text-foreground font-sans"
      >
        {safeIndex}
      </span>
    </div>
  );
}

/** Read-only column header: same colors and icon as main table, no dropdown or rename */
function PreviewColumnHeader(params: IHeaderParams & { tableColumn: TableColumn }) {
  const { tableColumn: column } = params;
  const colors = getColumnColors(column);
  const { icon, title } = getHeaderIconInfoForColumn(column);
  const displayName = column.displayName || column.columnName || column.id;
  return (
    <div
      className="flex h-full w-full items-center gap-2 py-[7px] pr-2 pl-4"
      style={{
        backgroundColor: colors.headerBg,
        borderRight: `1px solid ${colors.headerBorder}`,
        marginRight: '-1px',
      }}
    >
      <div className="flex min-w-0 flex-1 items-center gap-1">
        <span
          className="flex size-4 shrink-0 items-center justify-center"
          style={{ color: colors.iconColor }}
          title={title}
        >
          {icon}
        </span>
        <span
          className="flex-1 overflow-hidden truncate font-normal text-xs leading-[1.45] tracking-[-0.06px] font-sans"
          style={{ color: colors.textColor }}
          title={displayName}
        >
          {displayName}
        </span>
      </div>
    </div>
  );
}

/**
 * PreviewTable
 *
 * Read-only AG Grid that matches the main table look and feel: Serial # column,
 * colored headers with icons, same row/cell styling. No actionable UI (no
 * checkboxes, run buttons, header menus, or cell editing).
 */
export function PreviewTable({ columns, data, gridRef }: PreviewTableProps) {
  const handleScroll = useCallback(async () => {
    // No infinite scroll for preview (limited rows)
  }, []);

  const columnDefs = useMemo<ColDef<TableRowData>[]>(() => {
    const sorted = [...columns].sort((a, b) => (a.columnOrder ?? 0) - (b.columnOrder ?? 0));

    const serialColumnDef: ColDef<TableRowData> = {
      headerName: 'Serial #',
      field: 'rowNumber',
      width: 140,
      minWidth: 140,
      maxWidth: 140,
      pinned: 'left',
      sortable: false,
      resizable: false,
      lockPosition: true,
      suppressPaste: true,
      suppressFillHandle: true,
      headerComponent: PreviewSerialHeader,
      cellRenderer: PreviewSerialCell,
    };

    const dataColumnDefs: ColDef<TableRowData>[] = sorted.map((column) => {
      const columnType = column.columnType || (column as { type?: string }).type || 'static';
      return {
        field: column.id,
        headerName: column.displayName || column.columnName || column.id,
        width: 219,
        minWidth: 150,
        sortable: false,
        resizable: true,
        filter: false,
        editable: false,
        wrapText: true,
        autoHeight: true,
        headerClass: 'ag-header-colored',
        headerComponent: PreviewColumnHeader,
        headerComponentParams: { tableColumn: column },
        valueGetter: createValueGetter(column.id),
        cellRenderer: (params: Record<string, unknown>) => (
          <AGCellRenderer
            {...params}
            columnId={column.id}
            columnType={columnType}
            dataSemanticType={column.dataSemanticType}

          />
        ),
      };
    });

    return [serialColumnDef, ...dataColumnDefs];
  }, [columns]);

  if (!columns?.length) {
    return (
      <div className="flex h-full items-center justify-center rounded-lg border border-dashed border-border bg-muted/40">
        <div className="text-center">
          <p
            className="text-sm font-medium text-foreground font-sans"
          >
            No columns configured
          </p>
          <p
            className="mt-1 text-xs text-muted-foreground font-sans"
          >
            Once this template has output columns, they will appear in the preview table here.
          </p>
        </div>
      </div>
    );
  }

  return (
    <div className="flex h-full w-full">
      <div className="flex-1 min-h-0 overflow-hidden">
        <AGDataTable
          ref={gridRef}
          columnDefs={columnDefs}
          data={data}
          handleScroll={handleScroll}
          enableRangeSelection={false}
        />
      </div>
    </div>
  );
}
