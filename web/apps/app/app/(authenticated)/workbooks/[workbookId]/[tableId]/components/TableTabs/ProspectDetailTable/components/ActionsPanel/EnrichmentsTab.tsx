"use client";

import { AssetIcon } from '@/components/AssetIcon';
import { Globe, Loader2, Sparkles } from "lucide-react";
import { useState, useRef, useEffect, type FC } from "react";
import { useWorkspaceTablesApi } from "@/services/workspaceTablesApi";
import { useBilling } from "@/store/hooks/useBilling";
import { useBillingEnabled, useCapabilities } from "@/providers/CapabilitiesProvider";
import { actionRunsOnTexauCredits } from "@/lib/texauServices";
import type { Action, TableColumn } from "@/services/types";
import { EnrichmentPicker, gtmRank } from "../v3/EnrichmentPanel";
import { ACTIVE_ACTIONS_FILTER, mergeSearchResults, searchTerms } from "@/lib/actionSearch";
import { AI_HTTP_ITEMS, type SubViewHeaderState, type ActionSaveConfig, type CreditBadge, ApiActionCard, ApiActionDetailView, SourceItemCard, UpgradeLockView, isSourceAction, useSaveActionColumn } from "./shared";
import { AiColumnPanelContent } from "../../../MenuModalBody/AIColumnModal/AiColumnPanelContent";
import { HttpColumnForm } from "../../../MenuModalBody/HttpColumnModal/HttpColumnForm";
import { CreateFormulaColumnModal } from "../../../MenuModalBody/CreateFormulaColumnModal";

type FixedSubView = "list" | "ai-column" | "http-column" | "formula-column";

const ACTIONS_PAGE_LIMIT = 100;
const ENRICHMENT_FILTERS = { ...ACTIVE_ACTIONS_FILTER, categories: ["enrichment"], outputsMultipleResults: false };

const byGtmRank = (actions: Action[]) =>
    [...actions].sort((a, b) => gtmRank(a.displayName) - gtmRank(b.displayName));

export function isChecklistEnrichment(action: Action): boolean {
    const labels: (Action['actionLabels'] & { direction?: string }) | undefined = action.actionLabels;
    return action.categories?.includes('enrichment') === true && !isSourceAction(action) && labels?.direction !== 'outgoing';
}

interface EnrichmentsTabProps {
    isActive: boolean;
    allActions?: boolean;
    tableId: string;
    existingColumns: TableColumn[];
    search: string;
    onHeaderChange: (state: SubViewHeaderState) => void;
    onActionColumnSaved: () => void;
    onEnrichmentAdded?: () => void;
    onClose: () => void;
    /** Increments each time the panel is asked to jump straight to this tab (e.g. column-menu "add enrichment") */
    openRequestId?: number;
    openRequestDataSemanticType?: string;
    openRequestColumnOrder?: number;
    /** Flag-on enrichment panel: called with the new column id instead of closing. */
    onColumnAdded?: (columnId: string) => void;
    /** Flag-on enrichment panel: Try saves the column first, then hands its id over. */
    onTryColumn?: (columnId: string) => void;
    tryLabel?: string;
}

export const EnrichmentsTab: FC<EnrichmentsTabProps> = ({
    isActive,
    allActions = false,
    tableId,
    existingColumns,
    search,
    onHeaderChange,
    onActionColumnSaved,
    onEnrichmentAdded,
    onClose,
    openRequestId,
    openRequestDataSemanticType,
    openRequestColumnOrder,
    onColumnAdded,
    onTryColumn,
    tryLabel,
}) => {
    const { getActions, getAction, isAuthReady } = useWorkspaceTablesApi();
    const { saveActionColumn, isSaving, saveError } = useSaveActionColumn(tableId);
    const { subscription } = useBilling();
    const { richApiRequired } = useCapabilities();
    const billing = useBillingEnabled();

    // Same gate as the column header's "+" insert menu (useAgColumnDefs.tsx)
    const isHttpColumnLocked = billing && !subscription?.entitlements?.httpApiEnabled;

    const [enrichmentActions, setEnrichmentActions] = useState<Action[]>([]);
    const [enrichmentPage, setEnrichmentPage] = useState(0);
    const [enrichmentTotalPages, setEnrichmentTotalPages] = useState(1);
    const [enrichmentNextBuffer, setEnrichmentNextBuffer] = useState<Action[] | null>(null);
    const [isEnrichmentInitialLoading, setIsEnrichmentInitialLoading] = useState(false);
    const enrichmentPrefetchingPageRef = useRef<number | null>(null);
    const [selectedEnrichmentAction, setSelectedEnrichmentAction] = useState<Action | null>(null);
    const [isEnrichmentActionLoading, setIsEnrichmentActionLoading] = useState(false);
    const [debouncedSearch, setDebouncedSearch] = useState('');
    const [searchResults, setSearchResults] = useState<Action[] | null>(null);
    const [isSearchLoading, setIsSearchLoading] = useState(false);
    const [requestDataSemanticType, setRequestDataSemanticType] = useState<string | undefined>(undefined);
    const [requestColumnOrder, setRequestColumnOrder] = useState<number | undefined>(undefined);
    const [fixedSubView, setFixedSubView] = useState<FixedSubView>("list");

    // Apply the incoming open-request context (jump here + optional data-type filter/column position)
    useEffect(() => {
        if (!openRequestId) return;
        setRequestDataSemanticType(openRequestDataSemanticType);
        setRequestColumnOrder(openRequestColumnOrder);
    // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [openRequestId]);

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

    const filters = allActions ? ACTIVE_ACTIONS_FILTER : ENRICHMENT_FILTERS;
    useEffect(() => {
        if (!isActive || !debouncedSearch || !isAuthReady) return;

        let cancelled = false;
        setIsSearchLoading(true);
        Promise.allSettled(searchTerms(debouncedSearch).map(t => getActions({ ...filters, search: t })))
            .then(settled => { const responses = settled.flatMap(r => (r.status === "fulfilled" ? [r.value] : [])); if (!cancelled) setSearchResults(mergeSearchResults(responses.map(res => res.data?.all ?? []), gtmRank)); })
            .catch(() => { if (!cancelled) setSearchResults([]); })
            .finally(() => { if (!cancelled) setIsSearchLoading(false); });

        return () => { cancelled = true; };
    }, [isActive, debouncedSearch, isAuthReady, getActions, filters]);

    // Reset pagination whenever the requested data-type filter changes
    useEffect(() => {
        setEnrichmentPage(0);
        setEnrichmentActions([]);
        setEnrichmentNextBuffer(null);
        setEnrichmentTotalPages(1);
        enrichmentPrefetchingPageRef.current = null;
    }, [requestDataSemanticType, filters]);

    // Preload enrichment page 1 as soon as auth is ready (before user switches to the tab)
    useEffect(() => {
        if (!isAuthReady || enrichmentPage !== 0) return;

        let cancelled = false;
        setIsEnrichmentInitialLoading(true);
        getActions({
            ...filters, page: 1, limit: ACTIONS_PAGE_LIMIT,
            dataSemanticType: requestDataSemanticType,
        })
            .then(res => {
                if (cancelled) return;
                const actions = byGtmRank(res.data?.all ?? []);
                setEnrichmentActions(actions);
                setEnrichmentTotalPages(res.pagination?.totalPages ?? 1);
                setEnrichmentPage(1);
            })
            .catch(() => {
                if (!cancelled) setEnrichmentPage(1);
            })
            .finally(() => {
                if (!cancelled) setIsEnrichmentInitialLoading(false);
            });

        return () => { cancelled = true; };
    }, [isAuthReady, enrichmentPage, filters, requestDataSemanticType, getActions]);

    // Silently prefetch the next page whenever the current page advances
    useEffect(() => {
        if (!isAuthReady || enrichmentPage === 0 || enrichmentPage >= enrichmentTotalPages) return;

        const nextPage = enrichmentPage + 1;
        if (enrichmentPrefetchingPageRef.current === nextPage) return;
        enrichmentPrefetchingPageRef.current = nextPage;

        let cancelled = false;
        getActions({
            ...filters, page: nextPage, limit: ACTIONS_PAGE_LIMIT,
            dataSemanticType: requestDataSemanticType,
        })
            .then(res => {
                if (!cancelled) setEnrichmentNextBuffer(res.data?.all ?? []);
            })
            .catch(() => {});

        return () => { cancelled = true; };
    }, [isAuthReady, enrichmentPage, enrichmentTotalPages, getActions, filters, requestDataSemanticType]);

    // Fetch enrichment action detail when one is selected
    useEffect(() => {
        if (!selectedEnrichmentAction || !isAuthReady) return;

        let cancelled = false;
        setIsEnrichmentActionLoading(true);
        getAction(selectedEnrichmentAction.id, tableId)
            .then(res => {
                if (!cancelled) {
                    const resAny = res as unknown as { data?: Action };
                    const actionData: Action = resAny?.data !== undefined ? resAny.data : res as Action;
                    setSelectedEnrichmentAction(actionData);
                }
            })
            .catch(() => { /* keep existing */ })
            .finally(() => {
                if (!cancelled) setIsEnrichmentActionLoading(false);
            });

        return () => { cancelled = true; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [selectedEnrichmentAction?.id, isAuthReady]);

    // Sync header state
    useEffect(() => {
        if (!isActive) {
            setSelectedEnrichmentAction(null);
            setFixedSubView("list");
            onHeaderChange(null);
            return;
        }

        if (fixedSubView === "ai-column") {
            onHeaderChange({ title: "AI column", icon: <Sparkles className="h-4 w-4" />, onBack: () => setFixedSubView("list"), onTexauCredits: !richApiRequired });
        } else if (fixedSubView === "http-column") {
            onHeaderChange({ title: "HTTP column", icon: <Globe className="h-4 w-4" />, onBack: () => setFixedSubView("list") });
        } else if (selectedEnrichmentAction) {
            const icon = selectedEnrichmentAction.iconUrl
                ? <AssetIcon src={selectedEnrichmentAction.iconUrl} alt="" className="h-4 w-4 rounded object-contain" />
                : undefined;
            onHeaderChange({
                title: selectedEnrichmentAction.displayName ?? "Enrichment",
                icon,
                onBack: () => setSelectedEnrichmentAction(null),
                onTexauCredits: actionRunsOnTexauCredits(selectedEnrichmentAction, richApiRequired),
            });
        } else {
            onHeaderChange(null);
        }
    // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [selectedEnrichmentAction, fixedSubView, isActive, richApiRequired]);

    const handleFixedItemClick = (id: string) => {
        if (id === "ai-column") { setFixedSubView("ai-column"); return; }
        if (id === "http-column") { setFixedSubView("http-column"); return; }
        if (id === "formula-column") { setFixedSubView("formula-column"); return; }
    };

    const handleSaveEnrichmentAction = async (config: ActionSaveConfig) => {
        if (!selectedEnrichmentAction) return;
        try {
            const created = await saveActionColumn(selectedEnrichmentAction, { ...config, columnOrder: requestColumnOrder });
            onActionColumnSaved();
            if (created?.data?.id && isChecklistEnrichment(selectedEnrichmentAction)) onEnrichmentAdded?.();
            setSelectedEnrichmentAction(null);
            if (onColumnAdded && created?.data?.id) {
                onColumnAdded(created.data.id);
                return;
            }
            onClose();
        } catch {
            /* apiClient already surfaces an error toast */
        }
    };

    const handleTryEnrichmentAction = async (config: ActionSaveConfig) => {
        if (!selectedEnrichmentAction || !onTryColumn) return;
        try {
            const created = await saveActionColumn(selectedEnrichmentAction, { ...config, columnOrder: requestColumnOrder });
            onActionColumnSaved();
            if (created?.data?.id) {
                if (isChecklistEnrichment(selectedEnrichmentAction)) onEnrichmentAdded?.();
                onTryColumn(created.data.id);
            }
        } catch {
            /* apiClient already surfaces an error toast */
        }
    };

    const handleEnrichmentScroll = (e: React.UIEvent<HTMLDivElement>) => {
        if (!enrichmentNextBuffer) return;
        const el = e.currentTarget;
        if (el.scrollHeight - el.scrollTop - el.clientHeight < 120) {
            // Rank the merged list, not just the new page, so a ranked action from a later page moves up.
            // A ranked action on a page not loaded yet still shows only after scrolling; rank on the server if that matters.
            setEnrichmentActions(prev => byGtmRank([...prev, ...enrichmentNextBuffer]));
            setEnrichmentNextBuffer(null);
            setEnrichmentPage(p => p + 1);
        }
    };

    if (!isActive) return null;

    if (fixedSubView === "ai-column") {
        return (
            <AiColumnPanelContent
                onClose={() => setFixedSubView("list")}
                onSuccess={() => { onActionColumnSaved(); setFixedSubView("list"); }}
                tableId={tableId}
                tableColumns={existingColumns}
            />
        );
    }

    if (fixedSubView === "http-column") {
        if (isHttpColumnLocked) {
            return <UpgradeLockView description="HTTP columns are not available on your current plan." />;
        }
        return (
            <HttpColumnForm
                tableId={tableId}
                tableColumns={existingColumns}
                columnOrder={requestColumnOrder}
                onSuccess={() => { onActionColumnSaved(); setFixedSubView("list"); }}
            />
        );
    }

    if (fixedSubView === "formula-column") {
        return (
            <CreateFormulaColumnModal
                isOpen
                onClose={() => setFixedSubView("list")}
                tableId={tableId}
                columnOrder={requestColumnOrder ?? existingColumns.length}
                onSuccess={() => { onActionColumnSaved(); setFixedSubView("list"); }}
            />
        );
    }

    if (selectedEnrichmentAction) {
        return isEnrichmentActionLoading ? (
            <div className="flex flex-1 items-center justify-center">
                <Loader2 className="h-5 w-5 animate-spin text-muted-foreground" />
            </div>
        ) : (
            <ApiActionDetailView action={selectedEnrichmentAction} existingColumns={existingColumns} onSave={handleSaveEnrichmentAction} isSaving={isSaving} saveError={saveError} onColumnCreated={onActionColumnSaved} onTry={onTryColumn ? handleTryEnrichmentAction : undefined} tryLabel={tryLabel} />
        );
    }

    const fixedItems = AI_HTTP_ITEMS.map(item =>
        item.id === "http-column" && isHttpColumnLocked
            ? { ...item, badge: { type: "upgrade" } as CreditBadge }
            : item
    );
    const filteredFixedItems = search
        ? fixedItems.filter(item => searchTerms(search).some(t => item.label.toLowerCase().includes(t.toLowerCase())))
        : fixedItems;
    // Server search covers the whole catalog. Until it returns, filter the loaded page in the picker.
    const searching = search.trim().length > 0;
    const serverReady = searching && !isSearchLoading && searchResults !== null;
    const pickerActions = serverReady ? searchResults : enrichmentActions;
    const catalogLoading = isEnrichmentInitialLoading && enrichmentActions.length === 0 && !serverReady;
    const empty = catalogLoading || (searching && isSearchLoading) ? (
        <div className="flex flex-1 items-center justify-center py-8">
            <Loader2 className="h-5 w-5 animate-spin text-muted-foreground" />
        </div>
    ) : searching ? (
        <p className="py-8 text-center text-sm text-muted-foreground">
            No exact matches for &ldquo;{search}&rdquo;
        </p>
    ) : (
        <p className="py-8 text-center text-sm text-muted-foreground">
            No actions available.
        </p>
    );

    return (
        <div className="flex h-full flex-col gap-3 overflow-y-auto p-4" onScroll={searching ? undefined : handleEnrichmentScroll}>
            <EnrichmentPicker
                actions={pickerActions}
                search={serverReady ? "" : search}
                leading={filteredFixedItems.length > 0 ? filteredFixedItems.map(item => (
                    <SourceItemCard key={item.id} item={item} onClick={() => handleFixedItemClick(item.id)} />
                )) : null}
                renderAction={(action, favorite) => (
                    <ApiActionCard action={action} favorite={favorite} onClick={() => setSelectedEnrichmentAction(action)} />
                )}
                empty={empty}
            />
        </div>
    );
};
