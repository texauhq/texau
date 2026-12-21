"use client";

import { RecordDetails } from '@/app/(authenticated)/components/v3/RecordDetails';
import { PageContainer } from "../../../components/v3/PageContainer";
import { TablePicker } from "../../../components/v3/TablePicker";
import { useRole } from "@/hooks/useRole";
import { useWorkspace } from "@/hooks/useWorkspace";
import type { WebhookListItem } from "@/services/types";
import { useWebhooksApi } from "@/services/webhooksApi";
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
import { MoreHorizontal, Webhook } from "lucide-react";
import { useRouter } from "next/navigation";
import Link from "next/link";
import { useCallback, useEffect, useRef, useState } from "react";
import { WebhookDetailsSidebar } from "../components/WebhookDetailsSidebar";
import {
  EMPTY_BODY,
  EMPTY_HEADING,
  ERROR_BODY,
  ERROR_HEADING,
  TRY_AGAIN,
  actionsLabel,
  deleteBody,
  deleteTitle,
  deleteToast,
  editHref,
  footText,
  leadText,
  openHref,
  pageCount,
  rowName,
  subline,
  switchName,
  switchOffToast,
  switchOnToast,
  tableText,
  typeLabel,
  visiblePages,
} from "./webhookCopy";

const PAGE_SIZE = 20;

function presentId(value?: string | null): string | null {
  if (typeof value !== "string") return null;
  const trimmed = value.trim();
  return trimmed.length > 0 ? trimmed : null;
}

export function WebhooksList() {
  const router = useRouter();
  const { can } = useRole();
  const canAdmin = can("admin");
  const { currentWorkspace, isInitialized } = useWorkspace();
  const workspaceId = currentWorkspace?.id;
  const { getWebhooks, updateWebhookConfig, deleteWebhook, isAuthReady } = useWebhooksApi();
  const getWebhooksRef = useRef(getWebhooks);
  getWebhooksRef.current = getWebhooks;

  const [items, setItems] = useState<WebhookListItem[]>([]);
  const [total, setTotal] = useState(0);
  const [totalPages, setTotalPages] = useState(1);
  const [page, setPage] = useState(1);
  const [loading, setLoading] = useState(true);
  const [hasLoaded, setHasLoaded] = useState(false);
  const [loadError, setLoadError] = useState(false);
  const requestRef = useRef(0);

  const [pickOpen, setPickOpen] = useState(false);
  const [detailsId, setDetailsId] = useState<string | null>(null);
  const [detailsOpen, setDetailsOpen] = useState(false);
  const [deleteTarget, setDeleteTarget] = useState<WebhookListItem | null>(null);
  const [deleting, setDeleting] = useState(false);

  const load = useCallback(async () => {
    if (!isAuthReady || !isInitialized) return;
    const id = requestRef.current + 1;
    requestRef.current = id;
    setLoading(true);
    setLoadError(false);
    try {
      if (!workspaceId) {
        setLoadError(true);
        return;
      }
      const response = await getWebhooksRef.current({ page, limit: PAGE_SIZE });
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
  }, [isAuthReady, isInitialized, page, workspaceId]);

  useEffect(() => {
    void load();
  }, [load]);

  const onToggle = async (webhook: WebhookListItem, nextOn: boolean) => {
    if (!canAdmin) return;
    const previous = webhook.isActive;
    const name = rowName(webhook);
    setItems((current) =>
      current.map((item) => (item.id === webhook.id ? { ...item, isActive: nextOn } : item)),
    );
    try {
      await updateWebhookConfig(webhook.id, { isActive: nextOn });
      toast.success(nextOn ? switchOnToast(name) : switchOffToast(webhook.type, name));
    } catch {
      setItems((current) =>
        current.map((item) => (item.id === webhook.id ? { ...item, isActive: previous } : item)),
      );
    }
  };

  const onDelete = async () => {
    if (!deleteTarget || deleting || !workspaceId) return;
    const target = deleteTarget;
    setDeleting(true);
    try {
      await deleteWebhook(workspaceId, target.id);
      toast.success(deleteToast(rowName(target)));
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
    <PageContainer title="Webhooks" subtitle={leadText}>
      <div role="region" aria-label="All webhooks" aria-busy={loading}>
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
            icon={Webhook}
            title={EMPTY_HEADING}
            description={EMPTY_BODY}
            action={canAdmin ? { label: "New webhook", onClick: () => setPickOpen(true) } : { label: "Open workbooks", onClick: () => router.push("/workbooks") }}
          />
        ) : null}
        {showRows ? (
          <div className="overflow-hidden rounded-md border border-border">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Webhook</TableHead>
                  <TableHead className="hidden lg:table-cell">Table</TableHead>
                  <TableHead className="hidden lg:table-cell">Type</TableHead>
                  <TableHead>On</TableHead>
                  <TableHead><span className="sr-only">Actions</span></TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {items.map((webhook) => {
                  const name = rowName(webhook);
                  const detail = subline(webhook);
                  const tableId = presentId(webhook.tableInstanceId);
                  const hasTableName = presentId(webhook.tableName) != null;
                  const liveTableId = hasTableName ? tableId : null;
                  const canEdit = canAdmin && liveTableId != null;
                  const on = webhook.isActive;
                  return (
                    <TableRow key={webhook.id}>
                      <TableCell className="whitespace-normal wrap-anywhere">
                        {canEdit && liveTableId ? (
                          <Link href={editHref(liveTableId, webhook.id)} className="font-medium">
                            {name}
                          </Link>
                        ) : (
                          <span className="font-medium">{name}</span>
                        )}
                        {detail ? <p className="text-muted-foreground text-sm">{detail}</p> : null}
                        <RecordDetails>
                          <div>Type: {typeLabel(webhook.type)}</div>
                          <div>Table: {tableText(webhook.tableName)}</div>
                        </RecordDetails>
                      </TableCell>
                      <TableCell className="hidden whitespace-normal wrap-anywhere lg:table-cell">
                        {liveTableId ? (
                          <Link href={openHref(liveTableId)}>{tableText(webhook.tableName)}</Link>
                        ) : (
                          <span>{tableText(webhook.tableName)}</span>
                        )}
                      </TableCell>
                      <TableCell className="hidden lg:table-cell">{typeLabel(webhook.type)}</TableCell>
                      <TableCell>
                        <Switch
                          checked={on}
                          disabled={!canAdmin}
                          aria-label={switchName(name, on)}
                          onCheckedChange={(checked) => {
                            if (!canAdmin) return;
                            void onToggle(webhook, checked);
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
                              aria-label={actionsLabel(name)}
                            >
                              <MoreHorizontal className="size-4" aria-hidden="true" />
                            </Button>
                          </DropdownMenuTrigger>
                          <DropdownMenuContent align="end">
                            {canEdit && liveTableId ? (
                              <DropdownMenuItem asChild>
                                <Link href={editHref(liveTableId, webhook.id)}>Edit</Link>
                              </DropdownMenuItem>
                            ) : null}
                            <DropdownMenuItem
                              onSelect={() => {
                                setDetailsId(webhook.id);
                                setDetailsOpen(true);
                              }}
                            >
                              Details
                            </DropdownMenuItem>
                            {hasTableName ? (
                              liveTableId ? (
                                <DropdownMenuItem asChild>
                                  <Link href={openHref(liveTableId)}>Open table</Link>
                                </DropdownMenuItem>
                              ) : (
                                <DropdownMenuItem disabled>Open table</DropdownMenuItem>
                              )
                            ) : null}
                            {canAdmin ? (
                              <DropdownMenuItem variant="destructive" onSelect={() => setDeleteTarget(webhook)}>
                                Delete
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

      <WebhookDetailsSidebar webhookId={detailsId} isOpen={detailsOpen} onClose={() => setDetailsOpen(false)} />

      <Dialog
        open={deleteTarget != null}
        onOpenChange={(open) => {
          if (!open && !deleting) setDeleteTarget(null);
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{deleteTarget ? deleteTitle(deleteTarget.type, rowName(deleteTarget)) : ""}</DialogTitle>
            <DialogDescription>{deleteTarget ? deleteBody(deleteTarget.type) : ""}</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => setDeleteTarget(null)} disabled={deleting}>
              Cancel
            </Button>
            <Button type="button" variant="destructive" onClick={() => void onDelete()} disabled={deleting}>
              Delete
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
      <TablePicker
        open={pickOpen}
        onOpenChange={setPickOpen}
        title="Pick a table for this webhook"
        onPick={(table) => router.push(`${openHref(table.id)}?guidedOpen=webhook`)}
        onOpenWorkbooks={() => router.push("/workbooks")}
      />
    </PageContainer>
  );
}
