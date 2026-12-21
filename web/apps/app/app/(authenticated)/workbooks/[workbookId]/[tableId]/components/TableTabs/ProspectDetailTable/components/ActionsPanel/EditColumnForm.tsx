'use client';

import type { TableColumn } from '@/services/types';
import type { FC } from 'react';
import { EditAiColumnPanelContent } from '../../../MenuModalBody/EditColumnModal/EditAiColumnPanelContent';
import { StaticColumnPanelContent } from '../../../MenuModalBody/EditColumnModal/StaticColumnPanelContent';
import { EditActionColumnPanelContent } from './shared';

/**
 * The edit form for one column: static, AI or action-backed. The Actions panel
 * and the flag-on enrichment panel both render it, so a column saves one way.
 */
export const EditColumnForm: FC<{
  tableId: string;
  column: TableColumn;
  tableColumns: TableColumn[];
  onClose: () => void;
  onSuccess: () => void;
  onPollTableRows?: (
    pollInterval: number,
    targetType: string,
    targetIds: string[],
    jobId?: string | string[]
  ) => void;
  /** Flag-on enrichment panel only. */
  onTry?: (columnId: string) => void;
  tryLabel?: string;
}> = ({
  tableId,
  column,
  tableColumns,
  onClose,
  onSuccess,
  onPollTableRows,
  onTry,
  tryLabel,
}) => {
  if (column.columnType === 'static') {
    return (
      <StaticColumnPanelContent
        tableId={tableId}
        column={column}
        onClose={onClose}
        onSuccess={onSuccess}
      />
    );
  }
  // AI columns are `processor` columns backed by a prompt config (no action_id), so they
  // can't use the action editor. Detect them the same way EditColumnModal does.
  const isAiColumn =
    column.columnType === 'processor' &&
    Boolean(
      column.processorConfig?.prompt_config ||
        column.processorConfig?.promptId ||
        column.processorConfig?.prompt_id ||
        column.processorConfig?.prompt_name
    );
  if (isAiColumn) {
    return (
      <EditAiColumnPanelContent
        tableId={tableId}
        column={column}
        onClose={onClose}
        onSuccess={onSuccess}
      />
    );
  }
  return (
    <EditActionColumnPanelContent
      tableId={tableId}
      column={column}
      tableColumns={tableColumns}
      onClose={onClose}
      onSuccess={onSuccess}
      onPollTableRows={onPollTableRows}
      onTry={onTry}
      tryLabel={tryLabel}
    />
  );
};
