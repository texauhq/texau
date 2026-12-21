import { Button } from '@repo/design-system/components/ui/button';
import { MoreVertical, Webhook } from 'lucide-react';

export interface WebhookCardProps {
  title: string;
  subtitle: string;
  lastTriggered: string;
  callCount: string;
  successRate: string;
  isActive: boolean;
}

export const WebhookCard = ({ title, subtitle, lastTriggered, callCount, successRate, isActive }: WebhookCardProps) => (
  <div className='flex flex-col gap-4 rounded-lg border p-4' style={{ borderColor: 'var(--border)' }}>
    <div className='flex items-start justify-between'>
      <div className="flex gap-3">
        <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-full" style={{ backgroundColor: 'color-mix(in srgb, var(--primary) 10%, transparent)' }}>
          <Webhook className='h-5 w-5' style={{ color: 'var(--foreground)' }} />
        </div>
        <div className="flex flex-col gap-1">
          <div className="flex flex-col">
            <span className='font-normal text-base leading-[145%]' style={{ color: 'var(--foreground)' }}>{title}</span>
            <span className='font-light text-sm leading-[120%]' style={{ color: 'var(--foreground)' }}>{subtitle}</span>
          </div>
          <div className='flex items-start gap-1 font-light text-sm leading-[120%]' style={{ color: 'var(--muted-foreground)' }}>
            <span>{lastTriggered}</span>
            <span>•</span>
            <span>{callCount}</span>
            <span>•</span>
            <span>{successRate}</span>
          </div>
        </div>
      </div>
      <div className="flex items-center gap-1">
        <div className='rounded-md px-1.5 py-0.5 font-light text-sm leading-[120%]' style={{ backgroundColor: 'color-mix(in srgb, var(--success) 12%, transparent)', color: 'var(--success)' }}>
          {isActive ? 'Active' : 'Inactive'}
        </div>
        <Button type="button" variant="ghost" size="icon-sm">
          <MoreVertical className='h-5 w-5' style={{ color: 'var(--muted-foreground)' }} />
        </Button>
      </div>
    </div>
  </div>
);

