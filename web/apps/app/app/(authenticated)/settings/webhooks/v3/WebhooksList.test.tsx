import { V3Provider } from "@/providers/V3Provider";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import WebhooksPage from "../page";
import { actionsLabel, footText, leadText, rowName, subline } from "./webhookCopy";

const MISSING = "\u2014";

const roleState = vi.hoisted(() => ({
  role: "owner" as "owner" | "admin" | "member",
}));

const apiState = vi.hoisted(() => ({
  getWebhooks: vi.fn(),
  getWebhookConfig: vi.fn(),
  getWebhookEvents: vi.fn(),
  createWebhook: vi.fn(),
  updateWebhookConfig: vi.fn(),
  deleteWebhook: vi.fn(),
  isAuthReady: true,
}));

const workspaceState = vi.hoisted(() => ({
  id: "ws1" as string | null,
  isInitialized: true,
}));

const toastState = vi.hoisted(() => ({
  success: vi.fn(),
  error: vi.fn(),
}));

const routerState = vi.hoisted(() => ({
  push: vi.fn(),
  replace: vi.fn(),
}));

const detailsState = vi.hoisted(() => ({
  webhookId: null as string | null,
  isOpen: false,
}));

vi.mock("next/navigation", () => ({
  usePathname: () => "/settings/webhooks",
  useRouter: () => routerState,
  useSearchParams: () => new URLSearchParams(),
}));

vi.mock("next/link", () => ({
  default: ({
    href,
    children,
  }: {
    href: string;
    children?: ReactNode;
  }) => <a href={href}>{children}</a>,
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
vi.mock("@/services/webhooksApi", () => ({
  useWebhooksApi: () => apiState,
}));

vi.mock("@/hooks/useWorkspace", () => ({
  useWorkspace: () => ({
    currentWorkspace: workspaceState.id ? { id: workspaceState.id } : null,
    isInitialized: workspaceState.isInitialized,
  }),
}));

vi.mock("@/store/hooks/useUser", () => ({
  useUser: () => ({ user: null }),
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

vi.mock("../components/WebhookDetailsSidebar", () => ({
  WebhookDetailsSidebar: ({
    webhookId,
    isOpen,
  }: {
    webhookId: string | null;
    isOpen: boolean;
    onClose: () => void;
  }) => {
    detailsState.webhookId = webhookId;
    detailsState.isOpen = isOpen;
    if (!isOpen) return null;
    return <div>Details {webhookId}</div>;
  },
}));

type Row = {
  id: string;
  slug?: string;
  tableInstanceId?: string;
  columnId?: string;
  tableName?: string | null;
  columnName?: string | null;
  type: "INCOMING" | "OUTGOING";
  isActive: boolean;
  createdAt?: string;
  updatedAt?: string;
};

function row(overrides: Partial<Row> = {}): Row {
  return {
    id: "w1",
    slug: "hook",
    tableInstanceId: "t1",
    columnId: "c1",
    tableName: "Leads",
    columnName: "Email",
    type: "INCOMING",
    isActive: true,
    createdAt: "2026-01-01T00:00:00.000Z",
    updatedAt: "2026-01-02T00:00:00.000Z",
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

function renderFlag(on: boolean) {
  return render(
    <V3Provider initial={on}>
      <WebhooksPage />
    </V3Provider>,
  );
}

beforeEach(() => {
  roleState.role = "owner";
  apiState.isAuthReady = true;
  workspaceState.id = "ws1";
  workspaceState.isInitialized = true;
  apiState.getWebhooks.mockReset();
  apiState.getWebhooks.mockResolvedValue(pageOf([row()]));
  apiState.getWebhookConfig.mockReset();
  apiState.getWebhookEvents.mockReset();
  apiState.createWebhook.mockReset();
  apiState.updateWebhookConfig.mockReset();
  apiState.updateWebhookConfig.mockResolvedValue({ data: {}, message: "ok" });
  apiState.deleteWebhook.mockReset();
  apiState.deleteWebhook.mockResolvedValue({ message: "ok" });
  toastState.success.mockReset();
  toastState.error.mockReset();
  routerState.push.mockReset();
  routerState.replace.mockReset();
  detailsState.webhookId = null;
  detailsState.isOpen = false;
});

afterEach(() => {
  cleanup();
});

test("footText counts zero, one, two, and a grouped total", () => {
  expect(footText(0)).toBe("0 webhooks.");
  expect(footText(1)).toBe("1 webhook.");
  expect(footText(2)).toBe("2 webhooks.");
  expect(footText(18420)).toBe("18,420 webhooks.");
  expect(leadText).toBe(
    "Incoming URLs add rows to a table. Outgoing webhooks send a request when something happens in a table.",
  );
});

test("rowName covers an incoming table, an outgoing column, and a row with neither name", () => {
  expect(rowName({ type: "INCOMING", tableName: "Leads", columnName: "Email" })).toBe(
    "Incoming URL for Leads",
  );
  expect(rowName({ type: "OUTGOING", tableName: "Leads", columnName: "Email" })).toBe("Email");
  expect(rowName({ type: "OUTGOING", tableName: "  ", columnName: "" })).toBe(MISSING);
  expect(subline({ columnName: "Email", tableName: "Leads" })).toBe("Leads");
  expect(subline({ columnName: "Leads", tableName: "Leads" })).toBeNull();
  expect(subline({ columnName: "Email" })).toBeNull();
});

test("flag off keeps Loading webhooks and skips the new empty heading", () => {
  apiState.isAuthReady = false;
  renderFlag(false);
  expect(screen.getByText(/Loading webhooks/)).toBeTruthy();
  expect(screen.queryByRole("heading", { name: "No webhooks yet" })).toBeNull();
  expect(screen.queryByRole("heading", { name: "Webhooks" })).toBeNull();
});

test("flag on lists page 1 with limit 20", async () => {
  renderFlag(true);
  const name = rowName(row());
  expect(await screen.findByRole("heading", { level: 1, name: "Webhooks" })).toBeTruthy();
  expect(screen.getAllByRole("heading", { level: 1 })).toHaveLength(1);
  expect(document.body.innerHTML).toContain("max-w-[1200px]");
  expect(screen.getByText(leadText)).toBeTruthy();
  expect(screen.getByRole("region", { name: "All webhooks" }).getAttribute("aria-busy")).toBe("false");
  expect(screen.getByRole("columnheader", { name: "Webhook" })).toBeTruthy();
  expect(screen.getByRole("columnheader", { name: "Table" })).toBeTruthy();
  expect(screen.getByRole("columnheader", { name: "Type" })).toBeTruthy();
  expect(screen.getByRole("columnheader", { name: "On" })).toBeTruthy();
  expect(screen.getByRole("link", { name }).getAttribute("href")).toBe("/workbooks/open/t1?editWebhook=w1");
  expect(screen.getByRole("link", { name: "Edit" }).getAttribute("href")).toBe(
    "/workbooks/open/t1?editWebhook=w1",
  );
  expect(screen.getByRole("link", { name: "Open table" }).getAttribute("href")).toBe("/workbooks/open/t1");
  expect(screen.getByRole("link", { name: "Leads" }).getAttribute("href")).toBe("/workbooks/open/t1");
  expect(screen.getByText("Leads", { selector: "p" })).toBeTruthy();
  expect(screen.getByText("Incoming")).toBeTruthy();
  expect(screen.queryByRole("columnheader", { name: "URL" })).toBeNull();
  expect(screen.queryByRole("button", { name: "New webhook" })).toBeNull();
  expect(screen.queryByRole("button", { name: "Send a test" })).toBeNull();
  expect(screen.queryByRole("checkbox")).toBeNull();
  expect(screen.queryByRole("searchbox")).toBeNull();
  expect(screen.queryByRole("tab")).toBeNull();
  expect(screen.getByText(footText(1))).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Previous" })).toBeNull();
  expect(apiState.getWebhooks).toHaveBeenCalledWith({ page: 1, limit: 20 });
  expect(apiState.createWebhook).not.toHaveBeenCalled();
  expect(apiState.getWebhookEvents).not.toHaveBeenCalled();
  expect(apiState.getWebhookConfig).not.toHaveBeenCalled();
  expect(routerState.push).not.toHaveBeenCalled();
  expect(routerState.replace).not.toHaveBeenCalled();
  expect(detailsState.isOpen).toBe(false);
});

test("a member sees no delete control and a disabled switch", async () => {
  roleState.role = "member";
  renderFlag(true);
  const name = rowName(row());
  expect(await screen.findByText(name)).toBeTruthy();
  expect(screen.queryByRole("link", { name })).toBeNull();
  expect(screen.queryByText("Edit")).toBeNull();
  expect(screen.queryByText("Delete")).toBeNull();
  expect(screen.getByText("Details")).toBeTruthy();
  expect(screen.getByRole("link", { name: "Open table" })).toBeTruthy();
  const toggle = screen.getByRole("switch", { name: `Webhook ${name} is on` });
  expect(toggle.hasAttribute("disabled")).toBe(true);
  fireEvent.click(toggle);
  expect(apiState.updateWebhookConfig).not.toHaveBeenCalled();
});

test("admin and owner get an edit link", async () => {
  roleState.role = "admin";
  renderFlag(true);
  const name = rowName(row());
  expect(await screen.findByRole("link", { name })).toBeTruthy();
  expect(screen.getByRole("link", { name: "Edit" })).toBeTruthy();
  expect(screen.getByText("Delete")).toBeTruthy();
  expect(screen.getByRole("switch", { name: `Webhook ${name} is on` }).hasAttribute("disabled")).toBe(false);
  cleanup();
  roleState.role = "owner";
  renderFlag(true);
  expect(await screen.findByRole("link", { name: "Edit" })).toBeTruthy();
  expect(screen.getByText("Delete")).toBeTruthy();
});

test("a blank table id has no open-table link and no edit link", async () => {
  apiState.getWebhooks.mockResolvedValue(
    pageOf([row({ tableInstanceId: "  ", tableName: "Leads", columnName: "Email", type: "INCOMING" })]),
  );
  renderFlag(true);
  expect(await screen.findByText("Incoming URL for Leads")).toBeTruthy();
  expect(screen.queryByRole("link", { name: "Open table" })).toBeNull();
  expect(screen.getByText("Open table")).toBeTruthy();
  expect(screen.queryByRole("link", { name: "Edit" })).toBeNull();
  expect(screen.queryByRole("link", { name: "Incoming URL for Leads" })).toBeNull();
  expect(screen.queryByRole("link", { name: "Leads" })).toBeNull();
  expect(document.querySelector('a[href*="/workbooks/open/"]')).toBeNull();
  expect(screen.getByText("Details")).toBeTruthy();
  expect(screen.getByText("Delete")).toBeTruthy();
});

test("an empty list uses the empty copy and points to workbooks", async () => {
  apiState.getWebhooks.mockResolvedValue(pageOf([], 0));
  renderFlag(true);
  expect(await screen.findByRole("heading", { name: "No webhooks yet" })).toBeTruthy();
  expect(
    screen.getByText(
      "Make a URL, point a form or a tool at it, and every request adds a row. Or send rows to your own tools after a column fills or a row is added. Pick a table to start.",
    ),
  ).toBeTruthy();
  expect(screen.getByRole("button", { name: "New webhook" })).toBeTruthy();
  expect(screen.queryByText(footText(0))).toBeNull();
});

test("every failed load uses the same error sentence", async () => {
  apiState.getWebhooks.mockRejectedValueOnce({ status: 503, message: "down" });
  renderFlag(true);
  expect(await screen.findByRole("heading", { name: "Could not load webhooks" })).toBeTruthy();
  expect(
    screen.getByText(
      "The list did not load. Your URLs still accept requests and add rows. Webhooks that are on keep sending.",
    ),
  ).toBeTruthy();
  expect(screen.queryByRole("heading", { name: "No webhooks yet" })).toBeNull();
  expect(toastState.error).not.toHaveBeenCalled();
  apiState.getWebhooks.mockResolvedValueOnce(pageOf([row()]));
  fireEvent.click(screen.getByRole("button", { name: "Try again" }));
  expect(await screen.findByRole("link", { name: rowName(row()) })).toBeTruthy();

  cleanup();
  apiState.getWebhooks.mockRejectedValueOnce(new Error("boom"));
  renderFlag(true);
  expect(await screen.findByRole("heading", { name: "Could not load webhooks" })).toBeTruthy();
  expect(
    screen.getByText(
      "The list did not load. Your URLs still accept requests and add rows. Webhooks that are on keep sending.",
    ),
  ).toBeTruthy();
});

test("a missing workspace is the same error screen and does not call the list", async () => {
  workspaceState.id = null;
  renderFlag(true);
  expect(await screen.findByRole("heading", { name: "Could not load webhooks" })).toBeTruthy();
  expect(
    screen.getByText(
      "The list did not load. Your URLs still accept requests and add rows. Webhooks that are on keep sending.",
    ),
  ).toBeTruthy();
  expect(screen.getByRole("button", { name: "Try again" })).toBeTruthy();
  expect(apiState.getWebhooks).not.toHaveBeenCalled();
});

test("the first load is busy and a page change keeps the rows", async () => {
  let resolveList: (value: ReturnType<typeof pageOf>) => void = () => undefined;
  apiState.getWebhooks.mockReturnValue(
    new Promise((resolve) => {
      resolveList = resolve;
    }),
  );
  renderFlag(true);
  const region = screen.getByRole("region", { name: "All webhooks" });
  expect(region.getAttribute("aria-busy")).toBe("true");
  expect(region.querySelector("[data-slot='skeleton']")).toBeTruthy();
  expect(screen.queryByRole("heading", { name: "No webhooks yet" })).toBeNull();
  expect(screen.queryByText(footText(0))).toBeNull();
  expect(screen.queryByText(footText(60))).toBeNull();
  resolveList(pageOf([row()], 60));
  expect(await screen.findByRole("link", { name: rowName(row()) })).toBeTruthy();
  expect(region.getAttribute("aria-busy")).toBe("false");
  expect(screen.getByText(footText(60))).toBeTruthy();
  expect(screen.getByRole("button", { name: "3" })).toBeTruthy();

  let resolveNext: (value: ReturnType<typeof pageOf>) => void = () => undefined;
  apiState.getWebhooks.mockReturnValue(
    new Promise((resolve) => {
      resolveNext = resolve;
    }),
  );
  fireEvent.click(screen.getByRole("button", { name: "Next" }));
  expect(region.getAttribute("aria-busy")).toBe("true");
  expect(screen.getByRole("link", { name: rowName(row()) })).toBeTruthy();
  expect(screen.queryByRole("heading", { name: "No webhooks yet" })).toBeNull();
  expect(apiState.getWebhooks).toHaveBeenLastCalledWith({ page: 2, limit: 20 });
  resolveNext(pageOf([row({ id: "w2", type: "OUTGOING", columnName: "Later", tableName: "Other" })], 60));
  expect(await screen.findByRole("link", { name: "Later" })).toBeTruthy();
});

test("a not-ready auth state does not call the list or show an error", () => {
  apiState.isAuthReady = false;
  renderFlag(true);
  expect(apiState.getWebhooks).not.toHaveBeenCalled();
  expect(screen.queryByRole("heading", { name: "Could not load webhooks" })).toBeNull();
  expect(screen.queryByRole("heading", { name: "No webhooks yet" })).toBeNull();
});

test("a workspace that is not initialized yet is not an error", () => {
  workspaceState.isInitialized = false;
  workspaceState.id = null;
  renderFlag(true);
  expect(apiState.getWebhooks).not.toHaveBeenCalled();
  expect(screen.queryByRole("heading", { name: "Could not load webhooks" })).toBeNull();
  expect(screen.queryByRole("heading", { name: "No webhooks yet" })).toBeNull();
});

test("a stale list response does not replace a later page", async () => {
  apiState.getWebhooks.mockResolvedValue(pageOf([row()], 40, 2));
  renderFlag(true);
  expect(await screen.findByRole("button", { name: "2" })).toBeTruthy();
  let resolvePage2: (value: ReturnType<typeof pageOf>) => void = () => undefined;
  let resolvePage1: (value: ReturnType<typeof pageOf>) => void = () => undefined;
  apiState.getWebhooks.mockImplementation(({ page }: { page: number }) => {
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
  resolvePage2(pageOf([row({ id: "w2", type: "OUTGOING", columnName: "Stale", tableName: "Other" })], 40, 2));
  await act(async () => {
    await Promise.resolve();
  });
  expect(screen.queryByRole("link", { name: "Stale" })).toBeNull();
  expect(screen.getByRole("link", { name: rowName(row()) })).toBeTruthy();
  resolvePage1(pageOf([row({ tableName: "Fresh", columnName: "Email", type: "INCOMING" })], 40, 2));
  expect(await screen.findByRole("link", { name: "Incoming URL for Fresh" })).toBeTruthy();
  expect(screen.queryByRole("link", { name: "Stale" })).toBeNull();
});

test("paging shows every number through 7 and a window after that", async () => {
  apiState.getWebhooks.mockResolvedValue(pageOf([row()], 140, 7));
  renderFlag(true);
  expect(await screen.findByRole("button", { name: "7" })).toBeTruthy();
  expect(screen.getByRole("button", { name: "4" })).toBeTruthy();
  expect(screen.getByRole("button", { name: "Previous" }).hasAttribute("disabled")).toBe(true);
  fireEvent.click(screen.getByRole("button", { name: "7" }));
  await waitFor(() => {
    expect(apiState.getWebhooks).toHaveBeenLastCalledWith({ page: 7, limit: 20 });
  });
  expect(screen.getByRole("button", { name: "Next" }).hasAttribute("disabled")).toBe(true);
  expect(screen.getByRole("button", { name: "Previous" }).hasAttribute("disabled")).toBe(false);

  cleanup();
  apiState.getWebhooks.mockResolvedValue(pageOf([row()], 160, 8));
  renderFlag(true);
  expect(await screen.findByRole("button", { name: "8" })).toBeTruthy();
  expect(screen.getByRole("button", { name: "2" })).toBeTruthy();
  expect(screen.queryByRole("button", { name: "5" })).toBeNull();
  expect(screen.getByText("\u2026")).toBeTruthy();
});

test("a missing page count comes from the total and the limit", async () => {
  apiState.getWebhooks.mockResolvedValue(pageOf([row()], 40));
  renderFlag(true);
  expect(await screen.findByRole("button", { name: "2" })).toBeTruthy();
  expect(screen.queryByRole("button", { name: "3" })).toBeNull();
});

test("the grouped foot uses en-US grouping", async () => {
  apiState.getWebhooks.mockResolvedValue(pageOf([row()], 18420, 1));
  renderFlag(true);
  expect(await screen.findByText(footText(18420))).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Previous" })).toBeNull();
});

test("switching on sends isActive true and switching off sends isActive false", async () => {
  const name = rowName(row({ isActive: false }));
  apiState.getWebhooks.mockResolvedValue(pageOf([row({ isActive: false })]));
  renderFlag(true);
  fireEvent.click(await screen.findByRole("switch", { name: `Webhook ${name} is off` }));
  await waitFor(() => {
    expect(apiState.updateWebhookConfig).toHaveBeenCalledWith("w1", { isActive: true });
  });
  expect(toastState.success).toHaveBeenCalledWith(`${name} is on.`);
  expect(apiState.getWebhooks).toHaveBeenCalledTimes(1);
  expect(toastState.error).not.toHaveBeenCalled();

  cleanup();
  toastState.success.mockReset();
  apiState.updateWebhookConfig.mockReset();
  apiState.getWebhooks.mockClear();
  const offName = rowName(row());
  apiState.getWebhooks.mockResolvedValue(pageOf([row({ type: "INCOMING", isActive: true })]));
  renderFlag(true);
  fireEvent.click(await screen.findByRole("switch", { name: `Webhook ${offName} is on` }));
  await waitFor(() => {
    expect(apiState.updateWebhookConfig).toHaveBeenCalledWith("w1", { isActive: false });
  });
  expect(toastState.success).toHaveBeenCalledWith(
    `${offName} is off. It adds no rows until you switch it on.`,
  );
  expect(apiState.getWebhooks).toHaveBeenCalledTimes(1);
  expect(toastState.error).not.toHaveBeenCalled();
});

test("an outgoing off switch uses the send sentence", async () => {
  const item = row({ type: "OUTGOING", columnName: "Email", tableName: "Leads", isActive: true });
  apiState.getWebhooks.mockResolvedValue(pageOf([item]));
  renderFlag(true);
  fireEvent.click(await screen.findByRole("switch", { name: "Webhook Email is on" }));
  await waitFor(() => {
    expect(apiState.updateWebhookConfig).toHaveBeenCalledWith("w1", { isActive: false });
  });
  expect(toastState.success).toHaveBeenCalledWith(
    "Email is off. Nothing is sent until you switch it on.",
  );
  expect(apiState.getWebhooks).toHaveBeenCalledTimes(1);
});

test("a failed off call rolls the switch back and does not toast an error", async () => {
  const name = rowName(row());
  apiState.updateWebhookConfig.mockRejectedValueOnce(new Error("no"));
  renderFlag(true);
  fireEvent.click(await screen.findByRole("switch", { name: `Webhook ${name} is on` }));
  await waitFor(() => {
    expect(apiState.updateWebhookConfig).toHaveBeenCalledWith("w1", { isActive: false });
  });
  expect(screen.getByRole("switch", { name: `Webhook ${name} is on` }).getAttribute("aria-checked")).toBe(
    "true",
  );
  expect(toastState.success).not.toHaveBeenCalled();
  expect(toastState.error).not.toHaveBeenCalled();
  expect(apiState.getWebhooks).toHaveBeenCalledTimes(1);
});

test("details opens the sidebar with the webhook id", async () => {
  renderFlag(true);
  fireEvent.click(await screen.findByText("Details"));
  expect(detailsState.isOpen).toBe(true);
  expect(detailsState.webhookId).toBe("w1");
  expect(screen.getByText("Details w1")).toBeTruthy();
  expect(apiState.getWebhookEvents).not.toHaveBeenCalled();
  expect(apiState.getWebhookConfig).not.toHaveBeenCalled();
});

test("incoming delete copy reloads this page and toasts the name", async () => {
  const name = rowName(row());
  renderFlag(true);
  fireEvent.click(await screen.findByText("Delete"));
  const dialog = await screen.findByRole("dialog");
  expect(within(dialog).getByRole("heading", { name: "Delete this incoming URL?" })).toBeTruthy();
  expect(
    within(dialog).getByText(
      "Requests sent to it fail from now on. Rows it already added stay in the table.",
    ),
  ).toBeTruthy();
  expect(within(dialog).getByRole("button", { name: "Cancel" })).toBeTruthy();
  fireEvent.click(within(dialog).getByRole("button", { name: "Delete" }));
  await waitFor(() => {
    expect(toastState.success).toHaveBeenCalledWith(`Deleted ${name}.`);
  });
  expect(apiState.deleteWebhook).toHaveBeenCalledWith("ws1", "w1");
  expect(apiState.getWebhooks.mock.calls.filter((call) => call[0]?.page === 1 && call[0]?.limit === 20).length).toBe(
    2,
  );
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(toastState.error).not.toHaveBeenCalled();
});

test("outgoing delete copy names the webhook", async () => {
  apiState.getWebhooks.mockResolvedValue(
    pageOf([row({ type: "OUTGOING", columnName: "Email", tableName: "Leads" })]),
  );
  renderFlag(true);
  fireEvent.click(await screen.findByText("Delete"));
  const dialog = await screen.findByRole("dialog");
  expect(within(dialog).getByRole("heading", { name: "Delete Email?" })).toBeTruthy();
  expect(
    within(dialog).getByText("It stops sending. Deliveries already sent are not undone."),
  ).toBeTruthy();
  fireEvent.click(within(dialog).getByRole("button", { name: "Delete" }));
  await waitFor(() => {
    expect(toastState.success).toHaveBeenCalledWith("Deleted Email.");
  });
});

test("a failed delete leaves the dialog open", async () => {
  apiState.deleteWebhook.mockRejectedValueOnce(new Error("no"));
  renderFlag(true);
  fireEvent.click(await screen.findByText("Delete"));
  const dialog = await screen.findByRole("dialog");
  fireEvent.click(within(dialog).getByRole("button", { name: "Delete" }));
  await waitFor(() => {
    expect(apiState.deleteWebhook).toHaveBeenCalledWith("ws1", "w1");
  });
  expect(screen.getByRole("dialog")).toBeTruthy();
  expect(toastState.success).not.toHaveBeenCalled();
  expect(toastState.error).not.toHaveBeenCalled();
  expect(apiState.getWebhooks).toHaveBeenCalledTimes(1);
});

test("a page past 1 with zero rows after delete loads the previous page", async () => {
  let deleted = false;
  apiState.getWebhooks.mockImplementation(async ({ page }: { page: number }) => {
    if (page === 2 && deleted) return pageOf([], 20, 2);
    if (page === 2) {
      return pageOf([row({ id: "w2", type: "OUTGOING", columnName: "Later", tableName: "Other" })], 40, 2);
    }
    return pageOf([row()], 40, 2);
  });
  renderFlag(true);
  fireEvent.click(await screen.findByRole("button", { name: "2" }));
  expect(await screen.findByRole("link", { name: "Later" })).toBeTruthy();
  deleted = true;
  fireEvent.click(screen.getByText("Delete"));
  fireEvent.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Delete" }));
  expect(await screen.findByRole("link", { name: rowName(row()) })).toBeTruthy();
  expect(apiState.getWebhooks.mock.calls.map((call) => call[0]?.page)).toEqual([1, 2, 2, 1]);
});

test("the actions menu button sits in the last cell and the header has an Actions column", async () => {
  renderFlag(true);
  const name = rowName(row());
  const menuButton = await screen.findByRole("button", { name: actionsLabel(name) });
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

test("when tableName is empty (deleted table), Open table does not show", async () => {
  apiState.getWebhooks.mockResolvedValue(
    pageOf([row({ tableInstanceId: "t1", tableName: "", columnName: "Email", type: "OUTGOING" })]),
  );
  renderFlag(true);
  expect(await screen.findByText("Email")).toBeTruthy();
  expect(screen.queryByText("Open table")).toBeNull();
  expect(screen.queryByRole("link", { name: "Open table" })).toBeNull();
  expect(screen.getByText("Details")).toBeTruthy();
});

test("deleted table (tableInstanceId 't1', tableName '') renders no /workbooks/open/t1 link and no Edit item", async () => {
  apiState.getWebhooks.mockResolvedValue(
    pageOf([row({ tableInstanceId: "t1", tableName: "", columnName: "Email", type: "OUTGOING" })]),
  );
  renderFlag(true);
  expect(await screen.findByText("Email")).toBeTruthy();
  expect(screen.getByText(MISSING)).toBeTruthy();
  expect(document.querySelector('a[href*="/workbooks/open/t1"]')).toBeNull();
  expect(screen.queryByRole("link")).toBeNull();
  expect(screen.queryByText("Edit")).toBeNull();
  expect(screen.queryByText("Open table")).toBeNull();
  expect(screen.getByText("Details")).toBeTruthy();
});
