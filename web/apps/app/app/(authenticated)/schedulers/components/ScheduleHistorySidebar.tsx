'use client';

import { type ScheduleHistory, useSchedulersApi } from '@/services/schedulersApi';
import { Badge } from '@repo/design-system/components/ui/badge';
import { Button } from '@repo/design-system/components/ui/button';
import {
    Sheet,
    SheetContent,
    SheetDescription,
    SheetTitle,
} from '@repo/design-system/components/ui/sheet';
import {
    Table,
    TableBody,
    TableCell,
    TableHead,
    TableHeader,
    TableRow,
} from '@repo/design-system/components/ui/table';
import { Tooltip, TooltipContent, TooltipTrigger } from '@repo/design-system/components/ui/tooltip';
import { textStyles } from '@repo/design-system/lib/colors';
import { cn } from '@repo/design-system/lib/utils';
import { History, X } from 'lucide-react';
import type React from 'react';
import { useCallback, useEffect, useState } from 'react';
import { SettingsTablePagination } from '../../settings/components/SettingsTable';

interface ScheduleHistorySidebarProps {
    scheduleId: string | null;
    isOpen: boolean;
    onClose: () => void;
}

// Pagination constants
const DEFAULT_PAGE_SIZE = 20;

interface PaginationState {
    page: number;
    limit: number;
    total: number;
    totalPages: number;
}

const formatDate = (dateString: string) => {
    const date = new Date(dateString);
    return date.toLocaleString('en-US', {
        day: 'numeric',
        month: 'short',
        year: 'numeric',
        hour: 'numeric',
        minute: '2-digit',
        hour12: true,
    });
};

const getStatusBadgeVariant = (status: string) => {
    switch (status.toLowerCase()) {
        case 'failed':
            return 'destructive-subtle' as const;
        case 'queued':
            return 'warning-subtle' as const;
        case 'active':
        case 'running':
        case 'in_progress':
            return 'primary-subtle' as const;
        default:
            return 'success-subtle' as const;
    }
};

const getStatusLabel = (status: string) => {
    switch (status.toLowerCase()) {
        case 'failed':
            return 'Failed';
        case 'queued':
            return 'Queued';
        case 'active':
        case 'running':
        case 'in_progress':
            return 'Active';
        default:
            return 'Completed';
    }
};

/** Status badge, with an error-message tooltip for failed jobs */
function StatusCell({ item }: { item: ScheduleHistory }) {
    const badge = (
        <Badge variant={getStatusBadgeVariant(item.status)}>
            {getStatusLabel(item.status)}
        </Badge>
    );

    if (item.status.toLowerCase() === 'failed' && item.errorMessage) {
        return (
            <Tooltip>
                <TooltipTrigger asChild>
                    <span>{badge}</span>
                </TooltipTrigger>
                <TooltipContent side="top" className="max-w-[300px]">
                    {item.errorMessage}
                </TooltipContent>
            </Tooltip>
        );
    }

    return badge;
}

/** Page-size Select and the failed-job tooltip portal outside the panel. Clicks on them are not "outside". */
function isPortaledPopupTarget(target: EventTarget | null): boolean {
    const element = target instanceof Element
        ? target
        : target instanceof Node
            ? target.parentElement
            : null;
    if (!element || element.closest('[data-slot="sheet-overlay"]')) {
        return false;
    }
    return Boolean(
        element.closest('[data-radix-select-content], [role="listbox"], [data-state="open"]')
    );
}

export const ScheduleHistorySidebar: React.FC<ScheduleHistorySidebarProps> = ({
    scheduleId,
    isOpen,
    onClose,
}) => {
    const [history, setHistory] = useState<ScheduleHistory[]>([]);
    const [loading, setLoading] = useState(false);
    const [error, setError] = useState<string | null>(null);
    const [pagination, setPagination] = useState<PaginationState>({
        page: 1,
        limit: DEFAULT_PAGE_SIZE,
        total: 0,
        totalPages: 0,
    });
    const { getScheduleHistory, isAuthReady } = useSchedulersApi();

    const loadHistory = useCallback(async (page: number = pagination.page, limit: number = pagination.limit) => {
        if (!scheduleId || !isAuthReady) {
            return;
        }

        try {
            setLoading(true);
            setError(null);
            const response = await getScheduleHistory(scheduleId, page, limit);
            setHistory(response.data);

            if (response.pagination) {
                setPagination({
                    page: response.pagination.page,
                    limit: response.pagination.limit,
                    total: response.pagination.total,
                    totalPages: response.pagination.totalPages,
                });
            }
        } catch (err: unknown) {
            const errorMessage = err instanceof Error ? err.message : 'Failed to load schedule history';
            setError(errorMessage);
            setHistory([]);
        } finally {
            setLoading(false);
        }
    }, [scheduleId, isAuthReady, getScheduleHistory, pagination.page, pagination.limit]);

    // Reset pagination when scheduleId changes
    useEffect(() => {
        if (scheduleId) {
            setPagination((prev) => ({ ...prev, page: 1, limit: DEFAULT_PAGE_SIZE }));
        }
    }, [scheduleId]);

    useEffect(() => {
        if (isOpen && scheduleId) {
            loadHistory();
        }
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [isOpen, scheduleId, isAuthReady, pagination.page, pagination.limit]);

    const handlePageChange = useCallback((newPage: number) => {
        if (newPage >= 1 && newPage <= pagination.totalPages) {
            setPagination((prev) => ({ ...prev, page: newPage }));
        }
    }, [pagination.totalPages]);

    const handlePageSizeChange = useCallback((newSize: string) => {
        const size = Number.parseInt(newSize, 10);
        setPagination((prev) => ({ ...prev, page: 1, limit: size }));
    }, []);

    return (
        <Sheet
            open={isOpen}
            onOpenChange={(next) => {
                if (!next) {
                    onClose();
                }
            }}
        >
            <SheetContent
                side="right"
                className="w-[420px] overflow-y-auto overscroll-contain bg-background shadow-2xl sm:max-w-[420px] [&>button]:hidden"
                onInteractOutside={(event) => {
                    if (isPortaledPopupTarget(event.target)) {
                        event.preventDefault();
                    }
                }}
            >
                <div className="flex h-full w-full min-w-0 flex-col items-start p-6">
                    <div className="flex w-full min-w-0 items-center justify-between pb-2">
                        <div className="flex min-w-0 flex-col items-start gap-2">
                            <SheetTitle className={cn('font-semibold text-lg', textStyles.title)}>History</SheetTitle>
                            <SheetDescription className="sr-only">Schedule run history</SheetDescription>
                        </div>
                        <Button
                            type="button"
                            variant="ghost"
                            size="icon"
                            onClick={onClose}
                            className="h-8 w-8"
                            aria-label="Close sidebar"
                        >
                            <X className="h-5 w-5" strokeWidth={1.5} />
                        </Button>
                    </div>

                    {loading && (
                        <div className="flex w-full items-center justify-center py-8">
                            <span className="font-light text-muted-foreground text-sm">Loading history...</span>
                        </div>
                    )}

                    {!loading && error && (
                        <div className="flex w-full items-center justify-center py-8">
                            <span className="font-light text-destructive text-sm">{error}</span>
                        </div>
                    )}

                    {!loading && !error && history.length === 0 && (
                        <div className="flex w-full flex-1 flex-col items-center justify-center text-center">
                            <History className="mb-4 h-10 w-10 text-muted-foreground" />
                            <h3 className="mb-2 font-medium text-foreground">No history available</h3>
                            <p className="text-muted-foreground text-sm">This schedule hasn't run yet.</p>
                        </div>
                    )}

                    {!loading && !error && history.length > 0 && (
                        <div className="flex w-full min-w-0 flex-col gap-4">
                            <div className="w-full min-w-0 overflow-x-auto rounded-lg border border-border">
                                <Table>
                                    <TableHeader>
                                        <TableRow>
                                            <TableHead className="px-3">Job ID</TableHead>
                                            <TableHead className="px-3">Status</TableHead>
                                            <TableHead className="px-3">Started</TableHead>
                                            <TableHead className="px-3">Ended</TableHead>
                                        </TableRow>
                                    </TableHeader>
                                    <TableBody>
                                        {history.map((item) => (
                                            <TableRow key={item.id}>
                                                <TableCell className="max-w-[100px] truncate px-3 font-light text-foreground text-xs">
                                                    {item.id}
                                                </TableCell>
                                                <TableCell className="px-3">
                                                    <StatusCell item={item} />
                                                </TableCell>
                                                <TableCell className="px-3 font-light text-muted-foreground text-xs">
                                                    {item.startDate
                                                        ? formatDate(item.startDate)
                                                        : item.startedAt
                                                            ? formatDate(item.startedAt)
                                                            : formatDate(item.queuedAt)}
                                                </TableCell>
                                                <TableCell className="px-3 font-light text-muted-foreground text-xs">
                                                    {item.endDate
                                                        ? formatDate(item.endDate)
                                                        : item.completedAt
                                                            ? formatDate(item.completedAt)
                                                            : '-'}
                                                </TableCell>
                                            </TableRow>
                                        ))}
                                    </TableBody>
                                </Table>
                            </div>

                            <SettingsTablePagination
                                page={pagination.page}
                                limit={pagination.limit}
                                totalPages={pagination.totalPages}
                                onPageChange={handlePageChange}
                                onPageSizeChange={handlePageSizeChange}
                            />
                        </div>
                    )}
                </div>
            </SheetContent>
        </Sheet>
    );
};
