import { Button } from '@repo/design-system/components/ui/button';
import { Plus } from 'lucide-react';
import { WebhookCard, type WebhookCardProps } from './WebhookCard';

export interface IncomingWebhooksTabProps {
  webhooks: WebhookCardProps[];
  onCreateNew: () => void;
}

export const IncomingWebhooksTab = ({ webhooks, onCreateNew }: IncomingWebhooksTabProps) => (
  <div className="flex flex-col gap-4">
    <div className='flex items-center justify-between'>
      <h2 className='font-semibold text-base leading-[145%]' style={{ color: 'var(--foreground)' }}>
        Incoming webhooks
      </h2>
      <Button
        size="sm"
        className='flex items-center gap-0.5 rounded-md px-1 py-1 pr-2'
        style={{ backgroundColor: 'var(--primary)' }}
        onClick={onCreateNew}
      >
        <Plus className='h-5 w-5 text-white' />
        <span className='font-semibold text-sm text-white leading-[145%]'>Create new</span>
      </Button>
    </div>
    <div className="flex flex-col gap-2">
      {webhooks.map((webhook, index) => (
        <WebhookCard key={index} {...webhook} />
      ))}
    </div>
  </div>
);

