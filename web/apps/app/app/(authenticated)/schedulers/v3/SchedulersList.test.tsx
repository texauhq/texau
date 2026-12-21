import { V3Provider } from "@/providers/V3Provider";
import { convertUTCToWallClock, convertWallClockToUTCReliable, dateToUTCEnd, dateToUTCStart } from "@/utils/timezoneUtils";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import SchedulersPage from "../page";
import { actionsLabel, footText, leadText } from "./scheduleCopy";
import { nextLabel, whenDetail } from "./whenLabel";

const MISSING = "\u2014";
const NEXT_ISO = "2026-11-16T14:05:00.000Z";
const ZONE = "Asia/Kolkata";

const roleState = vi.hoisted(() => ({
  role: "owner" as "owner" | "admin" | "member",
}));

const apiState = vi.hoisted(() => ({
  getAllSchedules: vi.fn(),
  getSchedule: vi.fn(),
  updateSchedule: vi.fn(),
  deleteSchedule: vi.fn(),
  createSchedule: vi.fn(),
  getSchedulesByTableId: vi.fn(),
  getScheduleHistory: vi.fn(),
  isAuthReady: true,
}));

const tablesState = vi.hoisted(() => ({
  getWorkspaceTables: vi.fn(async () => ({ data: [] })),
}));

const headerState = vi.hoisted(() => ({
  setCustomHeader: vi.fn(),
}));

const toastState = vi.hoisted(() => ({
  success: vi.fn(),
  error: vi.fn(),
}));

const editState = vi.hoisted(() => ({
  props: null as null | {
    open: boolean;
    scheduler: {
      id?: string;
      name?: string;
      mode?: string;
      timezone?: string;
      userTimezone?: string;
      startDate?: string;
      endDate?: string;
      startTime?: string;
      endTime?: string;
      startTimeEveryDay?: string;
      endTimeEveryDay?: string;
      cronExpression?: string;
      filter?: unknown;
      tableAssociated?: { name: string } | null;
    } | null;
    onOpenChange: (open: boolean) => void;
    onSave: (data: Record<string, unknown>) => Promise<void> | void;
    tableName?: string;
    tableId?: string;
  },
}));

const historyState = vi.hoisted(() => ({
  scheduleId: null as string | null,
  isOpen: false,
}));

const detailsState = vi.hoisted(() => ({
  renders: 0,
}));

vi.mock("next/navigation", () => ({
  usePathname: () => "/schedulers",
  useRouter: () => ({ push: vi.fn(), replace: vi.fn() }),
  useSearchParams: () => new URLSearchParams(),
}));

vi.mock("next/link", () => ({
  default: ({
    href,
    children,
    onClick,
  }: {
    href: string;
    children?: ReactNode;
    onClick?: (event: { stopPropagation: () => void }) => void;
  }) => (
    <a href={href} onClick={onClick}>
      {children}
    </a>
  ),
}));

vi.mock("next/image", () => ({
  default: () => null,
}));

vi.mock("@repo/design-system/components/ui/dropdown-menu", () => ({
  DropdownMenu: ({ children }: { children?: ReactNode }) => <div>{children}</div>,
  DropdownMenuTrigger: ({ children }: { children?: ReactNode }) => <>{children}</>,
  DropdownMenuContent: ({ children }: { children?: ReactNode }) => <div>{children}</div>,
  DropdownMenuItem: ({
    children,
    onSelect,
  }: {
    children?: ReactNode;
    onSelect?: () => void;
  }) => <div onClick={() => onSelect?.()}>{children}</div>,
  DropdownMenuSeparator: () => <hr />,
}));

vi.mock("@repo/design-system/components/ui/dialog", () => ({
  Dialog: ({ open, children }: { open?: boolean; children?: ReactNode }) => (open ? <>{children}</> : null),
  DialogContent: ({ children }: { children?: ReactNode }) => <div role="dialog">{children}</div>,
  DialogHeader: ({ children }: { children?: ReactNode }) => <div>{children}</div>,
  DialogFooter: ({ children }: { children?: ReactNode }) => <div>{children}</div>,
  DialogTitle: ({ children }: { children?: ReactNode }) => <h2>{children}</h2>,
  DialogDescription: ({ children }: { children?: ReactNode }) => <p>{children}</p>,
}));

vi.mock("@repo/design-system/components/ui/switch", () => ({
  Switch: ({
    checked,
    onCheckedChange,
    disabled,
    "aria-label": ariaLabel,
  }: {
    checked?: boolean;
    onCheckedChange?: (checked: boolean) => void;
    disabled?: boolean;
    "aria-label"?: string;
  }) => (
    <button
      type="button"
      role="switch"
      aria-label={ariaLabel}
      aria-checked={checked ? "true" : "false"}
      disabled={disabled}
      onClick={() => onCheckedChange?.(checked !== true)}
    />
  ),
}));

vi.mock("@/services/tablesApi", () => ({ useTablesApi: () => ({ getTables: vi.fn(async () => ({ data: [{ id: "t1", name: "Leads" }] })), isAuthReady: true }) }));
vi.mock("@/services/schedulersApi", () => ({
  useSchedulersApi: () => apiState,
}));

vi.mock("@/services/dashboardApi", () => ({
  useDashboardApi: () => tablesState,
}));

vi.mock("@/app/(authenticated)/components/HeaderContext", () => ({
  useHeader: () => headerState,
}));

vi.mock("@/hooks/useRole", () => ({
  useRole: () => ({
    role: roleState.role,
    can: (need: "owner" | "admin" | "member") => {
      const rank = { member: 0, admin: 1, owner: 2 };
      return rank[roleState.role] >= rank[need];
    },
    deny: () => undefined,
  }),
}));

vi.mock("@repo/design-system/components/ui/sonner", () => ({
  toast: {
    success: (...args: unknown[]) => toastState.success(...args),
    error: (...args: unknown[]) => toastState.error(...args),
  },
}));

vi.mock("../components/EditSchedulerModal", () => ({
  EditSchedulerModal: (props: NonNullable<typeof editState.props>) => {
    editState.props = props;
    if (!props.open) return null;
    return (
      <div role="dialog" aria-label="Edit schedule">
        <button
          type="button"
          onClick={() =>
            props.onSave({
              name: props.scheduler?.name,
              mode: props.scheduler?.mode,
              timezone: props.scheduler?.timezone,
              userTimezone: props.scheduler?.userTimezone,
              startDate: props.scheduler?.startDate,
              endDate: props.scheduler?.endDate,
              startTime: props.scheduler?.startTime,
              endTime: props.scheduler?.endTime,
              startTimeEveryDay: props.scheduler?.startTimeEveryDay,
              endTimeEveryDay: props.scheduler?.endTimeEveryDay,
              cronExpression: props.scheduler?.cronExpression,
              filter: props.scheduler?.filter,
            })
          }
        >
          Save schedule
        </button>
      </div>
    );
  },
}));

vi.mock("../components/ScheduleHistorySidebar", () => ({
  ScheduleHistorySidebar: ({
    scheduleId,
    isOpen,
  }: {
    scheduleId: string | null;
    isOpen: boolean;
    onClose: () => void;
  }) => {
    historyState.scheduleId = scheduleId;
    historyState.isOpen = isOpen;
    if (!isOpen) return null;
    return <div>History {scheduleId}</div>;
  },
}));

vi.mock("../components/SchedulerDetailsSidebar", () => ({
  SchedulerDetailsSidebar: () => {
    detailsState.renders += 1;
    return null;
  },
}));

type Row = {
  id: string;
  name: string;
  tableInstanceId?: string;
  tableName?: string;
  tableInstance?: { id: string; name: string } | null;
  mode: string;
  timezone?: string;
  userTimezone?: string;
  status: string;
  cronExpression?: string;
  nextExecutionAt?: string;
  scheduledAt?: string;
  startDate?: string;
  endDate?: string;
  executionCount?: number;
  errorMsg?: string;
  filter?: { advancedFilter: { operator: "and" | "or"; conditions: Array<Record<string, unknown>> } };
};

function row(overrides: Partial<Row> = {}): Row {
  return {
    id: "s1",
    name: "Daily",
    tableInstanceId: "t1",
    tableName: "Leads",
    tableInstance: { id: "t1", name: "Other" },
    mode: "interval",
    timezone: "America/Chicago",
    userTimezone: ZONE,
    status: "active",
    cronExpression: "0 9 * * *",
    nextExecutionAt: NEXT_ISO,
    executionCount: 4,
    ...overrides,
  };
}

function pageOf(data: Row[], total = data.length, totalPages?: number) {
  return {
    data,
    message: "ok",
    pagination: {
      total,
      page: 1,
      limit: 20,
      ...(typeof totalPages === "number" ? { totalPages } : {}),
    },
  };
}

function formattedNext(iso = NEXT_ISO, zone = ZONE) {
  return new Intl.DateTimeFormat("en-US", {
    timeZone: zone,
    day: "numeric",
    month: "short",
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: "h23",
  }).format(new Date(iso));
}

function renderFlag(on: boolean) {
  return render(
    <V3Provider initial={on}>
      <SchedulersPage />
    </V3Provider>,
  );
}

beforeEach(() => {
  roleState.role = "owner";
  apiState.isAuthReady = true;
  apiState.getAllSchedules.mockReset();
  apiState.getAllSchedules.mockResolvedValue(pageOf([row()]));
  apiState.getSchedule.mockReset();
  apiState.updateSchedule.mockReset();
  apiState.updateSchedule.mockResolvedValue({ data: {}, message: "ok" });
  apiState.deleteSchedule.mockReset();
  apiState.deleteSchedule.mockResolvedValue({ message: "ok" });
  apiState.createSchedule.mockReset();
  apiState.getSchedulesByTableId.mockReset();
  apiState.getScheduleHistory.mockReset();
  tablesState.getWorkspaceTables.mockClear();
  headerState.setCustomHeader.mockReset();
  toastState.success.mockReset();
  toastState.error.mockReset();
  editState.props = null;
  historyState.scheduleId = null;
  historyState.isOpen = false;
  detailsState.renders = 0;
});

afterEach(() => {
  cleanup();
});

test("whenDetail covers on with a next label, on without one, and off", () => {
  expect(whenDetail(true, "Nov 16, 19:35", ZONE)).toBe(`${ZONE}. Next Nov 16, 19:35`);
  expect(whenDetail(true, "", "UTC")).toBe("UTC. No more runs");
  expect(whenDetail(false, "Nov 16, 19:35", "Europe/Berlin")).toBe("Europe/Berlin. Off");
});

test("nextLabel rejects an invalid stamp and formats a valid one in the given zone", () => {
  expect(nextLabel("not-a-date", ZONE)).toBe("");
  expect(nextLabel("", "UTC")).toBe("");
  expect(nextLabel(NEXT_ISO, ZONE)).toBe(formattedNext());
  expect(nextLabel(NEXT_ISO, "UTC")).toBe(formattedNext(NEXT_ISO, "UTC"));
  expect(nextLabel(NEXT_ISO, ZONE)).not.toBe(formattedNext(NEXT_ISO, "UTC"));
});

test("footText counts one schedule, two schedules, and a grouped total", () => {
  expect(footText(1)).toBe(
    "1 schedule. Times show in each schedule's own timezone and follow daylight saving.",
  );
  expect(footText(2)).toBe(
    "2 schedules. Times show in each schedule's own timezone and follow daylight saving.",
  );
  expect(footText(18420)).toBe(
    "18,420 schedules. Times show in each schedule's own timezone and follow daylight saving.",
  );
  expect(leadText).toBe("Rerun a table on a timer.");
});

test("flag off keeps Loading schedulers and skips the new empty heading", () => {
  apiState.isAuthReady = false;
  renderFlag(false);
  expect(screen.getByText(/Loading schedulers/)).toBeTruthy();
  expect(screen.queryByRole("heading", { name: "No schedules yet" })).toBeNull();
});

test("flag on lists page 1 with limit 20 and the schedule columns", async () => {
  renderFlag(true);
  expect(await screen.findByRole("heading", { level: 1, name: "Schedules" })).toBeTruthy();
  expect(screen.getAllByRole("heading", { level: 1 })).toHaveLength(1);
  expect(document.body.innerHTML).toContain("max-w-[1200px]");
  expect(screen.getByText(leadText)).toBeTruthy();
  expect(screen.getByRole("region", { name: "All schedules" }).getAttribute("aria-busy")).toBe("false");
  expect(screen.getByRole("columnheader", { name: "Schedule" })).toBeTruthy();
  expect(screen.getByRole("columnheader", { name: "When" })).toBeTruthy();
  expect(screen.getByRole("columnheader", { name: "On" })).toBeTruthy();
  expect(screen.queryByRole("columnheader", { name: "What runs" })).toBeNull();
  expect(screen.queryByRole("columnheader", { name: "Last run" })).toBeNull();
  expect(screen.queryByRole("columnheader", { name: "Total run" })).toBeNull();
  expect(screen.queryByRole("button", { name: "Run now" })).toBeNull();
  expect(screen.queryByRole("checkbox")).toBeNull();
  expect(screen.queryByRole("searchbox")).toBeNull();
  expect(screen.queryByRole("tab")).toBeNull();
  expect(screen.getByText("Every day")).toBeTruthy();
  expect(screen.getByText(`${ZONE}. Next ${formattedNext()}`)).toBeTruthy();
  expect(screen.getByRole("link", { name: "Leads" }).getAttribute("href")).toBe("/workbooks/open/t1");
  expect(screen.queryByRole("link", { name: "Other" })).toBeNull();
  expect(screen.getByText(footText(1))).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Previous" })).toBeNull();
  expect(apiState.getAllSchedules).toHaveBeenCalledWith(1, 20);
  expect(apiState.createSchedule).not.toHaveBeenCalled();
  expect(apiState.getSchedulesByTableId).not.toHaveBeenCalled();
  expect(apiState.getScheduleHistory).not.toHaveBeenCalled();
  expect(tablesState.getWorkspaceTables).not.toHaveBeenCalled();
  expect(headerState.setCustomHeader).not.toHaveBeenCalled();
  expect(detailsState.renders).toBe(0);
});

test("a once row shows Once and an off row uses the legacy timezone then UTC", async () => {
  apiState.getAllSchedules.mockResolvedValue(
    pageOf([
      row({ id: "once", name: "One shot", mode: "once", cronExpression: undefined, status: "paused" }),
      row({ id: "daily", name: "Day job", cronExpression: "0 9 * * *" }),
      row({
        id: "bare",
        name: "Bare",
        mode: "interval",
        cronExpression: undefined,
        status: "active",
        userTimezone: undefined,
        timezone: undefined,
        nextExecutionAt: "not-a-date",
        tableName: undefined,
        tableInstance: null,
        tableInstanceId: undefined,
      }),
      row({
        id: "legacy",
        name: "Legacy zone",
        status: "inactive",
        userTimezone: "",
        timezone: "Europe/Berlin",
        cronExpression: "0 0 * * 1",
        nextExecutionAt: undefined,
        tableName: "  ",
        tableInstance: { id: "t9", name: "Sheet" },
        tableInstanceId: "t9",
      }),
    ]),
  );
  renderFlag(true);
  expect(await screen.findByText("Once")).toBeTruthy();
  expect(screen.getByText("Every day")).toBeTruthy();
  expect(screen.getByText("Days of week")).toBeTruthy();
  expect(screen.getByText("Europe/Berlin. Off")).toBeTruthy();
  expect(screen.getByText("UTC. No more runs")).toBeTruthy();
  expect(screen.getByText(`${ZONE}. Off`)).toBeTruthy();
  expect(screen.getByText(MISSING)).toBeTruthy();
  expect(screen.getByRole("link", { name: "Sheet" }).getAttribute("href")).toBe("/workbooks/open/t9");
  expect(screen.getAllByText("Open table").length).toBeGreaterThan(0);
  expect(screen.getAllByRole("link", { name: "Open table" }).length).toBeGreaterThan(0);
});

test("a member sees no delete control and a disabled switch", async () => {
  roleState.role = "member";
  renderFlag(true);
  expect(await screen.findByText("Daily")).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Daily" })).toBeNull();
  expect(screen.queryByText("Edit")).toBeNull();
  expect(screen.queryByText("Delete schedule")).toBeNull();
  expect(screen.getByText("History")).toBeTruthy();
  expect(screen.getByRole("link", { name: "Open table" })).toBeTruthy();
  const toggle = screen.getByRole("switch", { name: "Schedule Daily is on" });
  expect(toggle.hasAttribute("disabled")).toBe(true);
  fireEvent.click(toggle);
  expect(apiState.updateSchedule).not.toHaveBeenCalled();
});

test("admin and owner can open edit from the name", async () => {
  roleState.role = "admin";
  renderFlag(true);
  expect(await screen.findByRole("button", { name: "Daily" })).toBeTruthy();
  expect(screen.getByText("Edit")).toBeTruthy();
  expect(screen.getByText("Delete schedule")).toBeTruthy();
  expect(screen.getByRole("switch", { name: "Schedule Daily is on" }).hasAttribute("disabled")).toBe(false);
  cleanup();
  roleState.role = "owner";
  renderFlag(true);
  expect(await screen.findByRole("button", { name: "Daily" })).toBeTruthy();
  expect(screen.getByText("Delete schedule")).toBeTruthy();
});

test("a schedule whose last run failed shows why", async () => {
  apiState.getAllSchedules.mockResolvedValue(pageOf([row({ errorMsg: "Insufficient credits" })]));
  renderFlag(true);
  expect(await screen.findByText("Last run failed: Insufficient credits")).toBeTruthy();
});

test("an empty list uses the empty copy and points to workbooks", async () => {
  apiState.getAllSchedules.mockResolvedValue(pageOf([], 0));
  renderFlag(true);
  expect(await screen.findByRole("heading", { name: "No schedules yet" })).toBeTruthy();
  expect(
    screen.getByText("A schedule reruns a table on a timer. Pick a table to start."),
  ).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Try again" })).toBeNull();
  expect(screen.getByRole("button", { name: "New schedule" })).toBeTruthy();
  expect(screen.queryByText(footText(0))).toBeNull();
});

test("every failed load uses the same error sentence", async () => {
  apiState.getAllSchedules.mockRejectedValueOnce({ status: 503, message: "down" });
  renderFlag(true);
  expect(await screen.findByRole("heading", { name: "Could not load schedules" })).toBeTruthy();
  expect(
    screen.getByText(
      "The scheduler service did not answer. Your schedules are unchanged and keep running on time. Nothing was charged.",
    ),
  ).toBeTruthy();
  expect(screen.queryByRole("heading", { name: "No schedules yet" })).toBeNull();
  expect(toastState.error).not.toHaveBeenCalled();
  apiState.getAllSchedules.mockResolvedValueOnce(pageOf([row()]));
  fireEvent.click(screen.getByRole("button", { name: "Try again" }));
  expect(await screen.findByRole("button", { name: "Daily" })).toBeTruthy();

  cleanup();
  apiState.getAllSchedules.mockRejectedValueOnce(new Error("boom"));
  renderFlag(true);
  expect(await screen.findByRole("heading", { name: "Could not load schedules" })).toBeTruthy();
  expect(
    screen.getByText(
      "The scheduler service did not answer. Your schedules are unchanged and keep running on time. Nothing was charged.",
    ),
  ).toBeTruthy();
});

test("the first load is busy and a page change keeps the rows", async () => {
  let resolveList: (value: ReturnType<typeof pageOf>) => void = () => undefined;
  apiState.getAllSchedules.mockReturnValue(
    new Promise((resolve) => {
      resolveList = resolve;
    }),
  );
  renderFlag(true);
  const region = screen.getByRole("region", { name: "All schedules" });
  expect(region.getAttribute("aria-busy")).toBe("true");
  expect(region.querySelector("[data-slot='skeleton']")).toBeTruthy();
  expect(screen.queryByRole("heading", { name: "No schedules yet" })).toBeNull();
  expect(screen.queryByText(/Times show in each schedule/)).toBeNull();
  resolveList(pageOf([row()], 60));
  expect(await screen.findByRole("button", { name: "Daily" })).toBeTruthy();
  expect(region.getAttribute("aria-busy")).toBe("false");
  expect(screen.getByText(footText(60))).toBeTruthy();
  expect(screen.getByRole("button", { name: "3" })).toBeTruthy();

  let resolveNext: (value: ReturnType<typeof pageOf>) => void = () => undefined;
  apiState.getAllSchedules.mockReturnValue(
    new Promise((resolve) => {
      resolveNext = resolve;
    }),
  );
  fireEvent.click(screen.getByRole("button", { name: "Next" }));
  expect(region.getAttribute("aria-busy")).toBe("true");
  expect(screen.getByRole("button", { name: "Daily" })).toBeTruthy();
  expect(screen.queryByRole("heading", { name: "No schedules yet" })).toBeNull();
  expect(apiState.getAllSchedules).toHaveBeenLastCalledWith(2, 20);
  resolveNext(pageOf([row({ id: "s2", name: "Later" })], 60));
  expect(await screen.findByRole("button", { name: "Later" })).toBeTruthy();
});

test("a not-ready auth state does not call the list or show an error", () => {
  apiState.isAuthReady = false;
  renderFlag(true);
  expect(apiState.getAllSchedules).not.toHaveBeenCalled();
  expect(screen.queryByRole("heading", { name: "Could not load schedules" })).toBeNull();
  expect(screen.queryByRole("heading", { name: "No schedules yet" })).toBeNull();
});

test("a stale list response does not replace a later page", async () => {
  apiState.getAllSchedules.mockResolvedValue(pageOf([row()], 40, 2));
  renderFlag(true);
  expect(await screen.findByRole("button", { name: "2" })).toBeTruthy();
  let resolvePage2: (value: ReturnType<typeof pageOf>) => void = () => undefined;
  let resolvePage1: (value: ReturnType<typeof pageOf>) => void = () => undefined;
  apiState.getAllSchedules.mockImplementation((page: number) => {
    if (page === 2) {
      return new Promise((resolve) => {
        resolvePage2 = resolve;
      });
    }
    return new Promise((resolve) => {
      resolvePage1 = resolve;
    });
  });
  fireEvent.click(screen.getByRole("button", { name: "Next" }));
  fireEvent.click(screen.getByRole("button", { name: "1" }));
  resolvePage2(pageOf([row({ id: "s2", name: "Stale" })], 40, 2));
  await act(async () => {
    await Promise.resolve();
  });
  expect(screen.queryByRole("button", { name: "Stale" })).toBeNull();
  expect(screen.getByRole("button", { name: "Daily" })).toBeTruthy();
  resolvePage1(pageOf([row({ name: "Fresh" })], 40, 2));
  expect(await screen.findByRole("button", { name: "Fresh" })).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Stale" })).toBeNull();
});

test("paging shows every number through 7 and a window after that", async () => {
  apiState.getAllSchedules.mockResolvedValue(pageOf([row()], 140, 7));
  renderFlag(true);
  expect(await screen.findByRole("button", { name: "7" })).toBeTruthy();
  expect(screen.getByRole("button", { name: "4" })).toBeTruthy();
  expect(screen.getByRole("button", { name: "Previous" }).hasAttribute("disabled")).toBe(true);
  fireEvent.click(screen.getByRole("button", { name: "7" }));
  await waitFor(() => {
    expect(apiState.getAllSchedules).toHaveBeenLastCalledWith(7, 20);
  });
  expect(screen.getByRole("button", { name: "Next" }).hasAttribute("disabled")).toBe(true);
  expect(screen.getByRole("button", { name: "Previous" }).hasAttribute("disabled")).toBe(false);

  cleanup();
  apiState.getAllSchedules.mockResolvedValue(pageOf([row()], 160, 8));
  renderFlag(true);
  expect(await screen.findByRole("button", { name: "8" })).toBeTruthy();
  expect(screen.getByRole("button", { name: "2" })).toBeTruthy();
  expect(screen.queryByRole("button", { name: "5" })).toBeNull();
  expect(screen.getByText("\u2026")).toBeTruthy();
});

test("a missing page count comes from the total and the limit", async () => {
  apiState.getAllSchedules.mockResolvedValue(pageOf([row()], 40));
  renderFlag(true);
  expect(await screen.findByRole("button", { name: "2" })).toBeTruthy();
  expect(screen.queryByRole("button", { name: "3" })).toBeNull();
});

test("the grouped foot uses en-US grouping", async () => {
  apiState.getAllSchedules.mockResolvedValue(pageOf([row()], 18420, 1));
  renderFlag(true);
  expect(await screen.findByText(footText(18420))).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Previous" })).toBeNull();
});

test("switching on sends active and switching off sends paused", async () => {
  apiState.getAllSchedules.mockResolvedValue(
    pageOf([row({ status: "paused", nextExecutionAt: NEXT_ISO })]),
  );
  renderFlag(true);
  fireEvent.click(await screen.findByRole("switch", { name: "Schedule Daily is off" }));
  await waitFor(() => {
    expect(apiState.updateSchedule).toHaveBeenCalledWith("s1", { status: "active" });
  });
  expect(toastState.success).toHaveBeenCalledWith(
    `Daily is on. Next run ${formattedNext()}, ${ZONE}.`,
  );
  expect(apiState.getAllSchedules).toHaveBeenCalledTimes(1);
  expect(toastState.error).not.toHaveBeenCalled();

  cleanup();
  toastState.success.mockReset();
  apiState.updateSchedule.mockReset();
  apiState.getAllSchedules.mockResolvedValue(pageOf([row({ nextExecutionAt: undefined })]));
  apiState.getAllSchedules.mockClear();
  renderFlag(true);
  fireEvent.click(await screen.findByRole("switch", { name: "Schedule Daily is on" }));
  await waitFor(() => {
    expect(apiState.updateSchedule).toHaveBeenCalledWith("s1", { status: "paused" });
  });
  expect(toastState.success).toHaveBeenCalledWith(
    "Paused Daily. It does not run until you switch it on.",
  );
  expect(apiState.getAllSchedules).toHaveBeenCalledTimes(1);
});

test("an on switch with no next run uses the short toast", async () => {
  apiState.getAllSchedules.mockResolvedValue(
    pageOf([row({ status: "paused", nextExecutionAt: "not-a-date" })]),
  );
  renderFlag(true);
  fireEvent.click(await screen.findByRole("switch", { name: "Schedule Daily is off" }));
  await waitFor(() => {
    expect(toastState.success).toHaveBeenCalledWith("Daily is on.");
  });
});

test("a failed off call rolls the switch back and does not toast an error", async () => {
  apiState.updateSchedule.mockRejectedValueOnce(new Error("no"));
  renderFlag(true);
  fireEvent.click(await screen.findByRole("switch", { name: "Schedule Daily is on" }));
  await waitFor(() => {
    expect(apiState.updateSchedule).toHaveBeenCalledWith("s1", { status: "paused" });
  });
  expect(screen.getByRole("switch", { name: "Schedule Daily is on" }).getAttribute("aria-checked")).toBe(
    "true",
  );
  expect(toastState.success).not.toHaveBeenCalled();
  expect(toastState.error).not.toHaveBeenCalled();
  expect(apiState.getAllSchedules).toHaveBeenCalledTimes(1);
});

test("edit opens the modal after getSchedule and save reloads the page", async () => {
  const schedule = row({
    mode: "once",
    timezone: "America/Chicago",
    userTimezone: ZONE,
    scheduledAt: "2026-01-22T13:04:00.000Z",
    cronExpression: undefined,
    tableName: "From column",
    tableInstance: { id: "t1", name: "From instance" },
    filter: { advancedFilter: { operator: "and", conditions: [{ columnId: "c1", operator: "contains" }] } },
  });
  let resolveGet: (value: { data: Row }) => void = () => undefined;
  apiState.getSchedule.mockReturnValue(
    new Promise((resolve) => {
      resolveGet = resolve;
    }),
  );
  renderFlag(true);
  fireEvent.click(await screen.findByRole("button", { name: "Daily" }));
  expect(editState.props?.open).not.toBe(true);
  resolveGet({ data: schedule });
  await waitFor(() => {
    expect(editState.props?.open).toBe(true);
  });
  expect(apiState.getSchedule).toHaveBeenCalledWith("s1");
  const wall = convertUTCToWallClock("2026-01-22T13:04:00.000Z", "America/Chicago");
  expect(editState.props?.scheduler?.timezone).toBe("America/Chicago");
  expect(editState.props?.scheduler?.userTimezone).toBe("America/Chicago");
  expect(editState.props?.scheduler?.startDate).toBe(wall.dateStr);
  expect(editState.props?.scheduler?.startTime).toBe(wall.timeStr);
  expect(editState.props?.scheduler?.mode).toBe("once");
  expect(editState.props?.tableName).toBe("From instance");
  expect(editState.props?.tableId).toBe("t1");
  fireEvent.click(screen.getByRole("button", { name: "Save schedule" }));
  await waitFor(() => {
    expect(apiState.updateSchedule).toHaveBeenCalledTimes(1);
  });
  const payload = apiState.updateSchedule.mock.calls[0]?.[1] as {
    name?: string;
    mode?: string;
    scheduledAt?: string;
    startDate?: string;
    userTimezone?: string;
    cronExpression?: string;
    filter?: unknown;
  };
  expect(apiState.updateSchedule.mock.calls[0]?.[0]).toBe("s1");
  expect(payload.name).toBe("Daily");
  expect(payload.mode).toBe("once");
  expect(payload.scheduledAt).toBe(
    convertWallClockToUTCReliable(wall.dateStr, wall.timeStr, "America/Chicago"),
  );
  expect(payload.userTimezone).toBe("America/Chicago");
  expect(payload.cronExpression).toBeUndefined();
  expect(payload.filter).toEqual(schedule.filter);
  expect(payload.startDate).toBeUndefined(); // one-time runs use scheduledAt only
  expect(toastState.success).toHaveBeenCalledWith("Schedule saved.");
  expect(apiState.getAllSchedules.mock.calls.length).toBeGreaterThan(1);
  expect(toastState.error).not.toHaveBeenCalled();
});

test("interval edit keeps the legacy zone fallback and time window", async () => {
  const schedule = row({
    mode: "interval",
    timezone: undefined,
    userTimezone: undefined,
    cronExpression: "0 9 * * *",
    startDate: "2026-02-01T15:00:00.000Z",
    endDate: "2026-03-01T15:00:00.000Z",
  });
  apiState.getSchedule.mockResolvedValue({ data: schedule });
  renderFlag(true);
  fireEvent.click(await screen.findByText("Edit"));
  await waitFor(() => {
    expect(editState.props?.open).toBe(true);
  });
  const start = convertUTCToWallClock("2026-02-01T15:00:00.000Z", "America/New_York");
  const end = convertUTCToWallClock("2026-03-01T15:00:00.000Z", "America/New_York");
  expect(editState.props?.scheduler?.timezone).toBe("America/New_York");
  expect(editState.props?.scheduler?.userTimezone).toBe("America/New_York");
  expect(editState.props?.scheduler?.startDate).toBe(start.dateStr);
  expect(editState.props?.scheduler?.startTimeEveryDay).toBe(start.timeStr);
  expect(editState.props?.scheduler?.endDate).toBe(end.dateStr);
  expect(editState.props?.scheduler?.endTimeEveryDay).toBe(end.timeStr);
  fireEvent.click(screen.getByRole("button", { name: "Save schedule" }));
  await waitFor(() => {
    expect(apiState.updateSchedule).toHaveBeenCalledTimes(1);
  });
  const payload = apiState.updateSchedule.mock.calls[0]?.[1] as {
    cronExpression?: string;
    scheduledAt?: string;
    startDate?: string;
    endDate?: string;
    userTimezone?: string;
  };
  expect(payload.cronExpression).toBe("0 9 * * *");
  expect(payload.scheduledAt).toBeUndefined();
  expect(payload.userTimezone).toBe("America/New_York");
  expect(payload.startDate).toBe(
    convertWallClockToUTCReliable(start.dateStr, start.timeStr, "America/New_York"),
  );
  expect(payload.endDate).toBe(convertWallClockToUTCReliable(end.dateStr, end.timeStr, "America/New_York"));
});

test("a 24/7 interval save uses the legacy end-of-day conversion", async () => {
  const schedule = row({
    mode: "interval",
    timezone: "UTC",
    userTimezone: "UTC",
    cronExpression: "*/15 * * * *",
    startDate: "2026-02-01T15:00:00.000Z",
    endDate: "2026-03-01T15:00:00.000Z",
  });
  apiState.getSchedule.mockResolvedValue({ data: schedule });
  renderFlag(true);
  fireEvent.click(await screen.findByText("Edit"));
  await waitFor(() => {
    expect(editState.props?.open).toBe(true);
  });
  expect(editState.props?.scheduler?.startDate).toBe("2026-02-01");
  expect(editState.props?.scheduler?.endDate).toBe("2026-03-01");
  expect(editState.props?.scheduler?.startTimeEveryDay).toBeFalsy();
  fireEvent.click(screen.getByRole("button", { name: "Save schedule" }));
  await waitFor(() => {
    expect(apiState.updateSchedule).toHaveBeenCalledTimes(1);
  });
  const payload = apiState.updateSchedule.mock.calls[0]?.[1] as {
    cronExpression?: string;
    startDate?: string;
    endDate?: string;
  };
  expect(payload.cronExpression).toBe("*/15 * * * *");
  expect(payload.startDate).toBe(dateToUTCStart("2026-02-01", "UTC"));
  expect(payload.endDate).toBe(dateToUTCEnd("2026-03-01", "UTC"));
});

test("an interval save without an end date clears the saved end date", async () => {
  const schedule = row({ mode: "interval", timezone: "UTC", userTimezone: "UTC", cronExpression: "*/15 * * * *" });
  apiState.getSchedule.mockResolvedValue({ data: schedule });
  renderFlag(true);
  fireEvent.click(await screen.findByText("Edit"));
  await waitFor(() => {
    expect(editState.props?.open).toBe(true);
  });
  fireEvent.click(screen.getByRole("button", { name: "Save schedule" }));
  await waitFor(() => {
    expect(apiState.updateSchedule).toHaveBeenCalledTimes(1);
  });
  const payload = apiState.updateSchedule.mock.calls[0]?.[1] as { endDate?: string; clearEndDate?: boolean };
  expect(payload.endDate).toBeUndefined();
  expect(payload.clearEndDate).toBe(true);
});

test("a 24/7 schedule shows its dates in the schedule's timezone", async () => {
  const schedule = row({
    mode: "interval",
    timezone: "Asia/Kolkata",
    userTimezone: "Asia/Kolkata",
    cronExpression: "*/15 * * * *",
    startDate: dateToUTCStart("2026-02-01", "Asia/Kolkata"),
    endDate: dateToUTCEnd("2026-03-01", "Asia/Kolkata"),
  });
  apiState.getSchedule.mockResolvedValue({ data: schedule });
  renderFlag(true);
  fireEvent.click(await screen.findByText("Edit"));
  await waitFor(() => {
    expect(editState.props?.open).toBe(true);
  });
  expect(editState.props?.scheduler?.startDate).toBe("2026-02-01");
  expect(editState.props?.scheduler?.endDate).toBe("2026-03-01");
});

test("a failed edit load does not open the modal or add an error toast", async () => {
  apiState.getSchedule.mockRejectedValueOnce(new Error("no"));
  renderFlag(true);
  fireEvent.click(await screen.findByText("Edit"));
  await waitFor(() => {
    expect(apiState.getSchedule).toHaveBeenCalledWith("s1");
  });
  expect(editState.props?.open).not.toBe(true);
  expect(toastState.error).not.toHaveBeenCalled();
  expect(toastState.success).not.toHaveBeenCalled();
});

test("history opens the sidebar with the schedule id", async () => {
  renderFlag(true);
  fireEvent.click(await screen.findByText("History"));
  expect(historyState.isOpen).toBe(true);
  expect(historyState.scheduleId).toBe("s1");
  expect(screen.getByText("History s1")).toBeTruthy();
  expect(detailsState.renders).toBe(0);
});

test("delete names the table, toasts, and reloads this page", async () => {
  renderFlag(true);
  fireEvent.click(await screen.findByText("Delete schedule"));
  const dialog = await screen.findByRole("dialog");
  expect(within(dialog).getByRole("heading", { name: "Delete Daily?" })).toBeTruthy();
  expect(
    within(dialog).getByText("It stops running. Rows it already added stay in Leads."),
  ).toBeTruthy();
  fireEvent.click(within(dialog).getByRole("button", { name: "Delete schedule" }));
  await waitFor(() => {
    expect(toastState.success).toHaveBeenCalledWith("Deleted Daily.");
  });
  expect(apiState.deleteSchedule).toHaveBeenCalledWith("s1");
  expect(apiState.getAllSchedules.mock.calls.filter((call) => call[0] === 1 && call[1] === 20).length).toBe(
    2,
  );
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(toastState.error).not.toHaveBeenCalled();
});

test("delete without a table uses the generic sentence", async () => {
  apiState.getAllSchedules.mockResolvedValue(
    pageOf([row({ tableName: undefined, tableInstance: null, tableInstanceId: "t1" })]),
  );
  renderFlag(true);
  fireEvent.click(await screen.findByText("Delete schedule"));
  const dialog = await screen.findByRole("dialog");
  expect(
    within(dialog).getByText("It stops running. Rows it already added stay in the table."),
  ).toBeTruthy();
});

test("a failed delete leaves the dialog open", async () => {
  apiState.deleteSchedule.mockRejectedValueOnce(new Error("no"));
  renderFlag(true);
  fireEvent.click(await screen.findByText("Delete schedule"));
  const dialog = await screen.findByRole("dialog");
  fireEvent.click(within(dialog).getByRole("button", { name: "Delete schedule" }));
  await waitFor(() => {
    expect(apiState.deleteSchedule).toHaveBeenCalledWith("s1");
  });
  expect(screen.getByRole("dialog")).toBeTruthy();
  expect(toastState.success).not.toHaveBeenCalled();
  expect(toastState.error).not.toHaveBeenCalled();
  expect(apiState.getAllSchedules).toHaveBeenCalledTimes(1);
});

test("a page past 1 with zero rows after delete loads the previous page", async () => {
  let deleted = false;
  apiState.getAllSchedules.mockImplementation(async (page: number) => {
    if (page === 2 && deleted) return pageOf([], 20, 2);
    if (page === 2) return pageOf([row({ id: "s2", name: "Later" })], 40, 2);
    return pageOf([row({ name: "Daily" })], 40, 2);
  });
  renderFlag(true);
  fireEvent.click(await screen.findByRole("button", { name: "2" }));
  expect(await screen.findByRole("button", { name: "Later" })).toBeTruthy();
  deleted = true;
  fireEvent.click(screen.getByText("Delete schedule"));
  fireEvent.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Delete schedule" }));
  expect(await screen.findByRole("button", { name: "Daily" })).toBeTruthy();
  expect(apiState.getAllSchedules.mock.calls.map((call) => call[0])).toEqual([1, 2, 2, 1]);
});

test("the actions menu button sits in the last cell and the header has an Actions column", async () => {
  renderFlag(true);
  const menuButton = await screen.findByRole("button", { name: actionsLabel("Daily") });
  const headerCells = screen.getAllByRole("columnheader");
  const lastHeader = headerCells.at(-1);
  expect(lastHeader?.textContent).toBe("Actions");
  expect(within(lastHeader as HTMLElement).getByText("Actions").className).toContain("sr-only");
  const bodyRow = menuButton.closest("tr");
  expect(bodyRow).toBeTruthy();
  const rowCells = within(bodyRow as HTMLElement).getAllByRole("cell");
  expect(rowCells.at(-1)?.contains(menuButton)).toBe(true);
  expect(rowCells[0]?.contains(menuButton)).toBe(false);
});
