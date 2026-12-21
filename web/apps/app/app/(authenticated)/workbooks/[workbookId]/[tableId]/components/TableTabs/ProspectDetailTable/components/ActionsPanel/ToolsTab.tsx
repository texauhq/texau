"use client";

import { AssetIcon } from '@/components/AssetIcon';
import { Loader2 } from "lucide-react";
import { useState, useRef, useEffect, type FC } from "react";
import { useWorkspaceTablesApi } from "@/services/workspaceTablesApi";
import type { Action, TableColumn } from "@/services/types";
import { type SubViewHeaderState, type ActionSaveConfig, ApiActionCard, ApiActionDetailView, useSaveActionColumn } from "./shared";

const ACTIONS_PAGE_LIMIT = 25;

interface ToolsTabProps {
    isActive: boolean;
    tableId: string;
    existingColumns: TableColumn[];
    search: string;
    onHeaderChange: (state: SubViewHeaderState) => void;
    onFirstPageLoaded: (actions: Action[]) => void;
    onActionColumnSaved: () => void;
    onClose: () => void;
}

export const ToolsTab: FC<ToolsTabProps> = ({
    isActive,
    tableId,
    existingColumns,
    search,
    onHeaderChange,
    onFirstPageLoaded,
    onActionColumnSaved,
    onClose,
}) => {
    const { getActions, getAction, isAuthReady } = useWorkspaceTablesApi();
    const { saveActionColumn, isSaving, saveError } = useSaveActionColumn(tableId);

    const [toolActions, setToolActions] = useState<Action[]>([]);
    const [toolPage, setToolPage] = useState(0);
    const [toolTotalPages, setToolTotalPages] = useState(1);
    const [toolNextBuffer, setToolNextBuffer] = useState<Action[] | null>(null);
    const [isToolInitialLoading, setIsToolInitialLoading] = useState(false);
    const toolPrefetchingPageRef = useRef<number | null>(null);
    const [selectedToolAction, setSelectedToolAction] = useState<Action | null>(null);
    const [isToolActionLoading, setIsToolActionLoading] = useState(false);
    const [debouncedSearch, setDebouncedSearch] = useState('');
    const [searchResults, setSearchResults] = useState<Action[] | null>(null);
    const [isSearchLoading, setIsSearchLoading] = useState(false);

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

    // Fetch search results scoped to the tools category
    useEffect(() => {
        if (!isActive || !debouncedSearch || !isAuthReady) return;

        let cancelled = false;
        setIsSearchLoading(true);
        getActions({ categories: ["tools"], isActive: true, search: debouncedSearch })
            .then(res => { if (!cancelled) setSearchResults(res.data?.all ?? []); })
            .catch(() => { if (!cancelled) setSearchResults([]); })
            .finally(() => { if (!cancelled) setIsSearchLoading(false); });

        return () => { cancelled = true; };
    }, [isActive, debouncedSearch, isAuthReady, getActions]);

    // Preload tools page 1 on mount (before user switches to this tab)
    useEffect(() => {
        if (!isAuthReady || toolPage !== 0) return;

        let cancelled = false;
        setIsToolInitialLoading(true);
        getActions({
            categories: ["tools"], isActive: true, page: 1, limit: ACTIONS_PAGE_LIMIT,
        })
            .then(res => {
                if (cancelled) return;
                const actions = res.data?.all ?? [];
                setToolActions(actions);
                setToolTotalPages(res.pagination?.totalPages ?? 1);
                setToolPage(1);
                onFirstPageLoaded(actions);
            })
            .catch(() => {
                if (!cancelled) setToolPage(1);
            })
            .finally(() => {
                if (!cancelled) setIsToolInitialLoading(false);
            });

        return () => { cancelled = true; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [isAuthReady, toolPage]);

    // Silently prefetch next tools page whenever current page advances
    useEffect(() => {
        if (!isAuthReady || toolPage === 0 || toolPage >= toolTotalPages) return;

        const nextPage = toolPage + 1;
        if (toolPrefetchingPageRef.current === nextPage) return;
        toolPrefetchingPageRef.current = nextPage;

        let cancelled = false;
        getActions({
            categories: ["tools"], isActive: true, page: nextPage, limit: ACTIONS_PAGE_LIMIT,
        })
            .then(res => {
                if (!cancelled) setToolNextBuffer(res.data?.all ?? []);
            })
            .catch(() => {});

        return () => { cancelled = true; };
    }, [isAuthReady, toolPage, toolTotalPages, getActions]);

    // Fetch tool action detail when one is selected
    useEffect(() => {
        if (!selectedToolAction || !isAuthReady) return;

        let cancelled = false;
        setIsToolActionLoading(true);
        getAction(selectedToolAction.id, tableId)
            .then(res => {
                if (!cancelled) {
                    const resAny = res as unknown as { data?: Action };
                    const actionData: Action = resAny?.data !== undefined ? resAny.data : res as Action;
                    setSelectedToolAction(actionData);
                }
            })
            .catch(() => {})
            .finally(() => {
                if (!cancelled) setIsToolActionLoading(false);
            });

        return () => { cancelled = true; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [selectedToolAction?.id, isAuthReady]);

    // Sync header state
    useEffect(() => {
        if (!isActive) {
            setSelectedToolAction(null);
            onHeaderChange(null);
            return;
        }

        if (selectedToolAction) {
            const icon = selectedToolAction.iconUrl
                ? <AssetIcon src={selectedToolAction.iconUrl} alt="" className="h-4 w-4 rounded object-contain" />
                : undefined;
            onHeaderChange({
                title: selectedToolAction.displayName ?? "Tool",
                icon,
                onBack: () => setSelectedToolAction(null),
            });
        } else {
            onHeaderChange(null);
        }
    // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [selectedToolAction, isActive]);

    const handleSaveToolAction = async (config: ActionSaveConfig) => {
        if (!selectedToolAction) return;
        try {
            await saveActionColumn(selectedToolAction, config);
            onActionColumnSaved();
            setSelectedToolAction(null);
            onClose();
        } catch {
            /* apiClient already surfaces an error toast */
        }
    };

    const handleToolScroll = (e: React.UIEvent<HTMLDivElement>) => {
        if (!toolNextBuffer) return;
        const el = e.currentTarget;
        if (el.scrollHeight - el.scrollTop - el.clientHeight < 120) {
            setToolActions(prev => [...prev, ...toolNextBuffer]);
            setToolNextBuffer(null);
            setToolPage(p => p + 1);
        }
    };

    if (!isActive) return null;

    if (selectedToolAction) {
        return isToolActionLoading ? (
            <div className="flex flex-1 items-center justify-center">
                <Loader2 className="h-5 w-5 animate-spin text-muted-foreground" />
            </div>
        ) : (
            <ApiActionDetailView action={selectedToolAction} existingColumns={existingColumns} onSave={handleSaveToolAction} isSaving={isSaving} saveError={saveError} onColumnCreated={onActionColumnSaved} />
        );
    }

    if (search) {
        return (
            <div className="flex flex-col gap-3 overflow-y-auto p-4">
                {isSearchLoading || !searchResults ? (
                    <div className="flex flex-1 items-center justify-center py-8">
                        <Loader2 className="h-5 w-5 animate-spin text-muted-foreground" />
                    </div>
                ) : searchResults.length === 0 ? (
                    <p className="py-8 text-center text-sm text-muted-foreground">
                        No exact matches for &ldquo;{search}&rdquo;
                    </p>
                ) : (
                    searchResults.map(action => (
                        <ApiActionCard key={action.id} action={action} onClick={() => setSelectedToolAction(action)} />
                    ))
                )}
            </div>
        );
    }

    return (
        <div className="flex h-full flex-col gap-3 overflow-y-auto p-4" onScroll={handleToolScroll}>
            {isToolInitialLoading ? (
                <div className="flex flex-1 items-center justify-center py-8">
                    <Loader2 className="h-5 w-5 animate-spin text-muted-foreground" />
                </div>
            ) : toolActions.length === 0 ? (
                <p className="py-8 text-center text-sm text-muted-foreground">
                    No tool actions available.
                </p>
            ) : (
                <>
                    {toolActions.map(action => (
                        <ApiActionCard key={action.id} action={action} onClick={() => setSelectedToolAction(action)} />
                    ))}
                </>
            )}
        </div>
    );
};
