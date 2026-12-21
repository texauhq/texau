'use client';

import type { WebhookConfig } from '@/services/types';
import { useWebhooksApi } from '@/services/webhooksApi';
import { Button } from '@repo/design-system/components/ui/button';
import { Loader2 } from 'lucide-react';
import { useEffect, useState } from 'react';
import { OutgoingWebhookForm } from './OutgoingWebhookForm';
import { WebhookConfigView } from './WebhookConfigView';

export interface WebhookEditPanelContentProps {
  webhookConfigId: string;
  tableId: string;
  workspaceId?: string;
  onClose: () => void;
  onWebhookUpdated?: () => void;
}

/**
 * Side-panel content for editing an existing webhook (column menu "Edit webhook").
 * Fetches the config, then renders the incoming or outgoing form — both forms
 * fetch their own table columns.
 */
export const WebhookEditPanelContent = ({
  webhookConfigId,
  tableId,
  workspaceId,
  onClose,
  onWebhookUpdated,
}: WebhookEditPanelContentProps) => {
  const { getWebhookConfig, isAuthReady } = useWebhooksApi();

  const [webhookConfig, setWebhookConfig] = useState<WebhookConfig | null>(
    null
  );
  const [isLoading, setIsLoading] = useState(true);
  const [loadError, setLoadError] = useState(false);
  const [retryToken, setRetryToken] = useState(0);

  // biome-ignore lint/correctness/useExhaustiveDependencies: retryToken intentionally re-triggers the fetch
  useEffect(() => {
    if (!isAuthReady || !webhookConfigId) return;

    let cancelled = false;
    setIsLoading(true);
    setLoadError(false);
    setWebhookConfig(null);
    getWebhookConfig(webhookConfigId)
      .then((res) => {
        if (!cancelled) setWebhookConfig(res.data ?? null);
      })
      .catch(() => {
        if (!cancelled) setLoadError(true);
      })
      .finally(() => {
        if (!cancelled) setIsLoading(false);
      });

    return () => {
      cancelled = true;
    };
  }, [webhookConfigId, isAuthReady, retryToken]);

  if (isLoading) {
    return (
      <div className="flex h-full items-center justify-center">
        <Loader2 className="h-5 w-5 animate-spin text-muted-foreground" />
      </div>
    );
  }

  if (loadError || !webhookConfig) {
    return (
      <div className="flex h-full flex-col items-center justify-center gap-3 p-8 text-center">
        <p className="text-muted-foreground text-sm">
          Failed to load webhook configuration.
        </p>
        <Button
          variant="outline"
          size="sm"
          onClick={() => setRetryToken((t) => t + 1)}
        >
          Retry
        </Button>
      </div>
    );
  }

  const isIncoming = webhookConfig.type === 'INCOMING';

  return (
    <div className="flex h-full flex-col">
      <div className="border-b px-4 py-3 pr-12">
        <h3 className="font-semibold text-sm">
          {isIncoming ? 'Edit incoming webhook' : 'Edit outgoing webhook'}
        </h3>
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto">
        {isIncoming ? (
          <WebhookConfigView
            onBack={onClose}
            webhookConfig={webhookConfig}
            workspaceId={workspaceId}
            webhookId={webhookConfigId}
            onWebhookCreated={onWebhookUpdated}
            onColumnCreated={onWebhookUpdated}
            panelMode
          />
        ) : (
          <OutgoingWebhookForm
            tableId={tableId}
            workspaceId={workspaceId}
            onBack={onClose}
            onWebhookCreated={onWebhookUpdated}
            webhookConfig={webhookConfig}
          />
        )}
      </div>
    </div>
  );
};
