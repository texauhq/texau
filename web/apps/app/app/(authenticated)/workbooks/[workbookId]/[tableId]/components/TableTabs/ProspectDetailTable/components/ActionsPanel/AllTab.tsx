"use client";

import { AssetIcon } from '@/components/AssetIcon';
import { Globe, Loader2, Sparkles } from "lucide-react";
import { useState, useRef, useEffect, useMemo, type FC } from "react";
import { useWorkspaceTablesApi } from "@/services/workspaceTablesApi";
import { useBilling } from "@/store/hooks/useBilling";
import { useBillingEnabled } from "@/providers/CapabilitiesProvider";
import type { Action, TableColumn } from "@/services/types";
import { ACTIVE_ACTIONS_FILTER, mergeSearchResults, searchTerms } from "@/lib/actionSearch";
import { groupByGoal, gtmRank } from "../v3/EnrichmentPanel";
import { isChecklistEnrichment } from "./EnrichmentsTab";
import { ActionFavoriteButton, useActionFavorites } from "./actionFavorites";
import { AI_HTTP_ITEMS, type SubViewHeaderState, type ActionSaveConfig, type CreditBadge, ApiActionCard, ApiActionDetailView, SourceItemCard, UpgradeLockView, useSaveActionColumn } from "./shared";
import { AiColumnPanelContent } from "../../../MenuModalBody/AIColumnModal/AiColumnPanelContent";
import { HttpColumnForm } from "../../../MenuModalBody/HttpColumnModal/HttpColumnForm";
import { CreateFormulaColumnModal } from "../../../MenuModalBody/CreateFormulaColumnModal";

const ACTIONS_PAGE_LIMIT = 25;

type FixedSubView = "list" | "ai-column" | "http-column" | "formula-column";

interface AllTabProps {
    isActive: boolean;
    tableId: string;
    search: string;
    existingColumns: TableColumn[];
    onHeaderChange: (state: SubViewHeaderState) => void;
    onActionColumnSaved: () => void;
    onEnrichmentAdded?: () => void;
    onClose: () => void;
}

export const AllTab: FC<AllTabProps> = ({
    isActive,
    tableId,
    search,
    existingColumns,
    onHeaderChange,
    onActionColumnSaved,
    onEnrichmentAdded,
    onClose,
}) => {
    const { getActions, getAction, isAuthReady } = useWorkspaceTablesApi();
    const { saveActionColumn, isSaving, saveError } = useSaveActionColumn(tableId);
    const { subscription } = useBilling();
    const billing = useBillingEnabled();
    const favorites = useActionFavorites();

    function renderActionCard(action: Action, dataTour?: string) {
        return (
            <ApiActionCard
                key={action.id}
                action={action}
                onClick={() => setSelectedAllAction(action)}
                dataTour={dataTour}
                favorite={isChecklistEnrichment(action) && (
                    <ActionFavoriteButton actionKey={action.actionKey} actionId={action.id} favorites={favorites} />
                )}
            />
        );
    }

    // Same gate as the column header's "+" insert menu (useAgColumnDefs.tsx)
    const isHttpColumnLocked = billing && !subscription?.entitlements?.httpApiEnabled;

    const [selectedAllAction, setSelectedAllAction] = useState<Action | null>(null);
    const [isAllActionLoading, setIsAllActionLoading] = useState(false);
    const [debouncedSearch, setDebouncedSearch] = useState('');
    const [searchApiResults, setSearchApiResults] = useState<Action[] | null>(null);
    const [searchApiSuggested, setSearchApiSuggested] = useState<Action[]>([]);
    const [isSearchLoading, setIsSearchLoading] = useState(false);
    const [allActions, setAllActions] = useState<Action[]>([]);
    const allGroups = useMemo(() => groupByGoal(allActions), [allActions]);
    const [allPage, setAllPage] = useState(0);
    const [allTotalPages, setAllTotalPages] = useState(1);
    const [allNextBuffer, setAllNextBuffer] = useState<Action[] | null>(null);
    const [isAllActionsLoading, setIsAllActionsLoading] = useState(false);
    const allPrefetchingPageRef = useRef<number | null>(null);
    const [fixedSubView, setFixedSubView] = useState<FixedSubView>("list");

    // Reset when tab becomes inactive
    useEffect(() => {
        if (!isActive) {
            setSelectedAllAction(null);
            setSearchApiResults(null);
            setSearchApiSuggested([]);
            setFixedSubView("list");
            onHeaderChange(null);
        }
    // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [isActive]);

    // Sync header state for selected action / fixed shortcut sub-view
    useEffect(() => {
        if (!isActive) return;

        if (fixedSubView === "ai-column") {
            onHeaderChange({ title: "AI column", icon: <Sparkles className="h-4 w-4" />, onBack: () => setFixedSubView("list") });
        } else if (fixedSubView === "http-column") {
            onHeaderChange({ title: "HTTP column", icon: <Globe className="h-4 w-4" />, onBack: () => setFixedSubView("list") });
        } else if (selectedAllAction) {
            const icon = selectedAllAction.iconUrl
                ? <AssetIcon src={selectedAllAction.iconUrl} alt="" className="h-4 w-4 rounded object-contain" />
                : undefined;
            onHeaderChange({
                title: selectedAllAction.displayName ?? "Action",
                icon,
                onBack: () => setSelectedAllAction(null),
            });
        } else {
            onHeaderChange(null);
        }
    // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [selectedAllAction, fixedSubView, isActive]);

    const handleFixedItemClick = (id: string) => {
        if (id === "ai-column") { setFixedSubView("ai-column"); return; }
        if (id === "http-column") { setFixedSubView("http-column"); return; }
        if (id === "formula-column") { setFixedSubView("formula-column"); return; }
    };

    // Debounce search input
    useEffect(() => {
        if (!search) {
            setDebouncedSearch('');
            setSearchApiResults(null);
            setSearchApiSuggested([]);
            return;
        }
        const timer = setTimeout(() => setDebouncedSearch(search), 300);
        return () => clearTimeout(timer);
    }, [search]);

    // Fetch page 1 of all actions (by usage) for the default (no-search) view
    useEffect(() => {
        if (!isAuthReady || allPage !== 0) return;

        let cancelled = false;
        setIsAllActionsLoading(true);
        getActions({ ...ACTIVE_ACTIONS_FILTER, sortBy: "usageCount", sortOrder: "desc", page: 1, limit: ACTIONS_PAGE_LIMIT })
            .then(res => {
                if (cancelled) return;
                setAllActions(res.data?.all ?? []);
                setAllTotalPages(res.pagination?.totalPages ?? 1);
                setAllPage(1);
            })
            .catch(() => { if (!cancelled) setAllPage(1); })
            .finally(() => { if (!cancelled) setIsAllActionsLoading(false); });

        return () => { cancelled = true; };
    }, [isAuthReady, allPage, getActions]);

    // Silently prefetch the next page whenever the current page advances
    useEffect(() => {
        if (!isAuthReady || allPage === 0 || allPage >= allTotalPages) return;

        const nextPage = allPage + 1;
        if (allPrefetchingPageRef.current === nextPage) return;
        allPrefetchingPageRef.current = nextPage;

        let cancelled = false;
        getActions({ ...ACTIVE_ACTIONS_FILTER, sortBy: "usageCount", sortOrder: "desc", page: nextPage, limit: ACTIONS_PAGE_LIMIT })
            .then(res => { if (!cancelled) setAllNextBuffer(res.data?.all ?? []); })
            .catch(() => {});

        return () => { cancelled = true; };
    }, [isAuthReady, allPage, allTotalPages, getActions]);

    const handleAllScroll = (e: React.UIEvent<HTMLDivElement>) => {
        if (!allNextBuffer || search) return;
        const el = e.currentTarget;
        if (el.scrollHeight - el.scrollTop - el.clientHeight < 120) {
            setAllNextBuffer(buffer => {
                if (!buffer) return null;
                setAllActions(prev => [...prev, ...buffer]);
                setAllPage(p => p + 1);
                return null;
            });
        }
    };

    // Fetch search results from API
    useEffect(() => {
        if (!isActive || !debouncedSearch || !isAuthReady) return;

        let cancelled = false;
        setIsSearchLoading(true);
        Promise.allSettled(searchTerms(debouncedSearch).map(t => getActions({ ...ACTIVE_ACTIONS_FILTER, search: t })))
            .then(settled => {
                const responses = settled.flatMap(r => (r.status === "fulfilled" ? [r.value] : []));
                if (cancelled) return;
                setSearchApiResults(mergeSearchResults(responses.map(res => res.data?.all ?? []), gtmRank));
                setSearchApiSuggested(responses[0]?.data?.suggested ?? []);
            })
            .catch(() => { if (!cancelled) { setSearchApiResults([]); setSearchApiSuggested([]); } })
            .finally(() => { if (!cancelled) setIsSearchLoading(false); });

        return () => { cancelled = true; };
    }, [isActive, debouncedSearch, isAuthReady, getActions]);

    // Fetch action detail for all-tab selection
    useEffect(() => {
        if (!selectedAllAction || !isAuthReady) return;

        let cancelled = false;
        setIsAllActionLoading(true);
        getAction(selectedAllAction.id, tableId)
            .then(res => {
                if (!cancelled) {
                    const resAny = res as unknown as { data?: Action };
                    const actionData: Action = resAny?.data !== undefined ? resAny.data : res as Action;
                    setSelectedAllAction(actionData);
                }
            })
            .catch(() => {})
            .finally(() => {
                if (!cancelled) setIsAllActionLoading(false);
            });

        return () => { cancelled = true; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [selectedAllAction?.id, isAuthReady]);

    const handleSaveAllAction = async (config: ActionSaveConfig) => {
        if (!selectedAllAction) return;
        try {
            const created = await saveActionColumn(selectedAllAction, config);
            onActionColumnSaved();
            if (created?.data?.id && isChecklistEnrichment(selectedAllAction)) onEnrichmentAdded?.();
            setSelectedAllAction(null);
            onClose();
        } catch {
            /* apiClient already surfaces an error toast */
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
                columnOrder={existingColumns.length}
                onSuccess={() => { onActionColumnSaved(); setFixedSubView("list"); }}
            />
        );
    }

    if (selectedAllAction) {
        return isAllActionLoading ? (
            <div className="flex flex-1 items-center justify-center">
                <Loader2 className="h-5 w-5 animate-spin text-muted-foreground" />
            </div>
        ) : (
            <ApiActionDetailView
                action={selectedAllAction}
                existingColumns={existingColumns}
                onSave={handleSaveAllAction}
                isSaving={isSaving}
                saveError={saveError}
                onColumnCreated={onActionColumnSaved}
            />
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

    return (
        <div className="flex h-full flex-col gap-4 overflow-y-auto p-4" onScroll={handleAllScroll}>
            {search ? (
                <section className="flex flex-col gap-2">
                    {filteredFixedItems.map(item => (
                        <SourceItemCard key={item.id} item={item} onClick={() => handleFixedItemClick(item.id)} />
                    ))}
                    {isSearchLoading || !searchApiResults ? (
                        <div className="flex items-center justify-center py-8">
                            <Loader2 className="h-5 w-5 animate-spin text-muted-foreground" />
                        </div>
                    ) : searchApiResults.length > 0 ? (
                        <>
                            <div className="text-xs font-semibold text-muted-foreground">
                                Results
                            </div>
                            {searchApiResults.map((action, index) => renderActionCard(action, index === 0 ? "actions-first-result" : undefined))}
                        </>
                    ) : (
                        <div className="flex flex-col gap-3">
                            <p className="text-xs text-muted-foreground">
                                No exact matches for &ldquo;{search}&rdquo;
                            </p>
                            {searchApiSuggested.length > 0 && (
                                <>
                                    <div className="text-xs font-semibold text-muted-foreground">
                                        Can&apos;t find what you&apos;re looking for? Here&apos;s some you might like
                                    </div>
                                    {searchApiSuggested.map(action => renderActionCard(action))}
                                </>
                            )}
                        </div>
                    )}
                </section>
            ) : (
                <section className="flex flex-col gap-2">
                    {filteredFixedItems.map(item => (
                        <SourceItemCard key={item.id} item={item} onClick={() => handleFixedItemClick(item.id)} />
                    ))}
                    {isAllActionsLoading ? (
                        <div className="flex items-center justify-center py-8">
                            <Loader2 className="h-5 w-5 animate-spin text-muted-foreground" />
                        </div>
                    ) : (
                        allGroups.map(([goal, list]) => (
                            <div key={goal} className="flex flex-col gap-2">
                                <p className="text-xs font-semibold text-muted-foreground">{goal}</p>
                                {list.map(action => renderActionCard(action))}
                            </div>
                        ))
                    )}
                </section>
            )}
        </div>
    );
};
