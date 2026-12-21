import { Button } from '@repo/design-system/components/ui/button';
import { Plus, Lock } from 'lucide-react';
import { useBilling } from '@/store/hooks/useBilling';
import { useBillingEnabled } from '@/providers/CapabilitiesProvider';
import { useRouter } from 'next/navigation';

export interface OutgoingWebhooksTabProps {
  onCreateNew: () => void;
}

export const OutgoingWebhooksTab = ({ onCreateNew }: OutgoingWebhooksTabProps) => {
  const { subscription } = useBilling();
  const billing = useBillingEnabled();
  const router = useRouter();

  // Check if outgoing webhooks are disabled (one_way sync or webhooks not enabled)
  const isOutgoingWebhooksDisabled =
    billing &&
    (!subscription?.entitlements?.webhooksEnabled ||
    subscription?.entitlements?.crmSyncDirection === 'one_way');

  const upgradeMessage = !subscription?.entitlements?.webhooksEnabled
    ? 'Webhooks are not available on your current plan'
    : 'Outgoing webhooks require two-way sync. Upgrade your plan to enable this feature.';

  const handleUpgradeClick = () => {
    router.push('/settings/billing');
  };

  if (isOutgoingWebhooksDisabled) {
    return (
      <div className="flex flex-col gap-4">
        <div className='flex items-center justify-between'>
          <h2 className='font-semibold text-base leading-[145%]' style={{ color: 'var(--foreground)' }}>
            Outgoing Webhooks
          </h2>
          <Button
            size="sm"
            className='flex items-center gap-0.5 rounded-md px-1 py-1 pr-2'
            disabled
          >
            <Plus className='h-5 w-5 text-white' />
            <span className='font-semibold text-sm text-white leading-[145%]'>Create new</span>
          </Button>
        </div>

        {/* Blurred Content with Upgrade Overlay */}
        <div className="relative rounded-lg border overflow-hidden" style={{ borderColor: 'var(--border)' }}>
          {/* Blurred Content */}
          <div className="blur-md pointer-events-none select-none bg-background p-6 rounded-lg">
            <p className="text-sm" style={{ color: 'var(--muted-foreground)' }}>
              No outgoing webhooks configured yet.
            </p>
            <div className="mt-4 h-32 bg-muted rounded-lg"></div>
          </div>

          {/* Upgrade Overlay */}
          <div className="absolute inset-0 flex flex-col items-center justify-center bg-background/35 backdrop-blur-sm rounded-lg">
            <div className="flex flex-col items-center gap-3 text-center">
              <div className="flex h-12 w-12 items-center justify-center rounded-full bg-accent">
                <Lock className="h-6 w-6 text-primary" />
              </div>
              <div>
                <p className="font-medium text-sm" style={{ color: 'var(--foreground)' }}>
                  Upgrade to Unlock
                </p>
                <p className="text-xs mt-1" style={{ color: 'var(--muted-foreground)' }}>
                  Enable outgoing webhooks with two-way sync
                </p>
              </div>
              <Button
                size="sm"
                onClick={handleUpgradeClick}
                className='mt-3'
              >
                Upgrade to Unlock Outgoing Webhooks
              </Button>
            </div>
          </div>
        </div>
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-4">
      <div className='flex items-center justify-between'>
        <h2 className='font-semibold text-base leading-[145%]' style={{ color: 'var(--foreground)' }}>
          Outgoing Webhooks
        </h2>
        <Button
          size="sm"
          className='flex items-center gap-0.5 rounded-md px-1 py-1 pr-2'
          onClick={onCreateNew}
        >
          <Plus className='h-5 w-5 text-white' />
          <span className='font-semibold text-sm text-white leading-[145%]'>Create new</span>
        </Button>
      </div>
      <div className="flex flex-col gap-2">
        <p className="text-sm" style={{ color: 'var(--muted-foreground)' }}>No outgoing webhooks configured yet.</p>
      </div>
    </div>
  );
};

