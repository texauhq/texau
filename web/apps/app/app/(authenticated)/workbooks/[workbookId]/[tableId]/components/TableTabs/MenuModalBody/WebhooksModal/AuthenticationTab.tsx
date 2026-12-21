import { useState, useEffect } from 'react';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@repo/design-system/components/ui/select';
import { Input } from '@repo/design-system/components/ui/input';
import { Button } from '@repo/design-system/components/ui/button';
import type { WebhookAuth, WebhookPreset } from '@/services/types';
import {
  DEFAULT_WEBHOOK_PRESETS,
  WEBHOOK_AUTH_OPTIONS,
  type WebhookAuthType,
  defaultHeaderForAuthType,
  normalizeWebhookAuthType,
  requiresWebhookSecret,
  webhookSecretError,
} from './webhookAuthUtils';

export interface AuthenticationTabProps {
  initialAuth?: WebhookAuth;
  presets?: readonly WebhookPreset[];
  onAuthChange?: (auth: WebhookAuth) => void;
  /** Called with false while the form holds a value the backend would reject. */
  onValidityChange?: (valid: boolean) => void;
}

export const AuthenticationTab = ({
  initialAuth,
  presets = DEFAULT_WEBHOOK_PRESETS,
  onAuthChange,
  onValidityChange,
}: AuthenticationTabProps = {}) => {
  const [authType, setAuthType] = useState<WebhookAuthType>(
    normalizeWebhookAuthType(initialAuth?.type)
  );
  // Only what the user typed. The stored secret is never sent back to the browser.
  const [secretToken, setSecretToken] = useState<string>('');
  const [customHeader, setCustomHeader] = useState<string>(initialAuth?.header ?? '');
  const [selectedPresetId, setSelectedPresetId] = useState<string | null>(null);

  useEffect(() => {
    setAuthType(normalizeWebhookAuthType(initialAuth?.type));
    setSecretToken('');
    setCustomHeader(initialAuth?.header ?? '');
    setSelectedPresetId(null);
  }, [initialAuth]);

  const selectedPreset = presets.find((p) => p.id === selectedPresetId) ?? null;

  const handleApplyPreset = (preset: WebhookPreset) => {
    setSelectedPresetId(preset.id);
    setAuthType(normalizeWebhookAuthType(preset.authType));
    setCustomHeader(preset.signatureHeader ?? '');
  };

  const initialNormalized = normalizeWebhookAuthType(initialAuth?.type);
  const secretStored =
    initialAuth?.secretSet === true &&
    requiresWebhookSecret(initialNormalized) &&
    initialNormalized === authType;
  const needsSecret = requiresWebhookSecret(authType);
  const typedError = secretToken ? webhookSecretError(secretToken) : null;
  const missingSecret = needsSecret && !secretToken && !secretStored;
  const error = typedError ?? (missingSecret ? 'Enter a secret of at least 16 characters.' : null);

  const trimmedHeader = customHeader.trim();
  const effectiveHeader = trimmedHeader || defaultHeaderForAuthType(authType);

  useEffect(() => {
    onAuthChange?.({
      type: authType,
      ...(needsSecret ? { header: trimmedHeader } : {}),
      ...(needsSecret && secretToken ? { secret: secretToken } : {}),
    });
  }, [authType, needsSecret, trimmedHeader, secretToken, onAuthChange]);

  const valid = error === null;
  useEffect(() => {
    onValidityChange?.(valid);
  }, [valid, onValidityChange]);

  return (
    <div className="flex flex-col gap-4">
      {presets.length > 0 && (
        <div className="flex flex-col gap-2">
          <span
            className="text-sm font-light leading-[120%]"
            style={{ color: 'var(--foreground)' }}
          >
            Vendor Presets
          </span>
          <div className="flex flex-wrap gap-1.5" role="group" aria-label="Vendor Presets">
            {presets.map((preset) => {
              const isSelected = selectedPresetId === preset.id;
              return (
                <Button
                  key={preset.id}
                  type="button"
                  size="sm"
                  variant={isSelected ? 'default' : 'outline'}
                  className="h-7 px-2.5 text-xs"
                  onClick={() => handleApplyPreset(preset)}
                >
                  {preset.name}
                </Button>
              );
            })}
          </div>
          {selectedPreset?.instructions && (
            <div className="rounded-md border border-border bg-muted/40 p-2.5 text-xs text-muted-foreground">
              <p className="font-medium text-foreground">{selectedPreset.name} setup</p>
              <p className="mt-1 whitespace-pre-line leading-relaxed">{selectedPreset.instructions}</p>
            </div>
          )}
        </div>
      )}

      <div className="flex flex-col gap-1">
        <label className="text-sm font-light leading-[120%]" style={{ color: 'var(--foreground)' }}>
          Authentication Type
        </label>
        <Select
          value={authType}
          onValueChange={(v) => {
            setAuthType(v as WebhookAuthType);
            setSelectedPresetId(null);
          }}
        >
          <SelectTrigger
            className="w-full rounded-md border px-2 py-1 h-auto gap-3 shadow-none [&_svg]:w-5 [&_svg]:h-5 [&_svg]:opacity-100 [&_svg]:text-muted-foreground [&_svg]:stroke-[1.5]"
            style={{ borderColor: 'var(--border)', backgroundColor: 'var(--background)' }}
          >
            <SelectValue
              className="text-sm font-light leading-[115%] flex-1"
              style={{ color: 'var(--foreground)' }}
            />
          </SelectTrigger>
          <SelectContent>
            {WEBHOOK_AUTH_OPTIONS.map((opt) => (
              <SelectItem key={opt.value} value={opt.value}>
                {opt.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>

      {needsSecret && (
        <>
          <div className="flex flex-col gap-1">
            <label
              htmlFor="webhook-header"
              className="text-sm font-light leading-[120%]"
              style={{ color: 'var(--foreground)' }}
            >
              Signature Header (optional)
            </label>
            <Input
              id="webhook-header"
              type="text"
              placeholder={defaultHeaderForAuthType(authType)}
              value={customHeader}
              onChange={(e) => setCustomHeader(e.target.value)}
              className="flex-1 text-sm font-light leading-[115%] outline-none bg-transparent"
            />
            <p className="text-xs text-muted-foreground">
              Leave blank to use <code>{defaultHeaderForAuthType(authType)}</code>.
            </p>
          </div>

          <div className="flex flex-col gap-1">
            <label
              htmlFor="webhook-secret"
              className="text-sm font-light leading-[120%]"
              style={{ color: 'var(--foreground)' }}
            >
              Secret Token
            </label>

            <Input
              id="webhook-secret"
              type="password"
              autoComplete="new-password"
              placeholder={
                secretStored
                  ? 'Secret is set. Type a new one to replace it.'
                  : 'At least 16 characters'
              }
              value={secretToken}
              onChange={(e) => setSecretToken(e.target.value)}
              aria-invalid={error !== null}
              className="flex-1 text-sm font-light leading-[115%] outline-none bg-transparent"
            />
            {secretStored && !secretToken ? (
              <p className="text-xs text-muted-foreground">Secret is set.</p>
            ) : null}
            {error ? (
              <p role="alert" className="text-xs text-destructive">
                {error}
              </p>
            ) : null}
            <p className="text-xs text-muted-foreground">
              The sender must send the secret or signature in the <code>{effectiveHeader}</code>{' '}
              header, for example <code>{effectiveHeader}: &lt;secret&gt;</code>.
            </p>
          </div>
        </>
      )}
    </div>
  );
};
