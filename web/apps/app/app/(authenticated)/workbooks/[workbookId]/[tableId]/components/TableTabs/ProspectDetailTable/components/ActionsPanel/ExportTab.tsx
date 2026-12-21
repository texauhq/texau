"use client";

import { AssetIcon } from '@/components/AssetIcon';
import { Loader2 } from "lucide-react";
import { useState, useRef, useEffect, type FC } from "react";
import { useWorkspaceTablesApi } from "@/services/workspaceTablesApi";
import { useBilling } from "@/store/hooks/useBilling";
import { useBillingEnabled } from "@/providers/CapabilitiesProvider";
import type { Action, TableColumn } from "@/services/types";
import type { IntegrationProvider } from "@/services/integrationsApi";
import {
    type ExportSubView,
    type SubViewHeaderState,
    type ActionSaveConfig,
    type CreditBadge,
    EXPORT_ITEMS,
    UpgradeLockView,
    SourceItemCard,
    IntegrationCard,
    ApiActionCard,
    ApiActionDetailView,
    useSaveActionColumn,
} from "./shared";
import { OutgoingWebhookForm } from "../../../MenuModalBody/WebhooksModal/OutgoingWebhookForm";

const ACTIONS_PAGE_LIMIT = 25;

interface ExportTabProps {
    isActive: boolean;
    providers: IntegrationProvider[];
    isProvidersLoading: boolean;
    workspaceId: string | undefined;
    tableId: string;
    existingColumns: TableColumn[];
    search: string;
    onExportCsv: () => void;
    onClose: () => void;
    onHeaderChange: (state: SubViewHeaderState) => void;
    onActionColumnSaved: () => void;
}

export const ExportTab: FC<ExportTabProps> = ({
    isActive,
    providers,
    isProvidersLoading,
    workspaceId,
    tableId,
    existingColumns,
    search,
    onExportCsv,
    onClose,
    onHeaderChange,
    onActionColumnSaved,
}) => {
    const { getActions, getAction, isAuthReady } = useWorkspaceTablesApi();
    const { saveActionColumn, isSaving, saveError } = useSaveActionColumn(tableId);
    const { subscription } = useBilling();
    const billing = useBillingEnabled();

    // Same gate as WebhookTypeSelectionDialog / OutgoingWebhooksTab: outgoing
    // webhooks need the webhooks entitlement AND two-way sync.
    const isOutgoingWebhookLocked =
        billing &&
        (!subscription?.entitlements?.webhooksEnabled ||
        subscription?.entitlements?.crmSyncDirection === "one_way");
    const outgoingWebhookLockMessage = !subscription?.entitlements?.webhooksEnabled
        ? "Webhooks are not available on your current plan."
        : "Outgoing webhooks require two-way sync. Upgrade your plan to enable this feature.";

    const [exportSubView, setExportSubView] = useState<ExportSubView>("main");
    const [selectedProvider, setSelectedProvider] = useState<IntegrationProvider | null>(null);
    const [crmActions, setCrmActions] = useState<Action[]>([]);
    const [crmPage, setCrmPage] = useState(0);
    const [crmTotalPages, setCrmTotalPages] = useState(1);
    const [crmNextBuffer, setCrmNextBuffer] = useState<Action[] | null>(null);
    const [isCrmInitialLoading, setIsCrmInitialLoading] = useState(false);
    const crmPrefetchingPageRef = useRef<number | null>(null);
    const [selectedApiAction, setSelectedApiAction] = useState<Action | null>(null);
    const [isApiActionLoading, setIsApiActionLoading] = useState(false);
    // Where "back" from action-detail should land: "main" for search-result entries
    // (there's no list to return to), "crm-actions" for the CRM browse flow.
    const [actionDetailReturnView, setActionDetailReturnView] = useState<"main" | "crm-actions">("crm-actions");
    const [debouncedSearch, setDebouncedSearch] = useState('');
    const [searchResults, setSearchResults] = useState<Action[] | null>(null);
    const [isSearchLoading, setIsSearchLoading] = useState(false);

    // Reset when tab becomes inactive
    useEffect(() => {
        if (!isActive) {
            setExportSubView("main");
        }
    }, [isActive]);

    // Debounce search input
    useEffect(() => {
        if (!search) {
            setDebouncedSearch('');
            setSearchResults(null);
            return;
        }
        const timer = setTimeout(() => setDebouncedSearch(search), 300);
        return () => clearTimeout(timer);
    }, [search]);

    // Fetch search results scoped to outgoing crm actions, same as the crm-actions list
    useEffect(() => {
        if (!isActive || !debouncedSearch || !isAuthReady) return;

        let cancelled = false;
        setIsSearchLoading(true);
        getActions({ categories: ["crm"], outputsMultipleResults: false, crmDirection: "outgoing", isActive: true, search: debouncedSearch })
            .then(res => { if (!cancelled) setSearchResults(res.data?.all ?? []); })
            .catch(() => { if (!cancelled) setSearchResults([]); })
            .finally(() => { if (!cancelled) setIsSearchLoading(false); });

        return () => { cancelled = true; };
    }, [isActive, debouncedSearch, isAuthReady, getActions]);

    // Sync header state
    useEffect(() => {
        if (!isActive) return;

        if (exportSubView === "main") {
            onHeaderChange(null);
        } else if (exportSubView === "webhook-out") {
            onHeaderChange({
                title: "Send via webhook",
                onBack: () => setExportSubView("main"),
            });
        } else if (exportSubView === "integrations") {
            onHeaderChange({
                title: "CRM / integrations",
                onBack: () => setExportSubView("main"),
            });
        } else if (exportSubView === "crm-actions") {
            const icon = selectedProvider?.iconUrl
                ? <AssetIcon src={selectedProvider.iconUrl} alt="" className="h-4 w-4 rounded object-contain" />
                : undefined;
            onHeaderChange({
                title: selectedProvider?.displayName ?? "Actions",
                icon,
                onBack: () => {
                    setCrmActions([]);
                    setCrmNextBuffer(null);
                    setCrmPage(0);
                    setCrmTotalPages(1);
                    crmPrefetchingPageRef.current = null;
                    setSelectedApiAction(null);
                    setSelectedProvider(null);
                    setExportSubView("integrations");
                },
            });
        } else if (exportSubView === "action-detail") {
            const icon = selectedApiAction?.iconUrl
                ? <AssetIcon src={selectedApiAction.iconUrl} alt="" className="h-4 w-4 rounded object-contain" />
                : undefined;
            onHeaderChange({
                title: selectedApiAction?.displayName ?? "Action",
                icon,
                onBack: () => {
                    setSelectedApiAction(null);
                    setExportSubView(actionDetailReturnView);
                },
            });
        }
    // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [exportSubView, selectedApiAction, selectedProvider, actionDetailReturnView, isActive]);

    // Fetch outbound CRM page 1 when a provider is selected
    useEffect(() => {
        if (!selectedProvider || !isAuthReady) return;

        let cancelled = false;
        setIsCrmInitialLoading(true);
        setCrmActions([]);
        setCrmNextBuffer(null);
        setCrmTotalPages(1);
        crmPrefetchingPageRef.current = null;
        getActions({
            packageId: selectedProvider.id, categories: ["crm"], outputsMultipleResults: false, crmDirection: "outgoing", isActive: true, page: 1, limit: ACTIONS_PAGE_LIMIT,
        })
            .then(res => {
                if (cancelled) return;
                setCrmActions(res.data?.all ?? []);
                setCrmTotalPages(res.pagination?.totalPages ?? 1);
                setCrmPage(1);
            })
            .catch(() => { if (!cancelled) setCrmPage(1); })
            .finally(() => { if (!cancelled) setIsCrmInitialLoading(false); });

        return () => { cancelled = true; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [selectedProvider?.id, isAuthReady, getActions]);

    // Silently prefetch next outbound CRM page when current page advances
    useEffect(() => {
        if (!selectedProvider || !isAuthReady || crmPage === 0 || crmPage >= crmTotalPages) return;

        const nextPage = crmPage + 1;
        if (crmPrefetchingPageRef.current === nextPage) return;
        crmPrefetchingPageRef.current = nextPage;

        let cancelled = false;
        getActions({
            packageId: selectedProvider.id, categories: ["crm"], outputsMultipleResults: false, crmDirection: "outgoing", isActive: true, page: nextPage, limit: ACTIONS_PAGE_LIMIT,
        })
            .then(res => { if (!cancelled) setCrmNextBuffer(res.data?.all ?? []); })
            .catch(() => {});

        return () => { cancelled = true; };
    }, [selectedProvider?.id, isAuthReady, crmPage, crmTotalPages, getActions]);

    // Fetch full action detail when an outbound CRM action is selected
    useEffect(() => {
        if (exportSubView !== "action-detail" || !selectedApiAction || !isAuthReady) return;

        let cancelled = false;
        setIsApiActionLoading(true);
        getAction(selectedApiAction.id, tableId)
            .then(actionData => {
                if (!cancelled) {
                    // Merge over the list item: the detail payload can omit fields the
                    // list already had (categories/packageId drive the account section).
                    setSelectedApiAction(prev => (prev ? { ...prev, ...actionData } : actionData));
                }
            })
            .catch(() => { /* keep existing selectedApiAction */ })
            .finally(() => {
                if (!cancelled) setIsApiActionLoading(false);
            });

        return () => { cancelled = true; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [exportSubView, isAuthReady]);

    const handleExportItemClick = (id: string) => {
        if (id === "export-csv")     { onExportCsv(); onClose(); return; }
        if (id === "export-webhook") { setExportSubView("webhook-out"); return; }
        if (id === "export-crm")     { setExportSubView("integrations"); return; }
    };

    const handleProviderClick = (provider: IntegrationProvider) => {
        setSelectedProvider(provider);
        setExportSubView("crm-actions");
    };

    const handleCrmActionClick = (action: Action) => {
        setActionDetailReturnView("crm-actions");
        setSelectedApiAction(action);
        setExportSubView("action-detail");
    };

    const handleSearchResultClick = (action: Action) => {
        setActionDetailReturnView("main");
        setSelectedApiAction(action);
        setExportSubView("action-detail");
    };

    const handleSaveApiAction = async (config: ActionSaveConfig) => {
        if (!selectedApiAction) return;
        try {
            await saveActionColumn(selectedApiAction, config);
            onActionColumnSaved();
            setSelectedApiAction(null);
            setExportSubView(actionDetailReturnView);
        } catch {
            /* apiClient already surfaces an error toast */
        }
    };

    const handleCrmScroll = (e: React.UIEvent<HTMLDivElement>) => {
        if (!crmNextBuffer) return;
        const el = e.currentTarget;
        if (el.scrollHeight - el.scrollTop - el.clientHeight < 120) {
            setCrmActions(prev => [...prev, ...crmNextBuffer]);
            setCrmNextBuffer(null);
            setCrmPage(p => p + 1);
        }
    };

    if (!isActive) return null;

    if (exportSubView === "webhook-out") {
        if (isOutgoingWebhookLocked) {
            return <UpgradeLockView description={outgoingWebhookLockMessage} />;
        }
        return (
            <div className="flex min-h-0 flex-1 flex-col overflow-y-auto animate-in fade-in-0 slide-in-from-right-4 duration-200">
                <OutgoingWebhookForm
                    tableId={tableId}
                    workspaceId={workspaceId}
                    onBack={() => setExportSubView("main")}
                    onWebhookCreated={() => {
                        onActionColumnSaved();
                    }}
                    webhookConfig={null}
                />
            </div>
        );
    }

    if (exportSubView === "action-detail" && selectedApiAction) {
        return isApiActionLoading ? (
            <div className="flex flex-1 items-center justify-center">
                <Loader2 className="h-5 w-5 animate-spin text-muted-foreground" />
            </div>
        ) : (
            <ApiActionDetailView
                action={selectedApiAction}
                existingColumns={existingColumns}
                onSave={handleSaveApiAction}
                isSaving={isSaving}
                saveError={saveError}
                onColumnCreated={onActionColumnSaved}
            />
        );
    }

    if (exportSubView === "crm-actions") {
        return (
            <div className="flex h-full flex-col gap-3 overflow-y-auto p-4" onScroll={handleCrmScroll}>
                {isCrmInitialLoading ? (
                    <div className="flex flex-1 items-center justify-center py-8">
                        <Loader2 className="h-5 w-5 animate-spin text-muted-foreground" />
                    </div>
                ) : crmActions.length === 0 ? (
                    <p className="py-8 text-center text-sm text-muted-foreground">
                        No CRM export actions available for this integration.
                    </p>
                ) : (
                    crmActions.map(action => (
                        <ApiActionCard key={action.id} action={action} onClick={() => handleCrmActionClick(action)} />
                    ))
                )}
            </div>
        );
    }

    if (exportSubView === "integrations") {
        return (
            <div className="flex flex-col gap-3 overflow-y-auto p-4">
                {isProvidersLoading ? (
                    <div className="flex flex-1 items-center justify-center py-8">
                        <Loader2 className="h-5 w-5 animate-spin text-muted-foreground" />
                    </div>
                ) : providers.length === 0 ? (
                    <p className="py-8 text-center text-sm text-muted-foreground">
                        No integrations available.
                    </p>
                ) : (
                    <>
                        <p className="text-xs text-muted-foreground">
                            Select an integration to see its available CRM export actions.
                        </p>
                        {providers.map(provider => (
                            <IntegrationCard key={provider.id} provider={provider} onClick={() => handleProviderClick(provider)} />
                        ))}
                    </>
                )}
            </div>
        );
    }

    // main
    const exportItems = EXPORT_ITEMS.map(item =>
        item.id === "export-webhook" && isOutgoingWebhookLocked
            ? { ...item, badge: { type: "upgrade" } as CreditBadge }
            : item
    );
    const filteredExportItems = search
        ? exportItems.filter(item => item.label.toLowerCase().includes(search.toLowerCase()))
        : exportItems;

    if (search) {
        return (
            <div className="flex flex-col gap-3 overflow-y-auto p-4">
                {filteredExportItems.map(item => (
                    <SourceItemCard key={item.id} item={item} onClick={() => handleExportItemClick(item.id)} />
                ))}
                {isSearchLoading || !searchResults ? (
                    <div className="flex flex-1 items-center justify-center py-8">
                        <Loader2 className="h-5 w-5 animate-spin text-muted-foreground" />
                    </div>
                ) : searchResults.length === 0 && filteredExportItems.length === 0 ? (
                    <p className="py-8 text-center text-sm text-muted-foreground">
                        No exact matches for &ldquo;{search}&rdquo;
                    </p>
                ) : (
                    searchResults.map(action => (
                        <ApiActionCard key={action.id} action={action} onClick={() => handleSearchResultClick(action)} />
                    ))
                )}
            </div>
        );
    }

    return (
        <div className="flex flex-col gap-3 overflow-y-auto p-4">
            {filteredExportItems.map(item => (
                <SourceItemCard key={item.id} item={item} onClick={() => handleExportItemClick(item.id)} />
            ))}
        </div>
    );
};
