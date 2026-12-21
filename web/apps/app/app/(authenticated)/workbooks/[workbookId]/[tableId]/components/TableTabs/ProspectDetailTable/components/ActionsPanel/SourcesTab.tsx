"use client";

import { AssetIcon } from '@/components/AssetIcon';
import { Button } from "@repo/design-system/components/ui/button";
import { Loader2 } from "lucide-react";
import { useState, useRef, useEffect, type FC } from "react";
import { useWorkspaceTablesApi } from "@/services/workspaceTablesApi";
import { useBilling } from "@/store/hooks/useBilling";
import { useBillingEnabled } from "@/providers/CapabilitiesProvider";
import { LEAD_SEARCH_ACTION_ID } from "@/constants/actions";
import type { Action, ImportCreateRequest, ImportUploadResponse, TableColumn } from "@/services/types";
import type { IntegrationProvider } from "@/services/integrationsApi";
import {
    type SourceSubView,
    type SubViewHeaderState,
    type ActionSaveConfig,
    type CreditBadge,
    SOURCE_ITEMS,
    UpgradeLockView,
    SourceItemCard,
    IntegrationCard,
    ApiActionCard,
    ApiActionDetailView,
    useSaveActionColumn,
} from "./shared";
import { CsvImportPanelView } from "../CsvImportPanelView";
import { WebhookConfigView } from "../../../MenuModalBody/WebhooksModal/WebhookConfigView";
import { DataSourceDetail } from "../../../MenuModalBody/DataSourceModal/DataSourceDetail";

const ACTIONS_PAGE_LIMIT = 25;

interface SourcesTabProps {
    isActive: boolean;
    providers: IntegrationProvider[];
    isProvidersLoading: boolean;
    workspaceId: string | undefined;
    tableId: string;
    existingColumns: TableColumn[];
    search: string;
    onFileUpload: (file: File) => Promise<ImportUploadResponse>;
    onImportComplete: (req: Omit<ImportCreateRequest, "workspaceId">) => Promise<void>;
    onHeaderChange: (state: SubViewHeaderState) => void;
    onActionColumnSaved: () => void;
    /** Starts row polling after a datasource column (e.g. Lead Search) kicks off a run */
    onPollTableRows?: (pollInterval: number, targetType: string, targetIds: string[], jobId?: string | string[]) => void;
    /** Deep-link: auto-select this provider (by packageId) and jump to its CRM actions */
    requestPackageId?: string;
    /** Deep-link: once the provider's actions load, auto-open this specific action's detail */
    requestActionId?: string;
    /** Deep-link: jump straight to this sub-view once (e.g. Guided Setup's "Import from Webhook") */
    requestSubView?: "csv-import" | "webhook-incoming";
    /** Called once the deep-linked sub-view has been applied, so the parent can clear the
     *  one-shot request (otherwise it re-fires every time this tab is re-activated). */
    onSubViewRequestHandled?: () => void;
    /** Opens the "Edit Column" view for the table's existing data source column. */
    onEditColumn?: (column: TableColumn) => void;
    /** Opens the "Edit Webhook" view for the table's existing webhook data source. */
    onEditWebhook?: (webhookConfigId: string) => void;
}

export const SourcesTab: FC<SourcesTabProps> = ({
    isActive,
    providers,
    isProvidersLoading,
    workspaceId,
    tableId,
    existingColumns,
    search,
    onFileUpload,
    onImportComplete,
    onHeaderChange,
    onActionColumnSaved,
    onPollTableRows,
    requestPackageId,
    requestActionId,
    requestSubView,
    onSubViewRequestHandled,
    onEditColumn,
    onEditWebhook,
}) => {
    const { getActions, getAction, isAuthReady } = useWorkspaceTablesApi();
    const { saveActionColumn, isSaving } = useSaveActionColumn(tableId);
    const { subscription } = useBilling();
    const billing = useBillingEnabled();

    // Incoming webhooks only need the webhooks entitlement (one-way sync still
    // allows data in) — same gate WebhookTypeSelectionDialog applies.
    const isIncomingWebhookLocked = billing && !subscription?.entitlements?.webhooksEnabled;

    const [sourceSubView, setSourceSubView] = useState<SourceSubView>("main");
    const [selectedProvider, setSelectedProvider] = useState<IntegrationProvider | null>(null);
    const [crmActions, setCrmActions] = useState<Action[]>([]);
    const [crmPage, setCrmPage] = useState(0);
    const [crmTotalPages, setCrmTotalPages] = useState(1);
    const [crmNextBuffer, setCrmNextBuffer] = useState<Action[] | null>(null);
    const [isCrmInitialLoading, setIsCrmInitialLoading] = useState(false);
    const crmPrefetchingPageRef = useRef<number | null>(null);
    const [selectedApiAction, setSelectedApiAction] = useState<Action | null>(null);
    const [isApiActionLoading, setIsApiActionLoading] = useState(false);
    // The action to load by id: a deep link or Find leads. attempt repeats it after a failure.
    const [actionRequest, setActionRequest] = useState<{ id: string; attempt: number } | null>(null);
    const [actionFailed, setActionFailed] = useState(false);
    // Where "back" from action-detail should land: "main" for lead-search/search-result
    // entries (there's no list to return to), "crm-actions" for the CRM browse flow.
    const [actionDetailReturnView, setActionDetailReturnView] = useState<"main" | "crm-actions">("crm-actions");
    const [debouncedSearch, setDebouncedSearch] = useState('');
    const [searchResults, setSearchResults] = useState<Action[] | null>(null);
    const [isSearchLoading, setIsSearchLoading] = useState(false);

    // Reset when tab becomes inactive
    useEffect(() => {
        if (!isActive) {
            setSourceSubView("main");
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

    // Fetch search results scoped to the crm category, same as the crm-actions list
    useEffect(() => {
        if (!isActive || !debouncedSearch || !isAuthReady) return;

        let cancelled = false;
        setIsSearchLoading(true);
        getActions({ categories: ["crm"], outputsMultipleResults: true, isActive: true, search: debouncedSearch })
            .then(res => { if (!cancelled) setSearchResults(res.data?.all ?? []); })
            .catch(() => { if (!cancelled) setSearchResults([]); })
            .finally(() => { if (!cancelled) setIsSearchLoading(false); });

        return () => { cancelled = true; };
    }, [isActive, debouncedSearch, isAuthReady, getActions]);

    // Deep link: jump straight to a specific sub-view (e.g. Guided Setup's webhook option).
    // Applied once, then the parent is told to clear the request — otherwise it would re-fire
    // every time this tab is re-activated (e.g. after the user backs out to "main" and switches
    // Actions Panel tabs), snapping them back into the sub-view they already left.
    useEffect(() => {
        if (!requestSubView || !isActive) return;
        setSourceSubView(requestSubView);
        onSubViewRequestHandled?.();
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [requestSubView, isActive]);

    // Deep link: once providers are loaded, auto-select the requested one and jump to its actions
    useEffect(() => {
        if (!requestPackageId || providers.length === 0) return;
        const provider = providers.find(p => p.id === requestPackageId);
        if (!provider) return;
        setSelectedProvider(provider);
        setSourceSubView("crm-actions");
    }, [requestPackageId, providers]);

    // Deep link: once a specific action is requested, fetch and open its detail view directly
    useEffect(() => {
        if (!requestActionId || !isAuthReady) return;
        // Only a link that names a provider has a CRM list to go back to.
        openActionById(requestActionId, requestPackageId ? "crm-actions" : "main");
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [requestActionId, requestPackageId, isAuthReady, tableId]);

    useEffect(() => {
        if (!actionRequest || !isAuthReady) return;

        let cancelled = false;
        setActionFailed(false);
        setIsApiActionLoading(true);
        getAction(actionRequest.id, tableId)
            .then(actionData => {
                if (cancelled) return;
                // A workspace without the action gets no data for it.
                if (actionData) setSelectedApiAction(actionData);
                else setActionFailed(true);
            })
            .catch(() => { if (!cancelled) setActionFailed(true); })
            .finally(() => { if (!cancelled) setIsApiActionLoading(false); });

        return () => { cancelled = true; };
        // getAction is left out: a new client must not reload a form that is being filled in.
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [actionRequest, isAuthReady, tableId]);

    // Sync header state based on current subview
    useEffect(() => {
        if (!isActive) return;

        if (sourceSubView === "main") {
            onHeaderChange(null);
        } else if (sourceSubView === "csv-import") {
            onHeaderChange({
                title: "Import CSV",
                onBack: () => {
                    setSourceSubView("main");
                },
            });
        } else if (sourceSubView === "webhook-incoming") {
            onHeaderChange({
                title: "Incoming webhook",
                onBack: () => {
                    setSourceSubView("main");
                },
            });
        } else if (sourceSubView === "integrations") {
            onHeaderChange({
                title: "CRM / data source",
                onBack: () => {
                    setSelectedProvider(null);
                    setSourceSubView("main");
                },
            });
        } else if (sourceSubView === "crm-actions") {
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
                    setSourceSubView("integrations");
                },
            });
        } else if (sourceSubView === "action-detail") {
            const icon = selectedApiAction?.iconUrl
                ? <AssetIcon src={selectedApiAction.iconUrl} alt="" className="h-4 w-4 rounded object-contain" />
                : undefined;
            onHeaderChange({
                title: selectedApiAction?.displayName ?? "Action",
                icon,
                onBack: () => {
                    setActionRequest(null);
                    setSelectedApiAction(null);
                    setSourceSubView(actionDetailReturnView);
                },
            });
        }
    // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [sourceSubView, selectedApiAction, selectedProvider, actionDetailReturnView, isActive]);

    // Fetch CRM page 1 when a provider is selected
    useEffect(() => {
        if (!selectedProvider || !isAuthReady) return;

        let cancelled = false;
        setIsCrmInitialLoading(true);
        setCrmActions([]);
        setCrmNextBuffer(null);
        setCrmTotalPages(1);
        crmPrefetchingPageRef.current = null;
        getActions({
            packageId: selectedProvider.id, categories: ["crm"], outputsMultipleResults: true, isActive: true, page: 1, limit: ACTIONS_PAGE_LIMIT,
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

    // Silently prefetch next CRM page when current page advances
    useEffect(() => {
        if (!selectedProvider || !isAuthReady || crmPage === 0 || crmPage >= crmTotalPages) return;

        const nextPage = crmPage + 1;
        if (crmPrefetchingPageRef.current === nextPage) return;
        crmPrefetchingPageRef.current = nextPage;

        let cancelled = false;
        getActions({
            packageId: selectedProvider.id, categories: ["crm"], outputsMultipleResults: true, isActive: true, page: nextPage, limit: ACTIONS_PAGE_LIMIT,
        })
            .then(res => { if (!cancelled) setCrmNextBuffer(res.data?.all ?? []); })
            .catch(() => {});

        return () => { cancelled = true; };
    }, [selectedProvider?.id, isAuthReady, crmPage, crmTotalPages, getActions]);

    // Fetch full action detail when an API action is selected (CRM flow)
    useEffect(() => {
        if (sourceSubView !== "action-detail" || !selectedApiAction || !isAuthReady) return;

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
    }, [sourceSubView, isAuthReady]);

    const openActionById = (id: string, returnView: "main" | "crm-actions") => {
        setActionDetailReturnView(returnView);
        setSelectedApiAction(null);
        setActionRequest({ id, attempt: 0 });
        setSourceSubView("action-detail");
    };

    const handleSourceItemClick = (id: string) => {
        // Clicking the source that matches the table's existing data source opens that
        // column's editor rather than kicking off a duplicate data-source flow.
        if (dataSourceColumn && id === dataSourceItemId) {
            if (dataSourceColumn.webhookConfigId) {
                onEditWebhook?.(dataSourceColumn.webhookConfigId);
                return;
            }
            // Action-backed data source (CRM / Lead Search) → open the Edit Column view.
            if (id !== "incoming-webhook") {
                onEditColumn?.(dataSourceColumn);
                return;
            }
            // Webhook data source with no resolvable config id → fall through to the
            // incoming-webhook view below so the user can still manage it.
        }
        if (id === "import-csv")       { setSourceSubView("csv-import"); return; }
        if (id === "incoming-webhook") { setSourceSubView("webhook-incoming"); return; }
        if (id === "crm-datasource")   { setSourceSubView("integrations"); return; }
        if (id === "lead-search") {
            openActionById(LEAD_SEARCH_ACTION_ID, "main");
            return;
        }
    };

    const handleProviderClick = (provider: IntegrationProvider) => {
        setSelectedProvider(provider);
        setSourceSubView("crm-actions");
    };

    const handleCrmActionClick = (action: Action) => {
        setActionDetailReturnView("crm-actions");
        setActionRequest(null);
        setSelectedApiAction(action);
        setSourceSubView("action-detail");
    };

    const handleSearchResultClick = (action: Action) => {
        setActionDetailReturnView("main");
        setActionRequest(null);
        setSelectedApiAction(action);
        setSourceSubView("action-detail");
    };

    const handleSaveApiAction = async (config: ActionSaveConfig) => {
        if (!selectedApiAction) return;
        try {
            await saveActionColumn(selectedApiAction, config);
            onActionColumnSaved();
            setSelectedApiAction(null);
            setSourceSubView("crm-actions");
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

    // A table may hold only one data source column. Once one exists, every option in the
    // Sources tab is disabled — adding another would create a second data source — with two
    // exceptions: Import CSV is always allowed (it appends rows rather than creating a data
    // source column), and the source that matches the existing data source stays enabled so
    // clicking it opens that column's editor instead of starting a duplicate.
    const dataSourceColumn = existingColumns.find(col => col.columnType === "datasource");
    const hasDataSource = Boolean(dataSourceColumn);
    const dataSourceLimitReason =
        "This table already has a data source. Delete the existing one before adding another.";

    // Maps the existing data source column back to the Sources-tab item that created it.
    // CRM and Lead Search columns are always action-backed (they carry an action_id);
    // a data source column with no action_id is the webhook-backed one.
    const dataSourceItemId = (() => {
        if (!dataSourceColumn) return null;
        if (dataSourceColumn.webhookConfigId) return "incoming-webhook";
        const actionId = dataSourceColumn.actionId ?? dataSourceColumn.datasourceConfig?.action_id;
        if (!actionId) return "incoming-webhook";
        if (actionId === LEAD_SEARCH_ACTION_ID) return "lead-search";
        return "crm-datasource";
    })();

    const isSourceItemDisabled = (itemId: string) =>
        hasDataSource && itemId !== "import-csv" && itemId !== dataSourceItemId;

    if (!isActive) return null;

    if (sourceSubView === "csv-import") {
        return (
            <CsvImportPanelView
                onFileUpload={onFileUpload}
                onImportComplete={onImportComplete}
                existingColumns={existingColumns}
                tableId={tableId}
                onBack={() => setSourceSubView("main")}
            />
        );
    }

    if (sourceSubView === "webhook-incoming") {
        if (isIncomingWebhookLocked) {
            return <UpgradeLockView description="Webhooks are not available on your current plan." />;
        }
        return (
            <div className="flex min-h-0 flex-1 flex-col overflow-y-auto animate-in fade-in-0 slide-in-from-right-4 duration-200">
                <WebhookConfigView
                    onBack={() => setSourceSubView("main")}
                    webhookConfig={null}
                    workspaceId={workspaceId}
                    webhookId={null}
                    onWebhookCreated={onActionColumnSaved}
                    onColumnCreated={onActionColumnSaved}
                    panelMode
                />
            </div>
        );
    }

    if (sourceSubView === "action-detail") {
        if (actionRequest && actionFailed) {
            return (
                <div role="alert" className="flex flex-1 flex-col items-center justify-center gap-3 p-4 text-center">
                    <p className="font-medium text-sm">This did not load</p>
                    <p className="text-muted-foreground text-sm">Nothing was charged. Try again in a moment.</p>
                    <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        onClick={() => setActionRequest({ ...actionRequest, attempt: actionRequest.attempt + 1 })}
                    >
                        Try again
                    </Button>
                </div>
            );
        }
        if (isApiActionLoading || !selectedApiAction) {
            return (
                <div className="flex flex-1 items-center justify-center">
                    <Loader2 className="h-5 w-5 animate-spin text-muted-foreground" />
                </div>
            );
        }
        return (
            <DataSourceDetail
                action={selectedApiAction}
                tableId={tableId}
                tableColumns={existingColumns}
                onSave={() => {
                    onActionColumnSaved();
                    setActionRequest(null);
                    setSelectedApiAction(null);
                    setSourceSubView(actionDetailReturnView);
                }}
                onPollTableRows={onPollTableRows}
            />
        );
    }

    if (sourceSubView === "crm-actions") {
        return (
            <div className="flex h-full flex-col gap-3 overflow-y-auto p-4" onScroll={handleCrmScroll}>
                {isCrmInitialLoading ? (
                    <div className="flex flex-1 items-center justify-center py-8">
                        <Loader2 className="h-5 w-5 animate-spin text-muted-foreground" />
                    </div>
                ) : crmActions.length === 0 ? (
                    <p className="py-8 text-center text-sm text-muted-foreground">
                        No CRM actions available for this integration.
                    </p>
                ) : (
                    crmActions.map(action => (
                        <ApiActionCard
                            key={action.id}
                            action={action}
                            onClick={() => handleCrmActionClick(action)}
                            disabled={hasDataSource}
                            disabledReason={dataSourceLimitReason}
                        />
                    ))
                )}
            </div>
        );
    }

    if (sourceSubView === "integrations") {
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
                            Select an integration to see its available CRM actions.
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
    const sourceItems = SOURCE_ITEMS.map(item =>
        item.id === "incoming-webhook" && isIncomingWebhookLocked
            ? { ...item, badge: { type: "upgrade" } as CreditBadge }
            : item
    );
    const filteredSourceItems = search
        ? sourceItems.filter(item => item.label.toLowerCase().includes(search.toLowerCase()))
        : sourceItems;

    if (search) {
        return (
            <div className="flex flex-col gap-3 overflow-y-auto p-4">
                {filteredSourceItems.map(item => (
                    <SourceItemCard
                        key={item.id}
                        item={item}
                        onClick={() => handleSourceItemClick(item.id)}
                        disabled={isSourceItemDisabled(item.id)}
                        disabledReason={dataSourceLimitReason}
                    />
                ))}
                {isSearchLoading || !searchResults ? (
                    <div className="flex flex-1 items-center justify-center py-8">
                        <Loader2 className="h-5 w-5 animate-spin text-muted-foreground" />
                    </div>
                ) : searchResults.length === 0 && filteredSourceItems.length === 0 ? (
                    <p className="py-8 text-center text-sm text-muted-foreground">
                        No exact matches for &ldquo;{search}&rdquo;
                    </p>
                ) : (
                    searchResults.map(action => (
                        <ApiActionCard
                            key={action.id}
                            action={action}
                            onClick={() => handleSearchResultClick(action)}
                            disabled={hasDataSource}
                            disabledReason={dataSourceLimitReason}
                        />
                    ))
                )}
            </div>
        );
    }

    return (
        <div className="flex flex-col gap-3 overflow-y-auto p-4">
            {filteredSourceItems.map(item => (
                <SourceItemCard
                    key={item.id}
                    item={item}
                    onClick={() => handleSourceItemClick(item.id)}
                    disabled={isSourceItemDisabled(item.id)}
                    disabledReason={dataSourceLimitReason}
                />
            ))}
        </div>
    );
};
