'use client';

import { AssetIcon } from '@/components/AssetIcon';
import { useRole } from '@/hooks/useRole';
import { catalogDescription, runsOnTexauCredits, UNUSED_KEY_NOTE } from '@/lib/texauServices';
import { useCapabilities } from '@/providers/CapabilitiesProvider';
import { useV3 } from '@/providers/V3Provider';
import { type IntegrationProvider, useIntegrationsApi } from '@/services/integrationsApi';
import { selectActiveWorkspace, selectCurrentUser } from '@/store/selectors';
import { useUser } from '@/store/hooks/useUser';
import { Badge } from '@repo/design-system/components/ui/badge';
import { Button } from '@repo/design-system/components/ui/button';
import { toast } from '@repo/design-system/components/ui/sonner';
import {
    Table,
    TableBody,
    TableCell,
    TableHead,
    TableHeader,
    TableRow,
} from '@repo/design-system/components/ui/table';
import {
    Tooltip,
    TooltipContent,
    TooltipTrigger,
} from '@repo/design-system/components/ui/tooltip';
import { cn } from '@repo/design-system/lib/utils';
import {
    PlugIcon,
    WrenchIcon,
} from 'lucide-react';
import Link from 'next/link';
import { useSearchParams } from 'next/navigation';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useSelector } from 'react-redux';
import { FilterDropdown } from '../components/FilterDropdown';
import {
    SettingsTableContainer,
    SettingsTableEmptyState,
    SettingsTableRowNumberCell,
} from '../components/SettingsTable';
import { ActionsCell, type IntegrationsGridContext } from './components/IntegrationActionsCell';
import { IntegrationConnectPanel } from './components/IntegrationConnectPanel';
import { IntegrationRemoveDialog } from './components/IntegrationRemoveDialog';
import { KeysPanel, type KeyTable } from './v3/KeysPanel';

/** Renders truncated text and only shows a tooltip with the full value when it's actually clipped */
function TruncatedText({ text, className }: { text: string; className?: string }) {
    const ref = useRef<HTMLSpanElement>(null);
    const [open, setOpen] = useState(false);

    // Only allow the tooltip to open once layout has settled and we can
    // confirm the text is actually clipped (scrollWidth > clientWidth).
    const handleOpenChange = (nextOpen: boolean) => {
        if (!nextOpen) {
            setOpen(false);
            return;
        }
        const el = ref.current;
        setOpen(!!el && el.scrollWidth > el.clientWidth);
    };

    return (
        <Tooltip open={open} onOpenChange={handleOpenChange}>
            <TooltipTrigger asChild>
                <span ref={ref} className={cn('block truncate', className)}>
                    {text}
                </span>
            </TooltipTrigger>
            <TooltipContent side="bottom" align="start" sideOffset={6} className="max-w-xs">
                {text}
            </TooltipContent>
        </Tooltip>
    );
}

/** Integration name + icon cell renderer */
function IntegrationCell({ integration }: { integration: IntegrationProvider }) {
    return (
        <div className="flex items-center gap-3">
            <div className='hidden h-8 w-8 shrink-0 items-center md:flex justify-center overflow-hidden rounded-lg bg-muted'>
                <AssetIcon
                    src={integration.iconUrl}
                    alt={integration.displayName}
                    width={32}
                    height={32}
                    className='h-full w-full object-contain'
                    fallback={
                        <span className='font-semibold text-sm text-foreground'>
                            {integration.displayName.charAt(0)}
                        </span>
                    }
                />
            </div>
            <span className='font-medium text-foreground wrap-anywhere'>
                {integration.displayName}
            </span>
        </div>
    );
}

/** Category badges cell renderer - neutral pills that wrap, Notion-tag style */
function CategoryCell({ categories: all }: { categories: string[] }) {
    // Every row is an integration, so that tag says nothing.
    const categories = all.filter((c) => c.toLowerCase() !== 'integration');
    if (categories.length === 0) {
        return <span className="text-muted-foreground">—</span>;
    }

    return (
        <div className="flex flex-wrap items-center gap-1.5">
            {categories.map((category) => (
                <Badge key={category} variant="outline" className="rounded-full">
                    {formatCategory(category)}
                </Badge>
            ))}
        </div>
    );
}

/** Status badge cell renderer */
function StatusCell({ integration }: { integration: IntegrationProvider }) {
    const { isConnected, isActive, connectionStatus } = integration;

    // A saved key runs only once verified (see richApiReady); say why when it is not.
    if (isConnected && connectionStatus === 'error') {
        return <Badge variant="destructive-subtle">Key rejected</Badge>;
    }
    if (isConnected && connectionStatus === 'expired') {
        return <Badge variant="destructive-subtle">Key expired</Badge>;
    }
    if (isConnected && connectionStatus === 'pending') {
        return <Badge variant="warning-subtle">Not verified</Badge>;
    }
    if (isConnected) {
        return <Badge variant="success-subtle">Connected</Badge>;
    }
    if (!isActive) {
        return <Badge variant="destructive-subtle">Inactive</Badge>;
    }
    return <span className="text-sm text-muted-foreground">Not connected</span>;
}

/**
 * Regex pattern for splitting category names into words
 */
const CATEGORY_SPLIT_REGEX = /[_\s-]+/;

/**
 * Format category name to Title Case
 */
const CATEGORY_ACRONYMS = new Set(['crm', 'ai', 'api', 'seo', 'hr']);

const formatCategory = (category: string): string => {
    return category
        .split(CATEGORY_SPLIT_REGEX)
        .map(word => CATEGORY_ACRONYMS.has(word.toLowerCase()) ? word.toUpperCase() : word.charAt(0).toUpperCase() + word.slice(1).toLowerCase())
        .join(' ');
};

/**
 * IntegrationsPage Component - Table-based layout
 */
export default function IntegrationsPage() {
    const currentWorkspace = useSelector(selectActiveWorkspace);
    return <IntegrationsTable key={currentWorkspace?.id} />;
}

function IntegrationsTable() {
    const v3 = useV3();
    const { role } = useRole();
    const currentUser = useSelector(selectCurrentUser);
    const isPlatformAdmin = currentUser?.isPlatformAdmin === true;

    const builderHeader = isPlatformAdmin ? (
        <Button variant="outline" size="sm" asChild>
                <Link href="/settings/integrations/builder">
                    <WrenchIcon className="size-4" aria-hidden="true" />
                    Builder
                </Link>
        </Button>
    ) : null;
    const [selectedCategories, setSelectedCategories] = useState<string[]>([]);
    const [isConnectModalOpen, setIsConnectModalOpen] = useState(false);
    const [selectedIntegration, setSelectedIntegration] = useState<IntegrationProvider | null>(null);
    const [modalMode, setModalMode] = useState<'connect' | 'manage'>('connect');
    const [showRemoveConfirm, setShowRemoveConfirm] = useState(false);
    const [integrations, setIntegrations] = useState<IntegrationProvider[]>([]);
    const [isLoading, setIsLoading] = useState(true);
    const [error, setError] = useState<string | null>(null);
    const [testingIntegrationId, setTestingIntegrationId] = useState<string | null>(null);

    const searchParams = useSearchParams();
    const { workspaces } = useUser();
    const { getProviders, testConnection, isAuthReady } = useIntegrationsApi();
    const hasFetchedRef = useRef(false);

    // Fetch integrations
    useEffect(() => {
        const loadIntegrations = async () => {
            // Wait for auth to be ready
            if (!isAuthReady) {
                return;
            }

            // If no workspaces, stop loading but don't fetch
            if (workspaces.length === 0) {
                setIsLoading(false);
                return;
            }

            // Prevent duplicate fetches
            if (hasFetchedRef.current) {
                return;
            }

            try {
                hasFetchedRef.current = true;
                setIsLoading(true);
                setError(null);

                const response = await getProviders();

                // Handle API response - support both direct array and wrapped response
                const integrationsData = Array.isArray(response)
                    ? response
                    : (response?.data ?? []);

                // Ensure we have valid IntegrationProvider objects
                if (Array.isArray(integrationsData) && integrationsData.length > 0) {
                    setIntegrations(integrationsData);
                } else {
                    setIntegrations([]);
                }
            } catch (err: unknown) {
                // Reset ref on error to allow retry
                hasFetchedRef.current = false;
                const errorMessage = err instanceof Error ? err.message : 'Failed to load integrations';
                console.error('Error loading integrations:', err);
                setError(errorMessage);
            } finally {
                setIsLoading(false);
            }
        };

        loadIntegrations();
    }, [isAuthReady, workspaces.length, getProviders]);

    // TexAu Cloud runs these services on TexAu credits, so it lists one only while an old connection exists.
    const { richApiRequired } = useCapabilities();
    const listedIntegrations = useMemo(
        () =>
            integrations.filter(
                (integration) =>
                    integration.isConnected ||
                    !runsOnTexauCredits(integration.packageKey, richApiRequired)
            ),
        [integrations, richApiRequired]
    );

    // Available categories for filtering
    const categories = useMemo(() => {
        const uniqueCategories = new Set<string>();
        for (const integration of listedIntegrations) {
            for (const category of integration.categories ?? []) {
                uniqueCategories.add(category.toLowerCase());
            }
        }

        uniqueCategories.delete('integration');
        return Array.from(uniqueCategories)
            .sort()
            .map(category => ({
                value: category,
                label: formatCategory(category),
            }));
    }, [listedIntegrations]);

    // Sync category filter from URL, e.g. /settings/integrations?category=crm
    useEffect(() => {
        const categoryParam = searchParams.get('category')?.trim().toLowerCase();
        if (!categoryParam) {
            return;
        }

        const isValid = categories.some((c) => c.value === categoryParam);
        setSelectedCategories(isValid ? [categoryParam] : []);
    }, [searchParams, categories]);

    // Categories to show (CRMs, Outbound platforms - show all by default)
    // Only filter out pure data providers that don't have any useful category
    const EXCLUDED_ONLY_CATEGORIES = ['data_provider', 'enrichment', 'utility', 'automation', 'scraping'];

    // Filter and sort integrations - connected first
    const filteredIntegrations = useMemo(() => {
        const filtered = listedIntegrations.filter(integration => {
            // Only filter out if ALL categories are in the excluded list
            // This allows integrations that have both CRM and data_provider to show
            const allCategoriesExcluded = integration.categories.length > 0 &&
                integration.categories.every(cat =>
                    EXCLUDED_ONLY_CATEGORIES.some(excluded => cat.toLowerCase() === excluded)
                );

            // Filter out only if ALL its categories are excluded
            if (allCategoriesExcluded && !(v3 && integration.isConnected)) {
                return false;
            }

            const matchesCategory =
                selectedCategories.length === 0 ||
                integration.categories.some(cat => selectedCategories.includes(cat.toLowerCase()));
            return matchesCategory;
        });

        // Sort: connected integrations first
        return filtered.sort((a, b) => {
            if (a.isConnected && !b.isConnected) {
                return -1;
            }
            if (!a.isConnected && b.isConnected) {
                return 1;
            }
            return a.displayName.localeCompare(b.displayName);
        });
    }, [listedIntegrations, selectedCategories, v3]);

    // Handlers
    const handleOpenConnectModal = useCallback((integration: IntegrationProvider) => {
        setSelectedIntegration(integration);
        setModalMode('connect');
        setIsConnectModalOpen(true);
    }, []);

    const handleCloseConnectModal = useCallback(() => {
        setIsConnectModalOpen(false);
        setSelectedIntegration(null);
        setModalMode('connect');
    }, []);

    const handleIntegrationSuccess = useCallback(async () => {
        if (!isAuthReady || workspaces.length === 0) {
            return;
        }

        try {
            // Reset ref to allow refetch
            hasFetchedRef.current = false;
            const response = await getProviders();

            // Handle API response - support both direct array and wrapped response
            const integrationsData = Array.isArray(response)
                ? response
                : (response?.data ?? []);

            // Ensure we have valid IntegrationProvider objects
            if (Array.isArray(integrationsData)) {
                setIntegrations(integrationsData);
            } else {
                setIntegrations([]);
            }
        } catch (err: unknown) {
            const errorMessage = err instanceof Error ? err.message : 'Failed to refresh integrations';
            console.error('Error refreshing integrations:', err);
            setError(errorMessage);
        }
    }, [isAuthReady, workspaces.length]);

    const handleShowRemoveConfirm = useCallback((integration: IntegrationProvider) => {
        setSelectedIntegration(integration);
        setShowRemoveConfirm(true);
    }, []);

    const handleCloseRemoveConfirm = useCallback(() => {
        setShowRemoveConfirm(false);
    }, []);

    const handleTestIntegration = useCallback(async (integration: IntegrationProvider) => {
        if (!integration.connectionId) {
            return;
        }
        setTestingIntegrationId(integration.id);
        try {
            const result = await testConnection(integration.connectionId);
            if (result.ok) {
                toast.success(`${integration.displayName} connection is healthy.`);
            } else {
                toast.error(`${integration.displayName} connection test failed. Reconnect or check credentials.`);
            }
        } catch (err: unknown) {
            const message = err instanceof Error ? err.message : 'Failed to test connection';
            toast.error(`${integration.displayName}: ${message}`);
        } finally {
            setTestingIntegrationId(null);
        }
    }, [testConnection]);

    const gridContext = useMemo<IntegrationsGridContext>(
        () => ({
            onConnect: handleOpenConnectModal,
            onRemove: handleShowRemoveConfirm,
            onTest: handleTestIntegration,
            testingId: testingIntegrationId,
        }),
        [handleOpenConnectModal, handleShowRemoveConfirm, handleTestIntegration, testingIntegrationId]
    );

    // Loading skeleton
    if (isLoading) {
        return (
            <div className='flex h-64 items-center justify-center'>
                <div className='font-light text-muted-foreground text-sm'>
                    Loading integrations...
                </div>
            </div>
        );
    }

    // Error state
    if (error) {
        return (
            <div className='flex h-64 flex-col items-center justify-center gap-2'>
                <div className='font-light text-destructive text-sm'>
                    Error: {error}
                </div>
                <Button
                    variant="outline"
                    size="sm"
                    onClick={async () => {
                        setError(null);
                        setIsLoading(true);
                        await handleIntegrationSuccess();
                        setIsLoading(false);
                    }}
                >
                    Retry
                </Button>
            </div>
        );
    }

    const renderTable = (keys?: KeyTable) => (
        <div className='space-y-4'>
            {/* Integrations Table */}
            {listedIntegrations.length === 0 ? (
                <SettingsTableEmptyState
                    icon={PlugIcon}
                    title="No integrations found"
                    description="Get started by connecting your first integration."
                />
            ) : (
                <>
                    {/* Filter */}
                    <div className="flex items-center gap-3">
                        <FilterDropdown
                            label="Category"
                            options={categories}
                            selected={selectedCategories}
                            onChange={setSelectedCategories}
                        />
                    </div>

                    {filteredIntegrations.length === 0 ? (
                        <SettingsTableEmptyState
                            icon={PlugIcon}
                            title="No integrations found"
                            description={
                                selectedCategories.length > 0
                                    ? 'Try adjusting your filter criteria.'
                                    : 'Get started by connecting your first integration.'
                            }
                        />
                    ) : (
                        <SettingsTableContainer className="mt-6">
                            <Table className="max-md:table-fixed">
                                <TableHeader>
                                    <TableRow>
                                        <TableHead className="max-md:hidden w-[50px] pl-6">#</TableHead>
                                        <TableHead className="px-2 md:w-[200px] md:px-4">Integration</TableHead>
                                        <TableHead className="max-md:hidden w-[220px] px-4">Description</TableHead>
                                        <TableHead className="max-md:hidden w-[220px] px-4">Category</TableHead>
                                        <TableHead className="max-md:hidden w-[110px] px-4">Status</TableHead>
                                        <TableHead className="w-[116px] px-2 md:w-[130px] md:px-4">Actions</TableHead>
                                    </TableRow>
                                </TableHeader>
                                <TableBody>
                                    {filteredIntegrations.map((integration, rowIndex) => (
                                        <TableRow key={integration.id} className="min-h-14">
                                            <TableCell className="max-md:hidden pl-6">
                                                <SettingsTableRowNumberCell value={rowIndex + 1} />
                                            </TableCell>
                                            <TableCell className="whitespace-normal wrap-anywhere px-2 md:px-4">
                                                <IntegrationCell integration={integration} />
                                                {keys?.details(integration)}
                                                {runsOnTexauCredits(integration.packageKey, richApiRequired) ? (
                                                    <p className="text-muted-foreground text-xs">{UNUSED_KEY_NOTE}</p>
                                                ) : null}
                                                <div className="md:hidden"><StatusCell integration={integration} /></div>
                                            </TableCell>
                                            <TableCell className="max-md:hidden max-w-[220px] px-4">
                                                <TruncatedText
                                                    text={catalogDescription(integration.description, richApiRequired)}
                                                    className='font-light text-muted-foreground'
                                                />
                                            </TableCell>
                                            <TableCell className="max-md:hidden max-w-[220px] whitespace-normal px-4 py-3">
                                                <CategoryCell categories={integration.categories ?? []} />
                                            </TableCell>
                                            <TableCell className="max-md:hidden px-4">
                                                <StatusCell integration={integration} />
                                            </TableCell>
                                            <TableCell className="px-2 md:px-4">
                                                {keys ? keys.actions(integration, gridContext) : (
                                                    <ActionsCell integration={integration} context={gridContext} />
                                                )}
                                            </TableCell>
                                        </TableRow>
                                    ))}
                                </TableBody>
                            </Table>
                        </SettingsTableContainer>
                    )}
                </>
            )}

            {/* Integration Connect/Manage Panel */}
            <IntegrationConnectPanel
                isOpen={isConnectModalOpen}
                onClose={handleCloseConnectModal}
                integration={selectedIntegration}
                mode={modalMode}
                onSuccess={() => { keys?.reload(); void handleIntegrationSuccess(); }}
            />

            {/* Integration Remove Confirmation Dialog */}
            <IntegrationRemoveDialog
                isOpen={showRemoveConfirm}
                onClose={handleCloseRemoveConfirm}
                integration={selectedIntegration}
                onSuccess={() => { keys?.reload(); void handleIntegrationSuccess(); }}
            />
        </div>
    );

    return v3 ? (
        <KeysPanel role={role} actions={builderHeader} providers={integrations} onChanged={handleIntegrationSuccess}>
            {renderTable}
        </KeysPanel>
    ) : (
        <div className="space-y-4">
            {builderHeader}
            {renderTable()}
        </div>
    );
}
