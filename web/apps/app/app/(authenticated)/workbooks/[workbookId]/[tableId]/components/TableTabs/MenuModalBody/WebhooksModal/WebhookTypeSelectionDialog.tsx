'use client';

import {
  Dialog,
  DialogContent,
} from '@repo/design-system/components/ui/dialog';
import { Inbox, Send, Lock } from 'lucide-react';
import type { TableColumn } from '@/services/types';
import { useBilling } from '@/store/hooks/useBilling';
import { useBillingEnabled } from '@/providers/CapabilitiesProvider';
import { useRouter } from 'next/navigation';

export interface WebhookTypeSelectionDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSelectIncoming: () => void;
  onSelectOutgoing: () => void;
  tableName?: string;
  tableColumns?: TableColumn[];
}

export const WebhookTypeSelectionDialog = ({
  open,
  onOpenChange,
  onSelectIncoming,
  onSelectOutgoing,
  tableName = 'Table Name',
  tableColumns,
}: WebhookTypeSelectionDialogProps) => {
  const { subscription } = useBilling();
  const billing = useBillingEnabled();
  const router = useRouter();

  const hasIncomingWebhook = tableColumns?.some(
    (col) => col.webhookConfigId && col.columnType === 'datasource'
  );

  // Check if outgoing webhooks are disabled (one_way sync or webhooks not enabled)
  const isOutgoingWebhooksDisabled =
    billing &&
    (!subscription?.entitlements?.webhooksEnabled ||
    subscription?.entitlements?.crmSyncDirection === 'one_way');

  const handleSelectIncoming = () => {
    onOpenChange(false);
    onSelectIncoming();
  };

  const handleSelectOutgoing = () => {
    onOpenChange(false);
    onSelectOutgoing();
  };

  const handleUpgradeClick = (e: React.MouseEvent) => {
    e.stopPropagation();
    onOpenChange(false);
    router.push('/settings/billing');
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <div className="flex flex-col gap-4 py-2">
          <div>
            <h2 className="text-lg font-semibold" style={{ color: 'var(--foreground)' }}>
              Add webhook for {tableName}
            </h2>
            <p className="text-sm mt-1" style={{ color: 'var(--muted-foreground)' }}>
              Choose the type of webhook you want to set up.
            </p>
          </div>

          <div className="flex flex-col gap-3">
            <button
              type="button"
              onClick={hasIncomingWebhook ? undefined : handleSelectIncoming}
              disabled={hasIncomingWebhook}
              className={`flex items-start gap-3 p-4 rounded-lg border text-left transition-colors ${hasIncomingWebhook ? 'opacity-50 cursor-not-allowed' : 'hover:bg-muted'
                }`}
              style={{ borderColor: 'var(--border)' }}
            >
              <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-md bg-accent">
                <Inbox className="h-5 w-5 text-primary" />
              </div>
              <div className="flex-1 min-w-0">
                <div className="flex items-center gap-2">
                  <p className="font-medium text-sm" style={{ color: 'var(--foreground)' }}>
                    Incoming webhook
                  </p>
                  {hasIncomingWebhook && (
                    <span className="text-xs" style={{ color: 'var(--muted-foreground)' }}>
                      (Already configured)
                    </span>
                  )}
                </div>
                <p className="text-sm mt-0.5" style={{ color: 'var(--muted-foreground)' }}>
                  Receive data from external services into this table when they send requests to your webhook URL.
                </p>
              </div>
            </button>

            {isOutgoingWebhooksDisabled ? (
              <div
                className="relative flex items-start gap-3 p-4 rounded-lg border text-left overflow-hidden"
                style={{ borderColor: 'var(--border)' }}
              >
                {/* Blurred Content */}
                <div className="blur-md pointer-events-none select-none flex gap-3 flex-1">
                  <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-md bg-accent">
                    <Send className="h-5 w-5 text-primary" />
                  </div>
                  <div className="flex-1 min-w-0">
                    <p className="font-medium text-sm" style={{ color: 'var(--foreground)' }}>
                      Outgoing Webhook
                    </p>
                    <p className="text-sm mt-0.5" style={{ color: 'var(--muted-foreground)' }}>
                      Send data from this table to an external URL when rows are created or updated.
                    </p>
                  </div>
                </div>

                {/* Lock Overlay */}
                <div className="absolute inset-0 flex items-center justify-center rounded-lg bg-background/35 backdrop-blur-sm">
                  <div className="flex flex-col items-center gap-2">
                    <Lock className="h-5 w-5" style={{ color: 'var(--primary)' }} />
                    <button
                      type="button"
                      onClick={handleUpgradeClick}
                      className="text-xs font-semibold hover:opacity-70 transition-opacity"
                      style={{ color: 'var(--primary)' }}
                    >
                      Upgrade to unlock
                    </button>
                  </div>
                </div>
              </div>
            ) : (
              <button
                type="button"
                onClick={handleSelectOutgoing}
                className="flex items-start gap-3 p-4 rounded-lg border text-left transition-colors hover:bg-muted"
                style={{ borderColor: 'var(--border)' }}
              >
                <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-md bg-accent">
                  <Send className="h-5 w-5 text-primary" />
                </div>
                <div className="flex-1 min-w-0">
                  <p className="font-medium text-sm" style={{ color: 'var(--foreground)' }}>
                    Outgoing Webhook
                  </p>
                  <p className="text-sm mt-0.5" style={{ color: 'var(--muted-foreground)' }}>
                    Send data from this table to an external URL when rows are created or updated.
                  </p>
                </div>
              </button>
            )}
          </div>
        </div>
      </DialogContent>
    </Dialog>
  );
};
