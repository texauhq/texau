'use client';

import { useRichApiConnected } from '@/hooks/useRichApiConnected';
import { useWorkspace } from '@/hooks/useWorkspace';
import { RICHAPI_REFERRAL_URL } from '@/lib/richapi';
import { useCapabilities } from '@/providers/CapabilitiesProvider';
import { useIntegrationsApi } from '@/services/integrationsApi';
import { cn } from '@repo/design-system/lib/utils';
import { ExternalLink, RefreshCw, Zap } from 'lucide-react';
import { useCallback, useEffect, useRef, useState } from 'react';

const LOW_BALANCE_THRESHOLD = 50;
const countFormat = new Intl.NumberFormat('en-US', { maximumFractionDigits: 2 });

export function RichApiBalanceBadge() {
  const { richApiRequired } = useCapabilities();
  const status = useRichApiConnected();
  const { currentWorkspace } = useWorkspace();
  if (!richApiRequired || status !== 'connected' || !currentWorkspace?.id) {
    return null;
  }
  return <BalancePill key={currentWorkspace.id} />;
}

function BalancePill() {
  const { isAuthReady, testConnection } = useIntegrationsApi();
  const [balance, setBalance] = useState<number | null>(null);
  const [checking, setChecking] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);
  const mountedRef = useRef(true);
  const hasAutoFetchedRef = useRef(false);
  const requestIdRef = useRef(0);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  const checkBalance = useCallback(async () => {
    const requestId = ++requestIdRef.current;
    setChecking(true);
    setNotice(null);
    try {
      const result = await testConnection('richapi');
      if (!mountedRef.current || requestId !== requestIdRef.current) return;
      if (!result.ok) {
        setBalance(null);
        setNotice(result.message || 'RichAPI balance check failed. Try again.');
      } else if (typeof result.balance === 'number') {
        setBalance(result.balance);
      } else {
        setBalance(null);
        setNotice('RichAPI did not return a balance. Check your usage on RichAPI.');
      }
    } catch {
      if (!mountedRef.current || requestId !== requestIdRef.current) return;
      setBalance(null);
      setNotice('RichAPI balance check failed. Try again.');
    } finally {
      if (mountedRef.current && requestId === requestIdRef.current) {
        setChecking(false);
      }
    }
  }, [testConnection]);

  useEffect(() => {
    if (!isAuthReady || hasAutoFetchedRef.current) return;
    hasAutoFetchedRef.current = true;
    void checkBalance();
  }, [isAuthReady, checkBalance]);

  const isEmpty = balance === 0;
  const isLow = balance !== null && balance > 0 && balance <= LOW_BALANCE_THRESHOLD;
  const isLowOrEmpty = balance !== null && balance <= LOW_BALANCE_THRESHOLD;
  const isError = Boolean(notice);

  const toneIconClass = isError || isEmpty
    ? 'text-destructive'
    : isLow
      ? 'text-warning'
      : balance !== null
        ? 'text-emerald-500'
        : 'text-muted-foreground';

  const topUpAriaLabel =
    balance !== null
      ? `RichAPI balance: ${countFormat.format(balance)} credits left. Top up on RichAPI`
      : 'Top up on RichAPI';

  return (
    <div className="inline-flex h-8 shrink-0 items-center overflow-hidden rounded-lg border border-border bg-background text-xs max-md:hidden">
      <button
        type="button"
        aria-label="Check RichAPI balance"
        title={notice ?? 'Refresh RichAPI balance'}
        disabled={checking || !isAuthReady}
        onClick={() => void checkBalance()}
        className="inline-flex h-full items-center gap-1.5 px-2.5 transition-colors hover:bg-accent disabled:opacity-60"
      >
        <Zap aria-hidden className={cn('size-3.5 shrink-0', toneIconClass)} />
        {isError ? (
          <span className="font-medium text-destructive">Retry balance</span>
        ) : balance === null && checking ? (
          <span className="text-muted-foreground">Checking…</span>
        ) : balance !== null ? (
          <>
            <span
              className={cn(
                'font-semibold tabular-nums',
                isEmpty ? 'text-destructive' : isLow ? 'text-warning' : 'text-foreground'
              )}
            >
              {countFormat.format(balance)}
            </span>
            <span className="text-muted-foreground">cr</span>
          </>
        ) : (
          <span className="text-muted-foreground">RichAPI</span>
        )}
        <RefreshCw
          aria-hidden
          className={cn('ml-0.5 size-3 shrink-0 text-muted-foreground', checking && 'animate-spin')}
        />
      </button>

      <span aria-hidden="true" className="h-4 w-px bg-border" />

      <a
        href={RICHAPI_REFERRAL_URL}
        target="_blank"
        rel="noreferrer"
        data-low-balance={isLowOrEmpty || undefined}
        aria-label={topUpAriaLabel}
        className={cn(
          'inline-flex h-full items-center gap-1 px-2.5 font-medium no-underline transition-colors',
          isEmpty
            ? 'bg-destructive text-destructive-foreground hover:bg-destructive/90'
            : isLow
              ? 'bg-warning/15 text-warning hover:bg-warning/25'
              : 'text-muted-foreground hover:bg-accent hover:text-foreground'
        )}
      >
        Top up
        <ExternalLink aria-hidden className="size-3 shrink-0" />
      </a>

      {notice && (
        <span role="status" className="sr-only">
          {notice}
        </span>
      )}
    </div>
  );
}
