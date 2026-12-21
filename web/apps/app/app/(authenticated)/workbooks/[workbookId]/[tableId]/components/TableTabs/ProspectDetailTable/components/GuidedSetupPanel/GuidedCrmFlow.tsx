'use client';

import { Button } from '@repo/design-system/components/ui/button';
import { Database, Loader2, UserSearch, type LucideIcon } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import { useParams } from 'next/navigation';
import { useIntegrationsApi, type IntegrationProvider } from '@/services/integrationsApi';
import { useWorkspaceTablesApi } from '@/services/workspaceTablesApi';
import type { Action } from '@/services/types';
import { IntegrationCard, ApiActionCard } from '../ActionsPanel/shared';
import { DataSourceDetail } from '../../../MenuModalBody/DataSourceModal/DataSourceDetail';

type CrmSubView = 'providers' | 'actions' | 'detail';

export type CrmHeaderState = { title: string; icon: LucideIcon; onBack: () => void; backDisabled?: boolean } | null;

type Props = {
  mode: 'crm' | 'lead-search';
  leadSearchActionId?: string;
  /** Pre-populate the Lead Search form's input fields (e.g. tour mode prefills keyword/limit). */
  leadSearchInitialFormValues?: Record<string, string>;
  /** Tour mode: the optional field chips are shown for demonstration but can't be picked. */
  disableOptionalFieldSelection?: boolean;
  resolveTableId: () => Promise<string | null>;
  onSuccess: (tableId?: string, runInfo?: { columnId: string; jobId: string }) => void;
  onHeaderChange: (header: CrmHeaderState) => void;
  /** Exit the whole CRM/Lead Search flow, back to Guided Setup's main option list. */
  onExit: () => void;
};

/**
 * Guided Setup's "Import from CRM" / "Lead Search" flow. Browses the same real providers/actions
 * Sources tab uses (IntegrationCard -> ApiActionCard), then reuses `DataSourceDetail` for the save
 * step — kept as its own simpler "datasource column, writes directly into this table" model rather
 * than ApiActionDetailView's processor/multi-output-target-table model, since here the table being
 * set up IS the destination (see plan discussion — the two models aren't equivalent for
 * multi-output actions).
 */
export function GuidedCrmFlow({ mode, leadSearchActionId, leadSearchInitialFormValues, disableOptionalFieldSelection, resolveTableId, onSuccess, onHeaderChange, onExit }: Props) {
  const { getProviders, isAuthReady: isIntegrationsAuthReady } = useIntegrationsApi();
  const { getActions, getAction, isAuthReady } = useWorkspaceTablesApi();
  const params = useParams();
  const tableIdFromUrl = params?.tableId as string | undefined;

  const [subView, setSubView] = useState<CrmSubView>(mode === 'lead-search' ? 'detail' : 'providers');
  const [providers, setProviders] = useState<IntegrationProvider[]>([]);
  const [isProvidersLoading, setIsProvidersLoading] = useState(false);
  const [selectedProvider, setSelectedProvider] = useState<IntegrationProvider | null>(null);
  const [actions, setActions] = useState<Action[]>([]);
  const [isActionsLoading, setIsActionsLoading] = useState(false);
  const [selectedAction, setSelectedAction] = useState<Action | null>(null);
  // Id of the action we're configuring. We always fetch the FULL action via getAction before
  // rendering DataSourceDetail — the getActions list payload omits the input/output parameter
  // schemas, so handing a list item straight to the form leaves it with no outputs to select and
  // Save permanently disabled. Lead Search fixes this id up front; CRM sets it on action click.
  const [detailActionId, setDetailActionId] = useState<string | null>(
    mode === 'lead-search' ? (leadSearchActionId ?? null) : null,
  );
  const [isActionLoading, setIsActionLoading] = useState(false);
  const [actionLoadError, setActionLoadError] = useState(false);
  const [actionRetryToken, setActionRetryToken] = useState(0);
  const [isSaving, setIsSaving] = useState(false);
  const providersLoadedRef = useRef(false);
  // Tracks the (actionId, retryToken) pair we last actually fetched, so the effect below can
  // no-op when it re-runs only because `getAction`/`tableIdFromUrl` got a new reference from an
  // unrelated parent re-render — otherwise it unmounts DataSourceDetail (back to the loading
  // spinner) and wipes the whole form even though nothing meaningful changed.
  const lastFetchedActionRef = useRef<{ id: string; retryToken: number } | null>(null);

  // Load CRM providers (once) for the "crm" browse mode.
  useEffect(() => {
    if (mode !== 'crm' || !isIntegrationsAuthReady || providersLoadedRef.current) return;
    providersLoadedRef.current = true;
    setIsProvidersLoading(true);
    getProviders()
      .then(res => setProviders((res.data ?? []).filter(p => p.categories?.includes('crm'))))
      .catch(() => setProviders([]))
      .finally(() => setIsProvidersLoading(false));
  }, [mode, isIntegrationsAuthReady, getProviders]);

  // Load a provider's CRM actions once selected.
  useEffect(() => {
    if (!selectedProvider || !isAuthReady) return;
    let cancelled = false;
    setIsActionsLoading(true);
    setActions([]);
    getActions({ packageId: selectedProvider.id, categories: ['crm'], outputsMultipleResults: true, isActive: true, limit: 100 })
      .then(res => { if (!cancelled) setActions(res.data?.all ?? []); })
      .catch(() => { if (!cancelled) setActions([]); })
      .finally(() => { if (!cancelled) setIsActionsLoading(false); });
    return () => { cancelled = true; };
  }, [selectedProvider, isAuthReady, getActions]);

  // Fetch the full action detail whenever we enter the configure step (both CRM and Lead Search).
  useEffect(() => {
    if (!detailActionId || !isAuthReady) return;
    // Already have this exact action loaded — this run was triggered by `getAction`/
    // `tableIdFromUrl` getting a new reference, not by an actual need to refetch.
    if (lastFetchedActionRef.current?.id === detailActionId && lastFetchedActionRef.current?.retryToken === actionRetryToken) {
      return;
    }
    let cancelled = false;
    setIsActionLoading(true);
    setActionLoadError(false);
    setSelectedAction(null);
    getAction(detailActionId, tableIdFromUrl)
      .then(res => {
        if (cancelled) return;
        const resAny = res as unknown as { data?: Action };
        setSelectedAction(resAny?.data !== undefined ? resAny.data : (res as Action));
        lastFetchedActionRef.current = { id: detailActionId, retryToken: actionRetryToken };
      })
      .catch(() => { if (!cancelled) setActionLoadError(true); })
      .finally(() => { if (!cancelled) setIsActionLoading(false); });
    return () => { cancelled = true; };
  }, [detailActionId, isAuthReady, getAction, tableIdFromUrl, actionRetryToken]);

  // Keep the panel's sticky header in sync with the current step.
  useEffect(() => {
    if (subView === 'providers') {
      onHeaderChange({ title: 'Import from CRM', icon: Database, onBack: onExit });
    } else if (subView === 'actions') {
      onHeaderChange({
        title: selectedProvider?.displayName ?? 'Actions',
        icon: Database,
        onBack: () => { setSelectedProvider(null); setActions([]); setSubView('providers'); },
      });
    } else {
      // "detail"
      const backTo = mode === 'lead-search' ? onExit : () => { setSelectedAction(null); setDetailActionId(null); setSubView('actions'); };
      onHeaderChange({
        title: selectedAction?.displayName ?? (mode === 'lead-search' ? 'Lead Search' : 'Configure action'),
        icon: mode === 'lead-search' ? UserSearch : Database,
        onBack: backTo,
        backDisabled: isSaving,
      });
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [subView, selectedProvider, selectedAction, mode, isSaving]);

  const handleProviderClick = (provider: IntegrationProvider) => {
    setSelectedProvider(provider);
    setSubView('actions');
  };

  const handleActionClick = (action: Action) => {
    setDetailActionId(action.id);
    setSubView('detail');
  };

  if (subView === 'detail') {
    if (isActionLoading) {
      return (
        <div className="flex flex-1 items-center justify-center p-8">
          <Loader2 className="h-5 w-5 animate-spin text-muted-foreground" />
        </div>
      );
    }
    if (actionLoadError || !selectedAction) {
      return (
        <div className="flex flex-1 flex-col items-center justify-center gap-3 p-8 text-center">
          <p className="text-sm text-muted-foreground">Failed to load this action's details.</p>
          <Button variant="outline" size="sm" onClick={() => setActionRetryToken(t => t + 1)}>
            Retry
          </Button>
        </div>
      );
    }
    return (
      <DataSourceDetail
        action={selectedAction}
        tableId=""
        tableColumns={[]}
        onSave={onSuccess}
        resolveTableId={resolveTableId}
        onSavingChange={setIsSaving}
        initialFormValues={mode === 'lead-search' ? leadSearchInitialFormValues : undefined}
        disableOptionalFieldSelection={disableOptionalFieldSelection}
      />
    );
  }

  if (subView === 'actions') {
    return (
      <div className="flex flex-col gap-3 overflow-y-auto p-4">
        {isActionsLoading ? (
          <div className="flex flex-1 items-center justify-center py-8">
            <Loader2 className="h-5 w-5 animate-spin text-muted-foreground" />
          </div>
        ) : actions.length === 0 ? (
          <p className="py-8 text-center text-sm text-muted-foreground">
            No CRM actions available for this integration.
          </p>
        ) : (
          actions.map(action => (
            <ApiActionCard key={action.id} action={action} onClick={() => handleActionClick(action)} />
          ))
        )}
      </div>
    );
  }

  // "providers"
  return (
    <div className="flex flex-col gap-3 overflow-y-auto p-4">
      {isProvidersLoading ? (
        <div className="flex flex-1 items-center justify-center py-8">
          <Loader2 className="h-5 w-5 animate-spin text-muted-foreground" />
        </div>
      ) : providers.length === 0 ? (
        <p className="py-8 text-center text-sm text-muted-foreground">No integrations available.</p>
      ) : (
        <>
          <p className="text-xs text-muted-foreground">Select an integration to see its available CRM actions.</p>
          {providers.map(provider => (
            <IntegrationCard key={provider.id} provider={provider} onClick={() => handleProviderClick(provider)} />
          ))}
        </>
      )}
    </div>
  );
}
