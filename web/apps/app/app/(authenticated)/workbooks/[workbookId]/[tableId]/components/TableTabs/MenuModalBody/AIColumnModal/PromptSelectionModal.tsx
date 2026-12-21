'use client';

import { useWorkspace } from '@/hooks/useWorkspace';
import type { Prompt, PromptDetail } from '@/services/types';
import { useWorkspaceTablesApi } from '@/services/workspaceTablesApi';
import { Button } from '@repo/design-system/components/ui/button';
import { Input } from '@repo/design-system/components/ui/input';
import { Separator } from '@repo/design-system/components/ui/separator';
import {
    Tabs,
    TabsList,
    TabsTrigger,
} from '@repo/design-system/components/ui/tabs';
import { Loader2, Plus, Sparkles, X } from 'lucide-react';
import { toast } from '@repo/design-system/components/ui/sonner';
import { TemplateCard } from './TemplateCard';
import { useCallback, useEffect, useMemo, useRef, useState} from 'react';
import { useUser } from '@/store/hooks/useUser';
import { useBillingSubscription } from '@/store/hooks/useBilling';
import { useBillingEnabled } from '@/providers/CapabilitiesProvider';
import { aiLockedForPlan } from '@/billing/aiPlanLock';
import Link from 'next/link';


interface PromptSelectionModalProps {
    isOpen: boolean;
    onClose: () => void;
    onSelectTemplate: (promptDetail: PromptDetail) => void;
    onCreateNew: () => void;
}

type TabType = 'workspace' | 'system' | 'favourites';

export const PromptSelectionModal: React.FC<PromptSelectionModalProps> = ({
    isOpen,
    onClose,
    onSelectTemplate,
    onCreateNew,
}) => {
    const { getPrompts, getPromptById, toggleFavorite, deletePrompt, isAuthReady } = useWorkspaceTablesApi();
    const { user } = useUser();
    const [prompts, setPrompts] = useState<Prompt[]>([]);
    const [isLoading, setIsLoading] = useState(false);
    const [isLoadingMore, setIsLoadingMore] = useState(false);
    const [searchQuery, setSearchQuery] = useState('');
    const [activeTab, setActiveTab] = useState<TabType>('workspace');
    const [loadingPromptId, setLoadingPromptId] = useState<string | null>(null);
    const { currentWorkspace } = useWorkspace();
    const { currentPlan } = useBillingSubscription();
    const billing = useBillingEnabled();

    // Pagination state
    const [currentPage, setCurrentPage] = useState(1);
    const [totalPages, setTotalPages] = useState(1);
    const [hasMore, setHasMore] = useState(true);
    const scrollContainerRef = useRef<HTMLDivElement>(null);
    const [isSearchingAll, setIsSearchingAll] = useState(false);
    const [hasSearchedAll, setHasSearchedAll] = useState(false);

    // Trial, Free, Solo and Starter do not have these AI features
    const isStarterOrFree = aiLockedForPlan(billing, currentPlan);

    // Reset pagination when switching tabs
    useEffect(() => {
        setCurrentPage(1);
        setTotalPages(1);
        setHasMore(true);
        setPrompts([]);
        setHasSearchedAll(false);
    }, [activeTab]);

    // Show toast when starter/free user clicks on system tab
    useEffect(() => {
        if (activeTab === 'system' && currentPlan && isStarterOrFree) {
            toast.error('Your workspace plan does not include access to this feature. Please upgrade your plan.');
        }
    }, [activeTab, currentPlan, isStarterOrFree]);

    // Clear search query and reset search state when modal closes
    useEffect(() => {
        if (!isOpen) {
            setSearchQuery('');
            setHasSearchedAll(false);
            setIsSearchingAll(false);
        }
    }, [isOpen]);

    const fetchPrompts = useCallback(async (page: number, reset: boolean = false) => {
        // Skip fetching if user is on starter/free plan and tries to access system tab
        if (activeTab === 'system' && currentPlan && isStarterOrFree) {
            if (reset) {
                setIsLoading(false);
            }
            return;
        }

        if (reset) {
            setIsLoading(true);
        } else {
            setIsLoadingMore(true);
        }

        try {
            // Determine API parameters based on active tab
            let source: 'user' | 'system' | undefined;
            let isFavorite: boolean | undefined;

            switch (activeTab) {
                case 'workspace':
                    source = 'user';
                    break;
                case 'system':
                    source = 'system';
                    break;
                case 'favourites':
                    isFavorite = true;
                    break;
            }

            const response = await getPrompts(
                currentWorkspace?.id || '',
                page,
                100,
                source,
                isFavorite
            );

            // Filter out soft-deleted prompts (in case backend returns them)
            const activePrompts = (response.data || []).filter(p => !p.deletedAt);

            if (reset) {
                setPrompts(activePrompts);
                setCurrentPage(1);
            } else {
                setPrompts((prev) => [...prev, ...activePrompts]);
                setCurrentPage(page);
            }

            // Update pagination state
            setTotalPages(response.pagination.totalPages);
            setHasMore(page < response.pagination.totalPages);
        } catch (error: unknown) {
            const errorMessage = error instanceof Error ? error.message : 'Failed to fetch prompts';
            console.error('Failed to fetch prompts:', error);
            toast.error(errorMessage);
        } finally {
            if (reset) {
                setIsLoading(false);
            } else {
                setIsLoadingMore(false);
            }
        }
    }, [activeTab, currentPlan, isStarterOrFree, getPrompts, currentWorkspace?.id]);

    // Fetch prompts when modal opens or when active tab changes
    useEffect(() => {
        if (isOpen && isAuthReady && currentWorkspace?.id) {
            fetchPrompts(1, true);
        }
    }, [isOpen, isAuthReady, currentWorkspace?.id, activeTab, fetchPrompts]);

    // Fetch all remaining pages for search functionality
    const fetchAllRemainingPages = useCallback(async () => {
        // Skip if we've already fetched all pages or currently fetching
        if (hasSearchedAll || isSearchingAll || !hasMore || isLoading || isLoadingMore) {
            return;
        }

        setIsSearchingAll(true);

        try {
            let page = currentPage + 1;
            let allNewPrompts: Prompt[] = [];

            while (page <= totalPages) {
                // Determine API parameters based on active tab
                let source: 'user' | 'system' | undefined;
                let isFavorite: boolean | undefined;

                switch (activeTab) {
                    case 'workspace':
                        source = 'user';
                        break;
                    case 'system':
                        source = 'system';
                        break;
                    case 'favourites':
                        isFavorite = true;
                        break;
                }

                const response = await getPrompts(
                    currentWorkspace?.id || '',
                    page,
                    100,
                    source,
                    isFavorite
                );

                const activePrompts = (response.data || []).filter(p => !p.deletedAt);
                allNewPrompts = [...allNewPrompts, ...activePrompts];
                page++;
            }

            // Add all fetched prompts to state
            setPrompts((prev) => [...prev, ...allNewPrompts]);
            setHasSearchedAll(true);
        } catch (error: unknown) {
            const errorMessage = error instanceof Error ? error.message : 'Failed to fetch all prompts';
            console.error('Failed to fetch all prompts:', error);
            toast.error(errorMessage);
        } finally {
            setIsSearchingAll(false);
        }
    }, [currentPage, totalPages, hasMore, isLoading, isLoadingMore, hasSearchedAll, isSearchingAll, activeTab, currentWorkspace?.id, getPrompts]);

    const loadMore = useCallback(() => {
        if (!isLoadingMore && hasMore && !isLoading && currentPage < totalPages) {
            fetchPrompts(currentPage + 1, false);
        }
    }, [currentPage, totalPages, hasMore, isLoading, isLoadingMore, fetchPrompts]);

    // Infinite scroll detection
    useEffect(() => {
        const scrollContainer = scrollContainerRef.current;
        if (!scrollContainer) return;

        const handleScroll = () => {
            const { scrollTop, scrollHeight, clientHeight } = scrollContainer;
            const scrollPercentage = (scrollTop + clientHeight) / scrollHeight;

            // Load more when user scrolls to 80% of the content
            if (scrollPercentage > 0.8 && hasMore && !isLoading && !isLoadingMore) {
                loadMore();
            }
        };

        scrollContainer.addEventListener('scroll', handleScroll);
        return () => scrollContainer.removeEventListener('scroll', handleScroll);
    }, [hasMore, isLoading, isLoadingMore, loadMore]);

    // When user searches, fetch all remaining pages if not already done
    useEffect(() => {
        if (searchQuery.trim() && !hasSearchedAll && hasMore && !isLoading && !isLoadingMore) {
            fetchAllRemainingPages();
        }
    }, [searchQuery, hasSearchedAll, hasMore, isLoading, isLoadingMore, fetchAllRemainingPages]);

    // Filter and sort prompts based on search query
    const filteredPrompts = useMemo(() => {
        let filtered = [...prompts];

        // Apply search filter
        if (searchQuery.trim()) {
            const query = searchQuery.toLowerCase();
            filtered = filtered.filter(
                (p) =>
                    p.name.toLowerCase().includes(query) ||
                    p.description?.toLowerCase().includes(query)
            );
        }

        // For starter/free plans on favourites tab, ensure only user prompts are shown
        // (This is a safety filter in case backend sends system prompts in favorites)
        if (activeTab === 'favourites' && currentPlan && isStarterOrFree) {
            filtered = filtered.filter((p) => p.source === 'user');
        }

        // Sort by updated date
        filtered.sort((a, b) =>
            new Date(b.updatedAt).getTime() - new Date(a.updatedAt).getTime()
        );

        return filtered;
    }, [prompts, searchQuery, activeTab, currentPlan, isStarterOrFree]);

    // Get counts for each tab
    const tabCounts = useMemo(() => {
        const workspace = prompts.filter((p) => p.source === 'user').length;
        const system = prompts.filter((p) => p.source === 'system').length;
        const favourites = prompts.filter((p) => p.isFavorite === true).length;
        return {
            workspace,
            system,
            favourites,
        };
    }, [prompts]);

    const handleUseTemplate = async (prompt: Prompt) => {
        if (!currentWorkspace?.id) {
            return;
        }

        try {
            const response = await getPromptById(currentWorkspace.id, prompt.id);
            onSelectTemplate(response.data);
        } catch (error: unknown) {
            const errorMessage = error instanceof Error ? error.message : 'Failed to load prompt details';
            console.error('Failed to fetch prompt details:', error);
            toast.error(errorMessage);
        }
    };

    const handleDelete = async (prompt: Prompt) => {
        if (!currentWorkspace?.id) {
            return;
        }

        try {
            await deletePrompt(currentWorkspace.id, prompt.id);
            // Remove from local state
            setPrompts((prev) => prev.filter((p) => p.id !== prompt.id));
            toast.success('Prompt deleted successfully');
        } catch (error: unknown) {
            const errorMessage = error instanceof Error ? error.message : 'Failed to delete prompt';
            console.error('Failed to delete prompt:', error);
            toast.error(errorMessage);
            throw error; // Re-throw so TemplateCard can handle loading state
        }
    };

    const handleToggleFavorite = async (promptId: string) => {
        try {
            const response = await toggleFavorite(promptId);

            // Update local state based on API response
            setPrompts((prevPrompts) =>
                prevPrompts.map((prompt) =>
                    prompt.id === promptId
                        ? { ...prompt, isFavorite: response.isFavorite }
                        : prompt
                )
            );
        } catch (error: any) {
            console.error('Failed to toggle favorite:', error);
            toast.error(error?.message || 'Failed to update favorite');
        }
    };

    if (!isOpen) return null;

    const TABS: { key: TabType; label: string }[] = [
        { key: 'workspace', label: 'Workspace' },
        { key: 'system', label: 'System' },
        { key: 'favourites', label: 'Favourites' },
    ];

    const body = (
        <>
            {/* Sticky header */}
            <div className="flex shrink-0 flex-col bg-background">
                <Tabs
                    value={activeTab}
                    onValueChange={(value) => setActiveTab(value as TabType)}
                    className="gap-0"
                >
                    <TabsList
                        variant="chip"
                        className="overflow-x-auto px-4 pt-3 pb-3 [scrollbar-width:none]"
                    >
                        {TABS.map((tab) => (
                            <TabsTrigger key={tab.key} variant="chip" value={tab.key}>
                                {tab.label}
                            </TabsTrigger>
                        ))}
                    </TabsList>
                </Tabs>

                <div className="px-4 pb-3">
                    <div className="relative">
                        <Input
                            icon="Search"
                            placeholder="Search templates"
                            value={searchQuery}
                            onChange={(e) => setSearchQuery(e.target.value)}
                            inputClassName={searchQuery ? 'pr-8' : ''}
                        />
                        {isSearchingAll && (
                            <div className="absolute right-8 top-1/2 -translate-y-1/2">
                                <Loader2 className="h-4 w-4 animate-spin text-muted-foreground" />
                            </div>
                        )}
                        {searchQuery && !isSearchingAll && (
                            <button
                                type="button"
                                onClick={() => setSearchQuery('')}
                                className="absolute inset-y-0 right-2.5 flex items-center text-muted-foreground transition-colors hover:text-foreground"
                            >
                                <X className="h-3.5 w-3.5" />
                            </button>
                        )}
                    </div>
                    {isSearchingAll && (
                        <div className="mt-2 flex items-center gap-2 text-xs text-muted-foreground">
                            <Loader2 className="h-3 w-3 animate-spin" />
                            <span>Searching through all pages...</span>
                        </div>
                    )}
                </div>

                <Separator />
            </div>

            {/* Scrollable content area */}
            <div ref={scrollContainerRef} className="flex-1 min-h-0 overflow-y-auto">
                {activeTab === 'system' && currentPlan && isStarterOrFree ? (
                    <div className="flex h-full items-center justify-center p-8">
                        <div className="w-full max-w-md text-center">
                            <div className="mb-4 flex justify-center">
                                <Sparkles className="lucide-sparkles h-10 w-10 text-primary" />
                            </div>
                            <h3 className="mb-2 font-semibold text-lg">
                                Unlock System Prompts
                            </h3>
                            <p className="mb-6 text-muted-foreground text-sm">
                                Choose a prompt from the library for your AI column.
                            </p>
                            <Link href="/settings/billing">
                                <Button size="default">Upgrade Now</Button>
                            </Link>
                        </div>
                    </div>
                ) : isLoading ? (
                    <div className="flex items-center justify-center py-12">
                        <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
                        <span className="ml-2 text-muted-foreground text-sm">Loading templates...</span>
                    </div>
                ) : filteredPrompts.length === 0 ? (
                    <div className="flex flex-col items-center justify-center py-12 text-center">
                        {isSearchingAll ? (
                            <>
                                <Loader2 className="mb-4 h-12 w-12 animate-spin text-muted-foreground/40" />
                                <p className="text-muted-foreground text-sm">
                                    Searching through all templates...
                                </p>
                            </>
                        ) : (
                            <>
                                <Sparkles className="mb-4 h-12 w-12 text-muted-foreground/40" />
                                <p className="text-muted-foreground text-sm">
                                    {searchQuery ? 'No templates found matching your search' : 'No templates available'}
                                </p>
                            </>
                        )}
                    </div>
                ) : (
                    <div className="flex flex-col gap-2 p-4">
                        {filteredPrompts.map((prompt) => (
                            <TemplateCard
                                key={prompt.id}
                                prompt={prompt}
                                onUse={handleUseTemplate}
                                onToggleFavorite={handleToggleFavorite}
                            />
                        ))}
                        {isLoadingMore && (
                            <div className="flex items-center justify-center py-6">
                                <Loader2 className="h-5 w-5 animate-spin text-muted-foreground" />
                                <span className="ml-2 text-muted-foreground text-sm">Loading more templates...</span>
                            </div>
                        )}
                    </div>
                )}
            </div>

            {/* Bottom actions */}
            {(activeTab !== 'system' || !isStarterOrFree) && (
                <div className="flex shrink-0 items-center border-t px-4 py-3">
                    <Button onClick={onCreateNew}>
                        <Plus className="mr-2 h-4 w-4" />
                        Create new
                    </Button>
                </div>
            )}
        </>
    );

    return <div className="flex h-full flex-col overflow-hidden">{body}</div>;
};

