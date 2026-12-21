'use client';

import { useV3 } from '@/providers/V3Provider';
import { useDashboardApi } from '@/services/dashboardApi';
import { type Schedule, type ScheduleFilter, useSchedulersApi } from '@/services/schedulersApi';
import { convertUTCToWallClock, convertWallClockToUTCReliable, scheduleDateRange } from '@/utils/timezoneUtils';
import { cronFields, getScheduleModeLabel } from '@/utils/cronUtils';
import { DataTable } from '@repo/design-system/components/ui/DataTable';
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
import { Button } from '@repo/design-system/components/ui/button';
import { Checkbox } from '@repo/design-system/components/ui/checkbox';
import { toast } from '@repo/design-system/lib/utils';
import * as Sentry from '@sentry/nextjs';
import type { ColumnDef } from '@tanstack/react-table';
import { Clock, Pencil, Trash2 } from 'lucide-react';
import Image from 'next/image';
import Link from 'next/link';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useHeader } from '../components/HeaderContext';
import { EditSchedulerModal } from './components/EditSchedulerModal';
import { ScheduleHistorySidebar } from './components/ScheduleHistorySidebar';
import { SchedulerDetailsSidebar } from './components/SchedulerDetailsSidebar';
import { SchedulersList } from './v3/SchedulersList';

interface Scheduler {
  id: string;
  name: string;
  tableInstanceId?: string;
  tableAssociated: {
    name: string;
    icon?: string;
  } | null;
  status: 'active' | 'inactive' | 'completed' | 'paused' | 'failed';
  totalRun: number;
  mode: 'interval' | 'once';
  /** User's selected timezone - stored in both timezone and userTimezone for compatibility */
  timezone?: string;
  /** User's selected timezone sent to backend (cron is converted to UTC) */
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
  filter?: ScheduleFilter;
  nextExecution?: string;
  nextExecutionAt?: string;
  scheduledAt?: string;
  startDateTime?: string;
  endDateTime?: string;
  errorMsg?: string;
}

// Validate and normalize status from API to ensure it matches the allowed union
const validateSchedulerStatus = (status: string): Scheduler['status'] => {
  const validStatuses: Scheduler['status'][] = ['active', 'inactive', 'completed', 'paused', 'failed'];
  const normalizedStatus = status.toLowerCase() as Scheduler['status'];
  return validStatuses.includes(normalizedStatus) ? normalizedStatus : 'inactive';
};

const LegacySchedulersPage = () => {
  const { setCustomHeader } = useHeader();
  const { getAllSchedules, getSchedule, deleteSchedule, updateSchedule, isAuthReady } = useSchedulersApi();
  const { getWorkspaceTables } = useDashboardApi();
  const [schedulers, setSchedulers] = useState<Scheduler[]>([]);
  const [tablesLookup, setTablesLookup] = useState<Record<string, string>>({});
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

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
  const hasLoadedRef = useRef(false);

  // Load tables to create lookup for table names
  useEffect(() => {
    const loadTables = async () => {
      try {
        const response = await getWorkspaceTables({ limit: 200 });
        const lookup: Record<string, string> = {};
        for (const table of response.data) {
          lookup[table.id] = table.name;
        }
        setTablesLookup(lookup);
      } catch (err: unknown) {
        Sentry.captureException(err);
      }
    };
    if (isAuthReady) {
      loadTables();
    }
  }, [isAuthReady, getWorkspaceTables]);

  const loadSchedulers = useCallback(async () => {
    if (!isAuthReady) {
      return;
    }

    if (isLoadingRef.current) {
      return;
    }

    try {
      isLoadingRef.current = true;
      setLoading(true);
      setError(null);
      const response = await getAllSchedules();

      const transformedSchedulers: Scheduler[] = response.data.map((schedule: Schedule) => {
        // Get table name from tableName field, fallback to tableInstance or tablesLookup
        const tableName = schedule.tableName || schedule.tableInstance?.name || tablesLookup[schedule.tableInstanceId] || '';

        const isOnceMode = schedule.mode === 'once';
        return {
          id: schedule.id,
          name: schedule.name,
          tableInstanceId: schedule.tableInstanceId,
          tableAssociated: tableName ? {
            name: tableName,
            icon: 'google-sheet',
          } : null,
          status: validateSchedulerStatus(schedule.status),
          totalRun: schedule.executionCount,
          mode: isOnceMode ? 'once' : 'interval',
          timezone: schedule.timezone || schedule.userTimezone || 'America/New_York',
          userTimezone: schedule.userTimezone || schedule.timezone || 'America/New_York',
          startDate: isOnceMode && schedule.scheduledAt
            ? new Date(schedule.scheduledAt).toLocaleDateString('en-US', { day: '2-digit', month: 'short', year: 'numeric' })
            : schedule.startDate
              ? new Date(schedule.startDate).toLocaleDateString('en-US', { day: '2-digit', month: 'short', year: 'numeric' })
              : undefined,
          endDate: schedule.endDate ? new Date(schedule.endDate).toLocaleDateString('en-US', { day: '2-digit', month: 'short', year: 'numeric' }) : undefined,
          filter: schedule.filter,
          cronExpression: schedule.cronExpression,
        };
      });

      setSchedulers(transformedSchedulers);
      hasLoadedRef.current = true;
    } catch (err: unknown) {
      const errorMessage = err instanceof Error ? err.message : 'Failed to load schedulers';
      setError(errorMessage);
      setSchedulers([]);
    } finally {
      setLoading(false);
      isLoadingRef.current = false;
    }
  }, [isAuthReady, getAllSchedules, tablesLookup]);

  // Load schedulers when tables lookup is ready or if it hasn't loaded yet
  useEffect(() => {
    if (!hasLoadedRef.current || Object.keys(tablesLookup).length > 0) {
      loadSchedulers();
    }
  }, [loadSchedulers, tablesLookup]);

  useEffect(() => {
    setCustomHeader(
      <header className='sticky top-0 z-30 flex h-16 w-full items-center justify-between border-b border-l bg-background px-4'>
        <div className="flex flex-col">
          <h1 className='font-semibold text-foreground text-lg leading-[145%] font-sans'>
            Schedulers
          </h1>
          <p className='font-light text-muted-foreground text-sm leading-[115%] font-sans'>
            Last update
          </p>
        </div>
      </header>
    );
    return () => {
      setCustomHeader(null);
    };
  }, [setCustomHeader]);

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
      setDeleteDialogOpen(false);
      setSchedulerToDelete(null);
      toast.success('Schedule deleted successfully');
    } catch (err: unknown) {
      // API errors are automatically toasted by the API client
      console.error('Failed to delete scheduler:', err);
    } finally {
      setIsDeleting(false);
    }
  }, [schedulerToDelete, deleteSchedule]);

  const cancelDelete = useCallback(() => {
    setDeleteDialogOpen(false);
    setSchedulerToDelete(null);
  }, []);

  const handleEdit = useCallback(async (id: string) => {
    try {
      // Fetch fresh schedule data from API so EditSchedulerModal can normalize it
      const response = await getSchedule(id);
      const apiSchedule = response.data;

      // Prioritize user's display timezone preference, fallback to userTimezone (which might be UTC)
      const displayTimezone = apiSchedule.timezone || apiSchedule.userTimezone || 'America/New_York';
      const isOnceMode = apiSchedule.mode === 'once';

      // For 'once' mode, derive wall-clock date/time from scheduledAt in user's timezone
      let startDate = '';
      let startTime = '';

      if (isOnceMode && apiSchedule.scheduledAt && apiSchedule.scheduledAt.includes('T')) {
        const { dateStr, timeStr } = convertUTCToWallClock(apiSchedule.scheduledAt, displayTimezone);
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
            const { dateStr, timeStr } = convertUTCToWallClock(apiSchedule.startDate, displayTimezone);
            intervalStartDate = dateStr;
            startTimeEveryDay = timeStr;
          } else {
            intervalStartDate = apiSchedule.startDate || '';
          }

          if (apiSchedule.endDate && apiSchedule.endDate.includes('T')) {
            const { dateStr, timeStr } = convertUTCToWallClock(apiSchedule.endDate, displayTimezone);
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
        tableAssociated: apiSchedule.tableInstance ? {
          name: apiSchedule.tableInstance.name,
          icon: 'google-sheet',
        } : null,
        status: apiSchedule.status === 'active' ? 'active' as const : 'inactive' as const,
        totalRun: apiSchedule.executionCount,
        mode: isOnceMode ? 'once' as const : 'interval' as const,
        timezone: displayTimezone,
        userTimezone: displayTimezone,
        // For once mode, pass derived wall-clock date; for interval, pass extracted window start/end
        startDate: isOnceMode ? startDate : intervalStartDate,
        endDate: !isOnceMode ? intervalEndDate : '',
        // Only once mode needs a direct startTime; interval mode derives from cronExpression inside the modal
        startTime: isOnceMode ? startTime : '',
        endTime: '',
        startTimeEveryDay: !isOnceMode ? startTimeEveryDay : undefined,
        endTimeEveryDay: !isOnceMode ? endTimeEveryDay : undefined,
        cronExpression: apiSchedule.cronExpression,
        filter: apiSchedule.filter,
      };

      setSelectedScheduler(schedulerData);
      setEditModalOpen(true);
    } catch (err: unknown) {
      // API errors are automatically toasted by the API client
      console.error('Failed to load schedule details:', err);
    }
  }, [getSchedule]);

  const handleManage = useCallback((id: string) => {
    setHistoryScheduleId(id);
    setHistorySidebarOpen(true);
  }, []);

  const handleSaveScheduler = useCallback(async (data: Scheduler) => {
    try {
      const isOnceMode = data.mode === 'once';
      const updateData: { name: string; mode?: 'once' | 'interval'; scheduledAt?: string; cronExpression?: string; startDate?: string; endDate?: string; clearEndDate?: boolean; userTimezone?: string; filter?: any } = {
        name: data.name,
        mode: data.mode,
      };

      const timezone = data.timezone || 'America/New_York';

      // For 'once' mode, convert user's timezone time to UTC
      if (isOnceMode && data.startDate && data.startTime) {
        updateData.scheduledAt = convertWallClockToUTCReliable(data.startDate, data.startTime, timezone);
      }

      // For 'interval' mode, use cronExpression from modal (already in UTC)
      if (!isOnceMode) {
        updateData.cronExpression = data.cronExpression;
      }

      if (!isOnceMode) {
        const { startDate, endDate } = scheduleDateRange(data, timezone);
        if (startDate) updateData.startDate = startDate;
        if (endDate) updateData.endDate = endDate;
        else updateData.clearEndDate = true;
      }

      // Send the user's selected timezone in userTimezone field - cron expression is already in UTC
      if (data.userTimezone) {
        updateData.userTimezone = data.userTimezone;
      }

      // Include filter if present (transform to match API type)
      if (data.filter) {
        updateData.filter = data.filter;
      }

      await updateSchedule(data.id, updateData);

      setSchedulers((prev) =>
        prev.map((s) => (s.id === data.id ? { ...s, ...data } : s))
      );

      await loadSchedulers();

      // Show success message after successful save
      toast.success('Schedule saved successfully');
    } catch (err: unknown) {
      // API errors are automatically toasted by the API client
      console.error('Failed to update scheduler:', err);
      throw err;
    }
  }, [updateSchedule, loadSchedulers]);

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
            icon: 'google-sheet',
          } : null,
          status: validateSchedulerStatus(schedule.status),
          totalRun: schedule.executionCount,
          mode: isOnceMode ? 'once' : 'interval',
          timezone: schedule.timezone || schedule.userTimezone || 'America/New_York',
          userTimezone: schedule.userTimezone || schedule.timezone || 'America/New_York',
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

  const columns: ColumnDef<Scheduler>[] = useMemo(
    () => [
      {
        id: 'select',
        header: ({ table }) => (
          <Checkbox
            checked={table.getIsAllPageRowsSelected()}
            onCheckedChange={(value) => table.toggleAllPageRowsSelected(!!value)}
            aria-label="Select all"
          />
        ),
        cell: ({ row }) => (
          <Checkbox
            checked={row.getIsSelected()}
            onCheckedChange={(value) => row.toggleSelected(!!value)}
            aria-label="Select row"
          />
        ),
        enableSorting: false,
        enableHiding: false,
        size: 50,
        minSize: 50,
        maxSize: 50,
      },
      {
        accessorKey: 'name',
        header: ({ column: _column }) => (
          <div className='font-normal text-foreground text-xs leading-[145%] font-sans'>
            Name
          </div>
        ),
        cell: ({ row }) => (
          <div className='font-light text-foreground text-sm leading-[120%] font-sans'>
            {row.original.name}
          </div>
        ),
        size: 400,
      },
      {
        accessorKey: 'tableAssociated',
        header: ({ column: _column }) => (
          <div className='font-normal text-foreground text-xs leading-[145%] font-sans'>
            Table Associated
          </div>
        ),
        cell: ({ row }) => {
          const table = row.original.tableAssociated;
          const tableId = row.original.tableInstanceId;
          if (!table) {
            return null;
          }
          return (
            <div className="flex items-center gap-1">
              {table.icon && (
                <>
                  {/* eslint-disable-next-line @next/next/no-img-element */}
                  <Image
                    src="/scheduler-env.png"
                    alt={table.icon}
                    width={16}
                    height={16}
                    className="h-4 w-4"
                  />
                </>
              )}
              {tableId ? (
                <Link
                  href={`/workbooks/open/${tableId}`}
                  className='font-light text-sm text-primary leading-[120%] hover:text-primary/80 hover:underline font-sans'
                >
                  {table.name}
                </Link>
              ) : (
                <span
                  className='font-light text-foreground text-sm leading-[120%] font-sans'
                >
                  {table.name}
                </span>
              )}
            </div>
          );
        },
        size: 300,
      },
      {
        accessorKey: 'status',
        header: ({ column: _column }) => (
          <div className='font-normal text-foreground text-xs leading-[145%] font-sans'>
            Status
          </div>
        ),
        cell: ({ row }) => {
          const status = row.original.status;

          const getStatusConfig = (status: Scheduler['status']) => {
            switch (status) {
              case 'active':
                return {
                  label: 'Active',
                  bgColor: 'bg-success/10',
                  textColor: 'text-success',
                };
              case 'completed':
                return {
                  label: 'Completed',
                  bgColor: 'bg-success/10',
                  textColor: 'text-success',
                };
              case 'paused':
                return {
                  label: 'Paused',
                  bgColor: 'bg-warning/10',
                  textColor: 'text-warning',
                };
              case 'failed':
                return {
                  label: 'Failed',
                  bgColor: 'bg-destructive/10',
                  textColor: 'text-destructive',
                };
              case 'inactive':
              default:
                return {
                  label: 'Inactive',
                  bgColor: 'bg-muted',
                  textColor: 'text-foreground',
                };
            }
          };

          const statusConfig = getStatusConfig(status);
          return (
            <div
              className={`inline-flex items-center justify-center rounded-lg px-1.5 py-0.5 ${statusConfig.bgColor}`}
            >
              <span
                className={`font-sans font-light text-sm leading-[120%] ${statusConfig.textColor}`}
              >
                {statusConfig.label}
              </span>
            </div>
          );
        },
        size: 150,
      },
      {
        accessorKey: 'totalRun',
        header: ({ column: _column }) => (
          <div className='font-normal text-foreground text-xs leading-[145%] font-sans'>
            Total Run
          </div>
        ),
        cell: ({ row }) => (
          <div className='font-light text-foreground text-sm leading-[120%] font-sans'>
            {row.original.totalRun}
          </div>
        ),
        size: 150,
      },
      {
        accessorKey: 'mode',
        header: ({ column: _column }) => (
          <div className='font-normal text-foreground text-xs leading-[145%] font-sans'>
            Mode
          </div>
        ),
        cell: ({ row }) => {
          const modeLabel = getScheduleModeLabel(row.original.mode, row.original.cronExpression);
          return (
            <div className='inline-flex items-center justify-center rounded-lg bg-muted px-1.5 py-0.5'>
              <span className='font-light text-foreground text-sm leading-[120%] font-sans'>
                {modeLabel}
              </span>
            </div>
          );
        },
        size: 150,
      },
      {
        id: 'actions',
        header: ({ column: _column }) => (
          <div className='font-normal text-foreground text-xs leading-[145%] font-sans'>
            Actions
          </div>
        ),
        size: 180,
        cell: ({ row }) => {
          const hasData = row.original.name !== '';
          if (!hasData) {
            return null;
          }

          return (
            <div className="flex items-center gap-2">
              <Button
                variant="ghost"
                size="icon"
                className="h-8 w-8"
                onClick={(e) => {
                  e.preventDefault();
                  e.stopPropagation();
                  handleManage(row.original.id);
                }}
              >
                <Clock className="h-4 w-4 text-muted-foreground" />
              </Button>
              <Button
                variant="ghost"
                size="icon"
                className="h-8 w-8"
                onClick={(e) => {
                  e.preventDefault();
                  e.stopPropagation();
                  handleEdit(row.original.id);
                }}
              >
                <Pencil className="h-4 w-4 text-muted-foreground" />
              </Button>
              <Button
                variant="ghost"
                size="icon"
                className="h-8 w-8"
                onClick={(e) => {
                  e.preventDefault();
                  e.stopPropagation();
                  handleDelete(row.original);
                }}
              >
                <Trash2 className="h-4 w-4 text-destructive" />
              </Button>
            </div>
          );
        },
      },
    ],
    [handleDelete, handleEdit, handleManage]
  );

  if (loading) {
    return (
      <div className="flex flex-col gap-4 p-6">
        <div className='flex h-64 items-center justify-center'>
          <div className='font-light text-muted-foreground text-sm font-sans'>
            Loading schedulers...
          </div>
        </div>
      </div>
    );
  }

  if (error) {
    return (
      <div className="flex flex-col gap-4 p-6">
        <div className='flex h-64 items-center justify-center'>
          <div className='font-light text-destructive text-sm font-sans'>
            Error: {error}
          </div>
        </div>
      </div>
    );
  }

  return (
    <>
      <div className="flex flex-col gap-4 p-6">
        <div className='overflow-hidden rounded-lg border border-border'>
          <DataTable
            columns={columns}
            data={schedulers}
            onRowClick={(row: { original: Scheduler }) => handleRowClick(row.original)}
          />
        </div>
      </div>

      <EditSchedulerModal
        open={editModalOpen}
        onOpenChange={setEditModalOpen}
        scheduler={selectedScheduler ? ({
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
        }) : null}
        onSave={(data) => {
          if (!selectedScheduler) {
            return;
          }
          return handleSaveScheduler({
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
              endDateTime: sidebarScheduler.endDateTime,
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
            <AlertDialogTitle className='font-semibold text-foreground text-base leading-[145%] font-sans'>
              Delete Scheduler
            </AlertDialogTitle>
            <AlertDialogDescription className='font-light text-muted-foreground text-sm leading-[120%] font-sans'>
              Are you sure you want to delete "{schedulerToDelete?.name}"? This action cannot be undone.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel onClick={cancelDelete} disabled={isDeleting}>
              Cancel
            </AlertDialogCancel>
            <AlertDialogAction
              onClick={confirmDelete}
              disabled={isDeleting}
              className='bg-destructive text-white hover:bg-destructive/90'
            >
              {isDeleting ? 'Deleting...' : 'Delete'}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  );
};

export default function SchedulersPage() {
  const v3 = useV3();
  if (v3) return <SchedulersList />;
  return <LegacySchedulersPage />;
}