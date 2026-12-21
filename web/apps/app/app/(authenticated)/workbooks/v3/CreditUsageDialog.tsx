"use client";

import { getTimeAgo } from "@/app/(authenticated)/settings/utils/dateUtils";
import { useBillingApi } from "@/billing/useBillingApi";
import type { WorkbookUsageItem } from "@/billing/billingTypes";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@repo/design-system/components/ui/dialog";
import Link from "next/link";
import { useEffect, useState } from "react";

const DAY = 86_400_000;
const count = (n: number, noun: string) => `${n.toLocaleString()} ${noun}${n === 1 ? "" : "s"}`;

type State = { kind: "loading" } | { kind: "error" } | { kind: "done"; item: WorkbookUsageItem | null };

export function CreditUsageDialog({
  workspaceId,
  workbook,
  onClose,
}: {
  workspaceId: string;
  workbook: { id: string; name: string };
  onClose: () => void;
}) {
  const { getUsageByWorkbook, isAuthReady } = useBillingApi();
  const [state, setState] = useState<State>({ kind: "loading" });

  useEffect(() => {
    if (!isAuthReady) return;
    let live = true;
    const now = Date.now();
    void (async () => {
      try {
        const response = await getUsageByWorkbook(workspaceId, {
          startTime: new Date(now - 30 * DAY).toISOString(),
          endTime: new Date(now).toISOString(),
          workbookName: workbook.name,
        });
        // The name filter is a LIKE match, so pick the exact workbook by id.
        const item = response.items.find((entry) => entry.workbookId === workbook.id) ?? null;
        if (live) setState({ kind: "done", item });
      } catch {
        if (live) setState({ kind: "error" });
      }
    })();
    return () => {
      live = false;
    };
    // biome-ignore lint/correctness/useExhaustiveDependencies: getUsageByWorkbook is a new function each render in tests; isAuthReady covers its auth change
  }, [workspaceId, workbook.id, workbook.name, isAuthReady]);

  const item = state.kind === "done" ? state.item : null;
  const activity = item?.lastActivity && !Number.isNaN(new Date(item.lastActivity).getTime()) ? getTimeAgo(item.lastActivity) : null;

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Credit usage</DialogTitle>
          <DialogDescription>{workbook.name}</DialogDescription>
        </DialogHeader>
        {state.kind === "loading" ? <p className="text-muted-foreground text-sm">Loading...</p> : null}
        {state.kind === "error" ? <p className="text-destructive text-sm">Could not load usage.</p> : null}
        {state.kind === "done" && !item ? (
          <p className="text-muted-foreground text-sm">No credits used in the last 30 days.</p>
        ) : null}
        {item ? (
          <div className="flex flex-col gap-1">
            <p className="font-medium">{`${count(item.totalCredits, "credit")} in the last 30 days`}</p>
            <p className="text-muted-foreground text-sm">{count(item.eventCount, "run")}</p>
            {activity ? <p className="text-muted-foreground text-sm">{`Last activity ${activity}`}</p> : null}
          </div>
        ) : null}
        <Link href="/settings/usage" className="text-sm underline">
          View all usage
        </Link>
      </DialogContent>
    </Dialog>
  );
}
