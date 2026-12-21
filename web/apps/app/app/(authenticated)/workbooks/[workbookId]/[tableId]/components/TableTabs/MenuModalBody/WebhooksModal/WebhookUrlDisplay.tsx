import { useState, useCallback, useEffect } from 'react';
import { Copy } from 'lucide-react';
import { Input } from '@repo/design-system/components/ui/input';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@repo/design-system/components/ui/select';
import { Switch } from '@repo/design-system/components/ui/switch';
import { toast } from '@repo/design-system/components/ui/sonner';
import { textStyles } from '@repo/design-system/lib/colors';
import { cn } from '@repo/design-system/lib/utils';
import { webhookBaseUrl } from '@/lib/publicUrls';
import { useWebhooksApi } from '@/services/webhooksApi';
import type { WebhookConfig } from '@/services/types';

export interface WebhookUrlDisplayProps {
  slug?: string;
  webhookConfig?: WebhookConfig | null;
  onUpdate?: () => void;
  /** Matches FieldMappingTab's `compact` mode so labels share the same type scale in panel contexts */
  compact?: boolean;
}

export const WebhookUrlDisplay = ({ slug, webhookConfig, onUpdate, compact = false }: WebhookUrlDisplayProps) => {
  const [rowAction, setRowAction] = useState<string>('create-new');
  const [isActive, setIsActive] = useState(webhookConfig?.isActive ?? true);
  const [isSaving, setIsSaving] = useState(false);

  const { updateWebhookConfig } = useWebhooksApi();

  const baseUrl = webhookBaseUrl();
  const normalizedBaseUrl = baseUrl.replace(/\/$/, ''); // Remove trailing slash if present
  const webhookUrl = slug ? `${normalizedBaseUrl}/${slug}` : '';

  // Sync isActive state with webhookConfig prop changes
  useEffect(() => {
    if (webhookConfig?.isActive !== undefined) {
      setIsActive(webhookConfig.isActive);
    }
  }, [webhookConfig?.isActive]);

  const handleToggleActive = useCallback(
    async (checked: boolean) => {
      if (!webhookConfig?.id) {
        return;
      }

      setIsSaving(true);
      try {
        await updateWebhookConfig(webhookConfig.id, {
          isActive: checked,
        });
        setIsActive(checked);
        toast.success(`Webhook ${checked ? 'activated' : 'paused'}`);
        onUpdate?.();
      } catch (error) {
        console.error('[WebhookUrlDisplay] Failed to update webhook status:', error);
        // API errors are automatically toasted by the API client
      } finally {
        setIsSaving(false);
      }
    },
    [webhookConfig?.id, updateWebhookConfig, onUpdate]
  );

  const handleCopy = async () => {
    if (!webhookUrl) return;
    try {
      await navigator.clipboard.writeText(webhookUrl);
      toast.success('Webhook URL copied to clipboard');
    } catch (error) {
      toast.error('Failed to copy URL');
    }
  };

  const labelClass = compact
    ? 'text-xs font-semibold uppercase tracking-wide text-muted-foreground'
    : 'text-base font-semibold leading-[145%] text-foreground';
  
  return (
    <div className="flex flex-col gap-2">
      <div className="flex items-center justify-between">
        <label className={labelClass}>
          Your Webhook URL
        </label>
        {webhookConfig && (
          <div className="flex items-center gap-3">
            <Switch
              checked={isActive}
              onCheckedChange={handleToggleActive}
              disabled={isSaving}
              aria-label="Webhook active"
            />
            <span
              className={cn(
                "font-light font-sans text-sm leading-[120%]",
                isActive ? textStyles.success : textStyles.body
              )}
            >
              {isActive ? 'Active' : 'Paused'}
            </span>
          </div>
        )}
      </div>

      <div className="flex items-center gap-2">
        <Input
          className="flex-1 text-sm font-light leading-[115%] outline-none bg-transparent"
          type="text"
          value={webhookUrl}
          readOnly
        />
        <button
          onClick={handleCopy}
          className="p-2 rounded-md hover:bg-muted transition-colors"
          aria-label="Copy webhook URL"
        >
          <Copy className="w-4 h-4 text-muted-foreground" />
        </button>
      </div>

      {/* <div className="flex flex-col gap-1">
        <label className="text-base  leading-[145%]" >
          Row Action
        </label>
        <Select value={rowAction} onValueChange={setRowAction}>
          <SelectTrigger
            className="w-full rounded-md border px-2 py-1 h-auto gap-3 shadow-none border-border bg-background [&_svg]:w-5 [&_svg]:h-5 [&_svg]:opacity-100 [&_svg]:text-muted-foreground [&_svg]:stroke-[1.5]"
          >
            <SelectValue
              className="text-sm font-light leading-[115%] flex-1 text-foreground"
            />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="create-new">Create new row</SelectItem>
            <SelectItem value="update-same">Update same row</SelectItem>
          </SelectContent>
        </Select>
      </div> */}

    </div>
  );
};

