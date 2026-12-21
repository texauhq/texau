'use client';

import { ApiKeyDialog, canAddApiKey } from '@/components/v3/ApiKeyDialog';
import { KeyUsage, useKeyUsage } from '@/components/v3/KeyUsage';
export { usedBy } from '@/components/v3/KeyUsage';
import { can, denyMessage, type Role } from '@/constants/roles';
import { AssetIcon } from '@/components/AssetIcon';
import { useWorkspace } from '@/hooks/useWorkspace';
import { runsOnTexauCredits, UNUSED_KEY_NOTE } from '@/lib/texauServices';
import { shortDate } from '@/lib/when';
import {
  useBillingEnabled,
  useCapabilities,
} from '@/providers/CapabilitiesProvider';
import type { ProviderUsageItem } from '@/billing/billingTypes';
import {
  type IntegrationConnection,
  type IntegrationProvider,
  useIntegrationsApi,
} from '@/services/integrationsApi';
import { useBillingApi } from '@/billing/useBillingApi';
import { Button } from '@repo/design-system/components/ui/button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@repo/design-system/components/ui/dialog';
import { Skeleton } from '@repo/design-system/components/ui/skeleton';
import { toast } from '@repo/design-system/components/ui/sonner';
import { Plus } from 'lucide-react';
import { type ReactNode, useEffect, useState } from 'react';
import { Banner } from '../../../../(unauthenticated)/components/AuthFrame';
import {
  ActionsCell,
  type IntegrationsGridContext,
} from '../components/IntegrationActionsCell';

export type KeyTable = {
  reload: () => void;
  details: (provider: IntegrationProvider) => ReactNode;
  actions: (
    provider: IntegrationProvider,
    context: IntegrationsGridContext
  ) => ReactNode;
};

type KeysPanelProps = {
  role: Role;
  actions?: ReactNode;
  providers?: IntegrationProvider[];
  onChanged?: () => void;
  children?: (table: KeyTable) => ReactNode;
};

const DAY_MS = 24 * 60 * 60 * 1000;
const creditCount = new Intl.NumberFormat('en-US');

type Spend = 'loading' | 'error' | Record<string, number>;

function last30Days(now = new Date()) {
  const start = new Date(now.getTime() - 30 * DAY_MS);
  return { startTime: start.toISOString(), endTime: now.toISOString() };
}

/** null while usage is loading or the call failed. A missing provider is 0. */
function creditsForPackage(packageKey: string, spend: Spend): number | null {
  if (spend === 'loading' || spend === 'error') {
    return null;
  }
  const value = spend[packageKey];
  return value ?? 0;
}

function spendByPackage(items: ProviderUsageItem[]): Record<string, number> {
  const totals: Record<string, number> = {};
  for (const item of items) {
    if (!Number.isFinite(item.totalCredits)) {
      continue;
    }
    totals[item.providerKey] =
      (totals[item.providerKey] ?? 0) + item.totalCredits;
  }
  return totals;
}

const noCharge = (billing: boolean) => (billing ? ' No credits charged.' : '');

function RemoveDialog({
  item,
  onClose,
  onRemoved,
}: {
  item: IntegrationConnection;
  onClose: () => void;
  onRemoved: () => void;
}) {
  const { removeIntegration } = useIntegrationsApi();
  const usage = useKeyUsage(item.id);
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);
  const mayRemove = Boolean(usage.dependents && usage.dependents !== 'loading');

  async function confirm() {
    if (!mayRemove || busy) return;
    setBusy(true);
    setFailed(false);
    try {
      await removeIntegration(item.id);
    } catch {
      setFailed(true);
      setBusy(false);
      return;
    }
    toast(`${item.providerName} key removed.`);
    onRemoved();
    onClose();
  }

  return (
    <Dialog
      open
      onOpenChange={(next) => {
        if (!next && !busy) onClose();
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Remove the {item.providerName} key?</DialogTitle>
          <DialogDescription>
            The key is deleted from TexAu, not from {item.providerName}.
          </DialogDescription>
        </DialogHeader>
        <KeyUsage {...usage} />
        {failed ? (
          <Banner title="The key was not removed">
            The server did not answer. Try again.
          </Banner>
        ) : null}
        <DialogFooter>
          <Button
            type="button"
            variant="ghost"
            onClick={onClose}
            disabled={busy}
          >
            Cancel
          </Button>
          <Button
            type="button"
            variant="destructive"
            disabled={busy || !mayRemove}
            aria-busy={busy}
            onClick={confirm}
          >
            {busy ? 'Removing' : 'Remove key'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function KeyDetails({
  item,
  spend,
}: { item: IntegrationConnection; spend: number | null }) {
  const checked = shortDate(item.lastVerifiedAt);
  return (
    <>
      <p className="text-muted-foreground text-xs">
        {item.keyName}
        {checked ? `. Checked ${checked}` : ''}
      </p>
      {spend === null ? null : (
        <p className="text-muted-foreground text-xs tabular-nums">
          {creditCount.format(spend)} credits (30d)
        </p>
      )}
    </>
  );
}

function KeyRow({
  provider,
  context,
  item,
  canManage,
  spend,
  onReplace,
  onRemove,
  onTested,
}: {
  provider?: IntegrationProvider;
  context?: IntegrationsGridContext;
  item: IntegrationConnection;
  canManage: boolean;
  spend: number | null;
  onTested: () => void;
  onReplace: () => void;
  onRemove: () => void;
}) {
  const { testConnection } = useIntegrationsApi();
  const billing = useBillingEnabled();
  const { richApiRequired } = useCapabilities();
  // TexAu Cloud does not use this key, so there is nothing to test or replace.
  const unused = runsOnTexauCredits(item.packageKey, richApiRequired);
  const [testing, setTesting] = useState(false);
  const [note, setNote] = useState<{ ok: boolean; text: string } | null>(null);

  const onTest = async () => {
    setTesting(true);
    setNote(null);
    try {
      const result = await testConnection(item.id);
      const left =
        result.balance == null
          ? ''
          : ` ${result.balance.toLocaleString('en-US')} lookups left on your ${item.providerName} account.`;
      setNote(
        result.ok
          ? { ok: true, text: `Key works.${left}${noCharge(billing)}` }
          : {
              ok: false,
              text: `${item.providerName} did not accept this key.${noCharge(billing)}`,
            }
      );
      // The test updates lastVerifiedAt on the server; refetch so "Checked" is fresh.
      onTested();
    } catch {
      setNote({ ok: false, text: 'Could not test this key. Try again.' });
    }
    setTesting(false);
  };

  const feedback = note ? (
    <p
      role="status"
      className={`wrap-anywhere text-xs ${note.ok ? 'text-success' : 'text-destructive'}`}
    >
      {note.text}
    </p>
  ) : null;
  if (provider && context) {
    return (
      <div className="max-w-48 whitespace-normal">
        <ActionsCell
          integration={provider}
          context={{
            ...context,
            onTest,
            testingId: testing ? provider.id : null,
            onReplace: canManage ? onReplace : undefined,
            onRemove: canManage ? onRemove : undefined,
          }}
        />
        {feedback}
      </div>
    );
  }

  return (
    <li className="flex flex-col gap-2 px-4 py-3">
      <div className="flex flex-col gap-3 @xl:flex-row @xl:items-center">
        <div className="flex min-w-0 flex-1 items-center gap-3">
          <span
            aria-hidden="true"
            className="flex size-8 shrink-0 items-center justify-center rounded-[var(--radius)] bg-muted font-medium text-sm"
          >
            <AssetIcon
              src={item.iconUrl}
              alt=""
              width={20}
              height={20}
              className="size-5 object-contain"
              fallback={item.providerName.charAt(0)}
            />
          </span>
          <div className="min-w-0 flex-1 wrap-anywhere">
            <h3 className="font-medium text-sm">{item.providerName}</h3>
            <KeyDetails item={item} spend={spend} />
            {unused ? (
              <p className="text-muted-foreground text-xs">{UNUSED_KEY_NOTE}</p>
            ) : null}
          </div>
        </div>
        <div className="flex shrink-0 flex-wrap gap-2">
          {/* Any member can test a saved key. Replace and Remove need Admin. */}
          {unused ? null : (
            <Button
              type="button"
              size="sm"
              variant="outline"
              disabled={testing}
              aria-busy={testing}
              onClick={onTest}
            >
              {testing ? 'Testing' : 'Test'}
            </Button>
          )}
          {canManage ? (
            <>
              {unused ? null : (
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  onClick={onReplace}
                >
                  Replace
                </Button>
              )}
              <Button
                type="button"
                size="sm"
                variant="ghost"
                onClick={onRemove}
              >
                Remove
              </Button>
            </>
          ) : null}
        </div>
      </div>
      {feedback}
    </li>
  );
}

export function KeysPanel({
  role,
  actions,
  providers = [],
  children,
  onChanged,
}: KeysPanelProps) {
  const { listConnections, isAuthReady } = useIntegrationsApi();
  const { getUsageByProvider, isAuthReady: billingReady } = useBillingApi();
  const { currentWorkspace } = useWorkspace();
  const workspaceId = currentWorkspace?.id;
  // Rows are tagged with their workspace, so a switch shows loading, never the old rows.
  const [keysState, setKeysState] = useState<{
    workspaceId?: string;
    value: IntegrationConnection[] | 'loading' | 'error';
  }>({ value: 'loading' });
  const keys =
    keysState.workspaceId === workspaceId ? keysState.value : 'loading';
  const [spend, setSpend] = useState<Spend>('loading');
  const [attempt, setAttempt] = useState(0);
  const [dialog, setDialog] = useState<
    | { kind: 'add' }
    | { kind: 'replace' | 'remove'; item: IntegrationConnection }
    | null
  >(null);
  // Connect, replace and remove need Admin or Owner. Testing a saved key does not.
  const canManage = can(role, 'admin');
  const billing = useBillingEnabled();
  const { richApiRequired } = useCapabilities();
  const canAdd = canManage && canAddApiKey(richApiRequired);
  // Credits are not spent on a key that TexAu Cloud does not use.
  const spendOn = (packageKey: string) =>
    runsOnTexauCredits(packageKey, richApiRequired)
      ? null
      : creditsForPackage(packageKey, spend);

  // A dialog for one workspace's key must not outlive a switch. Runs before the ?add=1 effect.
  // biome-ignore lint/correctness/useExhaustiveDependencies: workspaceId is the trigger
  useEffect(() => {
    setDialog(null);
  }, [workspaceId]);

  // The command palette links /settings/integrations?add=1.
  useEffect(() => {
    if (
      canAdd &&
      new URLSearchParams(window.location.search).get('add') === '1'
    ) {
      setDialog({ kind: 'add' });
    }
  }, [canAdd]);

  useEffect(() => {
    if (!(isAuthReady && workspaceId)) {
      return;
    }
    let live = true;
    // Keep rows on a same-workspace reload; anything else goes back to loading.
    setKeysState((current) =>
      Array.isArray(current.value) && current.workspaceId === workspaceId
        ? current
        : { workspaceId, value: 'loading' }
    );
    listConnections().then(
      (response) => live && setKeysState({ workspaceId, value: response.data }),
      () => live && setKeysState({ workspaceId, value: 'error' })
    );
    return () => {
      live = false;
    };
    // biome-ignore lint/correctness/useExhaustiveDependencies: attempt re-runs the load
  }, [isAuthReady, attempt, workspaceId]);

  useEffect(() => {
    if (!billing || !billingReady) {
      return;
    }
    if (!workspaceId) {
      return;
    }
    let live = true;
    setSpend('loading');
    getUsageByProvider(workspaceId, last30Days()).then(
      (result) => {
        if (live) {
          // providerKey is ActionPackage.packageKey.
          setSpend(spendByPackage(result.items ?? []));
        }
      },
      () => {
        if (live) {
          setSpend('error');
        }
      }
    );
    return () => {
      live = false;
    };
  }, [billing, billingReady, workspaceId, getUsageByProvider]);

  const reload = () => setAttempt((value) => value + 1);
  const changed = () => {
    reload();
    onChanged?.();
  };
  const saved = Array.isArray(keys) ? keys : [];
  const byId = new Map(saved.map((item) => [item.id, item]));
  const listed = new Set(providers.map((provider) => provider.connectionId));
  // A custom key can outlive its catalog entry. Keep it accessible below the table.
  const unlisted = saved.filter(
    (item) =>
      !listed.has(item.id) && (!item.authType || item.authType === 'api_key')
  );
  const renderKey = (
    item: IntegrationConnection,
    provider?: IntegrationProvider,
    context?: IntegrationsGridContext
  ) => (
    <KeyRow
      key={item.id}
      item={item}
      provider={provider}
      context={context}
      canManage={canManage}
      spend={spendOn(item.packageKey)}
      onTested={reload}
      onReplace={() => setDialog({ kind: 'replace', item })}
      onRemove={() => setDialog({ kind: 'remove', item })}
    />
  );
  const close = () => setDialog(null);
  const add = canAdd ? (
    <Button type="button" onClick={() => setDialog({ kind: 'add' })}>
      <Plus aria-hidden="true" className="size-4" />
      Add key
    </Button>
  ) : null;

  return (
    <div className="@container flex flex-col gap-6 text-foreground">
      <header className="flex flex-col items-start gap-3 @sm:flex-row">
        <div className="flex min-w-0 grow flex-col gap-1">
          <h2 className="font-semibold text-base">Integrations and keys</h2>
          <p className="text-muted-foreground text-sm">
            {richApiRequired
              ? 'Your own keys, billed by each provider. TexAu tests each key before saving it.'
              : 'Connect the tools you use, such as your CRM and email sequencer. Enrichments and AI run on TexAu credits, no key needed.'}
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {actions}
          {Array.isArray(keys) && keys.length === 0 ? null : add}
        </div>
      </header>
      {canManage ? null : (
        <Banner kind="warn" title="You can see keys, not change them">
          {denyMessage(role, 'admin')}
        </Banner>
      )}
      <section aria-label="Provider keys" className="flex flex-col gap-3">
        {keys === 'loading' ? (
          <div className="flex flex-col gap-2" aria-busy="true">
            <Skeleton className="h-14 w-full" />
            <Skeleton className="h-14 w-full" />
          </div>
        ) : null}
        {keys === 'error' ? (
          <Banner
            title="Could not load the integration list"
            action={
              <Button
                type="button"
                size="sm"
                variant="outline"
                onClick={reload}
              >
                Try again
              </Button>
            }
          >
            Your connections are unchanged and runs keep using them.
          </Banner>
        ) : null}
        {Array.isArray(keys) && keys.length === 0 ? (
          <div className="flex flex-col items-start gap-2 rounded-lg border border-border p-6">
            <h2 className="font-medium">{richApiRequired ? 'No provider keys yet' : 'Nothing connected yet'}</h2>
            <p className="text-muted-foreground text-sm">
              {richApiRequired
                ? 'Use RichAPI for lead enrichment or OpenRouter for AI columns. Connect your CRM separately below.'
                : 'Pick a tool in the list below and select Connect.'}
            </p>
            {add}
          </div>
        ) : null}
        {children?.({
          reload,
          details: (provider) => {
            const item = byId.get(provider.connectionId ?? '');
            return item && item.authType === 'api_key' ? (
              <KeyDetails
                item={item}
                spend={spendOn(item.packageKey)}
              />
            ) : null;
          },
          actions: (provider, context) => {
            const item = byId.get(provider.connectionId ?? '');
            // Do not fall back to Disconnect while we load an API key's usage controls.
            if (provider.isConnected && !item && !Array.isArray(keys))
              return null;
            if (
              item?.authType === 'api_key' &&
              provider.authConfig?.type !== 'oauth2'
            ) {
              return renderKey(item, provider, context);
            }
            return canManage ? (
              <ActionsCell integration={provider} context={context} />
            ) : null;
          },
        })}
        {unlisted.length > 0 ? (
          <ul className="divide-y divide-border rounded-lg border border-border">
            {unlisted.map((item) => renderKey(item))}
          </ul>
        ) : null}
      </section>
      <ApiKeyDialog
        open={dialog?.kind === 'add' || dialog?.kind === 'replace'}
        onOpenChange={(next) => {
          if (!next) close();
        }}
        current={dialog?.kind === 'replace' ? dialog.item : null}
        onSaved={changed}
      />
      {dialog?.kind === 'remove' ? (
        <RemoveDialog item={dialog.item} onClose={close} onRemoved={changed} />
      ) : null}
    </div>
  );
}
