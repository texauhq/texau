"use client";

import { useTablesApi } from "@/services/tablesApi";
import { Button } from "@repo/design-system/components/ui/button";
import { Input } from "@repo/design-system/components/ui/input";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@repo/design-system/components/ui/dialog";
import { ChevronDown, ChevronRight } from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";

type Pick = { id: string; name: string };

export type TableEntry = Pick & {
  workbookId?: string;
  workbookName?: string;
  workbookOrder?: number;
};

export type WorkbookGroup = {
  key: string;
  name: string;
  tables: TableEntry[];
};

const OTHER_GROUP_KEY = "__other__";

export function groupTablesByWorkbook(tables: TableEntry[]): WorkbookGroup[] {
  const groupsMap = new Map<string, WorkbookGroup>();

  for (const table of tables) {
    const wbId = table.workbookId?.trim();
    const wbName = table.workbookName?.trim();
    const key = wbId || (wbName ? `name:${wbName}` : OTHER_GROUP_KEY);
    const label = wbName || "Other";

    let group = groupsMap.get(key);
    if (!group) {
      group = { key, name: label, tables: [] };
      groupsMap.set(key, group);
    }
    group.tables.push(table);
  }

  const groups = Array.from(groupsMap.values());
  // Keep "Other" at the bottom when named workbooks exist.
  groups.sort((a, b) => {
    if (a.key === OTHER_GROUP_KEY && b.key !== OTHER_GROUP_KEY) return 1;
    if (b.key === OTHER_GROUP_KEY && a.key !== OTHER_GROUP_KEY) return -1;
    return 0;
  });

  for (const group of groups) {
    group.tables.sort(
      (a, b) =>
        (a.workbookOrder ?? Number.MAX_SAFE_INTEGER) -
        (b.workbookOrder ?? Number.MAX_SAFE_INTEGER),
    );
  }

  return groups;
}

export function TablePicker({
  open,
  onOpenChange,
  title,
  onPick,
  onOpenWorkbooks,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  onPick: (table: TableEntry) => void;
  onOpenWorkbooks: () => void;
}) {
  const { getTables, isAuthReady } = useTablesApi();
  const [tables, setTables] = useState<TableEntry[] | null>(null);
  const [failed, setFailed] = useState(false);
  const [loading, setLoading] = useState(false);
  const [page, setPage] = useState(1);
  const [totalPages, setTotalPages] = useState(1);
  const [retry, setRetry] = useState(0);
  const trigger = useRef<HTMLElement | null>(null);
  const [search, setSearch] = useState("");
  const [term, setTerm] = useState("");
  const [loadedTerm, setLoadedTerm] = useState<string | null>(null);
  const [expandedKeys, setExpandedKeys] = useState<Record<string, boolean>>({});

  useEffect(() => {
    if (!open) {
      setSearch("");
      setTerm("");
      setExpandedKeys({});
      setPage(1);
      setTables(null);
      setLoadedTerm(null);
    }
  }, [open]);

  // Debounce typing so each keystroke is not a request.
  useEffect(() => {
    const t = setTimeout(() => {
      if (search.trim() === term) return;
      setPage(1);
      setTerm(search.trim());
    }, 250);
    return () => clearTimeout(t);
  }, [search, term]);

  useEffect(() => {
    if (!open || !isAuthReady) return;
    let live = true;
    setFailed(false);
    setLoading(true);
    getTables({ page, limit: 50, search: term || undefined })
      .then((res) => {
        if (!live) return;
        setTables((previous) => {
          if (page === 1) return res.data ?? [];
          const seen = new Set(previous?.map((table) => table.id));
          return [...(previous ?? []), ...(res.data ?? []).filter((table) => !seen.has(table.id))];
        });
        setTotalPages(res.pagination?.totalPages ?? 1);
        setLoadedTerm(term);
      })
      .catch(() => {
        if (live) setFailed(true);
      })
      .finally(() => {
        if (live) setLoading(false);
      });
    return () => {
      live = false;
    };
  }, [open, isAuthReady, getTables, term, page, retry]);

  const currentTables = loadedTerm === term ? tables : null;
  const groups = useMemo(() => groupTablesByWorkbook(currentTables ?? []), [currentTables]);
  const query = search.trim().toLowerCase();
  const isSearching = query.length > 0;
  const searchSynced = search.trim() === term;

  const isGroupExpanded = (group: WorkbookGroup): boolean => {
    if (isSearching) {
      // Once the API search has returned for the current term, expand every returned workbook.
      if (searchSynced && term !== "") return true;
      // While typing ahead of the debounce, auto-expand groups whose name or tables match.
      return (
        group.name.toLowerCase().includes(query) ||
        group.tables.some((t) => t.name.toLowerCase().includes(query))
      );
    }
    if (group.key in expandedKeys) {
      return Boolean(expandedKeys[group.key]);
    }
    // Single-group workspaces start expanded so the table is immediately pickable.
    return groups.length === 1;
  };

  const toggleGroup = (group: WorkbookGroup) => {
    const currentlyExpanded = isGroupExpanded(group);
    setExpandedKeys((prev) => ({
      ...prev,
      [group.key]: !currentlyExpanded,
    }));
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        escapeClose
        onOpenAutoFocus={() => {
          trigger.current = document.activeElement instanceof HTMLElement ? document.activeElement : null;
        }}
        onCloseAutoFocus={(event) => {
          if (trigger.current?.isConnected) {
            event.preventDefault();
            trigger.current.focus();
          }
        }}
      >
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription>Choose the workbook and table to continue setup.</DialogDescription>
        </DialogHeader>
        <Input
          aria-label="Search tables"
          placeholder="Search tables"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
        {failed && (
          <div className="flex items-center justify-between gap-2">
            <p className="text-sm" role="alert">Could not load tables.</p>
            <Button type="button" size="sm" onClick={() => setRetry((value) => value + 1)}>Retry</Button>
          </div>
        )}
        {loading && <p className="text-muted-foreground text-sm" role="status">Loading tables…</p>}
        {currentTables?.length === 0 && searchSynced && !loading && !failed ? (
          <div className="flex flex-col items-start gap-3">
            <p className="text-sm">{term ? "No tables match." : "Create a table first."}</p>
            {term ? null : (
              <Button type="button" onClick={onOpenWorkbooks}>
                Open workbooks
              </Button>
            )}
          </div>
        ) : (
          <div className="flex min-h-0 max-h-80 flex-col gap-1 overflow-y-auto">
            {groups.map((group) => {
              const expanded = isGroupExpanded(group);
              return (
                <div key={group.key} className="rounded-md">
                  <button
                    type="button"
                    aria-expanded={expanded}
                    className="flex w-full items-center justify-between rounded-md px-2 py-1.5 text-left text-sm font-medium hover:bg-accent"
                    onClick={() => toggleGroup(group)}
                  >
                    <span className="flex min-w-0 items-center gap-1.5">
                      {expanded ? (
                        <ChevronDown className="h-4 w-4 shrink-0 text-muted-foreground" aria-hidden="true" />
                      ) : (
                        <ChevronRight className="h-4 w-4 shrink-0 text-muted-foreground" aria-hidden="true" />
                      )}
                      <span className="truncate">{group.name}</span>
                    </span>
                    <span className="ml-2 shrink-0 text-xs text-muted-foreground tabular-nums">
                      {group.tables.length}
                    </span>
                  </button>
                  {expanded ? (
                    <ul className="mt-0.5 flex flex-col gap-0.5 pl-6">
                      {group.tables.map((t) => (
                        <li key={t.id}>
                          <button
                            type="button"
                            className="w-full break-words rounded-md px-3 py-1.5 text-left text-sm hover:bg-accent"
                            disabled={!searchSynced}
                            aria-label={t.workbookName ? `${t.name} in ${group.name}` : t.name}
                            onClick={() => onPick({
                              id: t.id,
                              name: t.name,
                              workbookName: t.workbookName,
                            })}
                          >
                            {t.name}
                          </button>
                        </li>
                      ))}
                    </ul>
                  ) : null}
                </div>
              );
            })}
          </div>
        )}
        {currentTables && page < totalPages && !failed && (
          <Button type="button" variant="outline" disabled={loading || !searchSynced} onClick={() => setPage((value) => value + 1)}>
            Load more tables
          </Button>
        )}
      </DialogContent>
    </Dialog>
  );
}
