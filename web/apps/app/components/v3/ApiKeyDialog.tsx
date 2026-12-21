'use client';

import { KeyUsage, useKeyUsage } from './KeyUsage';
import { Banner } from '@/app/(unauthenticated)/components/AuthFrame';
import { denyMessage, type Role } from '@/constants/roles';
import { useRole } from '@/hooks/useRole';
import { RICHAPI_REFERRAL_URL } from '@/lib/richapi';
import { runsOnTexauCredits } from '@/lib/texauServices';
import { NATIVE_SELECT } from '@/lib/wave4Format';
import {
  useBillingEnabled,
  useCapabilities,
} from '@/providers/CapabilitiesProvider';
import {
  type IntegrationConnection,
  type IntegrationProvider,
  useIntegrationsApi,
} from '@/services/integrationsApi';
import { Button } from '@repo/design-system/components/ui/button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@repo/design-system/components/ui/dialog';
import { Input } from '@repo/design-system/components/ui/input';
import { Skeleton } from '@repo/design-system/components/ui/skeleton';
import { toast } from '@repo/design-system/components/ui/sonner';
import Link from 'next/link';
import { useContext, useEffect, useRef, useState } from 'react';
import { ReactReduxContext } from 'react-redux';

export const SUPPORTED_KEY_PACKAGES = new Set([
  'richapi',
  'openrouter',
  'ai-ark',
]);

/** False on TexAu Cloud: every package the dialog can add runs on TexAu credits there. */
export function canAddApiKey(richApiRequired: boolean): boolean {
  return [...SUPPORTED_KEY_PACKAGES].some(
    (key) => !runsOnTexauCredits(key, richApiRequired)
  );
}

const PROVIDER_LABELS: Record<string, string> = {
  richapi: 'RichAPI',
  openrouter: 'OpenRouter',
  'ai-ark': 'AI Ark',
};

export type ApiKeyDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** Lock the dialog to a single provider packageKey (e.g. 'richapi'). */
  providerKey?: string;
  /** Existing connection when replacing a saved key in place. */
  current?: IntegrationConnection | null;
  onSaved?: () => void;
};

type ApiKeyDialogBodyProps = ApiKeyDialogProps & {
  canManageKeys: boolean;
  role: Role;
};

/**
 * Compact modal to connect or replace a workspace API key.
 * Tests the key before saving (0 credits) and shows inline errors or confirmation.
 *
 * useRole needs a Redux provider. Callers rendered without one (unit tests) keep the form;
 * the backend still rejects a save the role cannot make.
 *
 * TexAu Cloud never uses a key for a TexAu service, so the dialog does not open for one there.
 */
export function ApiKeyDialog(props: ApiKeyDialogProps) {
  const redux = useContext(ReactReduxContext);
  const { richApiRequired } = useCapabilities();
  const locked = props.current?.packageKey ?? props.providerKey;
  if (
    locked
      ? runsOnTexauCredits(locked, richApiRequired)
      : !props.current && !canAddApiKey(richApiRequired)
  ) {
    return null;
  }
  if (!redux) {
    return <ApiKeyDialogBody {...props} canManageKeys role="admin" />;
  }
  return <ApiKeyDialogGated {...props} />;
}

function ApiKeyDialogGated(props: ApiKeyDialogProps) {
  const { can, role } = useRole();
  return (
    <ApiKeyDialogBody
      {...props}
      canManageKeys={can('admin')}
      role={role}
    />
  );
}

function ApiKeyDialogBody({
  open,
  onOpenChange,
  providerKey,
  current = null,
  onSaved,
  canManageKeys,
  role,
}: ApiKeyDialogBodyProps) {
  const { getProviders, addApiKey, replaceApiKey } = useIntegrationsApi();
  const getProvidersRef = useRef(getProviders);
  getProvidersRef.current = getProviders;
  const billing = useBillingEnabled();
  const { richApiRequired } = useCapabilities();

  const [providers, setProviders] = useState<
    IntegrationProvider[] | 'loading' | 'error'
  >(current ? [] : 'loading');
  const [packageId, setPackageId] = useState(current?.packageId ?? '');
  const [key, setKey] = useState('');
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string | null>(null);
  const [success, setSuccess] = useState<string | null>(null);
  const usage = useKeyUsage(open && current && canManageKeys ? current.id : undefined);
  const usagePending = current != null && (!usage.dependents || usage.dependents === 'loading');
  const [confirmDiscard, setConfirmDiscard] = useState(false);
  const opener = useRef<HTMLElement | null>(null);
  const keepEditing = useRef<HTMLButtonElement>(null);
  const keyField = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (confirmDiscard) keepEditing.current?.focus();
  }, [confirmDiscard]);

  useEffect(() => {
    setSuccess(null);
    if (!open) {
      setKey('');
      setProblem(null);
      setConfirmDiscard(false);
      setBusy(false);
      setPackageId('');
      return;
    }

    setKey('');
    setProblem(null);
    setConfirmDiscard(false);
    setBusy(false);

    if (current) {
      setProviders([]);
      setPackageId(current.packageId);
      return;
    }

    let live = true;
    setProviders('loading');
    setPackageId('');

    getProvidersRef.current().then(
      (response) => {
        if (!live) {
          return;
        }
        const openProviders = response.data.filter((p) => {
          if (providerKey) {
            return (
              p.packageKey === providerKey &&
              p.authConfig?.type !== 'oauth2' &&
              (!p.authConfig?.type || p.authConfig.type === 'api_key')
            );
          }
          return (
            SUPPORTED_KEY_PACKAGES.has(p.packageKey) &&
            !runsOnTexauCredits(p.packageKey, richApiRequired) &&
            p.authConfig?.type === 'api_key' &&
            !p.isConnected
          );
        });
        setProviders(openProviders);
        // Enrichments need RichAPI, so it is the default, whatever the list order.
        setPackageId(
          (
            openProviders.find((p) => p.packageKey === 'richapi') ??
            openProviders[0]
          )?.id ?? ''
        );
      },
      () => {
        if (live) {
          setProviders('error');
        }
      }
    );

    return () => {
      live = false;
    };
  }, [open, current, providerKey, richApiRequired]);

  const lockedLabel = providerKey
    ? (PROVIDER_LABELS[providerKey] ?? providerKey)
    : 'Provider';

  const connectedProvider =
    providerKey && !current && Array.isArray(providers)
      ? providers.find((p) => p.packageKey === providerKey && p.isConnected)
      : undefined;
  const connectedLocked = Boolean(connectedProvider);

  const name = current
    ? current.providerName
    : connectedProvider?.displayName ||
      (Array.isArray(providers)
        ? (providers.find((p) => p.id === packageId)?.displayName ?? lockedLabel)
        : lockedLabel);

  async function save() {
    if (busy || confirmDiscard || !packageId || usagePending) return;
    const value = key.trim();
    if (!value) {
      setProblem('Paste a key first. Nothing was saved.');
      return;
    }
    setBusy(true);
    setProblem(null);
    setSuccess(null);
    try {
      // Both routes check the key with the provider before they store it.
      if (current) {
        await replaceApiKey(current.id, value);
      } else {
        await addApiKey({
          packageId,
          credentials: { api_key: value },
          keyName: `${name} key`,
        });
      }
    } catch (error) {
      // The backend answers 422 invalid_api_key when the provider rejects the key (401 kept for safety); anything else is a server failure.
      const status = (error as { status?: number } | null)?.status;
      const reason =
        status === 422 || status === 401
          ? `${name} did not accept this key.`
          : `The server could not save the key${status ? ` (error ${status})` : ''}.`;
      setProblem(
        current
          ? `${reason} Nothing changed. Columns keep using the previous key.`
          : `${reason} Nothing was saved.`
      );
      setBusy(false);
      return;
    }
    const savedMessage = `${name} key ${current ? 'replaced' : 'added'}.`;
    setBusy(false);
    setSuccess(savedMessage);
    toast(savedMessage);
    onSaved?.();
    onOpenChange(false);
  }

  const title = connectedLocked
    ? `${name} is connected`
    : current && canManageKeys
      ? `Replace the ${name} key`
      : providerKey
        ? `Connect ${name}`
        : 'Add key';

  const description = connectedLocked
    ? `${name} is already connected in this workspace.`
    : !canManageKeys
      ? denyMessage(role, 'admin')
      : current
        ? 'The new key replaces the old one only after the test passes.'
        : billing
          ? 'Tested before saving (0 credits).'
          : 'A test call adds nothing to any bill.';

  function requestClose() {
    if (busy) return;
    if (key) {
      setConfirmDiscard(true);
      return;
    }
    onOpenChange(false);
  }

  return (
    <Dialog open={open} onOpenChange={(next) => next ? onOpenChange(true) : requestClose()}>
      <DialogContent
        className="gap-3 p-4 sm:max-w-md"
        escapeClose
        onOpenAutoFocus={() => {
          opener.current = document.activeElement instanceof HTMLElement ? document.activeElement : null;
        }}
        onCloseAutoFocus={(event) => {
          if (opener.current?.isConnected) {
            event.preventDefault();
            opener.current.focus();
          }
        }}
      >
        <DialogHeader className="gap-1 pr-7">
          <DialogTitle className="text-base wrap-anywhere">{title}</DialogTitle>
          <DialogDescription className="text-xs">
            {description}
          </DialogDescription>
        </DialogHeader>
        {connectedLocked ? (
          <DialogFooter className="pt-1">
            <Button
              type="button"
              onClick={() => {
                onSaved?.();
                onOpenChange(false);
              }}
            >
              Done
            </Button>
          </DialogFooter>
        ) : !canManageKeys ? (
          <div className="flex flex-col gap-2.5">
            <p className="text-sm">
              An admin can add this key in{' '}
              <Link href="/settings/integrations" className="text-primary underline">
                integration settings
              </Link>
              .
            </p>
            <DialogFooter className="pt-1">
              <Button
                type="button"
                variant="ghost"
                onClick={() => onOpenChange(false)}
              >
                Close
              </Button>
            </DialogFooter>
          </div>
        ) : (
        <form
          className="flex flex-col gap-2.5"
          noValidate
          onSubmit={(event) => {
            event.preventDefault();
            void save();
          }}
        >
          {problem ? <Banner title="Not saved">{problem}</Banner> : null}
          {success ? <Banner kind="ok" title="Saved">{success}</Banner> : null}
          {current ? <KeyUsage {...usage} /> : null}
          {current ? null : providerKey ? (
            <>
              {providers === 'error' ? (
                <p className="text-destructive text-sm" role="alert">
                  Could not load provider details. Close this and try again.
                </p>
              ) : null}
              {Array.isArray(providers) && providers.length === 0 ? (
                <p className="text-muted-foreground text-sm" role="alert">
                  {name} is not available for API key connection.
                </p>
              ) : null}
            </>
          ) : (
            <div className="flex flex-col gap-1.5">
              <label htmlFor="kp-p" className="font-medium text-sm">
                Provider
              </label>
              {providers === 'loading' ? <Skeleton className="h-9" /> : null}
              {providers === 'error' ? (
                <p className="text-destructive text-sm" role="alert">
                  Could not load the provider list. Close this and try again.
                </p>
              ) : null}
              {Array.isArray(providers) && providers.length === 0 ? (
                <p className="text-muted-foreground text-sm">
                  All supported providers already have keys. Replace one in the
                  list.
                </p>
              ) : null}
              {Array.isArray(providers) && providers.length === 1 ? (
                <p id="kp-p" className="text-sm wrap-anywhere">
                  {name}
                </p>
              ) : null}
              {Array.isArray(providers) && providers.length > 1 ? (
                <select
                  id="kp-p"
                  className={NATIVE_SELECT}
                  value={packageId}
                  onChange={(event) => setPackageId(event.target.value)}
                >
                  {providers.map((p) => (
                    <option key={p.id} value={p.id}>
                      {p.displayName}
                    </option>
                  ))}
                </select>
              ) : null}
            </div>
          )}
          <div className="flex flex-col gap-1.5">
            <label htmlFor="kp-k" className="font-medium text-sm">
              {current ? 'Replace key' : 'API key'}
            </label>
            <Input
              ref={keyField}
              id="kp-k"
              type="password"
              autoComplete="off"
              spellCheck={false}
              placeholder={`Paste the ${current ? 'new ' : ''}${name} key`}
              value={key}
              onChange={(event) => setKey(event.target.value)}
            />
            {Array.isArray(providers) &&
            providers.find((p) => p.id === packageId)?.packageKey ===
              'richapi' ? (
              <a
                className="text-muted-foreground text-xs underline"
                href={RICHAPI_REFERRAL_URL}
                target="_blank"
                rel="noreferrer"
              >
                Get a RichAPI key
              </a>
            ) : null}
          </div>
          {confirmDiscard ? (
            <div className="space-y-2 rounded-md border p-3">
              <p role="status" className="text-sm">Discard the unsaved key?</p>
              <DialogFooter>
                <Button type="button" ref={keepEditing} variant="outline" onClick={() => {
                  setConfirmDiscard(false);
                  keyField.current?.focus();
                }}>Keep editing</Button>
                <Button type="button" variant="destructive" onClick={() => onOpenChange(false)}>
                  Discard key
                </Button>
              </DialogFooter>
            </div>
          ) : (
            <DialogFooter className="pt-1">
              <Button type="button" variant="ghost" onClick={requestClose} disabled={busy}>
                Cancel
              </Button>
              <Button type="submit" disabled={busy || packageId === '' || usagePending} aria-busy={busy}>
                {busy ? 'Testing' : 'Save and test'}
              </Button>
            </DialogFooter>
          )}
        </form>
        )}
      </DialogContent>
    </Dialog>
  );
}
