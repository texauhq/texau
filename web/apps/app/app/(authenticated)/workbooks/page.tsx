"use client";

import { useWorkbooksApi } from "@/services/workbooksApi";
import { useTablesApi } from "@/services/tablesApi";
import type { Workbook, WorkspaceTableItem } from "@/services/types";
import { Button } from "@repo/design-system/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@repo/design-system/components/ui/dialog";
import { Badge } from "@repo/design-system/components/ui/badge";
import { Checkbox } from "@repo/design-system/components/ui/checkbox";
import { EmptyState } from "@repo/design-system/components/ui/empty-state";
import { Input } from "@repo/design-system/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@repo/design-system/components/ui/select";
import { Skeleton } from "@repo/design-system/components/ui/skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@repo/design-system/components/ui/table";
import { Textarea } from "@repo/design-system/components/ui/textarea";
import { tabsListVariants, tabsTriggerVariants } from "@repo/design-system/components/ui/tabs";
import { toast } from "@repo/design-system/components/ui/sonner";
import { cn } from "@repo/design-system/lib/utils";
import {
  ChevronLeft,
  ChevronRight,
  ChevronDown,
  Clock,
  Coins,
  Loader2,
  Notebook,
  Pencil,
  Plus,
  Search,
  Star,
  Trash2,
  Webhook,
  X,
} from "lucide-react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { Fragment, useCallback, useEffect, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useSelector } from "react-redux";
import { useWorkbookTour } from "./hooks/useWorkbookTour";
import { AboutYouModal } from "@/app/(authenticated)/dashboard/components/AboutYouModal";
import { selectIsOnboarded, selectActiveWorkspace } from "@/store/selectors/index";
import { useV3 } from "@/providers/V3Provider";
import { WorkbooksList } from "./v3/WorkbooksList";

const DEFAULT_PAGE_SIZE = 10;
const PAGE_SIZE_OPTIONS = [10, 25, 50, 100] as const;
/** Prefilled first-table name in the create-workbook dialog. */
const DEFAULT_FIRST_TABLE_NAME = "New Table 1";
/** Max length for workbook and table names entered on creation. */
const MAX_NAME_LENGTH = 15;
/** Max length for the optional workbook description entered on creation. */
const MAX_DESCRIPTION_LENGTH = 150;

function getFullName(user?: { firstName?: string; lastName?: string } | null): string {
  if (!user) return "—";
  return [user.firstName, user.lastName].filter(Boolean).join(" ") || "—";
}

const TableStatusPill = ({ status }: { status: WorkspaceTableItem["status"] }) => {
  const cfg = (() => {
    switch (status) {
      case "running":
        return { label: "Running", variant: "primary-subtle" as const };
      case "completed":
        return { label: "Completed", variant: "success-subtle" as const };
      case "error":
        return { label: "Failed", variant: "destructive-subtle" as const };
      case "draft":
      default:
        return { label: "Draft", variant: "neutral-subtle" as const };
    }
  })();

  return <Badge variant={cfg.variant}>{cfg.label}</Badge>;
};

/** Full date + time-of-day, e.g. "Jul 9, 2:45 PM". */
function formatDateTime(dateString: string): string {
  return new Date(dateString).toLocaleString("en-US", {
    month: "short",
    day: "numeric",
    hour: "numeric",
    minute: "2-digit",
  });
}

const UserCell = ({ user }: { user?: { firstName?: string; lastName?: string } | null }) => (
  <span className="block truncate text-sm font-medium text-foreground">{getFullName(user)}</span>
);

const TimeCell = ({ time }: { time?: string | null }) => (
  <span className="truncate text-sm text-muted-foreground">{time ? formatDateTime(time) : "—"}</span>
);

/** Total columns in the workbooks table (checkbox, expand, name, created by/at, updated by/at, credits, actions) — child-table rows share this same layout. */
const WORKBOOK_TABLE_COLUMN_COUNT = 9;

const ExpandedTablesSkeleton = () => (
  <>
    {Array.from({ length: 3 }).map((_, idx) => (
      <TableRow key={idx} className="border-l-4 border-l-gray-200 bg-muted/70 hover:bg-muted/70">
        <TableCell />
        <TableCell />
        <TableCell className="pl-10">
          <div className="flex items-center gap-2">
            <Skeleton className="h-4 w-32" />
            <Skeleton className="h-4 w-16 rounded-full" />
          </div>
          <Skeleton className="mt-1.5 h-3 w-24" />
        </TableCell>
        <TableCell>
          <Skeleton className="h-3.5 w-24" />
        </TableCell>
        <TableCell>
          <Skeleton className="h-3.5 w-24" />
        </TableCell>
        <TableCell>
          <Skeleton className="h-3.5 w-20" />
        </TableCell>
        <TableCell>
          <Skeleton className="h-3.5 w-20" />
        </TableCell>
        <TableCell>
          <Skeleton className="h-3.5 w-16" />
        </TableCell>
        <TableCell>
          <Skeleton className="mx-auto h-7 w-7 rounded-md" />
        </TableCell>
      </TableRow>
    ))}
  </>
);

const TableExpansion = ({
  workbookId,
  tables,
  onOpenRename,
  onOpenDelete,
}: {
  workbookId: string;
  tables: WorkspaceTableItem[];
  onOpenRename: (ctx: { workbookId: string; table: WorkspaceTableItem }) => void;
  onOpenDelete: (ctx: { workbookId: string; table: WorkspaceTableItem }) => void;
}) => {
  const router = useRouter();

  if (!tables || tables.length === 0) {
    return (
      <TableRow className="hover:bg-transparent">
        <TableCell colSpan={WORKBOOK_TABLE_COLUMN_COUNT} className="bg-muted/60 py-5 pl-16 text-sm text-muted-foreground">
          No tables in this workbook yet.
        </TableCell>
      </TableRow>
    );
  }

  return (
    <>
      {tables.map((t) => {
        const rowCount = t.rowCount ?? "—";
        const colCount = t.columnCount ?? t.columns?.length ?? "—";
        return (
          <TableRow
            key={t.id}
            tabIndex={0}
            role="link"
            className="cursor-pointer border-l-4 border-l-gray-200 bg-muted/70 transition-colors hover:border-l-blue-300 hover:bg-accent focus-visible:outline focus-visible:outline-2 focus-visible:outline-blue-500 focus-visible:-outline-offset-2"
            onClick={() => router.push(`/workbooks/${workbookId}/${t.id}`)}
            onKeyDown={(e) => {
              if (e.target !== e.currentTarget) return;
              if (e.key === "Enter" || e.key === " ") {
                e.preventDefault();
                router.push(`/workbooks/${workbookId}/${t.id}`);
              }
            }}
          >
            {/* Aligns under checkbox column */}
            <TableCell />
            {/* Aligns under expand column */}
            <TableCell />
            {/* Table name + status + row/column count */}
            <TableCell className="whitespace-normal pl-10">
              <div className="flex max-w-[360px] flex-wrap items-center gap-2">
                <span className="truncate text-sm font-medium text-foreground" title={t.name}>
                  {t.name}
                </span>
                <TableStatusPill status={t.status} />
                {t.hasScheduler ? (
                  <span className="inline-flex items-center justify-center rounded bg-accent p-1 text-primary" title="Scheduled">
                    <Clock className="h-3 w-3" />
                  </span>
                ) : null}
                {t.hasWebhook ? (
                  <span className="inline-flex items-center justify-center rounded bg-warning/10 p-1 text-warning" title="Webhook">
                    <Webhook className="h-3 w-3" />
                  </span>
                ) : null}
              </div>
              <div className="mt-1 text-xs text-muted-foreground">
                {rowCount} rows · {colCount} columns
              </div>
            </TableCell>
            {/* Created by */}
            <TableCell>
              <UserCell user={t.createdBy} />
            </TableCell>
            {/* Created at */}
            <TableCell>
              <TimeCell time={t.createdAt} />
            </TableCell>
            {/* Updated by */}
            <TableCell>
              <UserCell user={t.updatedBy} />
            </TableCell>
            {/* Updated at */}
            <TableCell>
              <TimeCell time={t.updatedAt} />
            </TableCell>
            {/* Credits used */}
            <TableCell className="leading-tight">
              <div data-testid="credits-volatile" className="flex items-center gap-1 text-sm font-semibold text-success">
                <Coins className="h-3.5 w-3.5 shrink-0" />
                {t.totalCreditConsumed?.toLocaleString() ?? '—'}
              </div>
              <div className="text-xs text-muted-foreground">~{t.creditCostEstimate ?? 0} / row</div>
            </TableCell>
            {/* Actions */}
            <TableCell onClick={(e) => e.stopPropagation()}>
              <div className="flex items-center justify-end gap-1">
                <Button
                  variant="ghost"
                  size="icon"
                  className="h-8 w-8"
                  aria-label={`Rename ${t.name}`}
                  onClick={() => onOpenRename({ workbookId, table: t })}
                >
                  <Pencil className="h-4 w-4" />
                </Button>
                <Button
                  variant="destructive-outline"
                  size="icon"
                  className="h-8 w-8"
                  aria-label={`Delete ${t.name}`}
                  onClick={() => onOpenDelete({ workbookId, table: t })}
                >
                  <Trash2 className="h-4 w-4" />
                </Button>
              </div>
            </TableCell>
          </TableRow>
        );
      })}
    </>
  );
};

function LegacyWorkbooksPage() {
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();
  const { listWorkbooks, createWorkbook, updateWorkbook, deleteWorkbook, deleteWorkbooks, toggleFavorite, isAuthReady } = useWorkbooksApi();
  const { getTables, updateTable, deleteTable } = useTablesApi();

  const [items, setItems] = useState<Workbook[]>([]);
  const [isInitialLoading, setIsInitialLoading] = useState(true);
  const [isPagingLoading, setIsPagingLoading] = useState(false);
  const [hasLoadedOnce, setHasLoadedOnce] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const [page, setPage] = useState(() => Math.max(1, Number(searchParams.get("page") ?? 1) || 1));
  const [limit, setLimit] = useState(() => Math.max(1, Number(searchParams.get("limit") ?? DEFAULT_PAGE_SIZE) || DEFAULT_PAGE_SIZE));
  const [totalPages, setTotalPages] = useState(1);
  const [totalItems, setTotalItems] = useState(0);

  const [searchInput, setSearchInput] = useState("");
  const [searchQuery, setSearchQuery] = useState("");

  const isOnboarded = useSelector(selectIsOnboarded);
  const activeWorkspace = useSelector(selectActiveWorkspace);
  const isInvited = activeWorkspace?.role !== 'OWNER';
  // Session-only guard so the modal doesn't flash again right after `onDone`,
  // before the backend `isOnboarded` flag has refreshed. Must NOT be seeded
  // from `userOnboardingData` (a global, unscoped localStorage key) — that
  // key survives Clerk-side account deletion and falsely suppressed
  // onboarding for a brand-new account signing in from the same browser.
  const [onboardingDismissed, setOnboardingDismissed] = useState(false);
  // Defense in depth: once onboarding is confirmed complete server-side, drop
  // the scratch answers key so it can't be misread as a dismissal signal by
  // a different account signing in later in the same browser.
  useEffect(() => {
    if (!isOnboarded) return;
    try {
      localStorage.removeItem('userOnboardingData');
    } catch {
      // localStorage can fail in private mode
    }
  }, [isOnboarded]);
  const [filter, setFilter] = useState<"all" | "favorites">("all");

  const [createDialogOpen, setCreateDialogOpen] = useState(false);
  const [createForm, setCreateForm] = useState({ name: "", description: "", tableName: DEFAULT_FIRST_TABLE_NAME });
  const [isCreating, setIsCreating] = useState(false);
  const [createNameError, setCreateNameError] = useState<string | null>(null);

  const [renameDialogOpen, setRenameDialogOpen] = useState(false);
  const [renamingWorkbook, setRenamingWorkbook] = useState<Workbook | null>(null);
  const [renameValue, setRenameValue] = useState("");
  const [renameDescription, setRenameDescription] = useState("");
  const [isRenaming, setIsRenaming] = useState(false);
  const [renameNameError, setRenameNameError] = useState<string | null>(null);

  const existingWorkbookNames = useMemo(
    () => new Set(items.map((wb) => wb.name.trim().toLowerCase())),
    [items],
  );

  const [deleteDialogOpen, setDeleteDialogOpen] = useState(false);
  const [deletingWorkbook, setDeletingWorkbook] = useState<Workbook | null>(null);
  const [isDeleting, setIsDeleting] = useState(false);

  // Bulk selection for multi-workbook delete.
  const [selectedIds, setSelectedIds] = useState<Set<string>>(() => new Set());
  const [bulkDeleteDialogOpen, setBulkDeleteDialogOpen] = useState(false);
  const [isBulkDeleting, setIsBulkDeleting] = useState(false);

  const [expandedWorkbookIds, setExpandedWorkbookIds] = useState<Set<string>>(() => new Set());
  const [workbookTables, setWorkbookTables] = useState<Record<string, WorkspaceTableItem[]>>({});
  const [loadingWorkbookIds, setLoadingWorkbookIds] = useState<Set<string>>(() => new Set());

  const [renameTableDialogOpen, setRenameTableDialogOpen] = useState(false);
  const [renamingTableContext, setRenamingTableContext] = useState<{ workbookId: string; table: WorkspaceTableItem } | null>(null);
  const [renameTableValue, setRenameTableValue] = useState("");
  const [isRenamingTable, setIsRenamingTable] = useState(false);

  const [deleteTableDialogOpen, setDeleteTableDialogOpen] = useState(false);
  const [deletingTableContext, setDeletingTableContext] = useState<{ workbookId: string; table: WorkspaceTableItem } | null>(null);
  const [isDeletingTable, setIsDeletingTable] = useState(false);

  const hasInitializedFromUrlRef = useRef(false);
  const stopTourRef = useRef<() => void>(() => {});

  useEffect(() => {
    const rawPage = searchParams.get("page");
    const rawLimit = searchParams.get("limit");
    const nextPage = Math.max(1, Number(rawPage ?? 1) || 1);
    const nextLimit = Math.max(1, Number(rawLimit ?? DEFAULT_PAGE_SIZE) || DEFAULT_PAGE_SIZE);
    setPage((prev) => (prev === nextPage ? prev : nextPage));
    setLimit((prev) => (prev === nextLimit ? prev : nextLimit));
    hasInitializedFromUrlRef.current = true;
  }, [searchParams]);

  useEffect(() => {
    if (!hasInitializedFromUrlRef.current) return;
    const params = new URLSearchParams(searchParams.toString());
    params.set("page", String(page));
    params.set("limit", String(limit));
    const currentPage = searchParams.get("page") ?? "1";
    const currentLimit = searchParams.get("limit") ?? String(DEFAULT_PAGE_SIZE);
    if (currentPage === String(page) && currentLimit === String(limit)) return;
    router.replace(`${pathname}?${params.toString()}`);
  }, [limit, page, pathname, router, searchParams]);

  useEffect(() => {
    const t = setTimeout(() => setSearchQuery(searchInput), 300);
    return () => clearTimeout(t);
  }, [searchInput]);

  const fetchWorkbooks = useCallback(async () => {
    if (!isAuthReady) return;
    try {
      if (hasLoadedOnce) setIsPagingLoading(true);
      else setIsInitialLoading(true);
      setError(null);
      const res = await listWorkbooks({
        page,
        limit,
        search: searchQuery || undefined,
        isFavorite: filter === "favorites" ? true : undefined,
      });
      setItems(res.data ?? []);
      setTotalItems(res.pagination?.total ?? res.data?.length ?? 0);
      const derivedTotalPages = res.pagination?.totalPages ?? Math.max(1, Math.ceil((res.pagination?.total ?? 0) / limit));
      setTotalPages(derivedTotalPages);
    } catch {
      setError("Failed to load workbooks. Please try again.");
    } finally {
      setIsInitialLoading(false);
      setIsPagingLoading(false);
      setHasLoadedOnce(true);
    }
  }, [filter, isAuthReady, limit, listWorkbooks, page, searchQuery]);

  useEffect(() => { fetchWorkbooks(); }, [fetchWorkbooks]);

  const displayedItems = useMemo(() => {
    if (!searchQuery) return items;
    const q = searchQuery.toLowerCase();
    return items.filter((w) => w.name.toLowerCase().includes(q) || w.description?.toLowerCase().includes(q));
  }, [items, searchQuery]);

  const pageItems = useMemo(() => {
    const last = Math.max(1, totalPages);
    if (last <= 7) return Array.from({ length: last }, (_, i) => i + 1);
    const windowStart = Math.max(2, page - 1);
    const windowEnd = Math.min(last - 1, page + 1);
    const result: Array<number | "ellipsis"> = [1];
    if (windowStart > 2) result.push("ellipsis");
    for (let p = windowStart; p <= windowEnd; p += 1) result.push(p);
    if (windowEnd < last - 1) result.push("ellipsis");
    result.push(last);
    return result;
  }, [page, totalPages]);

  const onToggleFavorite = useCallback(async (wb: Workbook, e: React.MouseEvent) => {
    e.stopPropagation();
    setItems((prev) => prev.map((w) => (w.id === wb.id ? { ...w, isFavorite: !w.isFavorite } : w)));
    try {
      await toggleFavorite(wb.id);
    } catch {
      setItems((prev) => prev.map((w) => (w.id === wb.id ? { ...w, isFavorite: wb.isFavorite } : w)));
      toast.error("Failed to update favourite");
    }
  }, [toggleFavorite]);

  const onToggleExpanded = useCallback(async (workbookId: string) => {
    if (expandedWorkbookIds.has(workbookId)) {
      setExpandedWorkbookIds((prev) => { const next = new Set(prev); next.delete(workbookId); return next; });
      return;
    }
    if (workbookTables[workbookId]) {
      setExpandedWorkbookIds((prev) => new Set(prev).add(workbookId));
      return;
    }
    setLoadingWorkbookIds((prev) => new Set(prev).add(workbookId));
    setExpandedWorkbookIds((prev) => new Set(prev).add(workbookId));
    try {
      const res = await getTables({ workbookId, sortBy: "createdAt", sortOrder: "asc" });
      setWorkbookTables((prev) => ({ ...prev, [workbookId]: res.data ?? [] }));
    } catch {
      toast.error("Failed to load workbook tables");
      setExpandedWorkbookIds((prev) => { const next = new Set(prev); next.delete(workbookId); return next; });
    } finally {
      setLoadingWorkbookIds((prev) => { const next = new Set(prev); next.delete(workbookId); return next; });
    }
  }, [expandedWorkbookIds, getTables, workbookTables]);

  const onRename = useCallback(async () => {
    if (!renamingWorkbook || !renameValue.trim()) return;
    setIsRenaming(true);
    try {
      const newName = renameValue.trim();
      const newDescription = renameDescription.trim();
      await updateWorkbook(
        renamingWorkbook.id,
        { name: newName, description: newDescription },
        { skipToast: true },
      );
      setItems((prev) =>
        prev.map((wb) =>
          wb.id === renamingWorkbook.id ? { ...wb, name: newName, description: newDescription } : wb,
        ),
      );
      toast.success("Workbook updated");
      setRenameDialogOpen(false);
      setRenamingWorkbook(null);
      setRenameNameError(null);
    } catch (e) {
      const err = e as { code?: string; message?: string };
      if (err?.code === "DUPLICATE_WORKBOOK") {
        setRenameNameError(err.message ?? "A workbook with this name already exists");
      } else {
        toast.error(err?.message || "Failed to update workbook");
      }
    } finally {
      setIsRenaming(false);
    }
  }, [renamingWorkbook, renameValue, renameDescription, updateWorkbook]);

  const onDelete = useCallback(async () => {
    if (!deletingWorkbook) return;
    setIsDeleting(true);
    try {
      await deleteWorkbook(deletingWorkbook.id);
      setItems((prev) => prev.filter((wb) => wb.id !== deletingWorkbook.id));
      toast.success("Workbook deleted");
      setDeleteDialogOpen(false);
      setDeletingWorkbook(null);
    } catch {
      toast.error("Failed to delete workbook");
    } finally {
      setIsDeleting(false);
    }
  }, [deletingWorkbook, deleteWorkbook]);

  // Clear any selection whenever the visible set changes (page, search, filter, page size).
  useEffect(() => {
    setSelectedIds(new Set());
  }, [page, limit, searchQuery, filter]);

  const allSelected = displayedItems.length > 0 && displayedItems.every((wb) => selectedIds.has(wb.id));
  const someSelected = selectedIds.size > 0 && !allSelected;

  const toggleSelect = useCallback((workbookId: string) => {
    setSelectedIds((prev) => {
      const next = new Set(prev);
      if (next.has(workbookId)) next.delete(workbookId);
      else next.add(workbookId);
      return next;
    });
  }, []);

  const toggleSelectAll = useCallback(() => {
    setSelectedIds((prev) => {
      const allShownSelected = displayedItems.length > 0 && displayedItems.every((wb) => prev.has(wb.id));
      return allShownSelected ? new Set() : new Set(displayedItems.map((wb) => wb.id));
    });
  }, [displayedItems]);

  const clearSelection = useCallback(() => setSelectedIds(new Set()), []);

  const onBulkDelete = useCallback(async () => {
    const ids = Array.from(selectedIds);
    if (ids.length === 0) return;
    setIsBulkDeleting(true);
    try {
      await deleteWorkbooks(ids);
      const deleted = new Set(ids);
      setItems((prev) => prev.filter((wb) => !deleted.has(wb.id)));
      setSelectedIds(new Set());
      toast.success(ids.length === 1 ? "Workbook deleted" : `${ids.length} workbooks deleted`);
      setBulkDeleteDialogOpen(false);
    } catch {
      toast.error("Failed to delete workbooks");
    } finally {
      setIsBulkDeleting(false);
    }
  }, [selectedIds, deleteWorkbooks]);

  const onCreate = useCallback(async () => {
    if (!createForm.name.trim()) {
      return;
    }
    stopTourRef.current(); // end tour if user clicked Create directly without going through tour's Next
    setIsCreating(true);
    try {
      // Consumed once: also decides which workbook-creation shape to use below, so read it
      // before it resets rather than calling consumeTourCreate() a second time later.
      const isTourCreate = consumeTourCreate();
      const workbook = await createWorkbook(
        {
          name: createForm.name.trim(),
          description: createForm.description.trim() || undefined,
        },
        // Normal flow: skip the default table entirely — Guided Setup creates it fresh once the
        // user picks how to fill it. Tour flow: keep the auto-created default table (just skip
        // its default column/row) so createGuidedTable()'s "reuse existing first table" branch
        // renames it instead of creating a second one.
        isTourCreate ? { createDefaultTable: true, createDefaults: false } : { createDefaultTable: false },
      );
      // No table is created yet in the normal flow — the Guided Setup panel creates the first
      // table (with this name) once the user picks how to fill it. The layout reads guided=1 &
      // newTable. `&tour=1` continues the guided tour into the workbook when Create came from it.
      const tableName = encodeURIComponent(createForm.tableName.trim() || "Table 1");
      const tourSuffix = isTourCreate ? "&tour=1" : "";
      router.push(`/workbooks/${workbook.id}?guided=1&newTable=${tableName}${tourSuffix}`);
      setCreateDialogOpen(false);
      setCreateForm({ name: "", description: "", tableName: DEFAULT_FIRST_TABLE_NAME });
      setCreateNameError(null);
    } catch (e) {
      const err = e as { code?: string; message?: string };
      if (err?.code === "DUPLICATE_WORKBOOK") {
        setCreateNameError(err.message ?? "A workbook with this name already exists");
      } else if (err?.code === "WORKBOOK_LIMIT_REACHED") {
        toast.error(err.message || "Workbook limit reached");
      } else {
        toast.error(err?.message || "Failed to create workbook");
      }
    } finally {
      setIsCreating(false);
    }
  }, [createForm.description, createForm.name, createForm.tableName, createWorkbook, router]);

  // Closes the create sidebar and resets the form (same reset the dialog used to do on close).
  const closeCreateSidebar = useCallback(() => {
    setCreateDialogOpen(false);
    setCreateNameError(null);
    setCreateForm({ name: "", description: "", tableName: DEFAULT_FIRST_TABLE_NAME });
  }, []);

  const { onNewWorkbookBtnClick, stopTour, consumeTourCreate, isTourActive, skipTour } = useWorkbookTour({
    openCreateDialog: () => setCreateDialogOpen(true),
    closeCreateDialog: () => setCreateDialogOpen(false),
    setCreateForm,
    triggerCreate: onCreate,
  });
  stopTourRef.current = stopTour;

  const onRenameTable = useCallback(async () => {
    if (!renamingTableContext || !renameTableValue.trim()) return;
    setIsRenamingTable(true);
    try {
      const nextName = renameTableValue.trim();
      await updateTable(renamingTableContext.table.id, { name: nextName });
      setWorkbookTables((prev) => ({
        ...prev,
        [renamingTableContext.workbookId]: (prev[renamingTableContext.workbookId] ?? []).map((t) =>
          t.id === renamingTableContext.table.id ? { ...t, name: nextName } : t,
        ),
      }));
      toast.success("Table renamed");
      setRenameTableDialogOpen(false);
      setRenamingTableContext(null);
    } catch {
      toast.error("Failed to rename table");
    } finally {
      setIsRenamingTable(false);
    }
  }, [renameTableValue, renamingTableContext, updateTable]);

  const onDeleteTableConfirm = useCallback(async () => {
    if (!deletingTableContext) return;
    setIsDeletingTable(true);
    const currentWorkbookTables = workbookTables[deletingTableContext.workbookId];
    const fallbackWorkbook = items.find((wb) => wb.id === deletingTableContext.workbookId);
    const currentTableCount =
      currentWorkbookTables?.length ?? fallbackWorkbook?.tableCount ?? fallbackWorkbook?.tables?.length ?? 0;
    const isLastTable = currentTableCount === 1;

    try {
      await deleteTable(deletingTableContext.table.id);

      if (isLastTable) {
        await deleteWorkbook(deletingTableContext.workbookId);
        setItems((prev) => prev.filter((wb) => wb.id !== deletingTableContext.workbookId));
        setWorkbookTables((prev) => {
          const next = { ...prev };
          delete next[deletingTableContext.workbookId];
          return next;
        });
        setExpandedWorkbookIds((prev) => {
          const next = new Set(prev);
          next.delete(deletingTableContext.workbookId);
          return next;
        });
        toast.success("Workbook deleted");
        setDeleteTableDialogOpen(false);
        setDeletingTableContext(null);
        return;
      }

      setWorkbookTables((prev) => ({
        ...prev,
        [deletingTableContext.workbookId]: (prev[deletingTableContext.workbookId] ?? []).filter(
          (t) => t.id !== deletingTableContext.table.id,
        ),
      }));
      setItems((prev) =>
        prev.map((wb) =>
          wb.id === deletingTableContext.workbookId
            ? { ...wb, tableCount: Math.max(0, (wb.tableCount ?? 0) - 1) }
            : wb,
        ),
      );
      toast.success("Table deleted");
      setDeleteTableDialogOpen(false);
      setDeletingTableContext(null);
    } catch {
      toast.error(isLastTable ? "Failed to delete workbook" : "Failed to delete table");
    } finally {
      setIsDeletingTable(false);
    }
  }, [deleteTable, deleteWorkbook, deletingTableContext, items, workbookTables]);

  const isDeletingLastTable = useMemo(() => {
    if (!deletingTableContext) return false;
    const currentWorkbookTables = workbookTables[deletingTableContext.workbookId];
    const fallbackWorkbook = items.find((wb) => wb.id === deletingTableContext.workbookId);
    const currentTableCount =
      currentWorkbookTables?.length ?? fallbackWorkbook?.tableCount ?? fallbackWorkbook?.tables?.length ?? 0;
    return currentTableCount === 1;
  }, [deletingTableContext, items, workbookTables]);

  const ListSkeleton = useMemo(() => {
    const rows = Math.min(limit, 10);
    return (
      <div className="rounded-xl border border-border bg-card overflow-hidden shadow-sm font-sans">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead className="w-9" />
              <TableHead className="w-9" />
              <TableHead>Workbook</TableHead>
              <TableHead>Created by</TableHead>
              <TableHead>Created at</TableHead>
              <TableHead>Updated by</TableHead>
              <TableHead>Updated at</TableHead>
              <TableHead>Credits used</TableHead>
              <TableHead className="w-[112px]" />
            </TableRow>
          </TableHeader>
          <TableBody>
            {Array.from({ length: rows }).map((_, idx) => (
              <TableRow key={idx}>
                <TableCell>
                  <Skeleton className="h-4 w-4 rounded-sm" />
                </TableCell>
                <TableCell>
                  <Skeleton className="h-4 w-4 rounded-sm" />
                </TableCell>
                <TableCell>
                  <div className="flex items-center gap-2">
                    <Skeleton className="h-4 w-48" />
                    <Skeleton className="h-3 w-16" />
                  </div>
                </TableCell>
                <TableCell>
                  <Skeleton className="h-3.5 w-24" />
                </TableCell>
                <TableCell>
                  <Skeleton className="h-3.5 w-24" />
                </TableCell>
                <TableCell>
                  <Skeleton className="h-3.5 w-20" />
                </TableCell>
                <TableCell>
                  <Skeleton className="h-3.5 w-20" />
                </TableCell>
                <TableCell>
                  <Skeleton className="h-3.5 w-16" />
                </TableCell>
                <TableCell>
                  <div className="flex items-center justify-end gap-1">
                    <Skeleton className="h-7 w-7 rounded-md" />
                    <Skeleton className="h-7 w-7 rounded-md" />
                    <Skeleton className="h-7 w-7 rounded-md" />
                  </div>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
    );
  }, [limit]);

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      {/* Persistent "Skip" — ends the tour at any step, exactly like the popover's X. Portaled to
          document.body so it escapes any transformed/blurred ancestor stacking context and sits
          above driver.js's overlay (z-index 10000) and popover (z-index 1e9); otherwise the overlay
          swallows the click and nothing happens. */}
      {isTourActive
        ? createPortal(
          <button
            type="button"
            data-tour-skip-button="true"
            onPointerDown={(event) => {
              event.preventDefault();
              event.stopPropagation();
              skipTour();
            }}
            onClick={skipTour}
            style={{ zIndex: 2147483647, pointerEvents: "auto" }}
            className="fixed top-4 left-4 rounded-md bg-foreground/70 px-4 py-2 text-sm font-medium text-white/90 backdrop-blur-sm transition-colors hover:bg-foreground/90 hover:text-white"
          >
            Skip
          </button>,
          document.body,
        )
        : null}

      {/* Top bar */}
      <div className="border-b bg-background px-6 pt-4 pb-0">
        <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between pb-4">          
            <Input
              icon="Search"
              placeholder="Search workbooks..."
              value={searchInput}
              onChange={(e) => {
                setPage(1);
                setSearchInput(e.target.value);
              }}
              className="w-[260px] "
            />
            <Button
              type="button"
              data-tour="new-workbook-btn"
              onClick={() => { setCreateForm({ name: "", description: "", tableName: DEFAULT_FIRST_TABLE_NAME }); setCreateNameError(null); setCreateDialogOpen(true); onNewWorkbookBtnClick(); }}
            >
              <Plus className="h-4 w-4" />
              New Workbook
            </Button>
          
        </div>

        {/* Filter tabs */}
        <nav className={cn(tabsListVariants({ variant: "underline" }))}>
          <button
            type="button"
            onClick={() => { setFilter("all"); setPage(1); }}
            data-state={filter === "all" ? "active" : "inactive"}
            aria-current={filter === "all" ? "page" : undefined}
            className={cn(tabsTriggerVariants({ variant: "underline" }))}
          >
            All
          </button>
          <button
            type="button"
            onClick={() => { setFilter("favorites"); setPage(1); }}
            data-state={filter === "favorites" ? "active" : "inactive"}
            aria-current={filter === "favorites" ? "page" : undefined}
            className={cn(tabsTriggerVariants({ variant: "underline" }))}
          >
            <Star className={["h-3.5 w-3.5", filter === "favorites" ? "fill-warning text-warning" : "text-muted-foreground"].join(" ")} />
            Favourites
          </button>
        </nav>
      </div>

      {/* Content + create sidebar (side-by-side, sidebar mirrors the table Actions panel) */}
      <div className="flex min-h-0 flex-1 overflow-hidden">
        <div className="min-w-0 flex-1 overflow-auto bg-muted p-4 sm:p-6">
          {/* Bulk action bar — shown while one or more workbooks are selected. */}
          {selectedIds.size > 0 ? (
            <div className="mb-4 flex items-center justify-between rounded-xl border border-primary/24 bg-accent px-4 py-2.5">
              <div className="flex items-center gap-3">
                <span className="text-sm font-semibold text-primary">
                  {selectedIds.size} selected
                </span>
                <Button type="button" variant="link" size="sm" onClick={clearSelection} className="h-auto p-0 text-xs">
                  Clear
                </Button>
              </div>
              <Button
                variant="destructive"
                size="sm"
                onClick={() => setBulkDeleteDialogOpen(true)}
                className="gap-1.5"
              >
                <Trash2 className="h-4 w-4" />
                Delete {selectedIds.size === 1 ? "workbook" : "workbooks"}
              </Button>
            </div>
        ) : null}

        {error ? (
          <div className="flex h-64 items-center justify-center">
            <div className="text-center">
              <p className="text-destructive text-lg font-medium">{error}</p>
              <Button variant="outline" size="sm" className="mt-4" onClick={fetchWorkbooks}>
                Try Again
              </Button>
            </div>
          </div>
        ) : isInitialLoading ? (
          ListSkeleton
        ) : displayedItems.length === 0 ? (
          // While a filter/page/search refetch is in flight the held items are stale, so show the
          // skeleton rather than briefly flashing the empty state before the new results land.
          isPagingLoading ? (
            ListSkeleton
          ) : (
          <div className="flex h-64 items-center justify-center">
            <EmptyState
              icon={searchQuery ? Search : filter === "favorites" ? Star : Search}
              title={searchQuery ? "No results" : filter === "favorites" ? "No favourite workbooks yet" : "No workbooks yet"}
              description={
                searchQuery
                  ? "Try a different search query."
                  : filter === "favorites"
                  ? "Star a workbook to add it to your favourites."
                  : "Create your first workbook to start organizing tables."
              }
              action={
                searchQuery || filter === "favorites"
                  ? undefined
                  : { label: "New Workbook", onClick: () => { setCreateForm({ name: "", description: "", tableName: DEFAULT_FIRST_TABLE_NAME }); setCreateNameError(null); setCreateDialogOpen(true); }, icon: Plus }
              }
            />
          </div>
          )
        ) : (
          <div className="rounded-xl border border-border bg-card overflow-hidden shadow-sm font-sans">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead className="w-9 pl-6">
                    <Checkbox
                      checked={allSelected ? true : someSelected ? "indeterminate" : false}
                      onCheckedChange={toggleSelectAll}
                      aria-label="Select all workbooks on this page"
                    />
                  </TableHead>
                  <TableHead className="w-9" />
                  <TableHead>Workbook</TableHead>
                  <TableHead>Created by</TableHead>
                  <TableHead>Created at</TableHead>
                  <TableHead>Updated by</TableHead>
                  <TableHead>Updated at</TableHead>
                  <TableHead>Credits used</TableHead>
                  <TableHead className="w-[112px]" />
                </TableRow>
              </TableHeader>
              <TableBody>
                {isPagingLoading
                  ? Array.from({ length: Math.min(limit, 10) }).map((_, idx) => (
                    <TableRow key={`sk-${idx}`}>
                      <TableCell className="pl-6">
                        <Skeleton className="h-4 w-4 rounded-sm" />
                      </TableCell>
                      <TableCell>
                        <Skeleton className="h-4 w-4 rounded-sm" />
                      </TableCell>
                      <TableCell>
                        <div className="flex items-center gap-2">
                          <Skeleton className="h-4 w-48" />
                          <Skeleton className="h-3 w-16" />
                        </div>
                      </TableCell>
                      <TableCell>
                        <Skeleton className="h-3.5 w-24" />
                      </TableCell>
                      <TableCell>
                        <Skeleton className="h-3.5 w-24" />
                      </TableCell>
                      <TableCell>
                        <Skeleton className="h-3.5 w-20" />
                      </TableCell>
                      <TableCell>
                        <Skeleton className="h-3.5 w-20" />
                      </TableCell>
                      <TableCell>
                        <Skeleton className="h-3.5 w-16" />
                      </TableCell>
                      <TableCell>
                        <div className="flex items-center justify-end gap-1">
                          <Skeleton className="h-7 w-7 rounded-md" />
                          <Skeleton className="h-7 w-7 rounded-md" />
                          <Skeleton className="h-7 w-7 rounded-md" />
                        </div>
                      </TableCell>
                    </TableRow>
                  ))
                  : displayedItems.map((wb) => {
                    const isExpanded = expandedWorkbookIds.has(wb.id);
                    const isLoading = loadingWorkbookIds.has(wb.id);
                    const isSelected = selectedIds.has(wb.id);
                    const tableCount = wb.tableCount ?? wb.tables?.length ?? 0;
                    // Only known once this workbook has been expanded at least once (lazy-loaded);
                    // there's no workbook-level aggregate from the list endpoint.
                    const wbTables = workbookTables[wb.id];
                    const totalCredits = wbTables?.reduce<number | undefined>(
                      (sum, t) => sum === undefined || t.totalCreditConsumed == null ? undefined : sum + t.totalCreditConsumed,
                      0,
                    );
                    return (
                      <Fragment key={wb.id}>
                        {/* Workbook row */}
                        <TableRow
                          data-state={isSelected ? "selected" : undefined}
                          tabIndex={0}
                          role="link"
                          className={[
                            "cursor-pointer border-l-4 transition-all focus-visible:outline focus-visible:outline-2 focus-visible:outline-blue-500 focus-visible:-outline-offset-2",
                            isSelected
                              ? "border-l-blue-500 bg-accent/70 hover:bg-accent/70"
                              : isExpanded
                              ? "border-l-blue-500 bg-muted hover:bg-muted/90"
                              : "border-l-transparent hover:border-l-blue-300 hover:bg-accent",
                          ].join(" ")}
                          onClick={() => router.push(`/workbooks/${wb.id}`)}
                          onKeyDown={(e) => {
                            if (e.target !== e.currentTarget) return;
                            if (e.key === "Enter" || e.key === " ") {
                              e.preventDefault();
                              router.push(`/workbooks/${wb.id}`);
                            }
                          }}
                        >
                          {/* Select checkbox */}
                          <TableCell className="pl-6" onClick={(e) => e.stopPropagation()}>
                            <Checkbox
                              checked={isSelected}
                              onCheckedChange={() => toggleSelect(wb.id)}
                              aria-label={`Select ${wb.name}`}
                            />
                          </TableCell>

                          {/* Expand button */}
                          <TableCell onClick={(e) => e.stopPropagation()}>
                            <button
                              type="button"
                              aria-label={isExpanded ? "Collapse workbook" : "Expand workbook"}
                              className={[
                                "flex h-7 w-7 items-center justify-center  text-lg leading-none font-light transition-all duration-200",
                                isExpanded
                                  ? " text-primary  rotate-90"
                                  : " text-muted-foreground hover:text-primary ",
                              ].join(" ")}
                              onClick={() => onToggleExpanded(wb.id)}
                            >
                              {isLoading ? (
                                <Loader2 className="h-3.5 w-3.5 animate-spin" />
                              ) : (
                                <span className="select-none"><ChevronRight className="h-4 w-4" /></span>
                              )}
                            </button>
                          </TableCell>

                          {/* Name + inline count */}
                          <TableCell className="whitespace-normal">
                            <div className="flex max-w-[360px] min-w-0 items-center gap-2 pr-4">
                              <span className="truncate text-sm font-semibold text-foreground">{wb.name}</span>
                              <span className="shrink-0 text-xs text-muted-foreground">
                                · {tableCount} {tableCount === 1 ? "table" : "tables"}
                              </span>
                            </div>
                          </TableCell>

                          {/* Created by */}
                          <TableCell>
                            <UserCell user={wb.createdBy} />
                          </TableCell>

                          {/* Created at */}
                          <TableCell>
                            <TimeCell time={wb.createdAt} />
                          </TableCell>

                          {/* Updated by */}
                          <TableCell>
                            <UserCell user={wb.updatedBy} />
                          </TableCell>

                          {/* Updated at */}
                          <TableCell>
                            <TimeCell time={wb.updatedAt} />
                          </TableCell>

                          {/* Credits used — only known once expanded; no workbook-level aggregate from the list endpoint */}
                          <TableCell>
                            {totalCredits === undefined ? (
                              <span className="text-sm text-muted-foreground">—</span>
                            ) : (
                              <div data-testid="credits-volatile" className="flex items-center gap-1 text-sm font-semibold text-success">
                                <Coins className="h-3.5 w-3.5 shrink-0" />
                                {totalCredits.toLocaleString()}
                              </div>
                            )}
                          </TableCell>

                          {/* Actions */}
                          <TableCell onClick={(e) => e.stopPropagation()}>
                            <div className="flex items-center justify-end gap-1">
                              <Button
                                variant="ghost"
                                size="icon"
                                className="h-8 w-8"
                                aria-label={wb.isFavorite ? `Unfavourite ${wb.name}` : `Favourite ${wb.name}`}
                                onClick={(e) => onToggleFavorite(wb, e)}
                              >
                                <Star
                                  className={[
                                    "h-4 w-4 transition-colors",
                                    wb.isFavorite ? "fill-warning text-warning" : "",
                                  ].join(" ")}
                                />
                              </Button>
                              <Button
                                variant="ghost"
                                size="icon"
                                className="h-8 w-8"
                                aria-label={`Edit ${wb.name}`}
                                onClick={() => {
                                  setRenamingWorkbook(wb);
                                  setRenameValue(wb.name);
                                  setRenameDescription(wb.description ?? "");
                                  setRenameDialogOpen(true);
                                }}
                              >
                                <Pencil className="h-4 w-4" />
                              </Button>
                              <Button
                                variant="destructive-outline"
                                size="icon"
                                className="h-8 w-8"
                                aria-label={`Delete ${wb.name}`}
                                onClick={() => {
                                  setDeletingWorkbook(wb);
                                  setDeleteDialogOpen(true);
                                }}
                              >
                                <Trash2 className="h-4 w-4" />
                              </Button>
                            </div>
                          </TableCell>
                        </TableRow>

                        {/* Expanded sub-rows — same columns as the workbook row above, just indented */}
                        {isExpanded ? (
                          isLoading ? (
                            <ExpandedTablesSkeleton />
                          ) : (
                            <TableExpansion
                              workbookId={wb.id}
                              tables={workbookTables[wb.id] ?? []}
                              onOpenRename={(ctx) => {
                                setRenamingTableContext(ctx);
                                setRenameTableValue(ctx.table.name);
                                setRenameTableDialogOpen(true);
                              }}
                              onOpenDelete={(ctx) => {
                                setDeletingTableContext(ctx);
                                setDeleteTableDialogOpen(true);
                              }}
                            />
                          )
                        ) : null}
                      </Fragment>
                    );
                  })}
              </TableBody>
            </Table>
          </div>
        )}

          {/* Pagination */}
          {totalItems > 0 ? (
            <div className="mt-4 grid grid-cols-1 items-center gap-3 sm:grid-cols-3">
              {/* Left — showing X of Y */}
              <div className="text-sm text-muted-foreground justify-self-center sm:justify-self-start">
                {!isInitialLoading && (
                  <span>
                    Showing <span className="font-semibold text-foreground">{displayedItems.length}</span> of{" "}
                    <span className="font-semibold text-foreground">{totalItems}</span>{" "}
                    {totalItems === 1 ? "workbook" : "workbooks"}
                  </span>
                )}
              </div>

              {/* Middle — page controls */}
              {totalPages > 1 ? (
                <div className="flex items-center justify-center gap-1">
                  <Button
                    variant="ghost"
                    size="sm"
                    disabled={isPagingLoading || page <= 1}
                    onClick={() => setPage((p) => p - 1)}
                    className="gap-1 disabled:opacity-40"
                  >
                    <ChevronLeft className="h-4 w-4" />
                    Previous
                  </Button>

                  <div className="mx-1 flex items-center gap-1">
                    {pageItems.map((it, idx) =>
                      it === "ellipsis" ? (
                        <span key={`ellipsis-${idx}`} className="px-2 text-muted-foreground">…</span>
                      ) : (
                        <Button
                          key={it}
                          variant={it === page ? "outline" : "ghost"}
                          size="sm"
                          disabled={isPagingLoading}
                          onClick={() => setPage(it)}
                          className={["h-8 w-9 px-0", it === page ? "shadow-sm" : ""].join(" ")}
                        >
                          {it}
                        </Button>
                      ),
                    )}
                  </div>

                  <Button
                    variant="ghost"
                    size="sm"
                    disabled={isPagingLoading || page >= totalPages}
                    onClick={() => setPage((p) => p + 1)}
                    className="gap-1 disabled:opacity-40"
                  >
                    Next
                    <ChevronRight className="h-4 w-4" />
                  </Button>
                </div>
              ) : (
                <div />
              )}

              {/* Right — workbook per page */}
              <div className="flex items-center gap-2 text-sm text-muted-foreground justify-self-center sm:justify-self-end">
                <span>Workbook per page:</span>
                <Select
                  value={String(limit)}
                  onValueChange={(value) => {
                    const nextLimit = Number(value);
                    setPage(1);
                    setLimit(Number.isFinite(nextLimit) ? nextLimit : DEFAULT_PAGE_SIZE);
                  }}
                  disabled={isPagingLoading}
                >
                  <SelectTrigger className="h-8 w-[84px]">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {PAGE_SIZE_OPTIONS.map((opt) => (
                      <SelectItem key={opt} value={String(opt)}>{opt}</SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
            </div>
          ) : null}
        </div>

        {/* Create workbook sidebar — slides in from the right, mirrors the table Actions panel */}
        <div className={`overflow-hidden transition-all duration-300 ease-in-out ${createDialogOpen ? "w-[440px]" : "w-0"}`}>
          {createDialogOpen ? (
            <div className="flex h-full w-[440px] shrink-0 flex-col overflow-hidden border-l bg-background">
              {/* Header */}
              <div className="flex shrink-0 items-start justify-between border-b px-4 py-3">
                <div className="min-w-0">
                  <p className="text-sm font-semibold">New Workbook</p>
                  <p className="text-xs text-muted-foreground">Create a workbook to group related tables.</p>
                </div>
                <Button size="icon" variant="ghost" onClick={closeCreateSidebar} disabled={isCreating} className="h-7 w-7 shrink-0">
                  <X className="h-4 w-4" />
                </Button>
              </div>

              {/* Body */}
              <div className="flex-1 space-y-4 overflow-y-auto px-4 py-4">
                <div className="space-y-2">
                  <label htmlFor="workbook-name" className="font-medium text-sm">Name</label>
                  <Input
                    id="workbook-name"
                    data-tour="workbook-name-input"
                    value={createForm.name}
                    maxLength={MAX_NAME_LENGTH}
                    onChange={(e) => {
                      const name = e.target.value.slice(0, MAX_NAME_LENGTH);
                      setCreateForm((p) => ({ ...p, name }));
                      if (existingWorkbookNames.has(name.trim().toLowerCase())) {
                        setCreateNameError("A workbook with this name already exists");
                      } else {
                        setCreateNameError(null);
                      }
                    }}
                    onKeyDown={(e) => {
                      if (e.key === "Enter") {
                        e.preventDefault();
                        if (!isCreating && createForm.name.trim() && !createNameError) onCreate();
                      }
                    }}
                    placeholder="e.g. LinkedIn outreach campaign"
                    autoFocus
                  />
                  <div className="flex items-center justify-between">
                    {createNameError ? <p className="text-destructive text-sm">{createNameError}</p> : <span />}
                    <span className="text-muted-foreground text-xs">{createForm.name.length}/{MAX_NAME_LENGTH}</span>
                  </div>
                </div>
                <div className="space-y-2">
                  <label htmlFor="workbook-description" className="font-medium text-sm">Description (optional)</label>
                  <Textarea
                    id="workbook-description"
                    value={createForm.description}
                    maxLength={MAX_DESCRIPTION_LENGTH}
                    onChange={(e) => setCreateForm((p) => ({ ...p, description: e.target.value.slice(0, MAX_DESCRIPTION_LENGTH) }))}
                    placeholder="What's this workbook for?"
                    showCounter={false}
                    textareaClassName="resize-none min-h-[38px] text-sm"
                  />
                  <div className="flex justify-end">
                    <span className="text-muted-foreground text-xs">{createForm.description.length}/{MAX_DESCRIPTION_LENGTH}</span>
                  </div>
                </div>
                <div className="space-y-2">
                  <label htmlFor="workbook-first-table" className="font-medium text-sm">First table name</label>
                  <Input
                    id="workbook-first-table"
                    value={createForm.tableName}
                    maxLength={MAX_NAME_LENGTH}
                    onChange={(e) => setCreateForm((p) => ({ ...p, tableName: e.target.value.slice(0, MAX_NAME_LENGTH) }))}
                    onKeyDown={(e) => {
                      if (e.key === "Enter") {
                        e.preventDefault();
                        if (!isCreating && createForm.name.trim() && !createNameError) onCreate();
                      }
                    }}
                    placeholder="e.g. Leads"
                  />
                  <div className="flex justify-end">
                    <span className="text-muted-foreground text-xs">{createForm.tableName.length}/{MAX_NAME_LENGTH}</span>
                  </div>
                </div>
              </div>

              {/* Footer */}
              <div className="flex shrink-0 items-center justify-end gap-2 border-t px-4 py-3">
                <Button variant="outline" data-tour="workbook-cancel-btn" onClick={closeCreateSidebar} disabled={isCreating}>Cancel</Button>
                <Button data-tour="workbook-create-btn" onClick={onCreate} disabled={isCreating || !createForm.name.trim() || !!createNameError}>
                  {isCreating ? <Loader2 className="mr-2 h-4 w-4 animate-spin" /> : null}
                  Create
                </Button>
              </div>
            </div>
          ) : null}
        </div>
      </div>

      {/* Edit workbook dialog */}
      <Dialog open={renameDialogOpen} onOpenChange={(open) => { setRenameDialogOpen(open); if (!open) { setRenamingWorkbook(null); setRenameNameError(null); setRenameDescription(""); } }}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Edit Workbook</DialogTitle>
            <DialogDescription>Update the name and description for "{renamingWorkbook?.name}".</DialogDescription>
          </DialogHeader>
          <div className="space-y-4 py-2">
            <div className="space-y-2">
              <label htmlFor="rename-workbook-name" className="font-medium text-sm">Name</label>
              <Input
                id="rename-workbook-name"
                value={renameValue}
                maxLength={MAX_NAME_LENGTH}
                onChange={(e) => {
                  const name = e.target.value.slice(0, MAX_NAME_LENGTH);
                  setRenameValue(name);
                  const trimmed = name.trim().toLowerCase();
                  const isDuplicate =
                    existingWorkbookNames.has(trimmed) &&
                    trimmed !== renamingWorkbook?.name.trim().toLowerCase();
                  setRenameNameError(isDuplicate ? "A workbook with this name already exists" : null);
                }}
                onKeyDown={(e) => { if (e.key === "Enter" && !renameNameError && !isRenaming) { e.preventDefault(); onRename(); } }}
                placeholder="Workbook name"
                autoFocus
              />
              <div className="flex items-center justify-between">
                {renameNameError ? <p className="text-destructive text-sm">{renameNameError}</p> : <span />}
                <span className="text-muted-foreground text-xs">{renameValue.length}/{MAX_NAME_LENGTH}</span>
              </div>
            </div>
            <div className="space-y-2">
              <label htmlFor="rename-workbook-description" className="font-medium text-sm">Description (optional)</label>
              <Textarea
                id="rename-workbook-description"
                value={renameDescription}
                maxLength={MAX_DESCRIPTION_LENGTH}
                onChange={(e) => setRenameDescription(e.target.value.slice(0, MAX_DESCRIPTION_LENGTH))}
                placeholder="What's this workbook for?"
                showCounter={false}
                textareaClassName="resize-none min-h-[38px] text-sm"
              />
              <div className="flex justify-end">
                <span className="text-muted-foreground text-xs">{renameDescription.length}/{MAX_DESCRIPTION_LENGTH}</span>
              </div>
            </div>
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setRenameDialogOpen(false)} disabled={isRenaming}>Cancel</Button>
            <Button onClick={onRename} disabled={isRenaming || !renameValue.trim() || !!renameNameError}>
              {isRenaming ? <Loader2 className="mr-2 h-4 w-4 animate-spin" /> : null}
              Save
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Delete workbook dialog */}
      <Dialog open={deleteDialogOpen} onOpenChange={(open) => { setDeleteDialogOpen(open); if (!open) setDeletingWorkbook(null); }}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Delete Workbook</DialogTitle>
            <DialogDescription>
              Are you sure you want to delete "{deletingWorkbook?.name}"? This action cannot be undone.
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setDeleteDialogOpen(false)} disabled={isDeleting}>Cancel</Button>
            <Button variant="destructive" onClick={onDelete} disabled={isDeleting}>
              {isDeleting ? <Loader2 className="mr-2 h-4 w-4 animate-spin" /> : null}
              Delete
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Bulk delete workbooks dialog */}
      <Dialog open={bulkDeleteDialogOpen} onOpenChange={(open) => { if (!isBulkDeleting) setBulkDeleteDialogOpen(open); }}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>
              Delete {selectedIds.size} {selectedIds.size === 1 ? "workbook" : "workbooks"}
            </DialogTitle>
            <DialogDescription>
              Are you sure you want to delete {selectedIds.size === 1 ? "this workbook" : `these ${selectedIds.size} workbooks`}?
              This will also delete all their tables for everyone in this workspace. This action cannot be undone.
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setBulkDeleteDialogOpen(false)} disabled={isBulkDeleting}>Cancel</Button>
            <Button variant="destructive" onClick={onBulkDelete} disabled={isBulkDeleting}>
              {isBulkDeleting ? <Loader2 className="mr-2 h-4 w-4 animate-spin" /> : null}
              Delete
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Rename table dialog */}
      <Dialog open={renameTableDialogOpen} onOpenChange={(open) => { setRenameTableDialogOpen(open); if (!open) setRenamingTableContext(null); }}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Rename Table</DialogTitle>
            <DialogDescription>Enter a new name for "{renamingTableContext?.table?.name}".</DialogDescription>
          </DialogHeader>
          <div className="py-2">
            <Input
              value={renameTableValue}
              onChange={(e) => setRenameTableValue(e.target.value)}
              onKeyDown={(e) => { if (e.key === "Enter") onRenameTable(); }}
              placeholder="Table name"
              autoFocus
            />
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setRenameTableDialogOpen(false)} disabled={isRenamingTable}>Cancel</Button>
            <Button onClick={onRenameTable} disabled={isRenamingTable || !renameTableValue.trim()}>
              {isRenamingTable ? <Loader2 className="mr-2 h-4 w-4 animate-spin" /> : null}
              Rename
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Delete table dialog */}
      <Dialog open={deleteTableDialogOpen} onOpenChange={(open) => { setDeleteTableDialogOpen(open); if (!open) setDeletingTableContext(null); }}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{isDeletingLastTable ? "Delete workbook" : "Delete Table"}</DialogTitle>
            <DialogDescription>
              {isDeletingLastTable
                ? "This is the last table in this workbook. Deleting it will also permanently delete the entire workbook for everyone in this workspace. This action cannot be undone."
                : `Are you sure you want to delete "${deletingTableContext?.table?.name}"? This action cannot be undone.`}
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setDeleteTableDialogOpen(false)} disabled={isDeletingTable}>Cancel</Button>
            <Button variant="destructive" onClick={onDeleteTableConfirm} disabled={isDeletingTable}>
              {isDeletingTable ? <Loader2 className="mr-2 h-4 w-4 animate-spin" /> : null}
              {isDeletingLastTable ? "Delete table & workbook" : "Delete"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Onboarding questionnaire — shown once for new non-onboarded users */}
      {!isOnboarded && !onboardingDismissed && (
        <AboutYouModal onDone={() => setOnboardingDismissed(true)} isInvited={isInvited} />
      )}
    </div>
  );
}

export default function WorkbooksPage() {
  const v3 = useV3();
  if (v3) return <WorkbooksList />;
  return <LegacyWorkbooksPage />;
}
