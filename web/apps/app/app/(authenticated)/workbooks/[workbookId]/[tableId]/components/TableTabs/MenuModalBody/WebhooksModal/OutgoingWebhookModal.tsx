'use client';

import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@repo/design-system/components/ui/dialog';
import { useState, useEffect, useCallback } from 'react';
import { OutgoingWebhookForm } from './OutgoingWebhookForm';
import { useWebhooksApi } from '@/services/webhooksApi';
import { useWorkspaceTablesApi } from '@/services/workspaceTablesApi';
import { useActiveWorkspace } from '@/hooks/useActiveWorkspace';
import type { WebhookConfig, TableColumn } from '@/services/types';
import { Loader2 } from 'lucide-react';
import { useParams } from 'next/navigation';

export interface OutgoingWebhookModalProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  tableName?: string;
  tableId: string;
  workspaceId?: string;
  onWebhookCreated?: () => void;
  /** When editing an existing outgoing webhook, pass its config id to preload config. */
  webhookConfigId?: string | null;
  /** Column id when editing from a column — used to pick which column's webhookConfigId to load. */
  columnId?: string | null;
}

export const OutgoingWebhookModal = ({
  open,
  onOpenChange,
  tableName = 'Table Name',
  tableId,
  workspaceId: workspaceIdProp,
  onWebhookCreated,
  webhookConfigId,
  columnId,
}: OutgoingWebhookModalProps) => {
  const params = useParams();
  const resolvedTableId = tableId || (params.tableId as string);
  const [outgoingWebhookColumn, setOutgoingWebhookColumn] = useState<TableColumn | null>(null);
  const [outgoingWebhookConfig, setOutgoingWebhookConfig] = useState<WebhookConfig | null>(null);
  const [outgoingTableColumns, setOutgoingTableColumns] = useState<TableColumn[] | null>(null);
  const [isLoadingOutgoingWebhook, setIsLoadingOutgoingWebhook] = useState(false);
  const [outgoingWebhookError, setOutgoingWebhookError] = useState<string | null>(null);
  const [preloadedConfig, setPreloadedConfig] = useState<WebhookConfig | null>(null);

  const { getWebhookConfig, isAuthReady } = useWebhooksApi();
  const { getWorkspaceTable, isAuthReady: isTableAuthReady } = useWorkspaceTablesApi();
  const activeWorkspace = useActiveWorkspace();
  const workspaceId = workspaceIdProp ?? activeWorkspace?.id;

  const handleClose = useCallback(() => {
    onOpenChange(false);
  }, [onOpenChange]);

  const fetchOutgoingWebhook = useCallback(async (options?: { forceRefetch?: boolean }) => {
    if (!isTableAuthReady || !isAuthReady || !resolvedTableId || typeof resolvedTableId !== 'string' || !workspaceId) {
      setOutgoingWebhookColumn(null);
      setOutgoingWebhookConfig(null);
      setOutgoingTableColumns(null);
      return;
    }

    setIsLoadingOutgoingWebhook(true);
    setOutgoingWebhookError(null);

    try {
      const tableResponse = await getWorkspaceTable(resolvedTableId);
      const columns = tableResponse.data.columns || [];
      setOutgoingTableColumns(columns);

      // When opening for "add another" (no webhookConfigId), go straight to create form
      if (!webhookConfigId) {
        setOutgoingWebhookColumn(null);
        setOutgoingWebhookConfig(null);
        return;
      }

      // When editing, pick the column by columnId (so we show the correct webhook when there are multiple outgoing)
      const targetColumn = columnId
        ? (columns.find((col: TableColumn) => col.id === columnId) as TableColumn | undefined)
        : columns.find(
          (col: TableColumn) => col.webhookConfigId === webhookConfigId
        ) ?? columns.find(
          (col: TableColumn) => col.columnType === 'out' && col.webhookConfigId
        );

      if (targetColumn?.webhookConfigId) {
        setOutgoingWebhookColumn(targetColumn);

        // Only use preloaded config if we're not forcing a refetch (i.e., initial load)
        if (
          !options?.forceRefetch &&
          preloadedConfig &&
          preloadedConfig.type === 'OUTGOING' &&
          targetColumn.webhookConfigId === webhookConfigId
        ) {
          setOutgoingWebhookConfig(preloadedConfig);
        } else {
          try {
            const webhookResponse = await getWebhookConfig(targetColumn.webhookConfigId);
            setOutgoingWebhookConfig(webhookResponse.data);
          } catch (error) {
            console.error('[OutgoingWebhookModal] Failed to fetch outgoing webhook config:', error);
            setOutgoingWebhookError('Failed to load outgoing webhook configuration');
            setOutgoingWebhookConfig(null);
          }
        }
      } else {
        setOutgoingWebhookColumn(null);
        setOutgoingWebhookConfig(null);
      }
    } catch (error) {
      console.error('[OutgoingWebhookModal] Failed to fetch table columns:', error);
      setOutgoingWebhookError('Failed to load table columns');
      setOutgoingWebhookColumn(null);
      setOutgoingWebhookConfig(null);
      setOutgoingTableColumns(null);
    } finally {
      setIsLoadingOutgoingWebhook(false);
    }
  }, [isTableAuthReady, isAuthReady, resolvedTableId, workspaceId, webhookConfigId, columnId, preloadedConfig, getWebhookConfig, getWorkspaceTable]);

  const handleWebhookCreated = useCallback(async () => {
    onWebhookCreated?.();
  }, [onWebhookCreated]);

  // Preload config when opening with webhookConfigId (e.g. edit from column menu)
  useEffect(() => {
    if (!open || !webhookConfigId || !isAuthReady || !workspaceId) {
      setPreloadedConfig(null);
      return;
    }
    let cancelled = false;
    getWebhookConfig(webhookConfigId)
      .then((res) => {
        if (!cancelled && res.data?.type === 'OUTGOING') {
          setPreloadedConfig(res.data);
        } else {
          setPreloadedConfig(null);
        }
      })
      .catch(() => setPreloadedConfig(null));
    return () => {
      cancelled = true;
    };
  }, [open, webhookConfigId, isAuthReady, workspaceId]);

  // Fetch outgoing webhook when modal opens. If webhookConfigId is set, wait for preload so we can reuse config.
  useEffect(() => {
    if (!open) {
      setOutgoingWebhookColumn(null);
      setOutgoingWebhookConfig(null);
      setOutgoingTableColumns(null);
      setOutgoingWebhookError(null);
      return;
    }
    if (webhookConfigId && preloadedConfig === null) return;
    fetchOutgoingWebhook();
  }, [open, webhookConfigId, preloadedConfig]);

  if (!open) return null;

  // Compute whether we should show loading UI (during render, not via state)
  // This ensures loading UI shows IMMEDIATELY when modal opens in edit mode
  const shouldShowLoadingUI =
    !!webhookConfigId &&  // We're in edit mode (has a webhook ID to load)
    open &&               // Modal is open
    !outgoingWebhookConfig &&  // Data hasn't loaded yet
    !outgoingWebhookError;     // No error occurred

  // Early return with loading UI while fetching data in edit mode (prevents flickering)
  if (shouldShowLoadingUI) {
    const loadingContent = (
      <Dialog open={open} onOpenChange={onOpenChange}>
        <DialogContent outsideClose aria-describedby={undefined} className="flex h-[740px] flex-col gap-0 overflow-hidden p-0 sm:max-w-[800px]">
          <DialogHeader className="shrink-0 border-b px-4 pt-6 pb-4 pr-12">
            <div className="flex items-center gap-2">
              <DialogTitle className="text-lg">
                Outgoing Webhook — {tableName}
              </DialogTitle>
              <span className="px-2 py-1 text-xs font-medium bg-accent text-primary rounded-full">
                OUTGOING
              </span>
            </div>
        </DialogHeader>

          <div className="flex-1 flex items-center justify-center">
            <div className="flex flex-col items-center gap-2">
              <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
              <span className="text-sm text-muted-foreground">Loading webhook configuration...</span>
            </div>
          </div>
        </DialogContent>
      </Dialog>
    );
    return loadingContent;
  }

  const modalContent = (
    <Dialog open={open} onOpenChange={onOpenChange}>
        <DialogContent outsideClose aria-describedby={undefined} className="flex h-[740px] flex-col gap-0 overflow-hidden p-0 sm:max-w-[800px]">
        <DialogHeader className="shrink-0 border-b px-4 pt-6 pb-4 pr-12">
          <div className="flex items-center gap-2">
            <DialogTitle className="text-lg">
              Outgoing Webhook — {tableName}
            </DialogTitle>
            <span className="px-2 py-1 text-xs font-medium bg-accent text-primary rounded-full">
              OUTGOING
            </span>
          </div>
        </DialogHeader>

        <div className="flex-1 min-h-0 overflow-y-auto bg-background w-full">
          {isLoadingOutgoingWebhook ? (
            <div className="flex items-center justify-center h-full">
              <div className="flex flex-col items-center gap-2">
                <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
                <span className="text-sm text-muted-foreground">Loading outgoing webhook configuration...</span>
              </div>
            </div>
          ) : outgoingWebhookError ? (
            <div className="flex items-center justify-center h-full">
              <div className="flex flex-col items-center gap-2 px-4">
                <span className="text-sm text-destructive">{outgoingWebhookError}</span>
                <button
                  onClick={() => fetchOutgoingWebhook()}
                  className="text-sm text-primary hover:text-primary/80 underline"
                >
                  Retry
                </button>
              </div>
            </div>
          ) : outgoingWebhookConfig ? (
            <OutgoingWebhookForm
              tableId={resolvedTableId}
              workspaceId={workspaceId}
              onBack={handleClose}
              onWebhookCreated={handleWebhookCreated}
              webhookConfig={outgoingWebhookConfig}
              tableColumns={outgoingTableColumns}
            />
          ) : (
            <OutgoingWebhookForm
              tableId={resolvedTableId}
              workspaceId={workspaceId}
              onBack={handleClose}
              onWebhookCreated={handleWebhookCreated}
              tableColumns={outgoingTableColumns}
            />
          )}
        </div>
        </DialogContent>
      </Dialog>
  );

  return modalContent;
};
