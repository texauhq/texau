import type { TableRowData } from '@/services/types';
import { getGridElement, type GridApi, type IRowNode } from 'ag-grid-community';

export const ROW_HISTORY_EVENT = 'texau:open-row-history';

export type RowHistoryTarget = {
  rowId: string;
  tableId?: string;
  rowNumber?: number;
  restoreFocus: () => void;
};

/** Open the row history dialog from anywhere (grid cell button, context menu) without a route change. */
export function openRowHistory(rowId: string, context?: Omit<RowHistoryTarget, 'rowId' | 'restoreFocus'> & {
  restoreFocus?: RowHistoryTarget['restoreFocus'];
}) {
  const opener = document.activeElement;
  const detail: RowHistoryTarget = {
    ...context,
    rowId,
    restoreFocus: context?.restoreFocus ?? (() => {
      if (opener instanceof HTMLElement) opener.focus({ preventScroll: true });
    }),
  };
  window.dispatchEvent(new CustomEvent(ROW_HISTORY_EVENT, { detail }));
}

export function openGridRowHistory(
  api: GridApi<TableRowData>,
  node: IRowNode<TableRowData>,
  colId: string,
  tableId?: string,
  opener?: HTMLElement,
) {
  const rowId = node.data?.id;
  if (!rowId) return;
  openRowHistory(rowId, {
    tableId,
    rowNumber: node.rowIndex === null ? undefined : node.rowIndex + 1,
    restoreFocus: () => {
      if (api.isDestroyed()) return;
      const rowIndex = api.getRowNode(rowId)?.rowIndex;
      if (rowIndex == null) return;
      if (opener?.isConnected && opener.closest('[row-id]')?.getAttribute('row-id') === rowId) {
        opener.focus({ preventScroll: true });
        if (document.activeElement === opener) return;
      }
      const column = api.getColumn(colId);
      if (!column?.isVisible()) return;
      api.ensureIndexVisible(rowIndex);
      api.ensureColumnVisible(column);
      const grid = getGridElement(api);
      const selector = `.ag-row[row-id="${CSS.escape(rowId)}"] .ag-cell[col-id="${CSS.escape(colId)}"]`;
      // Scrolling can mount a new cell after the dialog's close callback runs.
      const focusCell = (framesLeft: number) => {
        if (api.isDestroyed()) return;
        const active = document.activeElement;
        if (active !== document.body && !active?.matches('.ag-tab-guard')) return;
        const index = api.getRowNode(rowId)?.rowIndex;
        if (index == null || !column.isVisible()) return;
        const cell = grid?.querySelector<HTMLElement>(selector);
        if (cell) {
          api.setFocusedCell(index, column);
          cell.focus({ preventScroll: true });
        } else if (framesLeft > 0) {
          requestAnimationFrame(() => focusCell(framesLeft - 1));
        }
      };
      requestAnimationFrame(() => focusCell(3));
    },
  });
}
