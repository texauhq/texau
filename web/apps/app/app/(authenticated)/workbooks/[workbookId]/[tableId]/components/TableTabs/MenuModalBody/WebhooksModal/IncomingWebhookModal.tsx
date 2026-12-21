'use client';

import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@repo/design-system/components/ui/dialog';
import { useState, useEffect, useCallback } from 'react';
import { WebhookConfigView } from './WebhookConfigView';
import { useWebhooksApi } from '@/services/webhooksApi';
import { useActiveWorkspace } from '@/hooks/useActiveWorkspace';
import type { WebhookConfig } from '@/services/types';
import { Loader2 } from 'lucide-react';

export interface IncomingWebhookModalProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  tableName?: string;
  webhookConfigId?: string | null;
  /** Column id when editing a webhook from a column — used to filter which config to show. */
  columnId?: string | null;
  onWebhookCreated?: () => void;
}

export const IncomingWebhookModal = ({
  open,
  onOpenChange,
  tableName = 'Table Name',
  webhookConfigId,
  columnId: _columnId,
  onWebhookCreated,
}: IncomingWebhookModalProps) => {
  const [webhookConfig, setWebhookConfig] = useState<WebhookConfig | null>(null);
  const [isLoadingWebhook, setIsLoadingWebhook] = useState(false);
  const [webhookError, setWebhookError] = useState<string | null>(null);

  const { getWebhookConfig, isAuthReady } = useWebhooksApi();
  const activeWorkspace = useActiveWorkspace();
  const workspaceId = activeWorkspace?.id;

  const handleClose = useCallback(() => {
    onOpenChange(false);
  }, [onOpenChange]);

  const fetchWebhookConfig = useCallback(async () => {
    if (!webhookConfigId || !isAuthReady || !workspaceId) {
      setWebhookConfig(null);
      return;
    }

    setIsLoadingWebhook(true);
    setWebhookError(null);
    try {
      const response = await getWebhookConfig(webhookConfigId);
      setWebhookConfig(response.data);
    } catch (error) {
      console.error('[IncomingWebhookModal] Failed to fetch webhook config:', error);
      setWebhookError('Failed to load webhook configuration');
      setWebhookConfig(null);
    } finally {
      setIsLoadingWebhook(false);
    }
  }, [webhookConfigId, isAuthReady, workspaceId]);

  useEffect(() => {
    if (open && webhookConfigId) {
      fetchWebhookConfig();
    } else if (!webhookConfigId) {
      setWebhookConfig(null);
      setWebhookError(null);
    }
  }, [open, webhookConfigId]);

  if (!open) return null;

  const modalContent = (
    <Dialog open={open} onOpenChange={onOpenChange}>
        <DialogContent outsideClose aria-describedby={undefined} className="flex h-[740px] flex-col gap-0 overflow-hidden p-0 sm:max-w-[800px]">
        <DialogHeader className="shrink-0 border-b px-4 pt-6 pb-4 pr-12">
          <div className="flex items-center gap-2">
            <DialogTitle className="text-lg">
              Incoming webhook — {tableName}
            </DialogTitle>
            <span className="px-2 py-1 text-xs font-medium bg-accent text-primary rounded-full">
              INCOMING
            </span>
          </div>
        </DialogHeader>

        <div className="flex-1 min-h-0 overflow-y-auto bg-background w-full">
          {isLoadingWebhook ? (
            <div className="flex items-center justify-center h-full">
              <div className="flex flex-col items-center gap-2">
                <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
                <span className="text-sm text-muted-foreground">Loading webhook configuration...</span>
              </div>
            </div>
          ) : webhookError ? (
            <div className="flex items-center justify-center h-full">
              <div className="flex flex-col items-center gap-2 px-4">
                <span className="text-sm text-destructive">{webhookError}</span>
                <button
                  onClick={fetchWebhookConfig}
                  className="text-sm text-primary hover:text-primary/80 underline"
                >
                  Retry
                </button>
              </div>
            </div>
          ) : (
            <WebhookConfigView
              onBack={handleClose}
              webhookConfig={webhookConfig}
              workspaceId={workspaceId}
              webhookId={webhookConfigId}
              onWebhookCreated={onWebhookCreated}
            />
          )}
        </div>
        </DialogContent>
      </Dialog>
  );

  return modalContent;
};
