'use client';

import { useCallback, useState } from 'react';
import { Button } from '@repo/design-system/components/ui/button';
import { Input } from '@repo/design-system/components/ui/input';
import { Label } from '@repo/design-system/components/ui/label';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@repo/design-system/components/ui/select';
import { Textarea } from '@repo/design-system/components/ui/textarea';
import { toast } from '@repo/design-system/components/ui/sonner';
import { Zap, X } from 'lucide-react';
import { formatBodyAsJson, parseCurlCommand, type WebhookHttpMethod } from '../WebhooksModal/utils/curlParser';

interface HttpColumnRequestSectionProps {
  method: WebhookHttpMethod;
  url: string;
  timeout: number;
  rateLimitPerMinute: number;
  onRateLimitPerMinuteChange: (value: number) => void;
  errors: { method?: string; url?: string; timeout?: string; rateLimit?: string };
  methodOptions: WebhookHttpMethod[];
  onMethodChange: (method: WebhookHttpMethod) => void;
  onUrlChange: (url: string) => void;
  onTimeoutChange: (timeout: number) => void;
  onBodyJsonChange: (body: string) => void;
  onHeadersChange: (headers: Record<string, string>) => void;
}

export const HttpColumnRequestSection = ({
  method,
  url,
  timeout,
  rateLimitPerMinute,
  onRateLimitPerMinuteChange,
  errors,
  methodOptions,
  onMethodChange,
  onUrlChange,
  onTimeoutChange,
  onBodyJsonChange,
  onHeadersChange,
}: HttpColumnRequestSectionProps) => {
  const [showCurlPanel, setShowCurlPanel] = useState(false);
  const [curlCommand, setCurlCommand] = useState('');

  const handleParseCurl = useCallback(() => {
    if (!curlCommand.trim()) {
      toast.error('Please paste a cURL command first');
      return;
    }

    const parsed = parseCurlCommand(curlCommand);
    if (!parsed.success) {
      toast.error(parsed.error || 'Failed to parse cURL command');
      return;
    }

    onMethodChange(parsed.method);
    onUrlChange(parsed.url);
    onHeadersChange(parsed.headers);
    onBodyJsonChange(formatBodyAsJson(parsed.body));
    setShowCurlPanel(false);
    setCurlCommand('');

    toast.success('cURL command parsed successfully');
  }, [curlCommand, onMethodChange, onUrlChange, onHeadersChange, onBodyJsonChange]);

  return (
    <>
      <div className="space-y-1.5">
        <div className="flex items-center justify-between">
          <Label className="text-xs" htmlFor="http-column-method">Request</Label>
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="h-7 text-xs"
            onClick={() => setShowCurlPanel((prev) => !prev)}
          >
            <Zap className="h-3.5 w-3.5" />
            <span>Paste cURL</span>
          </Button>
        </div>
        <div className="flex items-start gap-2">
          <Select
            value={method}
            onValueChange={(value) => onMethodChange(value as WebhookHttpMethod)}
          >
            <SelectTrigger id="http-column-method" aria-label="HTTP method" className="h-9 w-[110px] shrink-0 text-xs">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {methodOptions.map((m) => (
                <SelectItem key={m} value={m}>
                  {m}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>

          <div className="min-w-0 flex-1">
            <Input
              id="http-column-url"
              aria-label="URL"
              value={url}
              onChange={(e) => onUrlChange(e.target.value)}
              placeholder="https://api.example.com/endpoint"
              className={errors.url ? 'border-destructive' : ''}
            />
            {errors.url && (
              <p className="mt-1 text-xs text-destructive">{errors.url}</p>
            )}
          </div>
        </div>
      </div>

      <div className="w-40 space-y-1.5">
        <Label className="text-xs" htmlFor="http-column-timeout">Timeout (seconds)</Label>
        <Input
          id="http-column-timeout"
          type="number"
          min={1}
          value={Number.isNaN(timeout) ? '' : timeout}
          onChange={(e) => onTimeoutChange(Number(e.target.value) || 0)}
          className={errors.timeout ? 'border-destructive' : ''}
        />
        {errors.timeout && (
          <p className="mt-1 text-xs text-destructive">{errors.timeout}</p>
        )}
      </div>

      <div className="w-64 space-y-1.5">
        <Label className="text-xs" htmlFor="http-column-rate-limit">Rate limit (per minute)</Label>
        <Input
          id="http-column-rate-limit"
          type="number"
          min={1}
          max={600}
          placeholder="60"
          value={Number.isNaN(rateLimitPerMinute) ? '' : rateLimitPerMinute}
          onChange={(e) =>
            // Empty input stays empty (NaN) so it is not silently saved as the default.
            onRateLimitPerMinuteChange(e.target.value === '' ? Number.NaN : Number(e.target.value))
          }
          className={errors.rateLimit ? 'border-destructive' : ''}
        />
        {errors.rateLimit && (
          <p className="mt-1 text-xs text-destructive">{errors.rateLimit}</p>
        )}
      </div>

      {showCurlPanel && (
        <div
          className="flex flex-col gap-3 rounded-lg border p-3"
          style={{
            borderColor: 'var(--border)',
            boxShadow: '0 1px 2px 0 rgba(16, 24, 40, 0.05)',
          }}
        >
          <div className="flex items-center justify-between gap-3">
            <h3 className="text-sm font-semibold text-foreground">
              Paste cURL (auto-fill URL, headers & body)
            </h3>
            <button
              type="button"
              className="p-1 rounded-md hover:bg-muted transition-colors"
              onClick={() => setShowCurlPanel(false)}
              aria-label="Close cURL panel"
            >
              <X className="h-4 w-4 text-muted-foreground" />
            </button>
          </div>

          <Textarea
            rows={4}
            value={curlCommand}
            onChange={(e) => setCurlCommand(e.target.value)}
            placeholder='curl -X POST https://your-app.com/webhooks/incoming \
  -H "Authorization: Bearer 9f2a1c7b-45de-4c91-a12e-ef8710c3b4aa"\
  -H "Content-Type: application/json" \
  -d &apos;{
    "name": "Ava Martinez",
    "email": "ava.martinez@example.com",
    "amount": 1250
  }&apos;'
            className="font-mono text-sm"
          />

          <div className="flex items-center justify-between">
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => {
                setShowCurlPanel(false);
                setCurlCommand('');
              }}
            >
              Cancel
            </Button>
            <Button
              type="button"
              size="sm"
              onClick={handleParseCurl}
            >
              Parse cURL
            </Button>
          </div>
        </div>
      )}
    </>
  );
};
