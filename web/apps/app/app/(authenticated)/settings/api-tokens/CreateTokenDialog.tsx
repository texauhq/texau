'use client';

import {
  AGENT_SCOPES,
  type AgentScope,
  DAYS_DEFAULT,
  DAYS_MAX,
  DAYS_MIN,
  NAME_MAX,
  type TokenFormErrors,
  canGrant,
  scopeDenyReason,
  validateTokenForm,
} from '@/lib/agentTokens';
import { useBillingEnabled, useCapabilities } from '@/providers/CapabilitiesProvider';
import {
  type AgentToken,
  errorMessage,
  useAgentTokensApi,
} from '@/services/agentTokensApi';
import { Button } from '@repo/design-system/components/ui/button';
import { Checkbox } from '@repo/design-system/components/ui/checkbox';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@repo/design-system/components/ui/dialog';
import { Input } from '@repo/design-system/components/ui/input';
import { Label } from '@repo/design-system/components/ui/label';
import { type FormEvent, useId, useState } from 'react';

type CreateTokenDialogProps = {
  workspace: { id: string; name: string; role: string };
  onClose: () => void;
  // The token's metadata, and the plaintext token to show once. The caller
  // must keep the token in component state only.
  onCreated: (meta: AgentToken, token: string) => void;
};

function scopeLine(
  scope: AgentScope,
  label: string,
  billing: boolean,
  richApiRequired: boolean
) {
  if (scope === 'runs:execute') {
    if (!richApiRequired) {
      return `${label}. Runs use TexAu credits.`;
    }
    return billing
      ? `${label}. Runs spend credits.`
      : `${label}. Runs call your provider keys.`;
  }
  return `${label}.`;
}

export function CreateTokenDialog({
  workspace,
  onClose,
  onCreated,
}: CreateTokenDialogProps) {
  const { create } = useAgentTokensApi();
  const billing = useBillingEnabled();
  const { richApiRequired } = useCapabilities();
  const ids = useId();
  const [name, setName] = useState('');
  const [scopes, setScopes] = useState<AgentScope[]>(
    canGrant(workspace.role, 'tables:read') ? ['tables:read'] : []
  );
  const [days, setDays] = useState(String(DAYS_DEFAULT));
  const [errors, setErrors] = useState<TokenFormErrors>({});
  const [serverError, setServerError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const toggle = (scope: AgentScope, on: boolean) => {
    setScopes((current) => {
      const next = on
        ? [...current.filter((item) => item !== scope), scope]
        : current.filter((item) => item !== scope);
      // Backend order, so the request matches what the list shows later.
      return AGENT_SCOPES.map((item) => item.scope).filter((item) =>
        next.includes(item)
      );
    });
  };

  async function submit(event: FormEvent) {
    event.preventDefault();
    setServerError(null);
    const found = validateTokenForm({ name, scopes, days }, workspace.role);
    setErrors(found);
    if (Object.keys(found).length > 0) {
      const first = (['name', 'scopes', 'days'] as const).find(
        (key) => found[key]
      );
      if (first) {
        document.getElementById(`${ids}-${first}`)?.focus();
      }
      return;
    }
    setBusy(true);
    try {
      const created = await create({
        name: name.trim(),
        workspaceId: workspace.id,
        scopes,
        expiresInDays: Number(days.trim()),
      });
      const { token, ...meta } = created;
      onCreated(meta, token);
    } catch (error) {
      setServerError(
        errorMessage(error, 'The server did not answer. Try again.')
      );
      setBusy(false);
    }
  }

  const describe = (key: keyof TokenFormErrors, hint?: string) =>
    [hint, errors[key] ? `${ids}-${key}-error` : null]
      .filter(Boolean)
      .join(' ') || undefined;

  return (
    <Dialog open onOpenChange={(next) => (next ? null : onClose())}>
      <DialogContent outsideClose>
        <form onSubmit={submit} noValidate className="flex flex-col gap-4">
          <DialogHeader>
            <DialogTitle>Create a token</DialogTitle>
            <DialogDescription>
              You see the token once, right after you create it.
            </DialogDescription>
          </DialogHeader>

          <div className="flex flex-col gap-1.5">
            <Label htmlFor={`${ids}-name`}>Name</Label>
            <Input
              id={`${ids}-name`}
              value={name}
              autoFocus
              autoComplete="off"
              maxLength={NAME_MAX * 2}
              aria-invalid={errors.name ? true : undefined}
              aria-describedby={describe('name', `${ids}-name-hint`)}
              onChange={(event) => setName(event.target.value)}
            />
            <p
              id={`${ids}-name-hint`}
              className="text-muted-foreground text-xs"
            >
              Where you will use it, for example Claude Desktop. Up to{' '}
              {NAME_MAX} characters.
            </p>
            {errors.name ? (
              <p id={`${ids}-name-error`} className="text-destructive text-xs">
                {errors.name}
              </p>
            ) : null}
          </div>

          <div className="flex flex-col gap-1.5">
            <Label htmlFor={`${ids}-workspace`}>Workspace</Label>
            <Input
              id={`${ids}-workspace`}
              value={workspace.name}
              readOnly
              aria-describedby={`${ids}-workspace-hint`}
            />
            <p
              id={`${ids}-workspace-hint`}
              className="text-muted-foreground text-xs"
            >
              The token works only in this workspace. To use another one, switch
              workspace first.
            </p>
          </div>

          <fieldset
            id={`${ids}-scopes`}
            tabIndex={-1}
            className="flex flex-col gap-2 outline-none"
            aria-describedby={errors.scopes ? `${ids}-scopes-error` : undefined}
          >
            <legend className="mb-1 font-medium text-sm">Permissions</legend>
            {AGENT_SCOPES.map((item) => {
              const reason = scopeDenyReason(workspace.role, item.scope);
              const boxId = `${ids}-scope-${item.scope}`;
              const lineId = `${ids}-scope-${item.scope}-line`;
              return (
                <div key={item.scope} className="flex items-start gap-2">
                  <Checkbox
                    id={boxId}
                    className="mt-0.5"
                    checked={scopes.includes(item.scope)}
                    disabled={reason !== null || busy}
                    aria-describedby={lineId}
                    onCheckedChange={(value) =>
                      toggle(item.scope, value === true)
                    }
                  />
                  <div className="flex flex-col">
                    <Label htmlFor={boxId} className="font-normal">
                      <code className="font-mono text-xs">{item.scope}</code>
                    </Label>
                    <span id={lineId} className="text-muted-foreground text-xs">
                      {scopeLine(item.scope, item.label, billing, richApiRequired)}
                      {reason ? ` ${reason}` : ''}
                    </span>
                  </div>
                </div>
              );
            })}
            {errors.scopes ? (
              <p
                id={`${ids}-scopes-error`}
                className="text-destructive text-xs"
              >
                {errors.scopes}
              </p>
            ) : null}
          </fieldset>

          <div className="flex flex-col gap-1.5">
            <Label htmlFor={`${ids}-days`}>Expires after (days)</Label>
            <Input
              id={`${ids}-days`}
              type="number"
              inputMode="numeric"
              min={DAYS_MIN}
              max={DAYS_MAX}
              step={1}
              value={days}
              aria-invalid={errors.days ? true : undefined}
              aria-describedby={describe('days', `${ids}-days-hint`)}
              onChange={(event) => setDays(event.target.value)}
            />
            <p
              id={`${ids}-days-hint`}
              className="text-muted-foreground text-xs"
            >
              {DAYS_MIN} to {DAYS_MAX} days. A token cannot be renewed; create a
              new one when it expires.
            </p>
            {errors.days ? (
              <p id={`${ids}-days-error`} className="text-destructive text-xs">
                {errors.days}
              </p>
            ) : null}
          </div>

          {serverError ? (
            <div
              role="alert"
              className="rounded-[var(--radius)] border border-destructive bg-destructive/10 px-4 py-3 text-sm"
            >
              <strong className="font-medium">
                The token was not created.
              </strong>{' '}
              {serverError}
            </div>
          ) : null}

          <DialogFooter>
            <Button type="button" variant="ghost" onClick={onClose}>
              Cancel
            </Button>
            <Button type="submit" disabled={busy} aria-busy={busy}>
              {busy ? 'Creating' : 'Create token'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
