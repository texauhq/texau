"use client";

import { useRole } from "@/hooks/useRole";
import {
  useSchedulersApi,
  type Schedule,
  type ScheduleFilter,
  type UpdateScheduleRequest,
} from "@/services/schedulersApi";
import { cronFields, getScheduleModeLabel } from "@/utils/cronUtils";
import { convertUTCToWallClock, convertWallClockToUTCReliable, scheduleDateRange } from "@/utils/timezoneUtils";
import { Button } from "@repo/design-system/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@repo/design-system/components/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@repo/design-system/components/ui/dropdown-menu";
import { Skeleton } from "@repo/design-system/components/ui/skeleton";
import { toast } from "@repo/design-system/components/ui/sonner";
import { Switch } from "@repo/design-system/components/ui/switch";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@repo/design-system/components/ui/table";
import { EmptyState } from "@repo/design-system/components/ui/empty-state";
import { CalendarClock, MoreHorizontal } from "lucide-react";
import { useRouter } from "next/navigation";
import Link from "next/link";
import { useCallback, useEffect, useRef, useState } from "react";
import { RecordDetails } from '@/app/(authenticated)/components/v3/RecordDetails';
import { PageContainer } from "../../components/v3/PageContainer";
import { TablePicker } from "../../components/v3/TablePicker";
import { EditSchedulerModal } from "../components/EditSchedulerModal";
import { ScheduleHistorySidebar } from "../components/ScheduleHistorySidebar";
import {
  EMPTY_BODY,
  EMPTY_HEADING,
  ERROR_BODY,
  ERROR_HEADING,
  SAVE_TOAST,
  TRY_AGAIN,
  actionsLabel,
  deleteBody,
  deleteTitle,
  deleteToast,
  footText,
  leadText,
  namedTable,
  pageCount,
  switchName,
  switchOffToast,
  switchOnToast,
  tableLabel,
  visiblePages,
} from "./scheduleCopy";
import { displayZone, nextLabel, whenDetail } from "./whenLabel";

const PAGE_SIZE = 20;
const EDIT_ZONE_FALLBACK = "America/New_York";

type EditorSchedule = {
  id: string;
  name: string;
  tableInstanceId?: string;
  tableAssociated: { name: string; icon?: string } | null;
  status: "active" | "inactive";
  totalRun: number;
  mode: "once" | "interval";
  timezone?: string;
  userTimezone?: string;
  startDate?: string;
  endDate?: string;
  startTime?: string;
  endTime?: string;
  startTimeEveryDay?: string;
  endTimeEveryDay?: string;
  cronExpression?: string;
  filter?: ScheduleFilter;
};

function toEditorSchedule(apiSchedule: Schedule): EditorSchedule {
  const displayTimezone = apiSchedule.timezone || apiSchedule.userTimezone || EDIT_ZONE_FALLBACK;
  const isOnceMode = apiSchedule.mode === "once";
  let startDate = "";
  let startTime = "";

  if (isOnceMode && apiSchedule.scheduledAt && apiSchedule.scheduledAt.includes("T")) {
    const wall = convertUTCToWallClock(apiSchedule.scheduledAt, displayTimezone);
    startDate = wall.dateStr;
    startTime = wall.timeStr;
  }

  let intervalStartDate = "";
  let intervalEndDate = "";
  let startTimeEveryDay = "";
  let endTimeEveryDay = "";

  if (!isOnceMode) {
    const cronParts = cronFields(apiSchedule.cronExpression);
    const hourPart = cronParts && cronParts.length >= 2 ? cronParts[1] : "";
    const hasHourRangeInCron = hourPart && hourPart !== "*" && (/[-,]/.test(hourPart) || /^\d+$/.test(hourPart));

    if (hasHourRangeInCron) {
      if (apiSchedule.startDate && apiSchedule.startDate.includes("T")) {
        const wall = convertUTCToWallClock(apiSchedule.startDate, displayTimezone);
        intervalStartDate = wall.dateStr;
        startTimeEveryDay = wall.timeStr;
      } else {
        intervalStartDate = apiSchedule.startDate || "";
      }

      if (apiSchedule.endDate && apiSchedule.endDate.includes("T")) {
        const wall = convertUTCToWallClock(apiSchedule.endDate, displayTimezone);
        intervalEndDate = wall.dateStr;
        endTimeEveryDay = wall.timeStr;
      } else {
        intervalEndDate = apiSchedule.endDate || "";
      }
    } else {
      if (apiSchedule.startDate) {
        intervalStartDate = convertUTCToWallClock(apiSchedule.startDate, displayTimezone).dateStr;
      }
      if (apiSchedule.endDate) {
        intervalEndDate = convertUTCToWallClock(apiSchedule.endDate, displayTimezone).dateStr;
      }
    }
  }

  return {
    id: apiSchedule.id,
    name: apiSchedule.name,
    tableInstanceId: apiSchedule.tableInstanceId,
    tableAssociated: apiSchedule.tableInstance
      ? { name: apiSchedule.tableInstance.name, icon: "google-sheet" }
      : null,
    status: apiSchedule.status === "active" ? "active" : "inactive",
    totalRun: apiSchedule.executionCount,
    mode: isOnceMode ? "once" : "interval",
    timezone: displayTimezone,
    userTimezone: displayTimezone,
    startDate: isOnceMode ? startDate : intervalStartDate,
    endDate: !isOnceMode ? intervalEndDate : "",
    startTime: isOnceMode ? startTime : "",
    endTime: "",
    startTimeEveryDay: !isOnceMode ? startTimeEveryDay : undefined,
    endTimeEveryDay: !isOnceMode ? endTimeEveryDay : undefined,
    cronExpression: apiSchedule.cronExpression,
    filter: apiSchedule.filter,
  };
}

function toUpdateRequest(data: EditorSchedule): UpdateScheduleRequest {
  const isOnceMode = data.mode === "once";
  const updateData: UpdateScheduleRequest = {
    name: data.name,
    mode: data.mode,
  };
  const timezone = data.timezone || EDIT_ZONE_FALLBACK;

  if (isOnceMode && data.startDate && data.startTime) {
    updateData.scheduledAt = convertWallClockToUTCReliable(data.startDate, data.startTime, timezone);
  }

  if (!isOnceMode) {
    updateData.cronExpression = data.cronExpression;
    const { startDate, endDate } = scheduleDateRange(data, timezone);
    if (startDate) updateData.startDate = startDate;
    if (endDate) updateData.endDate = endDate;
    else updateData.clearEndDate = true;
  }

  if (data.userTimezone) {
    updateData.userTimezone = data.userTimezone;
  }

  if (data.filter) {
    updateData.filter = data.filter;
  }

  return updateData;
}

export function SchedulersList() {
  const router = useRouter();
  const { can } = useRole();
  const canAdmin = can("admin");
  const { getAllSchedules, getSchedule, updateSchedule, deleteSchedule, isAuthReady } = useSchedulersApi();
  const [items, setItems] = useState<Schedule[]>([]);
  const [total, setTotal] = useState(0);
  const [totalPages, setTotalPages] = useState(1);
  const [page, setPage] = useState(1);
  const [loading, setLoading] = useState(true);
  const [hasLoaded, setHasLoaded] = useState(false);
  const [loadError, setLoadError] = useState(false);
  const requestRef = useRef(0);
  const editRequest = useRef(0);

  const [editor, setEditor] = useState<EditorSchedule | null>(null);
  const [editOpen, setEditOpen] = useState(false);
  const [pickOpen, setPickOpen] = useState(false);
  const [historyId, setHistoryId] = useState<string | null>(null);
  const [historyOpen, setHistoryOpen] = useState(false);
  const [deleteTarget, setDeleteTarget] = useState<Schedule | null>(null);
  const [deleting, setDeleting] = useState(false);

  const load = useCallback(async () => {
    if (!isAuthReady) return;
    const id = requestRef.current + 1;
    requestRef.current = id;
    setLoading(true);
    setLoadError(false);
    try {
      const response = await getAllSchedules(page, PAGE_SIZE);
      if (requestRef.current !== id) return;
      const nextItems = response.data ?? [];
      const nextTotal = response.pagination?.total ?? 0;
      if (page > 1 && nextItems.length === 0) {
        setPage(page - 1);
        return;
      }
      setItems(nextItems);
      setTotal(nextTotal);
      setTotalPages(pageCount(response.pagination?.totalPages, nextTotal, PAGE_SIZE));
      setHasLoaded(true);
    } catch {
      if (requestRef.current !== id) return;
      setLoadError(true);
    } finally {
      if (requestRef.current === id) setLoading(false);
    }
  }, [getAllSchedules, isAuthReady, page]);

  useEffect(() => {
    void load();
  }, [load]);

  const openEdit = async (id: string) => {
    const requestId = editRequest.current + 1;
    editRequest.current = requestId;
    try {
      const response = await getSchedule(id);
      if (editRequest.current !== requestId) return;
      setEditor(toEditorSchedule(response.data));
      setEditOpen(true);
    } catch {
      // The API client already toasts.
    }
  };

  const saveEditor = async (data: EditorSchedule) => {
    await updateSchedule(data.id, toUpdateRequest(data));
    await load();
    toast.success(SAVE_TOAST);
  };

  const onToggle = async (schedule: Schedule, nextOn: boolean) => {
    if (!canAdmin) return;
    const previous = schedule.status;
    const nextStatus = nextOn ? "active" : "paused";
    setItems((current) =>
      current.map((item) => (item.id === schedule.id ? { ...item, status: nextStatus } : item)),
    );
    try {
      await updateSchedule(schedule.id, { status: nextStatus });
      const zone = displayZone(schedule);
      toast.success(
        nextOn
          ? switchOnToast(schedule.name, nextLabel(schedule.nextExecutionAt, zone), zone)
          : switchOffToast(schedule.name),
      );
    } catch {
      setItems((current) =>
        current.map((item) => (item.id === schedule.id ? { ...item, status: previous } : item)),
      );
    }
  };

  const onDelete = async () => {
    if (!deleteTarget || deleting) return;
    setDeleting(true);
    try {
      await deleteSchedule(deleteTarget.id);
      toast.success(deleteToast(deleteTarget.name));
      setDeleteTarget(null);
      await load();
    } catch {
      // The API client already toasts. Leave the dialog open.
    } finally {
      setDeleting(false);
    }
  };

  const showError = !loading && loadError;
  const showSkeleton = loading && items.length === 0;
  const showEmpty = !loading && !loadError && hasLoaded && items.length === 0;
  const showRows = items.length > 0 && !showError;
  const showFoot = showRows;
  const showPaging = hasLoaded && !loadError && totalPages > 1;

  return (
    <PageContainer title="Schedules" subtitle={leadText}>
      <div role="region" aria-label="All schedules" aria-busy={loading}>
        {showError ? (
          <div className="flex flex-col items-start gap-3">
            <h2 className="font-semibold text-lg">{ERROR_HEADING}</h2>
            <p className="text-muted-foreground">{ERROR_BODY}</p>
            <Button type="button" onClick={() => void load()}>
              {TRY_AGAIN}
            </Button>
          </div>
        ) : null}
        {showSkeleton ? (
          <div className="flex flex-col gap-3">
            {Array.from({ length: 6 }, (_, index) => (
              <div key={index} className="flex gap-3">
                <Skeleton className="h-4 w-40" />
                <Skeleton className="h-4 w-32" />
                <Skeleton className="h-4 w-10" />
              </div>
            ))}
          </div>
        ) : null}
        {showEmpty ? (
          <EmptyState
            variant="panel"
            icon={CalendarClock}
            title={EMPTY_HEADING}
            description={EMPTY_BODY}
            action={canAdmin ? { label: "New schedule", onClick: () => setPickOpen(true) } : { label: "Open workbooks", onClick: () => router.push("/workbooks") }}
          />
        ) : null}
        {showRows ? (
          <div className="overflow-hidden rounded-md border border-border">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Schedule</TableHead>
                  <TableHead className="hidden lg:table-cell">When</TableHead>
                  <TableHead>On</TableHead>
                  <TableHead><span className="sr-only">Actions</span></TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {items.map((schedule) => {
                  const zone = displayZone(schedule);
                  const on = schedule.status === "active";
                  const label = tableLabel(schedule);
                  return (
                    <TableRow key={schedule.id}>
                      <TableCell className="whitespace-normal wrap-anywhere">
                        {canAdmin ? (
                          <Button
                            type="button"
                            variant="link"
                            className="h-auto justify-start whitespace-normal px-0 text-left wrap-anywhere"
                            onClick={() => void openEdit(schedule.id)}
                          >
                            {schedule.name}
                          </Button>
                        ) : (
                          <span className="font-medium">{schedule.name}</span>
                        )}
                        {schedule.tableInstanceId ? (
                          <div>
                            <Link
                              href={`/workbooks/open/${schedule.tableInstanceId}`}
                              className="text-muted-foreground text-sm"
                            >
                              {label}
                            </Link>
                          </div>
                        ) : (
                          <p className="text-muted-foreground text-sm">{label}</p>
                        )}
                        {schedule.errorMsg ? (
                          <p className="text-destructive text-sm">Last run failed: {schedule.errorMsg}</p>
                        ) : null}
                        <p className="text-xs text-muted-foreground lg:hidden">
                          Next: {whenDetail(on, nextLabel(schedule.nextExecutionAt, zone), zone)}
                        </p>
                        <RecordDetails>
                          <div>Frequency: {getScheduleModeLabel(schedule.mode, schedule.cronExpression)}</div>
                        </RecordDetails>
                      </TableCell>
                      <TableCell className="hidden whitespace-normal wrap-anywhere lg:table-cell">
                        <div>{getScheduleModeLabel(schedule.mode, schedule.cronExpression)}</div>
                        <p className="text-muted-foreground text-sm">
                          {whenDetail(on, nextLabel(schedule.nextExecutionAt, zone), zone)}
                        </p>
                      </TableCell>
                      <TableCell>
                        <Switch
                          checked={on}
                          disabled={!canAdmin}
                          aria-label={switchName(schedule.name, on)}
                          onCheckedChange={(checked) => {
                            if (!canAdmin) return;
                            void onToggle(schedule, checked);
                          }}
                        />
                      </TableCell>
                      <TableCell className="w-10 text-right">
                        <DropdownMenu>
                          <DropdownMenuTrigger asChild>
                            <Button
                              type="button"
                              variant="ghost"
                              size="icon"
                              aria-label={actionsLabel(schedule.name)}
                            >
                              <MoreHorizontal className="size-4" aria-hidden="true" />
                            </Button>
                          </DropdownMenuTrigger>
                          <DropdownMenuContent align="end">
                            {canAdmin ? (
                              <DropdownMenuItem onSelect={() => void openEdit(schedule.id)}>Edit</DropdownMenuItem>
                            ) : null}
                            <DropdownMenuItem
                              onSelect={() => {
                                setHistoryId(schedule.id);
                                setHistoryOpen(true);
                              }}
                            >
                              History
                            </DropdownMenuItem>
                            {schedule.tableInstanceId ? (
                              <DropdownMenuItem asChild>
                                <Link href={`/workbooks/open/${schedule.tableInstanceId}`}>Open table</Link>
                              </DropdownMenuItem>
                            ) : (
                              <DropdownMenuItem>Open table</DropdownMenuItem>
                            )}
                            {canAdmin ? (
                              <DropdownMenuItem variant="destructive" onSelect={() => setDeleteTarget(schedule)}>
                                Delete schedule
                              </DropdownMenuItem>
                            ) : null}
                          </DropdownMenuContent>
                        </DropdownMenu>
                      </TableCell>
                    </TableRow>
                  );
                })}
              </TableBody>
            </Table>
          </div>
        ) : null}
      </div>
      {showFoot ? <p className="text-muted-foreground text-sm">{footText(total)}</p> : null}
      {showPaging ? (
        <div className="flex flex-wrap items-center gap-2">
          <Button type="button" variant="outline" disabled={page <= 1} onClick={() => setPage((current) => current - 1)}>
            Previous
          </Button>
          {visiblePages(page, totalPages).map((entry, index) =>
            entry === "ellipsis" ? (
              <span key={`gap-${index}`}>{"\u2026"}</span>
            ) : (
              <Button
                key={entry}
                type="button"
                variant={entry === page ? "default" : "outline"}
                aria-current={entry === page ? "page" : undefined}
                onClick={() => setPage(entry)}
              >
                {entry}
              </Button>
            ),
          )}
          <Button
            type="button"
            variant="outline"
            disabled={page >= totalPages}
            onClick={() => setPage((current) => current + 1)}
          >
            Next
          </Button>
        </div>
      ) : null}

      <EditSchedulerModal
        open={editOpen}
        onOpenChange={setEditOpen}
        scheduler={
          editor
            ? {
                id: editor.id,
                name: editor.name,
                tableAssociated: editor.tableAssociated,
                timezone: editor.timezone,
                userTimezone: editor.userTimezone,
                mode: editor.mode,
                startDate: editor.startDate,
                endDate: editor.endDate,
                startTime: editor.startTime,
                endTime: editor.endTime,
                startTimeEveryDay: editor.startTimeEveryDay,
                endTimeEveryDay: editor.endTimeEveryDay,
                cronExpression: editor.cronExpression,
                filter: editor.filter,
              }
            : null
        }
        onSave={(data) => {
          if (!editor) return;
          return saveEditor({
            ...editor,
            name: data.name,
            timezone: data.timezone,
            userTimezone: data.userTimezone,
            mode: data.mode || "interval",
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
        tableName={editor?.tableAssociated?.name}
        tableId={editor?.tableInstanceId}
      />

      <ScheduleHistorySidebar scheduleId={historyId} isOpen={historyOpen} onClose={() => setHistoryOpen(false)} />

      <Dialog
        open={deleteTarget != null}
        onOpenChange={(open) => {
          if (!open && !deleting) setDeleteTarget(null);
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{deleteTarget ? deleteTitle(deleteTarget.name) : ""}</DialogTitle>
            <DialogDescription>{deleteTarget ? deleteBody(namedTable(deleteTarget)) : ""}</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => setDeleteTarget(null)} disabled={deleting}>
              Cancel
            </Button>
            <Button type="button" variant="destructive" onClick={() => void onDelete()} disabled={deleting}>
              Delete schedule
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
      <TablePicker
        open={pickOpen}
        onOpenChange={setPickOpen}
        title="Pick a table for this schedule"
        onPick={(table) => router.push(`/workbooks/open/${table.id}?guidedOpen=schedule`)}
        onOpenWorkbooks={() => router.push("/workbooks")}
      />
    </PageContainer>
  );
}
