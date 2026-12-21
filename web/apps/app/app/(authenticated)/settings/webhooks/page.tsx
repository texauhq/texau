'use client';

import { useWorkspace } from '@/hooks/useWorkspace';
import { useV3 } from '@/providers/V3Provider';
import type { WebhookListItem } from '@/services/types';
import { useWebhooksApi } from '@/services/webhooksApi';
import { useUser } from '@/store/hooks/useUser';
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@repo/design-system/components/ui/alert-dialog';
import { Badge } from '@repo/design-system/components/ui/badge';
import { Button } from '@repo/design-system/components/ui/button';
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
import { handleError, toast } from '@repo/design-system/lib/utils';
import { ExternalLink, Eye, PauseCircle, Pencil, PlayCircle, Trash2, Webhook } from 'lucide-react';
import { useRouter } from 'next/navigation';
import { useBillingEnabled } from '@/providers/CapabilitiesProvider';
import type React from 'react';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { FilterDropdown } from '../components/FilterDropdown';
import {
  SettingsTableContainer,
  SettingsTableEmptyState,
  SettingsTablePagination,
  SettingsTableRowNumberCell,
} from '../components/SettingsTable';
import { getTimeAgo } from '../utils';
import { WebhookDetailsSidebar } from './components/WebhookDetailsSidebar';
import { WebhooksList } from './v3/WebhooksList';

// Pagination constants
const DEFAULT_PAGE_SIZE = 20;

// Pagination state interface
interface PaginationState {
  page: number;
  limit: number;
  total: number;
  totalPages: number;
}

/**
 * Display interface for webhooks in the table
 */
interface WebhookDisplay {
  id: string;
  name: string;
  tableName: string;
  tableInstanceId: string;
  columnName: string | null;
  type: 'INCOMING' | 'OUTGOING';
  status: 'active' | 'inactive';
  lastTriggered?: string;
  triggerCount: number;
}

/**
 * Map WebhookListItem to display format
 */
const mapWebhookToDisplay = (item: WebhookListItem): WebhookDisplay => {
  const name = item.columnName
    ? `${item.columnName} → ${item.type === 'INCOMING' ? 'Create Rows' : 'Update Rows'}`
    : `${item.tableName} → ${item.type === 'INCOMING' ? 'Create Rows' : 'Update Rows'}`;

  return {
    id: item.id,
    name,
    tableName: item.tableName,
    tableInstanceId: item.tableInstanceId,
    columnName: item.columnName,
    type: item.type,
    status: item.isActive ? 'active' : 'inactive',
    lastTriggered: item.updatedAt ? getTimeAgo(item.updatedAt) : undefined,
    triggerCount: 0,
  };
};

/** Webhooks table context for action cell renderers */
export type WebhooksGridContext = {
  onView: (webhook: WebhookDisplay) => void;
  onToggleStatus: (webhook: WebhookDisplay) => void;
  onEdit: (webhook: WebhookDisplay) => void;
  onDelete: (webhook: WebhookDisplay) => void;
};

/** Webhook name cell renderer */
function NameCell({ webhook }: { webhook: WebhookDisplay }) {
    return (
        <span className='font-medium text-foreground leading-[120%]'>
            {webhook.name}
        </span>
    );
}

/** Table name cell renderer */
function TableNameCell({ webhook }: { webhook: WebhookDisplay }) {
    const tableName = webhook.tableName;
    const tableId = webhook.tableInstanceId;
    return tableId ? (
        <a
            href={`/workbooks/open/${tableId}`}
            target="_blank"
            rel="noopener noreferrer"
            className='group inline-flex cursor-pointer items-center gap-1 font-light text-foreground leading-[120%] hover:underline'
            onClick={(e) => e.stopPropagation()}
        >
            {tableName}
            <ExternalLink className="h-3 w-3 shrink-0 text-muted-foreground opacity-0 transition-opacity group-hover:opacity-100" />
        </a>
    ) : (
        <div className='font-light text-foreground leading-[120%]'>
            {tableName}
        </div>
    );
}

/** Type badge cell renderer - neutral outline pill, matching Integrations' Category style */
function TypeCell({ webhook }: { webhook: WebhookDisplay }) {
    return (
        <Badge variant="outline" className="rounded-full">
            {webhook.type === 'INCOMING' ? 'Incoming' : 'Outgoing'}
        </Badge>
    );
}

/** Status badge cell renderer - color-coded, matching Integrations' Status style */
function StatusCell({ webhook }: { webhook: WebhookDisplay }) {
    const isActive = webhook.status === 'active';
    return (
        <Badge variant={isActive ? 'success-subtle' : 'neutral-subtle'}>
            {isActive ? 'Active' : 'Paused'}
        </Badge>
    );
}

/** Last triggered cell renderer */
function LastTriggeredCell({ webhook }: { webhook: WebhookDisplay }) {
    return (
        <div className='font-light text-muted-foreground leading-[120%]'>
            {webhook.lastTriggered || 'Never'}
        </div>
    );
}

/** Icon action button with a styled tooltip, shared by every row action */
function ActionButton({
    label,
    onClick,
    children,
}: {
    label: string;
    onClick: (e: React.MouseEvent) => void;
    children: React.ReactNode;
}) {
    return (
        <Tooltip>
            <TooltipTrigger asChild>
                <Button
                    variant="ghost"
                    size="icon"
                    className="h-8 w-8"
                    onClick={onClick}
                    aria-label={label}
                >
                    {children}
                </Button>
            </TooltipTrigger>
            <TooltipContent side="bottom">{label}</TooltipContent>
        </Tooltip>
    );
}

/** Actions cell renderer */
function ActionsCell({ webhook, context }: { webhook: WebhookDisplay; context: WebhooksGridContext }) {
    return (
        <div className="flex items-center gap-2">
            <ActionButton
                label="View webhook details"
                onClick={(e) => {
                    e.preventDefault();
                    e.stopPropagation();
                    context.onView(webhook);
                }}
            >
                <Eye className="h-4 w-4 text-muted-foreground" />
            </ActionButton>
            <ActionButton
                label={webhook.status === 'active' ? 'Pause webhook' : 'Resume webhook'}
                onClick={(e) => {
                    e.preventDefault();
                    e.stopPropagation();
                    context.onToggleStatus(webhook);
                }}
            >
                {webhook.status === 'active' ? (
                    <PauseCircle className="h-4 w-4 text-muted-foreground" />
                ) : (
                    <PlayCircle className="h-4 w-4 text-muted-foreground" />
                )}
            </ActionButton>
            <ActionButton
                label="Edit in workbook"
                onClick={(e) => {
                    e.preventDefault();
                    e.stopPropagation();
                    context.onEdit(webhook);
                }}
            >
                <Pencil className="h-4 w-4 text-muted-foreground" />
            </ActionButton>
            <ActionButton
                label="Delete webhook"
                onClick={(e) => {
                    e.preventDefault();
                    e.stopPropagation();
                    context.onDelete(webhook);
                }}
            >
                <Trash2 className="h-4 w-4 text-destructive" />
            </ActionButton>
        </div>
    );
}

function LegacyWebhooksPage() {
  const router = useRouter();
  const billing = useBillingEnabled();
  const { getWebhooks, updateWebhookConfig, deleteWebhook, isAuthReady } = useWebhooksApi();
  const { user } = useUser();

  const [webhooks, setWebhooks] = useState<WebhookDisplay[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [pagination, setPagination] = useState<PaginationState>({
    page: 1,
    limit: DEFAULT_PAGE_SIZE,
    total: 0,
    totalPages: 0,
  });
  const [deleteDialogOpen, setDeleteDialogOpen] = useState(false);
  const [webhookToDelete, setWebhookToDelete] = useState<WebhookDisplay | null>(null);
  const [isDeleting, setIsDeleting] = useState(false);
  const [typeFilter, setTypeFilter] = useState<Array<'incoming' | 'outgoing'>>([]);

  // Sidebar state
  const [selectedWebhookId, setSelectedWebhookId] = useState<string | null>(null);
  const [isSidebarOpen, setIsSidebarOpen] = useState(false);

  const isLoadingRef = useRef(false);
  const { currentWorkspace } = useWorkspace();
  const workspaceId = currentWorkspace?.id;

  const loadWebhooks = useCallback(async (page: number = pagination.page, limit: number = pagination.limit) => {
    if (!isAuthReady || !workspaceId || isLoadingRef.current) {
      return;
    }

    try {
      isLoadingRef.current = true;
      setLoading(true);
      setError(null);

      const response = await getWebhooks({ page, limit });
      const transformedWebhooks = response.data.map(mapWebhookToDisplay);
      setWebhooks(transformedWebhooks);

      // Update pagination from API response
      if (response.pagination) {
        setPagination({
          page: response.pagination.page,
          limit: response.pagination.limit,
          total: response.pagination.total,
          totalPages: response.pagination.totalPages,
        });
      }
    } catch (err: unknown) {
      const apiError = err as { code?: string; status?: number; message?: string };
      const errorMessage = apiError?.message || (err instanceof Error ? err.message : 'Failed to load webhooks');
      setError(errorMessage);
      setWebhooks([]);
    } finally {
      setLoading(false);
      isLoadingRef.current = false;
    }
  }, [isAuthReady, workspaceId, pagination.page, pagination.limit]);

  useEffect(() => {
    loadWebhooks();
  }, [isAuthReady, workspaceId, loadWebhooks, pagination.page, pagination.limit]);

  // Handle page change
  const handlePageChange = useCallback((newPage: number) => {
    if (newPage >= 1 && newPage <= pagination.totalPages) {
      setPagination(prev => ({ ...prev, page: newPage }));
    }
  }, [pagination.totalPages]);

  // Handle page size change
  const handlePageSizeChange = useCallback((newSize: string) => {
    const size = Number.parseInt(newSize, 10);
    setPagination(prev => ({ ...prev, page: 1, limit: size }));
  }, []);

  const handleDelete = useCallback((webhook: WebhookDisplay) => {
    setWebhookToDelete(webhook);
    setDeleteDialogOpen(true);
  }, []);

  const confirmDelete = useCallback(async () => {
    if (!webhookToDelete || !workspaceId) {
      return;
    }

    try {
      setIsDeleting(true);
      // Call the API to delete the webhook
      await deleteWebhook(workspaceId, webhookToDelete.id);
      // Remove from local state after successful deletion
      setWebhooks((prev) => prev.filter((w) => w.id !== webhookToDelete.id));
      // Update pagination total locally
      const newTotal = Math.max(0, pagination.total - 1);
      const newTotalPages = Math.max(1, Math.ceil(newTotal / pagination.limit));
      setPagination(prev => ({
        ...prev,
        total: newTotal,
        totalPages: newTotalPages,
        page: Math.min(prev.page, newTotalPages),
      }));
      setDeleteDialogOpen(false);
      setWebhookToDelete(null);
      toast.success('Webhook deleted successfully');
    } catch (err: unknown) {
      handleError(err);
    } finally {
      setIsDeleting(false);
    }
  }, [webhookToDelete, workspaceId, deleteWebhook, pagination.total, pagination.limit]);

  const cancelDelete = useCallback(() => {
    setDeleteDialogOpen(false);
    setWebhookToDelete(null);
  }, []);

  const handleEdit = useCallback((webhook: WebhookDisplay) => {
    // Open the table page with webhook edit modal in a new tab to keep settings context
    window.open(`/workbooks/open/${webhook.tableInstanceId}?editWebhook=${webhook.id}`, '_blank', 'noopener,noreferrer');
  }, []);

  const handleViewWebhook = useCallback((webhookId: string) => {
    setSelectedWebhookId(webhookId);
    setIsSidebarOpen(true);
  }, []);

  const handleCloseSidebar = useCallback(() => {
    setIsSidebarOpen(false);
    setSelectedWebhookId(null);
  }, []);

  const handleToggleStatus = useCallback(async (webhook: WebhookDisplay) => {
    if (!workspaceId) {
      toast.error('Workspace not found');
      return;
    }

    const newIsActive = webhook.status !== 'active';

    try {
      // Optimistically update the UI
      setWebhooks((prev) =>
        prev.map((w) => (w.id === webhook.id ? { ...w, status: newIsActive ? 'active' : 'inactive' } : w))
      );

      // Call the API to update the webhook status
      await updateWebhookConfig(webhook.id, { isActive: newIsActive });

      toast.success(`Webhook ${newIsActive ? 'resumed' : 'paused'}`);
    } catch (err: unknown) {
      // Revert the optimistic update on error
      setWebhooks((prev) =>
        prev.map((w) => (w.id === webhook.id ? { ...w, status: webhook.status } : w))
      );
      handleError(err);
      // API errors are automatically toasted by the API client
    }
  }, [workspaceId, updateWebhookConfig]);

  // Create table context with callbacks
  const gridContext = useMemo<WebhooksGridContext>(
    () => ({
        onView: (webhook) => handleViewWebhook(webhook.id),
        onToggleStatus: handleToggleStatus,
        onEdit: handleEdit,
        onDelete: handleDelete,
    }),
    [handleViewWebhook, handleToggleStatus, handleEdit, handleDelete]
);

  // Filter webhooks based on type filter
  const filteredWebhooks = useMemo(() => {
    return webhooks.filter((w) => {
      const matchesType = typeFilter.length === 0 ||
        typeFilter.includes(w.type === 'INCOMING' ? 'incoming' : 'outgoing');
      return matchesType;
    });
  }, [webhooks, typeFilter]);

  const typeFilterOptions = useMemo(
    () => [
      { value: 'incoming' as const, label: 'Incoming' },
      { value: 'outgoing' as const, label: 'Outgoing' },
    ],
    []
  );



  if (loading) {
    return (
      <div className='flex h-64 items-center justify-center'>
        <div className='font-light text-muted-foreground text-sm'>
          Loading webhooks...
        </div>
      </div>
    );
  }

  if (error) {
    // Check if error is related to billing/plan limits
    const isPlanLimitError = error.toLowerCase().includes('plan') ||
                             error.toLowerCase().includes('upgrade') ||
                             error.toLowerCase().includes('webhook') ||
                             error.toLowerCase().includes('feature');

    if (isPlanLimitError) {
      return (
        <div className='flex h-64 flex-col items-center justify-center gap-4'>
          <Webhook className="h-16 w-16 text-muted-foreground" />
          <div className='text-center'>
            <h3 className='mb-2 font-semibold text-foreground text-lg'>
              Webhooks Not Available
            </h3>
            <p className="text-muted-foreground text-sm max-w-md">
              {billing
                ? error ||
                  'Webhooks are not available on your current plan. Upgrade to access webhook functionality.'
                : error || 'Webhooks are not available.'}
            </p>
          </div>
          {billing ? (
          <Button
            size="sm"
            onClick={() => router.push('/settings/billing')}
            className="mt-2"
          >
            Upgrade Plan
          </Button>
          ) : null}
        </div>
      );
    }

    return (
      <div className='flex h-64 flex-col items-center justify-center gap-2'>
        <div className='font-light text-destructive text-sm'>
          Error: {error}
        </div>
        <Button variant="outline" size="sm" onClick={() => loadWebhooks()}>
          Retry
        </Button>
      </div>
    );
  }

  return (
    <>
      <div className='space-y-4'>
        {/* Webhooks Table */}
        {webhooks.length === 0 ? (
          <SettingsTableEmptyState
            icon={Webhook}
            title="No webhooks found"
            description="Get started by creating your first webhook."
          />
        ) : (
          <>
            {/* Filter */}
            <div className="flex items-center gap-3">
              <FilterDropdown
                label="Type"
                options={typeFilterOptions}
                selected={typeFilter}
                onChange={setTypeFilter}
              />
            </div>

            {filteredWebhooks.length === 0 ? (
              <SettingsTableEmptyState
                icon={Webhook}
                title="No webhooks found"
                description="Try adjusting your filter criteria."
              />
            ) : (
              <>
                <SettingsTableContainer>
                  <Table>
                    <TableHeader>
                      <TableRow>
                        <TableHead className="w-[50px] pl-6">#</TableHead>
                        <TableHead className="w-[250px] px-4">Name</TableHead>
                        <TableHead className="w-[150px] px-4">Table</TableHead>
                        <TableHead className="w-[100px] px-4">Type</TableHead>
                        <TableHead className="w-[100px] px-4">Status</TableHead>
                        <TableHead className="w-[120px] px-4">Last Triggered</TableHead>
                        <TableHead className="w-[180px] px-4">Actions</TableHead>
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {filteredWebhooks.map((webhook, rowIndex) => (
                        <TableRow
                          key={webhook.id}
                          className="min-h-14 cursor-pointer"
                          onClick={(e) => {
                            const target = e.target as HTMLElement;
                            if (target.closest('button')) {
                              return;
                            }
                            handleViewWebhook(webhook.id);
                          }}
                        >
                          <TableCell className="pl-6">
                            <SettingsTableRowNumberCell value={(pagination.page - 1) * pagination.limit + rowIndex + 1} />
                          </TableCell>
                          <TableCell className="px-4">
                            <NameCell webhook={webhook} />
                          </TableCell>
                          <TableCell className="px-4">
                            <TableNameCell webhook={webhook} />
                          </TableCell>
                          <TableCell className="px-4">
                            <TypeCell webhook={webhook} />
                          </TableCell>
                          <TableCell className="px-4">
                            <StatusCell webhook={webhook} />
                          </TableCell>
                          <TableCell className="px-4">
                            <LastTriggeredCell webhook={webhook} />
                          </TableCell>
                          <TableCell className="px-4">
                            <ActionsCell webhook={webhook} context={gridContext} />
                          </TableCell>
                        </TableRow>
                      ))}
                    </TableBody>
                  </Table>
                </SettingsTableContainer>

                <SettingsTablePagination
                  page={pagination.page}
                  limit={pagination.limit}
                  totalPages={pagination.totalPages}
                  onPageChange={handlePageChange}
                  onPageSizeChange={handlePageSizeChange}
                  totalItems={pagination.total}
                  displayedItems={filteredWebhooks.length}
                  itemLabel="webhook"
                />
              </>
            )}
          </>
        )}
      </div>

      <AlertDialog open={deleteDialogOpen} onOpenChange={setDeleteDialogOpen}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Delete Webhook</AlertDialogTitle>
            <AlertDialogDescription>
              Are you sure you want to delete &quot;{webhookToDelete?.name}&quot;? This action cannot be undone.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel onClick={cancelDelete} disabled={isDeleting}>
              Cancel
            </AlertDialogCancel>
            <AlertDialogAction
              onClick={confirmDelete}
              disabled={isDeleting}
              className="bg-destructive text-white hover:bg-destructive/90"
            >
              {isDeleting ? 'Deleting...' : 'Delete'}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>

      {/* Webhook Details Sidebar */}
      <WebhookDetailsSidebar
        webhookId={selectedWebhookId}
        isOpen={isSidebarOpen}
        onClose={handleCloseSidebar}
      />
    </>
  );
}

export default function WebhooksPage() {
  const v3 = useV3();
  if (v3) return <WebhooksList />;
  return <LegacyWebhooksPage />;
}
