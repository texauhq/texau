'use client';

import { FlagRedirect } from '@/components/v3/FlagRedirect';
import { type Schedule, type ScheduleFilter, useSchedulersApi } from '@/services/schedulersApi';
import { cronFields, getScheduleModeLabel } from '@/utils/cronUtils';
import { convertUTCToWallClock, convertWallClockToUTCReliable, scheduleDateRange } from '@/utils/timezoneUtils';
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
import { Clock, ExternalLink, Eye, Pencil, Trash2 } from 'lucide-react';
import type React from 'react';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { EditSchedulerModal } from '../../schedulers/components/EditSchedulerModal';
import { ScheduleHistorySidebar } from '../../schedulers/components/ScheduleHistorySidebar';
import { SchedulerDetailsSidebar } from '../../schedulers/components/SchedulerDetailsSidebar';
import { FilterDropdown } from '../components/FilterDropdown';
import {
    SettingsTableContainer,
    SettingsTableEmptyState,
    SettingsTablePagination,
    SettingsTableRowNumberCell,
} from '../components/SettingsTable';

/**
 * Fallback timezone when user's timezone is not available.
 * Using America/New_York as it's a common US timezone.
 * TODO: Consider detecting user's timezone from browser: Intl.DateTimeFormat().resolvedOptions().timeZone
 */
const DEFAULT_TIMEZONE = 'America/New_York';

type SchedulerStatus = 'active' | 'inactive' | 'completed' | 'paused' | 'failed';

// Validate and normalize status from API to ensure it matches the allowed union
const validateSchedulerStatus = (status: string): SchedulerStatus => {
    const validStatuses: SchedulerStatus[] = ['active', 'inactive', 'completed', 'paused', 'failed'];
    const normalizedStatus = status.toLowerCase() as SchedulerStatus;
    return validStatuses.includes(normalizedStatus) ? normalizedStatus : 'inactive';
};

interface Scheduler {
    id: string;
    name: string;
    tableInstanceId?: string;
    tableAssociated: {
        name: string;
        icon?: string;
    } | null;
    status: SchedulerStatus;
    totalRun: number;
    mode: 'interval' | 'once';
    /** User's selected timezone (for UI display and time conversion) */
    timezone?: string;
    /** IMPORTANT: This is always "UTC" for new UTC-based scheduling.
     *  The timezone field above stores the user's display timezone preference.
     *  When set to "UTC", the cron expression is interpreted in UTC timezone. */
    userTimezone?: string;
    startDate?: string;
    endDate?: string;
    startTime?: string;
    endTime?: string;
    /** At Regular Intervals: time window start time (HH:MM 24h format) */
    startTimeEveryDay?: string;
    /** At Regular Intervals: time window end time (HH:MM 24h format) */
    endTimeEveryDay?: string;
    /** For interval schedules; passed through to EditSchedulerModal */
    cronExpression?: string;
    nextExecution?: string;
    nextExecutionAt?: string;
    scheduledAt?: string;
    startDateTime?: string;
    endDateTime?: string;
    errorMsg?: string;
    filter?: ScheduleFilter;
}

/** Schedules table context for action cell renderers */
export type SchedulesGridContext = {
    onView: (scheduler: Scheduler) => void;
    onManage: (id: string) => void;
    onEdit: (id: string) => void;
    onDelete: (scheduler: Scheduler) => void;
};

/** Name cell renderer */
function NameCell({ scheduler }: { scheduler: Scheduler }) {
    return (
        <span className="font-medium text-foreground leading-[120%]">
            {scheduler.name}
        </span>
    );
}

/** Table associated cell renderer */
function TableAssociatedCell({ scheduler }: { scheduler: Scheduler }) {
    const table = scheduler.tableAssociated;
    const tableId = scheduler.tableInstanceId;
    if (!table) {
        return null;
    }
    return tableId ? (
        <a
            href={`/workbooks/open/${tableId}`}
            target="_blank"
            rel="noopener noreferrer"
            className="group inline-flex cursor-pointer items-center gap-1 font-light text-foreground leading-[120%] hover:underline"
            onClick={(e) => e.stopPropagation()}
        >
            {table.name}
            <ExternalLink className="h-3 w-3 shrink-0 text-muted-foreground opacity-0 transition-opacity group-hover:opacity-100" />
        </a>
    ) : (
        <div className="font-light text-foreground leading-[120%]">
            {table.name}
        </div>
    );
}

const STATUS_BADGE_VARIANT: Record<SchedulerStatus, 'success-subtle' | 'warning-subtle' | 'destructive-subtle' | 'neutral-subtle'> = {
    active: 'success-subtle',
    completed: 'success-subtle',
    paused: 'warning-subtle',
    failed: 'destructive-subtle',
    inactive: 'neutral-subtle',
};

const STATUS_LABEL: Record<SchedulerStatus, string> = {
    active: 'Active',
    completed: 'Completed',
    paused: 'Paused',
    failed: 'Failed',
    inactive: 'Inactive',
};

/** Status badge cell renderer */
function StatusCell({ scheduler }: { scheduler: Scheduler }) {
    return (
        <Badge variant={STATUS_BADGE_VARIANT[scheduler.status]}>
            {STATUS_LABEL[scheduler.status]}
        </Badge>
    );
}

/** Total run cell renderer */
function TotalRunCell({ scheduler }: { scheduler: Scheduler }) {
    return (
        <div className="font-light text-foreground leading-[120%]">
            {scheduler.totalRun}
        </div>
    );
}

/** Mode badge cell renderer */
function ModeCell({ scheduler }: { scheduler: Scheduler }) {
    const modeLabel = getScheduleModeLabel(scheduler.mode, scheduler.cronExpression);
    return (
        <Badge variant="outline" className="rounded-full">
            {modeLabel}
        </Badge>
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
function ActionsCell({ scheduler, context }: { scheduler: Scheduler; context: SchedulesGridContext }) {
    return (
        <div className="flex items-center gap-2">
            <ActionButton
                label="View schedule details"
                onClick={(e) => {
                    e.preventDefault();
                    e.stopPropagation();
                    context.onView(scheduler);
                }}
            >
                <Eye className="h-4 w-4 text-muted-foreground" />
            </ActionButton>
            <ActionButton
                label="View execution history"
                onClick={(e) => {
                    e.preventDefault();
                    e.stopPropagation();
                    context.onManage(scheduler.id);
                }}
            >
                <Clock className="h-4 w-4 text-muted-foreground" />
            </ActionButton>
            <ActionButton
                label="Edit schedule"
                onClick={(e) => {
                    e.preventDefault();
                    e.stopPropagation();
                    context.onEdit(scheduler.id);
                }}
            >
                <Pencil className="h-4 w-4 text-muted-foreground" />
            </ActionButton>
            <ActionButton
                label="Delete schedule"
                onClick={(e) => {
                    e.preventDefault();
                    e.stopPropagation();
                    context.onDelete(scheduler);
                }}
            >
                <Trash2 className="h-4 w-4 text-destructive" />
            </ActionButton>
        </div>
    );
}

// Pagination constants
const DEFAULT_PAGE_SIZE = 20;

// Pagination state interface
interface PaginationState {
    page: number;
    limit: number;
    total: number;
    totalPages: number;
}

const SchedulesPage = () => {
    const { getAllSchedules, getSchedule, deleteSchedule, updateSchedule, isAuthReady } = useSchedulersApi();
    const [schedulers, setSchedulers] = useState<Scheduler[]>([]);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState<string | null>(null);
    const [statusFilter, setStatusFilter] = useState<SchedulerStatus[]>([]);
    const [pagination, setPagination] = useState<PaginationState>({
        page: 1,
        limit: DEFAULT_PAGE_SIZE,
        total: 0,
        totalPages: 0,
    });

    const [deleteDialogOpen, setDeleteDialogOpen] = useState(false);
    const [schedulerToDelete, setSchedulerToDelete] = useState<Scheduler | null>(null);
    const [isDeleting, setIsDeleting] = useState(false);
    const [editModalOpen, setEditModalOpen] = useState(false);
    const [selectedScheduler, setSelectedScheduler] = useState<Scheduler | null>(null);
    const [sidebarOpen, setSidebarOpen] = useState(false);
    const [sidebarScheduler, setSidebarScheduler] = useState<Scheduler | null>(null);
    const [historySidebarOpen, setHistorySidebarOpen] = useState(false);
    const [historyScheduleId, setHistoryScheduleId] = useState<string | null>(null);

    const isLoadingRef = useRef(false);

    const loadSchedulers = useCallback(async (page: number = 1, limit: number = DEFAULT_PAGE_SIZE) => {
        if (!isAuthReady || isLoadingRef.current) {
            return;
        }

        try {
            isLoadingRef.current = true;
            setLoading(true);
            setError(null);
            const response = await getAllSchedules(page, limit);

            const transformedSchedulers: Scheduler[] = response.data.map((schedule: Schedule) => {
                const isOnceMode = schedule.mode === 'once';
                return {
                    id: schedule.id,
                    name: schedule.name,
                    tableInstanceId: schedule.tableInstanceId,
                    tableAssociated: schedule.tableName || schedule.tableInstance?.name ? {
                        name: schedule.tableName || schedule.tableInstance?.name || '',
                        // TODO: Derive icon from tableInstance.type or tableInstance.source when available in API
                        icon: undefined,
                    } : null,
                    status: validateSchedulerStatus(schedule.status),
                    totalRun: schedule.executionCount,
                    mode: isOnceMode ? 'once' : 'interval',
                    timezone: schedule.userTimezone || DEFAULT_TIMEZONE,
                    startDate: isOnceMode && schedule.scheduledAt
                        ? new Date(schedule.scheduledAt).toLocaleDateString('en-US', { day: '2-digit', month: 'short', year: 'numeric' })
                        : schedule.startDate
                            ? new Date(schedule.startDate).toLocaleDateString('en-US', { day: '2-digit', month: 'short', year: 'numeric' })
                            : undefined,
                    endDate: schedule.endDate ? new Date(schedule.endDate).toLocaleDateString('en-US', { day: '2-digit', month: 'short', year: 'numeric' }) : undefined,
                    nextExecution: schedule.nextExecutionAt ? new Date(schedule.nextExecutionAt).toLocaleDateString('en-US', { day: '2-digit', month: 'short', year: 'numeric' }) : undefined,
                    filter: schedule.filter,
                    cronExpression: schedule.cronExpression,
                };
            });

            setSchedulers(transformedSchedulers);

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
            // TODO: Add Sentry.captureException for schedule loading failures
            const errorMessage = err instanceof Error ? err.message : 'Failed to load schedulers';
            setError(errorMessage);
            setSchedulers([]);
        } finally {
            setLoading(false);
            isLoadingRef.current = false;
        }
    }, [isAuthReady, getAllSchedules]);

    // Initial fetch
    useEffect(() => {
        loadSchedulers(pagination.page, pagination.limit);
    }, [loadSchedulers, pagination.page, pagination.limit]);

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

    const handleDelete = useCallback((scheduler: Scheduler) => {
        setSchedulerToDelete(scheduler);
        setDeleteDialogOpen(true);
    }, []);

    const confirmDelete = useCallback(async () => {
        if (!schedulerToDelete) {
            return;
        }

        try {
            setIsDeleting(true);
            await deleteSchedule(schedulerToDelete.id);
            setSchedulers((prev) => prev.filter((s) => s.id !== schedulerToDelete.id));
            // TODO: Add PostHog event tracking: 'schedule_deleted'
            setDeleteDialogOpen(false);
            setSchedulerToDelete(null);
            toast.success('Schedule deleted successfully');
            // Update pagination total locally and reload
            const newTotal = Math.max(0, pagination.total - 1);
            const newTotalPages = Math.max(1, Math.ceil(newTotal / pagination.limit));
            setPagination(prev => ({
                ...prev,
                total: newTotal,
                totalPages: newTotalPages,
                page: Math.min(prev.page, newTotalPages),
            }));
            await loadSchedulers(Math.min(pagination.page, newTotalPages), pagination.limit);
        } catch (err: unknown) {
            // TODO: Add Sentry.captureException for schedule deletion failures
            handleError(err);
        } finally {
            setIsDeleting(false);
        }
    }, [schedulerToDelete, deleteSchedule, loadSchedulers, pagination.total, pagination.limit, pagination.page]);

    const cancelDelete = useCallback(() => {
        setDeleteDialogOpen(false);
        setSchedulerToDelete(null);
    }, []);

    const handleEdit = useCallback(async (id: string) => {
        try {
            const response = await getSchedule(id);
            const apiSchedule = response.data;

            const userTimezone = apiSchedule.userTimezone || DEFAULT_TIMEZONE;
            const isOnceMode = apiSchedule.mode === 'once';

            // For 'once' mode, derive wall-clock date/time from scheduledAt in user's timezone
            let startDate = '';
            let startTime = '';

            if (isOnceMode && apiSchedule.scheduledAt && apiSchedule.scheduledAt.includes('T')) {
                const { dateStr, timeStr } = convertUTCToWallClock(apiSchedule.scheduledAt, userTimezone);
                startDate = dateStr;
                startTime = timeStr;
            }

            // For 'interval' mode, check if there's a time window before extracting times
            let intervalStartDate = '';
            let intervalEndDate = '';
            let startTimeEveryDay = '';
            let endTimeEveryDay = '';

            if (!isOnceMode) {
                // Check if cron has an hour range (time window) vs 24/7 (hour is "*")
                const cronParts = cronFields(apiSchedule.cronExpression);
                const hourPart = cronParts && cronParts.length >= 2 ? cronParts[1] : '';
                const hasHourRangeInCron = hourPart && hourPart !== '*' && (/[-,]/.test(hourPart) || /^\d+$/.test(hourPart));

                // Only extract times if it's a time window schedule, not 24/7
                if (hasHourRangeInCron) {
                    if (apiSchedule.startDate && apiSchedule.startDate.includes('T')) {
                        const { dateStr, timeStr } = convertUTCToWallClock(apiSchedule.startDate, userTimezone);
                        intervalStartDate = dateStr;
                        startTimeEveryDay = timeStr;
                    } else {
                        intervalStartDate = apiSchedule.startDate || '';
                    }

                    if (apiSchedule.endDate && apiSchedule.endDate.includes('T')) {
                        const { dateStr, timeStr } = convertUTCToWallClock(apiSchedule.endDate, userTimezone);
                        intervalEndDate = dateStr;
                        endTimeEveryDay = timeStr;
                    } else {
                        intervalEndDate = apiSchedule.endDate || '';
                    }
                } else {
                    // 24/7 schedule - no time window, just extract the date portion
                    if (apiSchedule.startDate) {
                        const dateObj = new Date(apiSchedule.startDate);
                        const year = dateObj.getUTCFullYear();
                        const month = String(dateObj.getUTCMonth() + 1).padStart(2, '0');
                        const day = String(dateObj.getUTCDate()).padStart(2, '0');
                        intervalStartDate = `${year}-${month}-${day}`;
                    }
                    if (apiSchedule.endDate) {
                        const dateObj = new Date(apiSchedule.endDate);
                        const year = dateObj.getUTCFullYear();
                        const month = String(dateObj.getUTCMonth() + 1).padStart(2, '0');
                        const day = String(dateObj.getUTCDate()).padStart(2, '0');
                        intervalEndDate = `${year}-${month}-${day}`;
                    }
                }
            }

            const schedulerData: Scheduler = {
                id: apiSchedule.id,
                name: apiSchedule.name,
                tableInstanceId: apiSchedule.tableInstanceId,
                tableAssociated: apiSchedule.tableInstance
                    ? { name: apiSchedule.tableInstance.name, icon: 'google-sheet' }
                    : apiSchedule.tableName
                        ? { name: apiSchedule.tableName, icon: undefined }
                        : null,
                status: apiSchedule.status === 'active' ? ('active' as const) : ('inactive' as const),
                totalRun: apiSchedule.executionCount,
                mode: isOnceMode ? ('once' as const) : ('interval' as const),
                timezone: userTimezone,
                startDate: isOnceMode ? startDate : intervalStartDate,
                endDate: !isOnceMode ? intervalEndDate : '',
                startTime: isOnceMode ? startTime : '',
                endTime: '',
                startTimeEveryDay: !isOnceMode ? startTimeEveryDay : undefined,
                endTimeEveryDay: !isOnceMode ? endTimeEveryDay : undefined,
                cronExpression: apiSchedule.cronExpression,
                filter: apiSchedule.filter,
                nextExecution: apiSchedule.nextExecutionAt
                    ? new Date(apiSchedule.nextExecutionAt).toLocaleDateString('en-US', { day: '2-digit', month: 'short', year: 'numeric' })
                    : undefined,
            };

            setSelectedScheduler(schedulerData);
            setEditModalOpen(true);
        } catch (err: unknown) {
            // TODO: Add Sentry.captureException for schedule edit loading failures
            handleError(err);
        }
    }, [getSchedule]);

    const handleManage = useCallback((id: string) => {
        setHistoryScheduleId(id);
        setHistorySidebarOpen(true);
    }, []);

    const handleSaveScheduler = useCallback(async (data: Scheduler) => {
        try {
            const isOnceMode = data.mode === 'once';
            const timezone = data.timezone || DEFAULT_TIMEZONE;
            const updateData: { name: string; mode?: 'once' | 'interval'; scheduledAt?: string; cronExpression?: string; startDate?: string; endDate?: string; clearEndDate?: boolean; userTimezone?: string; filter?: any } = {
                name: data.name,
                mode: data.mode,
            };

            if (isOnceMode && data.startDate && data.startTime) {
                updateData.scheduledAt = convertWallClockToUTCReliable(data.startDate, data.startTime, timezone);
            }

            if (!isOnceMode) {
                // Cron expression is always generated by EditSchedulerModal in UTC
                updateData.cronExpression = data.cronExpression;
            }

            if (!isOnceMode) {
              const { startDate, endDate } = scheduleDateRange(data, timezone);
              if (startDate) updateData.startDate = startDate;
              if (endDate) updateData.endDate = endDate;
              else updateData.clearEndDate = true;
            }

            // IMPORTANT: userTimezone is set by EditSchedulerModal to "UTC" for new UTC-based scheduling
            // This tells the backend to interpret the cron expression in UTC
            if (data.userTimezone) {
                updateData.userTimezone = data.userTimezone;
            }

            // Include filter if present (transform to match API type)
            if (data.filter) {
                updateData.filter = data.filter;
            }

            await updateSchedule(data.id, updateData);

            // TODO: Add PostHog event tracking: 'schedule_updated'
            setSchedulers((prev) =>
                prev.map((s) => (s.id === data.id ? { ...s, ...data } : s))
            );

            await loadSchedulers(pagination.page, pagination.limit);
            toast.success('Schedule updated successfully');
        } catch (err: unknown) {
            // TODO: Add Sentry.captureException for schedule update failures
            handleError(err);
        }
    }, [updateSchedule, loadSchedulers, pagination.page, pagination.limit]);

    const handleRowClick = useCallback(async (scheduler: Scheduler) => {
        if (scheduler.name) {
            setSidebarScheduler(scheduler);
            setSidebarOpen(true);

            try {
                const response = await getSchedule(scheduler.id);
                const schedule = response.data;

                const isOnceMode = schedule.mode === 'once';
                const updatedScheduler: Scheduler = {
                    id: schedule.id,
                    name: schedule.name,
                    tableInstanceId: schedule.tableInstanceId,
                    tableAssociated: schedule.tableName || schedule.tableInstance?.name ? {
                        name: schedule.tableName || schedule.tableInstance?.name || '',
                        // TODO: Derive icon from tableInstance.type or tableInstance.source when available in API
                        icon: undefined,
                    } : null,
                    status: validateSchedulerStatus(schedule.status),
                    totalRun: schedule.executionCount,
                    mode: isOnceMode ? 'once' : 'interval',
                    timezone: schedule.userTimezone || DEFAULT_TIMEZONE,
                    startDate: isOnceMode && schedule.scheduledAt
                        ? new Date(schedule.scheduledAt).toLocaleDateString('en-US', { day: '2-digit', month: 'short', year: 'numeric' })
                        : schedule.startDate
                            ? new Date(schedule.startDate).toLocaleDateString('en-US', { day: '2-digit', month: 'short', year: 'numeric' })
                            : undefined,
                    endDate: schedule.endDate ? new Date(schedule.endDate).toLocaleDateString('en-US', { day: '2-digit', month: 'short', year: 'numeric' }) : undefined,
                    nextExecution: schedule.nextExecutionAt ? new Date(schedule.nextExecutionAt).toLocaleDateString('en-US', { day: '2-digit', month: 'short', year: 'numeric' }) : undefined,
                    nextExecutionAt: schedule.nextExecutionAt,
                    scheduledAt: schedule.scheduledAt,
                    startDateTime: schedule.startDate,
                    endDateTime: schedule.endDate,
                    errorMsg: schedule.errorMsg,
                    filter: schedule.filter,
                    cronExpression: schedule.cronExpression,
                };

                setSidebarScheduler(updatedScheduler);
            } catch (_err: unknown) {
                // Silently handle error - sidebar will show stale data
            }
        }
    }, [getSchedule]);

    const handleCloseSidebar = useCallback(() => {
        setSidebarOpen(false);
    }, []);

    // Create table context with callbacks
    const gridContext = useMemo<SchedulesGridContext>(
        () => ({
            onView: handleRowClick,
            onManage: handleManage,
            onEdit: handleEdit,
            onDelete: handleDelete,
        }),
        [handleRowClick, handleManage, handleEdit, handleDelete]
    );

    // Filter schedulers based on status filter
    const filteredSchedulers = useMemo(() => {
        if (statusFilter.length === 0) {
            return schedulers;
        }
        return schedulers.filter((s) => statusFilter.includes(s.status));
    }, [schedulers, statusFilter]);

    const statusFilterOptions = useMemo(
        () => [
            { value: 'active' as const, label: 'Active' },
            { value: 'inactive' as const, label: 'Inactive' },
            { value: 'completed' as const, label: 'Completed' },
            { value: 'paused' as const, label: 'Paused' },
            { value: 'failed' as const, label: 'Failed' },
        ],
        []
    );

    if (loading) {
        return (
            <div className="flex h-64 items-center justify-center">
                <div className="font-light text-muted-foreground text-sm">
                    Loading schedules...
                </div>
            </div>
        );
    }

    if (error) {
        return (
            <div className="flex h-64 items-center justify-center">
                <div className="font-light text-destructive text-sm">
                    Error: {error}
                </div>
            </div>
        );
    }

    return (
        <>
            <div className="space-y-4">
                {/* Schedules Table */}
                {schedulers.length === 0 ? (
                    <SettingsTableEmptyState
                        icon={Clock}
                        title="No schedules found"
                        description="Get started by creating your first schedule."
                    />
                ) : (
                    <>
                        {/* Filter */}
                        <div className="flex items-center gap-3">
                            <FilterDropdown
                                label="Status"
                                options={statusFilterOptions}
                                selected={statusFilter}
                                onChange={setStatusFilter}
                            />
                        </div>

                        {filteredSchedulers.length === 0 ? (
                            <SettingsTableEmptyState
                                icon={Clock}
                                title="No schedules found"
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
                                                <TableHead className="w-[200px] px-4">Table Associated</TableHead>
                                                <TableHead className="w-[100px] px-4">Status</TableHead>
                                                <TableHead className="w-[100px] px-4">Total Run</TableHead>
                                                <TableHead className="w-[100px] px-4">Mode</TableHead>
                                                <TableHead className="w-[150px] px-4">Actions</TableHead>
                                            </TableRow>
                                        </TableHeader>
                                        <TableBody>
                                            {filteredSchedulers.map((scheduler, rowIndex) => (
                                                <TableRow
                                                    key={scheduler.id}
                                                    className="min-h-14 cursor-pointer"
                                                    onClick={(e) => {
                                                        const target = e.target as HTMLElement;
                                                        if (target.closest('button')) {
                                                            return;
                                                        }
                                                        handleRowClick(scheduler);
                                                    }}
                                                >
                                                    <TableCell className="pl-6">
                                                        <SettingsTableRowNumberCell value={(pagination.page - 1) * pagination.limit + rowIndex + 1} />
                                                    </TableCell>
                                                    <TableCell className="px-4">
                                                        <NameCell scheduler={scheduler} />
                                                    </TableCell>
                                                    <TableCell className="px-4">
                                                        <TableAssociatedCell scheduler={scheduler} />
                                                    </TableCell>
                                                    <TableCell className="px-4">
                                                        <StatusCell scheduler={scheduler} />
                                                    </TableCell>
                                                    <TableCell className="px-4">
                                                        <TotalRunCell scheduler={scheduler} />
                                                    </TableCell>
                                                    <TableCell className="px-4">
                                                        <ModeCell scheduler={scheduler} />
                                                    </TableCell>
                                                    <TableCell className="px-4">
                                                        <ActionsCell scheduler={scheduler} context={gridContext} />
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
                                    displayedItems={schedulers.length}
                                    itemLabel="schedule"
                                />
                            </>
                        )}
                    </>
                )}
            </div>

            <EditSchedulerModal
                open={editModalOpen}
                onOpenChange={setEditModalOpen}
                scheduler={selectedScheduler ? {
                    id: selectedScheduler.id,
                    name: selectedScheduler.name,
                    tableAssociated: selectedScheduler.tableAssociated,
                    timezone: selectedScheduler.timezone,
                    mode: selectedScheduler.mode,
                    startDate: selectedScheduler.startDate,
                    endDate: selectedScheduler.endDate,
                    startTime: selectedScheduler.startTime,
                    endTime: selectedScheduler.endTime,
                    startTimeEveryDay: selectedScheduler.startTimeEveryDay,
                    endTimeEveryDay: selectedScheduler.endTimeEveryDay,
                    cronExpression: selectedScheduler.cronExpression,
                    filter: selectedScheduler.filter,
                } : null}
                onSave={(data) => {
                    if (!selectedScheduler) {
                        return;
                    }
                    handleSaveScheduler({
                        ...selectedScheduler,
                        name: data.name,
                        timezone: data.timezone,
                        userTimezone: data.userTimezone,
                        mode: data.mode || 'interval',
                        startDate: data.startDate,
                        endDate: data.endDate,
                        startTime: data.startTime,
                        endTime: data.endTime,
                        startTimeEveryDay: data.startTimeEveryDay,
                        endTimeEveryDay: data.endTimeEveryDay,
                        cronExpression: data.cronExpression,
                        filter: data.filter,
                    });
                }}
                tableName={selectedScheduler?.tableAssociated?.name}
                tableId={selectedScheduler?.tableInstanceId}
            />

            <SchedulerDetailsSidebar
                scheduler={
                    sidebarScheduler
                        ? {
                            id: sidebarScheduler.id,
                            name: sidebarScheduler.name,
                            tableInstanceName: sidebarScheduler.tableAssociated?.name || sidebarScheduler.name,
                            status: sidebarScheduler.status,
                            mode: sidebarScheduler.mode,
                            filter: (sidebarScheduler.filter?.advancedFilter?.conditions?.length ?? 0) > 0 ? 'Advanced filter applied' : undefined,
                            startDate: sidebarScheduler.startDate,
                            endDate: sidebarScheduler.endDate,
                            startTime: sidebarScheduler.startTime,
                            timezone: sidebarScheduler.timezone,
                            nextExecution: sidebarScheduler.nextExecution,
                            nextExecutionAt: sidebarScheduler.nextExecutionAt,
                            scheduledAt: sidebarScheduler.scheduledAt,
                            startDateTime: sidebarScheduler.startDateTime,
                            errorMsg: sidebarScheduler.errorMsg,
                            totalRun: sidebarScheduler.totalRun,
                        }
                        : null
                }
                isOpen={sidebarOpen}
                onClose={handleCloseSidebar}
            />

            <ScheduleHistorySidebar
                scheduleId={historyScheduleId}
                isOpen={historySidebarOpen}
                onClose={() => setHistorySidebarOpen(false)}
            />

            <AlertDialog open={deleteDialogOpen} onOpenChange={setDeleteDialogOpen}>
                <AlertDialogContent>
                    <AlertDialogHeader>
                        <AlertDialogTitle>Delete Schedule</AlertDialogTitle>
                        <AlertDialogDescription>
                            Are you sure you want to delete &quot;{schedulerToDelete?.name}&quot;? This action cannot be undone.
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
        </>
    );
};

export default function SchedulesRoute() {
    return (
        <FlagRedirect href="/schedulers">
            <SchedulesPage />
        </FlagRedirect>
    );
}
