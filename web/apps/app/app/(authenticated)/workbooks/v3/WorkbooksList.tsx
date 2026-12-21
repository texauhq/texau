"use client";

import { useRole } from "@/hooks/useRole";
import { showBacklog } from "@/lib/backlog";
import { clearHref } from "@/lib/gettingStarted";
import { RecordDetails } from '@/app/(authenticated)/components/v3/RecordDetails';
import { PageContainer } from "../../components/v3/PageContainer";
import { useBillingEnabled } from "@/providers/CapabilitiesProvider";
import { useBillingApi } from "@/billing/useBillingApi";
import { selectCurrentUser } from "@/store/selectors/index";
import { useWorkbooksApi } from "@/services/workbooksApi";
import { useTemplateApi } from "@/services/useTemplateApi";
import { useWorkspaceTablesApi } from "@/services/workspaceTablesApi";
import type { Workbook } from "@/services/types";
import { selectActiveWorkspace } from "@/store/selectors/index";
import { Button } from "@repo/design-system/components/ui/button";
import { Checkbox } from "@repo/design-system/components/ui/checkbox";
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
import { Input } from "@repo/design-system/components/ui/input";
import { Skeleton } from "@repo/design-system/components/ui/skeleton";
import { toast } from "@repo/design-system/components/ui/sonner";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@repo/design-system/components/ui/table";
import { Textarea } from "@repo/design-system/components/ui/textarea";
import { EmptyState } from "@repo/design-system/components/ui/empty-state";
import { BookOpen, Building2, Linkedin, Mail, MoreHorizontal, Search, Sparkles, Star, Table2, Upload, UserSearch } from "lucide-react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { type ReactNode, useCallback, useEffect, useRef, useState } from "react";
import { useSelector } from "react-redux";
import { createStarterWorkbook, DEFAULT_TABLE_NAME, starterWorkbookPath } from "../../onboarding/v3/createStarterWorkbook";
import { CreditUsageDialog } from "./CreditUsageDialog";
import { editedLabel } from "./editedLabel";
import {
  DELETE_REFUND,
  DUPLICATE_NAME,
  EMPTY_ALL_BODY,
  bulkDeleteBody,
  bulkDeleteButton,
  bulkDeleteTitle,
  bulkDeleteToast,
  createVisibility,
  deleteOneBody,
  deleteOneTitle,
  errorDetails,
  STARTERS,
  footText,
  formatCount,
  greeting,
  leadText,
  loadErrorBody,
  ownerName,
  renameTitle,
  searchMissHeading,
} from "./listCopy";

const START_HIDDEN_KEY = "texau.workbooks.startCards.hidden";
const LIFT = "rounded-lg border bg-card transition-transform duration-200 motion-safe:hover:-translate-y-0.5";
const START_CARD = `flex min-w-0 flex-1 items-start gap-3 p-4 text-left @xl:flex-col @xl:gap-1 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-60 ${LIFT}`;
const UNTITLED_WORKBOOK = "Untitled workbook";

const STARTER_TILE: Record<(typeof STARTERS)[number]["key"], { tint: string; icon: typeof Mail }> = {
  emails: { tint: "bg-soft-pink/40", icon: Mail },
  companies: { tint: "bg-soft-mint/40", icon: Building2 },
  linkedin: { tint: "bg-soft-blue/40", icon: Linkedin },
  score: { tint: "bg-soft-lavender/40", icon: Sparkles },
};

function tintedIcon(tint: string, icon: ReactNode) {
  return <span className={`grid size-8 place-items-center rounded-md ${tint}`}>{icon}</span>;
}

function StartCard({ icon, title, desc }: { icon: ReactNode; title: string; desc: string }) {
  return (
    <>
      <span className="shrink-0" aria-hidden="true">{icon}</span>
      <span className="flex min-w-0 flex-col gap-1 wrap-anywhere">
        <span className="text-sm font-medium">{title}</span>
        <span className="text-xs text-muted-foreground">{desc}</span>
      </span>
    </>
  );
}

const PAGE_SIZE = 25;
const NAME_MAX = 80;
const DESCRIPTION_MAX = 150;

function canDiscard(dirty: boolean) {
  return !dirty || window.confirm("Discard unsaved changes?");
}

type LoadError = { status?: number; message: string };
type Picked = { id: string; name: string; tableCount: number };
type Tab = "all" | "favourites";

function readError(error: unknown): LoadError {
  if (typeof error === "object" && error !== null) {
    const record = error as { status?: unknown; message?: unknown };
    return {
      status: typeof record.status === "number" ? record.status : undefined,
      message: typeof record.message === "string" ? record.message : "",
    };
  }
  return { message: "" };
}

function errorFields(error: unknown): { code?: string; message?: string; status?: number } {
  if (typeof error !== "object" || error === null) return {};
  const record = error as { code?: unknown; message?: unknown; status?: unknown };
  return {
    code: typeof record.code === "string" ? record.code : undefined,
    message: typeof record.message === "string" ? record.message : undefined,
    status: typeof record.status === "number" ? record.status : undefined,
  };
}

export function WorkbooksList() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const { can } = useRole();
  const canDelete = can("admin");
  const {
    listWorkbooks,
    createWorkbook,
    updateWorkbook,
    deleteWorkbook,
    deleteWorkbooks,
    toggleFavorite,
    isAuthReady,
  } = useWorkbooksApi();
  const { createColumn } = useWorkspaceTablesApi();
  const { cloneTemplate } = useTemplateApi();
  const [startHidden, setStartHidden] = useState(true);
  const [startBusy, setStartBusy] = useState(false);
  useEffect(() => {
    setStartHidden(localStorage.getItem(START_HIDDEN_KEY) === "1");
  }, []);
  const hideStart = () => {
    localStorage.setItem(START_HIDDEN_KEY, "1");
    setStartHidden(true);
  };
  const showStart = () => {
    localStorage.removeItem(START_HIDDEN_KEY);
    setStartHidden(false);
  };
  const startWorkbook = async (withCsv: boolean) => {
    if (startBusy) return;
    setStartBusy(true);
    try {
      const workbook = await createStarterWorkbook({ createWorkbook, createColumn });
      if (workbook.missing.length) {
        toast.warning("Workbook created. Starter setup is incomplete.");
      }
      router.push(starterWorkbookPath(workbook, withCsv ? "csv" : undefined));
    } catch {
      toast.error("Failed to create workbook");
      setStartBusy(false);
    }
  };
  const startLeadSearch = async () => {
    if (startBusy) return;
    setStartBusy(true);
    try {
      let workbook: Workbook;
      for (let n = 1; ; n += 1) {
        try {
          workbook = await createWorkbook({
            name: n === 1 ? "Lead Search" : `Lead Search ${n}`,
            tableName: "Leads",
          }, { createDefaults: false });
          break;
        } catch (error) {
          if (errorFields(error).code !== "DUPLICATE_WORKBOOK" || n >= 20) throw error;
        }
      }
      const tableId = workbook.tables?.[0]?.id;
      router.push(
        tableId
          ? `/workbooks/${workbook.id}/${tableId}?guidedOpen=lead-search`
          : `/workbooks/${workbook.id}?guided=1&newTable=Leads`,
      );
    } catch (error) {
      const fields = errorFields(error);
      toast.error(
        fields.code === "WORKBOOK_LIMIT_REACHED"
          ? (fields.message ?? "")
          : "Failed to create workbook",
      );
      setStartBusy(false);
    }
  };
  const activeWorkspace = useSelector(selectActiveWorkspace);
  const workspaceName = activeWorkspace?.name ?? "";
  const firstName = useSelector(selectCurrentUser)?.firstName;
  const billing = useBillingEnabled();
  const { getUsageByWorkbook, isAuthReady: billingAuthReady } = useBillingApi();
  const workspaceId = activeWorkspace?.id ?? "";
  // undefined = not loaded, null = failed
  const [credits, setCredits] = useState<Map<string, number> | null | undefined>(undefined);

  const [items, setItems] = useState<Workbook[]>([]);
  const [total, setTotal] = useState(0);
  // Pages loaded so far; later pages append as the list scrolls.
  const [page, setPage] = useState(1);
  const [tab, setTab] = useState<Tab>("all");
  const [searchInput, setSearchInput] = useState("");
  const [searchQuery, setSearchQuery] = useState("");
  const [loading, setLoading] = useState(true);
  const [hasLoaded, setHasLoaded] = useState(false);
  const [loadError, setLoadError] = useState<LoadError | null>(null);
  const [selected, setSelected] = useState<Map<string, Picked>>(() => new Map());
  const appliedSearch = useRef("");
  const requestRef = useRef(0);
  const sentinelRef = useRef<HTMLDivElement | null>(null);
  const searchField = useRef<HTMLInputElement>(null);
  const newWorkbookButton = useRef<HTMLButtonElement>(null);
  const emptyWorkbooksPanel = useRef<HTMLDivElement>(null);
  const renameOpener = useRef<string | null>(null);

  const [createOpen, setCreateOpen] = useState(false);
  const [createName, setCreateName] = useState("");
  const [createDescription, setCreateDescription] = useState("");
  const [createNameError, setCreateNameError] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);
  // Set by the palette link ?new=1&import=1: after create, open the CSV import.
  const [createImport, setCreateImport] = useState(false);

  const [renameTarget, setRenameTarget] = useState<Workbook | null>(null);
  const [renameName, setRenameName] = useState("");
  const [renameDescription, setRenameDescription] = useState("");
  const [renameNameError, setRenameNameError] = useState<string | null>(null);
  const [renaming, setRenaming] = useState(false);

  const [deleteTarget, setDeleteTarget] = useState<Workbook | null>(null);
  const [usageTarget, setUsageTarget] = useState<Workbook | null>(null);
  const [bulkOpen, setBulkOpen] = useState(false);
  const [deleting, setDeleting] = useState(false);

  const pendingFavourites = useRef(new Map<string, boolean>());

  const load = useCallback(async (nextPage = 1) => {
    if (!isAuthReady) return;
    const id = requestRef.current + 1;
    requestRef.current = id;
    setLoading(true);
    setLoadError(null);
    try {
      const response = await listWorkbooks({
        page: nextPage,
        limit: PAGE_SIZE,
        ...(searchQuery ? { search: searchQuery } : {}),
        ...(tab === "favourites" ? { isFavorite: true } : {}),
      });
      if (requestRef.current !== id) return;
      const returnedItems = response.data ?? [];
      const nextItems = returnedItems.flatMap((item) => {
        const favourite = pendingFavourites.current.get(item.id);
        if (favourite === undefined) return [item];
        if (tab === "favourites" && !favourite) return [];
        return [{ ...item, isFavorite: favourite }];
      });
      const nextTotal = Math.max(0, (response.pagination?.total ?? 0) - (returnedItems.length - nextItems.length));
      setItems((current) => {
        if (nextPage === 1) return nextItems;
        // Rows can shift between pages after a create or delete; skip ones already shown.
        const seen = new Set(current.map((w) => w.id));
        return [...current, ...nextItems.filter((w) => !seen.has(w.id))];
      });
      setTotal(nextTotal);
      setPage(nextPage);
      setHasLoaded(true);
    } catch (error) {
      if (requestRef.current !== id) return;
      // A failed later page keeps the rows on screen; scrolling again retries it.
      if (nextPage > 1) toast.error("More workbooks did not load");
      else setLoadError(readError(error));
    } finally {
      if (requestRef.current === id) setLoading(false);
    }
  }, [isAuthReady, listWorkbooks, searchQuery, tab]);

  const latestLoad = useRef(load);
  latestLoad.current = load;

  // A new search or tab gives load a new identity, so the list starts again at page 1.
  useEffect(() => {
    void load(1);
  }, [load]);

  const hasMore = hasLoaded && !loadError && items.length < total;
  const loadMore = useCallback(() => {
    if (!loading && hasMore) void load(page + 1);
  }, [hasMore, load, loading, page]);

  useEffect(() => {
    const node = sentinelRef.current;
    if (!node || !hasMore || typeof IntersectionObserver === "undefined") return;
    const observer = new IntersectionObserver((entries) => {
      if (entries.some((e) => e.isIntersecting)) loadMore();
    }, { rootMargin: "300px" });
    observer.observe(node);
    return () => observer.disconnect();
  }, [hasMore, loadMore]);

  useEffect(() => {
    if (!billing || !workspaceId || !billingAuthReady) return;
    let live = true;
    setCredits(undefined);
    getUsageByWorkbook(workspaceId, { startTime: new Date(Date.now() - 30 * 864e5).toISOString() })
      .then((res) => {
        if (live) setCredits(new Map<string, number>((res.items ?? []).flatMap((i) => (i.workbookId ? [[i.workbookId, i.totalCredits] as [string, number]] : []))));
      })
      .catch(() => {
        if (live) setCredits(null);
      });
    return () => {
      live = false;
    };
  }, [billing, workspaceId, billingAuthReady, getUsageByWorkbook]);

  useEffect(() => {
    const handle = window.setTimeout(() => {
      if (appliedSearch.current === searchInput) return;
      appliedSearch.current = searchInput;
      setSearchQuery(searchInput);
    }, 300);
    return () => window.clearTimeout(handle);
  }, [searchInput]);

  const chooseTab = (next: Tab) => {
    if (next === tab) return;
    setItems([]);
    setHasLoaded(false);
    setTab(next);
    setSelected(new Map());
  };

  const clearSearch = () => {
    appliedSearch.current = "";
    setSearchInput("");
    setSearchQuery("");
  };

  const openCreate = useCallback((withImport = false) => {
    if (creating) return;
    setCreateName(UNTITLED_WORKBOOK);
    setCreateDescription("");
    setCreateNameError(null);
    setCreateImport(withImport);
    setCreateOpen(true);
  }, [creating]);

  const closeCreate = () => {
    if (canDiscard(createName !== UNTITLED_WORKBOOK || createDescription !== "")) {
      setCreateOpen(false);
    }
  };

  useEffect(() => {
    if (creating || searchParams.get("new") !== "1") return;
    const url = new URL(window.location.href);
    // Consume the flags synchronously so replaying the effect cannot reopen the dialog.
    if (url.searchParams.get("new") !== "1") return;
    const withImport = url.searchParams.get("import") === "1";
    url.searchParams.delete("new");
    url.searchParams.delete("import");
    window.history.replaceState(null, "", url);
    openCreate(withImport);
  }, [creating, openCreate, searchParams]);

  const openRename = (workbook: Workbook) => {
    if (renaming) return;
    renameOpener.current = `workbook-actions-${workbook.id}`;
    setRenameTarget(workbook);
    setRenameName(workbook.name.slice(0, NAME_MAX));
    setRenameDescription((workbook.description ?? "").slice(0, DESCRIPTION_MAX));
    setRenameNameError(null);
  };

  const closeRename = () => {
    if (renameTarget && canDiscard(
      renameName !== renameTarget.name.slice(0, NAME_MAX) ||
      renameDescription !== (renameTarget.description ?? "").slice(0, DESCRIPTION_MAX)
    )) {
      setRenameTarget(null);
    }
  };

  const onCreate = async () => {
    const name = createName.trim();
    if (!name || creating) return;
    const description = createDescription.trim();
    setCreating(true);
    setCreateNameError(null);
    try {
      const workbook = await createWorkbook({
        name,
        tableName: DEFAULT_TABLE_NAME,
        ...(description ? { description } : {}),
      }, createImport ? { createDefaults: false } : undefined);
      setCreateOpen(false);
      const tableId = workbook.tables?.[0]?.id;
      if (createImport && !tableId) {
        toast.error("Failed to create workbook");
        return;
      }
      router.push(
        createImport && tableId
          ? `/workbooks/${workbook.id}/${tableId}?guidedOpen=csv`
          : `/workbooks/${workbook.id}`,
      );
    } catch (error) {
      const fields = errorFields(error);
      if (fields.code === "DUPLICATE_WORKBOOK") {
        setCreateNameError(fields.message || DUPLICATE_NAME);
        return;
      }
      if (fields.code === "WORKBOOK_LIMIT_REACHED") {
        toast.error(fields.message ?? "");
        return;
      }
      toast.error("Failed to create workbook");
    } finally {
      setCreating(false);
    }
  };

  const onStarter = async (starter: (typeof STARTERS)[number]) => {
    if (creating || !workspaceId) return;
    setCreating(true);
    try {
      const cloned = await cloneTemplate(starter.templateId, {
        workspaceId,
        name: starter.name,
      });
      if (cloned.workbook_id && cloned.table_instance_id) {
        router.push(`/workbooks/${cloned.workbook_id}/${cloned.table_instance_id}`);
      } else if (cloned.workbook_id) {
        router.push(`/workbooks/${cloned.workbook_id}`);
      } else if (cloned.table_instance_id) {
        router.push(`/workbooks/open/${cloned.table_instance_id}`);
      }
    } catch (error) {
      const fields = errorFields(error);
      toast.error(fields.code === "WORKBOOK_LIMIT_REACHED" ? (fields.message ?? "") : "Failed to create workbook");
    } finally {
      setCreating(false);
    }
  };

  const onRename = async () => {
    if (!renameTarget || renaming) return;
    const name = renameName.trim();
    if (!name) return;
    const description = renameDescription.trim();
    setRenaming(true);
    setRenameNameError(null);
    try {
      await updateWorkbook(renameTarget.id, { name, description }, { skipToast: true });
      setItems((current) =>
        current.map((item) => (item.id === renameTarget.id ? { ...item, name, description } : item)),
      );
      setSelected((current) => {
        if (!current.has(renameTarget.id)) return current;
        const next = new Map(current);
        const existing = next.get(renameTarget.id);
        if (existing) next.set(renameTarget.id, { ...existing, name });
        return next;
      });
      toast.success("Workbook updated");
      setRenameTarget(null);
    } catch (error) {
      const fields = errorFields(error);
      if (fields.code === "DUPLICATE_WORKBOOK") {
        setRenameNameError(fields.message || DUPLICATE_NAME);
      }
    } finally {
      setRenaming(false);
    }
  };

  const onFavourite = async (workbook: Workbook) => {
    if (pendingFavourites.current.has(workbook.id)) return;
    const previous = workbook.isFavorite;
    pendingFavourites.current.set(workbook.id, !previous);
    const removing = tab === "favourites" && previous;
    const request = requestRef.current;
    if (removing) {
      setItems((current) => current.filter((item) => item.id !== workbook.id));
      setTotal((count) => Math.max(0, count - 1));
      setSelected((current) => {
        const next = new Map(current);
        next.delete(workbook.id);
        return next;
      });
    } else {
      setItems((current) =>
        current.map((item) => (item.id === workbook.id ? { ...item, isFavorite: !previous } : item)),
      );
    }
    try {
      await toggleFavorite(workbook.id);
      if (removing || requestRef.current !== request) void latestLoad.current(1);
      toast.success(previous ? "Removed from favourites" : "Added to favourites");
    } catch {
      if (removing || requestRef.current !== request) {
        void latestLoad.current(1);
      } else {
        setItems((current) =>
          current.map((item) => (item.id === workbook.id ? { ...item, isFavorite: previous } : item)),
        );
      }
      toast.error("Failed to update favourite");
    } finally {
      pendingFavourites.current.delete(workbook.id);
      setItems((current) => [...current]);
    }
  };

  const copyLink = async (id: string) => {
    const href = new URL(`/workbooks/${id}`, window.location.origin).href;
    await navigator.clipboard.writeText(href);
    toast.success("Link copied");
  };

  const copyError = async () => {
    if (!loadError) return;
    await navigator.clipboard.writeText(errorDetails(loadError.status, loadError.message));
    toast.success("Error details copied");
  };

  const finishDelete = async () => {
    setSelected(new Map());
    setDeleteTarget(null);
    setBulkOpen(false);
    await load();
  };

  const onDeleteOne = async () => {
    if (!deleteTarget || deleting) return;
    setDeleting(true);
    try {
      await deleteWorkbook(deleteTarget.id);
      clearHref(workspaceId, deleteTarget.id);
      toast.success("Workbook deleted");
      await finishDelete();
    } catch (error) {
      if (errorFields(error).status === 403) return;
    } finally {
      setDeleting(false);
    }
  };

  const onDeleteMany = async () => {
    const rows = Array.from(selected.values());
    if (rows.length === 0 || deleting) return;
    setDeleting(true);
    try {
      const ids = rows.map((item) => item.id);
      await deleteWorkbooks(ids);
      for (const id of ids) clearHref(workspaceId, id);
      toast.success(bulkDeleteToast(rows.length));
      await finishDelete();
    } catch (error) {
      if (errorFields(error).status === 403) return;
    } finally {
      setDeleting(false);
    }
  };

  const setRowSelected = (workbook: Workbook, checked: boolean) => {
    setSelected((current) => {
      const next = new Map(current);
      if (checked) {
        next.set(workbook.id, { id: workbook.id, name: workbook.name, tableCount: workbook.tableCount });
      } else {
        next.delete(workbook.id);
      }
      return next;
    });
  };

  const showError = !loading && loadError != null;
  const showSkeleton = loading && items.length === 0;
  const showEmpty = !loading && loadError == null && hasLoaded && items.length === 0;
  const showRows = items.length > 0 && !showError;
  const emptyKind = searchQuery
    ? "search"
    : tab === "favourites"
      ? "favourites"
      : total === 0
        ? "all"
        : "blank";
  // A workspace with no workbooks at all: tabs, search and the count have nothing to act on.
  const workspaceEmpty = showEmpty && emptyKind === "all";

  return (
    <PageContainer
      title="Workbooks"
      subtitle={
        workspaceEmpty ? (
          greeting(firstName)
        ) : hasLoaded ? (
          leadText(total, workspaceName)
        ) : loadError ? null : (
          <span aria-hidden="true" className="block h-5 w-56 max-w-full animate-pulse rounded-md bg-accent" />
        )
      }
      actions={
        workspaceEmpty ? null : (
          <div className="flex min-w-0 flex-wrap items-center gap-2">
            <Button type="button" variant="outline" className="h-auto min-h-9 max-w-full whitespace-normal" disabled={startBusy} onClick={() => void startLeadSearch()}>
              <UserSearch className="size-4" aria-hidden="true" />
              Lead Search
            </Button>
            <Button ref={newWorkbookButton} type="button" variant="default" className="h-auto min-h-9 max-w-full whitespace-normal" onClick={() => openCreate()}>
              New workbook
            </Button>
          </div>
        )
      }
    >
      {workspaceEmpty ? null : startHidden ? (
        <div>
          <Button type="button" variant="ghost" size="sm" onClick={showStart}>
            Show quick actions
          </Button>
        </div>
      ) : (
        <section className="@container flex flex-col gap-2" aria-label="Quick actions">
          <div className="flex items-center justify-between gap-2">
            <h2 className="font-semibold text-base">Quick actions</h2>
            <Button type="button" variant="ghost" size="sm" onClick={hideStart}>
              Hide
            </Button>
          </div>
          <div className="flex flex-col gap-3 @xl:flex-row">
            <button type="button" className={START_CARD} disabled={startBusy} onClick={() => startWorkbook(true)}>
              <StartCard icon={tintedIcon("bg-soft-yellow/40", <Upload className="size-4" />)} title="Import a CSV" desc="Bring a list you already have." />
            </button>
            <button type="button" className={START_CARD} disabled={startBusy} onClick={() => void startLeadSearch()}>
              <StartCard icon={tintedIcon("bg-soft-lavender/40", <UserSearch className="size-4" />)} title="Lead Search" desc="Find leads by title, company, or industry." />
            </button>
            {showBacklog ? (
              <Link className={START_CARD} href="/find-leads">
                <StartCard icon={tintedIcon("bg-soft-pink/40", <Search className="size-4" />)} title="Find leads" desc="Search people or companies." />
              </Link>
            ) : null}
            <button type="button" className={START_CARD} disabled={startBusy} onClick={() => startWorkbook(false)}>
              <StartCard icon={tintedIcon("bg-soft-blue/40", <Table2 className="size-4" />)} title="Blank workbook" desc="One empty table to fill yourself." />
            </button>
          </div>
        </section>
      )}
      <div className="flex min-w-0 flex-col gap-3">
      {workspaceEmpty ? null : (
        <>
      <div role="tablist" aria-label="Which workbooks" className="flex gap-4 border-b border-border">
        <button
          type="button"
          role="tab"
          aria-selected={tab === "all"}
          className={tab === "all" ? "border-b-2 border-foreground pb-2 text-foreground" : "pb-2 text-muted-foreground"}
          onClick={() => chooseTab("all")}
        >
          All
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={tab === "favourites"}
          className={
            tab === "favourites" ? "border-b-2 border-foreground pb-2 text-foreground" : "pb-2 text-muted-foreground"
          }
          onClick={() => chooseTab("favourites")}
        >
          Favourites
        </button>
      </div>
      <Input
        ref={searchField}
        icon="Search"
        value={searchInput}
        onChange={(event) => setSearchInput(event.target.value)}
        placeholder="Search workbooks"
        aria-label="Search workbooks"
      />
        </>
      )}
      {canDelete && selected.size > 0 ? (
        <div>
          <Button type="button" variant="destructive" onClick={() => setBulkOpen(true)}>
            {bulkDeleteButton(selected.size)}
          </Button>
        </div>
      ) : null}
      <div role="region" aria-label="Workbooks" aria-busy={loading}>
        {showError && loadError ? (
          <div className="flex flex-col items-start gap-3 rounded-lg border bg-card p-4">
            <h2 className="text-lg font-semibold">Workbooks did not load</h2>
            <p className="text-muted-foreground">{loadErrorBody(loadError.status)}</p>
            <div className="flex gap-2">
              <Button type="button" variant="secondary" onClick={() => void load(1)}>
                Try again
              </Button>
              <Button type="button" variant="outline" onClick={() => void copyError()}>
                Copy error details
              </Button>
            </div>
          </div>
        ) : null}
        {showSkeleton ? (
          <div className="flex flex-col gap-3">
            {Array.from({ length: 6 }, (_, index) => (
              <div key={index} className="flex gap-3">
                <Skeleton className="h-4 w-40" />
                <Skeleton className="h-4 w-16" />
                <Skeleton className="h-4 w-24" />
                <Skeleton className="h-4 w-24" />
              </div>
            ))}
          </div>
        ) : null}
        {workspaceEmpty ? (
          <EmptyState
            ref={emptyWorkbooksPanel}
            variant="panel"
            icon={BookOpen}
            title="No workbooks yet"
            description={EMPTY_ALL_BODY}
            action={{ label: "New workbook", onClick: () => openCreate() }}
            className="rounded-lg border-solid bg-card"
          />
        ) : null}
        {showEmpty && emptyKind === "favourites" ? (
          <EmptyState
            variant="inline"
            title="No favourites yet"
            description="Star a workbook in the All tab and it shows here."
            className="rounded-lg border bg-card p-4"
          />
        ) : null}
        {showEmpty && emptyKind === "search" ? (
          <EmptyState
            variant="inline"
            title={searchMissHeading(searchQuery)}
            description="Check the spelling, or search by a word in the description."
            action={{ label: "Clear search", onClick: clearSearch }}
            className="rounded-lg border bg-card p-4"
          />
        ) : null}
        {showRows ? (
          <div className="overflow-hidden rounded-md border border-[var(--border)]">
            <Table>
              <TableHeader>
                <TableRow>
                  {canDelete ? <TableHead className="w-10" /> : null}
                  <TableHead className="pl-11">Name</TableHead>
                  <TableHead className="hidden lg:table-cell">Tables</TableHead>
                  {billing ? <TableHead className="hidden text-right lg:table-cell">Credits, 30 days</TableHead> : null}
                  <TableHead className="hidden lg:table-cell">Last edited</TableHead>
                  <TableHead className="hidden lg:table-cell">Owner</TableHead>
                  <TableHead className="w-12" />
                </TableRow>
              </TableHeader>
              <TableBody>
                {items.map((workbook) => {
                  const path = `/workbooks/${workbook.id}`;
                  return (
                    <TableRow key={workbook.id} className="group h-12 cursor-pointer" onClick={() => router.push(path)}>
                      {canDelete ? (
                        <TableCell className="w-10 align-top lg:align-middle" onClick={(event) => event.stopPropagation()}>
                          <Checkbox
                            checked={selected.has(workbook.id)}
                            onCheckedChange={(checked) => setRowSelected(workbook, checked === true)}
                            aria-label={`Select ${workbook.name}`}
                            onClick={(event) => event.stopPropagation()}
                          />
                        </TableCell>
                      ) : null}
                      <TableCell className="whitespace-normal">
                        <div className="flex items-start gap-2">
                          <span className="w-7 shrink-0" onClick={(event) => event.stopPropagation()}>
                            <Button
                              type="button"
                              variant="ghost"
                              size="icon"
                              data-on={workbook.isFavorite ? "true" : "false"}
                              className="size-7"
                              aria-pressed={workbook.isFavorite}
                              disabled={pendingFavourites.current.has(workbook.id)}
                              aria-label={workbook.isFavorite ? `Remove ${workbook.name} from favourites` : `Add ${workbook.name} to favourites`}
                              onClick={() => void onFavourite(workbook)}
                            >
                              <Star
                                className={workbook.isFavorite ? "size-4 fill-warning text-warning" : "size-4 text-muted-foreground"}
                                aria-hidden="true"
                              />
                            </Button>
                          </span>
                          <div className="min-w-0 max-w-80 pt-1 wrap-anywhere">
                            <Link href={path} className="font-medium" onClick={(event) => event.stopPropagation()}>
                              {workbook.name}
                            </Link>
                            {workbook.description?.trim() ? (
                              <p className="text-muted-foreground text-sm">{workbook.description.trim()}</p>
                            ) : null}
                            <RecordDetails onClick={(event) => event.stopPropagation()}>
                              <div>Tables: {formatCount(workbook.tableCount)}</div>
                              <div>Last edited: {editedLabel(workbook.updatedAt, new Date())}</div>
                              <div>Owner: {ownerName(workbook.createdBy)}</div>
                              {billing ? <div>Credits, 30 days: {credits == null ? '—' : formatCount(credits.get(workbook.id) ?? 0)}</div> : null}
                            </RecordDetails>
                          </div>
                        </div>
                      </TableCell>
                      <TableCell className="hidden tabular-nums lg:table-cell">{formatCount(workbook.tableCount)}</TableCell>
                      {billing ? (
                        <TableCell className="hidden text-right tabular-nums lg:table-cell">
                          {credits === undefined ? "" : credits === null ? "\u2014" : formatCount(credits.get(workbook.id) ?? 0)}
                        </TableCell>
                      ) : null}
                      <TableCell className="hidden lg:table-cell">{editedLabel(workbook.updatedAt, new Date())}</TableCell>
                      <TableCell className="hidden whitespace-normal wrap-anywhere lg:table-cell">{ownerName(workbook.createdBy)}</TableCell>
                      <TableCell className="w-10 align-top lg:align-middle" onClick={(event) => event.stopPropagation()}>
                        <DropdownMenu>
                          <DropdownMenuTrigger asChild>
                            <Button id={`workbook-actions-${workbook.id}`} type="button" variant="ghost" size="icon-sm" aria-label={`Actions for ${workbook.name}`}>
                              <MoreHorizontal className="size-4" aria-hidden="true" />
                            </Button>
                          </DropdownMenuTrigger>
                          <DropdownMenuContent align="end">
                            <DropdownMenuItem onSelect={() => openRename(workbook)}>
                              Edit
                            </DropdownMenuItem>
                            <DropdownMenuItem onSelect={() => void copyLink(workbook.id)}>Copy link</DropdownMenuItem>
                            {billing ? <DropdownMenuItem onSelect={() => setUsageTarget(workbook)}>Credit usage</DropdownMenuItem> : null}
                            {canDelete ? (
                              <DropdownMenuItem variant="destructive" onSelect={() => setDeleteTarget(workbook)}>
                                Delete workbook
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
      {showRows ? <p className="text-muted-foreground text-sm">{footText(items.length, total)}</p> : null}
      {hasMore ? (
        <div ref={sentinelRef} className="flex justify-center">
          <Button type="button" variant="outline" disabled={loading} onClick={loadMore}>
            {loading ? "Loading\u2026" : "Load more"}
          </Button>
        </div>
      ) : null}

      </div>
      {(workspaceEmpty || (showRows && tab === "all" && !searchQuery && total < 3)) && !showError ? (
        <section className="@container flex flex-col gap-3" aria-label="Start from a template">
          <h2 className="font-semibold text-base">Start from a template</h2>
          <div className="grid grid-cols-1 gap-3 @md:grid-cols-2 @3xl:grid-cols-4">
            {STARTERS.map((starter) => {
              const tile = STARTER_TILE[starter.key];
              const Icon = tile.icon;
              return (
                <button
                  key={starter.key}
                  type="button"
                  disabled={creating}
                  onClick={() => void onStarter(starter)}
                  className={`flex min-w-0 flex-col items-start gap-3 p-4 text-left wrap-anywhere disabled:opacity-60 ${LIFT}`}
                >
                  <span className={`grid size-8 place-items-center rounded-md ${tile.tint}`}>
                    <Icon className="size-4" aria-hidden="true" />
                  </span>
                  <span className="block font-medium text-sm">{starter.title}</span>
                  <span className="block text-muted-foreground text-sm">{starter.body}</span>
                </button>
              );
            })}
          </div>
        </section>
      ) : null}

      <Dialog open={createOpen} onOpenChange={(open) => { if (!open) closeCreate(); }}>
        <DialogContent
          escapeClose
          aria-describedby={undefined}
          onCloseAutoFocus={(event) => {
            const trigger = newWorkbookButton.current ?? emptyWorkbooksPanel.current?.querySelector("button");
            if (trigger) {
              event.preventDefault();
              trigger.focus();
            }
          }}
        >
          <DialogHeader>
            <DialogTitle>New workbook</DialogTitle>
          </DialogHeader>
          <form
            className="flex flex-col gap-4"
            onSubmit={(event) => {
              event.preventDefault();
              void onCreate();
            }}
          >
          <div className="flex flex-col gap-3">
            <label className="flex flex-col gap-1 text-sm" htmlFor="create-workbook-name">
              Name
              <Input
                id="create-workbook-name"
                value={createName}
                maxLength={NAME_MAX}
                placeholder="Q1 outbound"
                autoFocus
                onFocus={(event) => event.currentTarget.select()}
                onChange={(event) => setCreateName(event.target.value.slice(0, NAME_MAX))}
              />
            </label>
            {createNameError ? <p className="text-destructive text-sm">{createNameError}</p> : null}
            <label className="flex flex-col gap-1 text-sm" htmlFor="create-workbook-description">
              Description
              <Textarea
                id="create-workbook-description"
                value={createDescription}
                maxLength={DESCRIPTION_MAX}
                showCounter={false}
                placeholder="Optional. Who is in it and why."
                onChange={(event) => setCreateDescription(event.target.value.slice(0, DESCRIPTION_MAX))}
              />
            </label>
            <p className="text-muted-foreground text-sm">{createVisibility(workspaceName)}</p>
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={closeCreate}>
              Cancel
            </Button>
            <Button type="submit" disabled={creating}>
              Create workbook
            </Button>
          </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <Dialog open={renameTarget != null} onOpenChange={(open) => { if (!open) closeRename(); }}>
        <DialogContent
          escapeClose
          aria-describedby={undefined}
          onCloseAutoFocus={(event) => {
            const trigger = document.getElementById(renameOpener.current ?? "") ?? searchField.current;
            if (trigger) {
              event.preventDefault();
              trigger.focus();
            }
          }}
        >
          <DialogHeader>
            <DialogTitle>{renameTarget ? renameTitle(renameTarget.name) : "Edit workbook"}</DialogTitle>
          </DialogHeader>
          <form
            className="flex flex-col gap-4"
            onSubmit={(event) => {
              event.preventDefault();
              void onRename();
            }}
          >
          <div className="flex flex-col gap-3">
            <label className="flex flex-col gap-1 text-sm" htmlFor="rename-workbook-name">
              Name
              <Input
                id="rename-workbook-name"
                value={renameName}
                maxLength={NAME_MAX}
                onChange={(event) => setRenameName(event.target.value.slice(0, NAME_MAX))}
              />
            </label>
            {renameNameError ? <p className="text-destructive text-sm">{renameNameError}</p> : null}
            <label className="flex flex-col gap-1 text-sm" htmlFor="rename-workbook-description">
              Description
              <Textarea
                id="rename-workbook-description"
                value={renameDescription}
                maxLength={DESCRIPTION_MAX}
                showCounter={false}
                onChange={(event) => setRenameDescription(event.target.value.slice(0, DESCRIPTION_MAX))}
              />
            </label>
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={closeRename}>
              Cancel
            </Button>
            <Button type="submit" disabled={renaming}>
              Save
            </Button>
          </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <Dialog open={deleteTarget != null} onOpenChange={(open) => { if (!open && !deleting) setDeleteTarget(null); }}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{deleteTarget ? deleteOneTitle(deleteTarget.name) : "Delete workbook"}</DialogTitle>
            <DialogDescription>
              {deleteTarget ? deleteOneBody(deleteTarget.tableCount, workspaceName) : ""}
            </DialogDescription>
          </DialogHeader>
          <p className="text-sm">{DELETE_REFUND}</p>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => setDeleteTarget(null)} disabled={deleting}>
              Cancel
            </Button>
            <Button type="button" variant="destructive" onClick={() => void onDeleteOne()} disabled={deleting}>
              Delete workbook
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={bulkOpen} onOpenChange={(open) => { if (!deleting) setBulkOpen(open); }}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{bulkDeleteTitle(selected.size)}</DialogTitle>
            <DialogDescription>{bulkDeleteBody(Array.from(selected.values()))}</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => setBulkOpen(false)} disabled={deleting}>
              Cancel
            </Button>
            <Button type="button" variant="destructive" onClick={() => void onDeleteMany()} disabled={deleting}>
              {bulkDeleteButton(selected.size)}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {usageTarget && activeWorkspace ? (
        <CreditUsageDialog workspaceId={activeWorkspace.id} workbook={usageTarget} onClose={() => setUsageTarget(null)} />
      ) : null}
    </PageContainer>
  );
}
