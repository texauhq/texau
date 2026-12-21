"use client";

import { clearHref } from "@/lib/gettingStarted";
import { selectActiveWorkspaceId } from "@/store/selectors";
import { showBacklog } from "@/lib/backlog";
import { useV3 } from "@/providers/V3Provider";
import { useTablesApi } from "@/services/tablesApi";
import { Button } from "@repo/design-system/components/ui/button";
import Link from "next/link";
import { PageContainer } from "../../components/v3/PageContainer";
import { WorkbookCover } from "./v3/WorkbookCover";
import { useWorkbooksApi } from "@/services/workbooksApi";
import { setActiveWorkbook } from "@/store/slices/workbookSlice";
import { Loader2 } from "lucide-react";
import { useParams, useRouter, useSearchParams } from "next/navigation";
import { useEffect, useState } from "react";
import { useDispatch, useSelector } from "react-redux";

function WorkbookPage() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const dispatch = useDispatch();
  const workspaceId = useSelector(selectActiveWorkspaceId);
  const params = useParams<{ workbookId: string }>();
  const workbookId = params.workbookId;
  // In Guided Setup mode the workbook has no table yet — the (blocking) panel in the layout
  // creates it. Don't redirect or bounce; just render so the panel is visible.
  const isGuided = searchParams.get("guided") === "1";

  const { getWorkbook, isAuthReady } = useWorkbooksApi();
  const { getTables } = useTablesApi();
  const [state, setState] = useState<"loading" | "ready" | "missing" | "failed">("loading");
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    if (isGuided) {
      dispatch(setActiveWorkbook(workbookId));
      setState("ready");
      return;
    }

    let cancelled = false;
    setState("loading");

    async function run() {
      if (!isAuthReady) return;
      try {
        // Verify the workbook exists (handles 404) and list its tables without the
        // includeTables flag, which would provision a default table on the backend.
        await getWorkbook(workbookId, { skipNotFoundToast: true });
        if (cancelled) return;
        dispatch(setActiveWorkbook(workbookId));
        const res = await getTables({ workbookId, sortBy: "createdAt", sortOrder: "asc" });
        if (cancelled) return;
        const firstTableId = res.data?.[0]?.id;
        if (firstTableId) {
          router.replace(`/workbooks/${workbookId}/${firstTableId}`);
        }
        setState("ready");
        // No tables: the workbook's setup was never completed (abandoned). Stay here and
        // render nothing — the layout resumes the blocking Guided Setup panel.
      } catch (e: unknown) {
        if (cancelled) return;
        const err = e as { status?: number };
        if (err?.status === 404) {
          clearHref(workspaceId ?? "", workbookId);
          setState("missing");
          return;
        }
        setState("failed");
      }
    }

    run();
    return () => {
      cancelled = true;
    };
  }, [attempt, dispatch, getWorkbook, getTables, isGuided, isAuthReady, router, workbookId, workspaceId]);

  if (isGuided) return null;
  if (state === "loading") {
    return (
      <div role="status" className="flex flex-1 items-center justify-center gap-2 text-sm text-muted-foreground">
        <Loader2 className="size-5 motion-safe:animate-spin" aria-hidden="true" />
        Loading workbook…
      </div>
    );
  }
  if (state === "missing" || state === "failed") {
    return (
      <PageContainer title={state === "missing" ? "Workbook not found" : "Workbook could not load"}>
        <div className="flex flex-wrap gap-2">
          {state === "failed" ? <Button onClick={() => setAttempt((n) => n + 1)}>Retry</Button> : null}
          <Button variant="outline" asChild><Link href="/workbooks">Go to workbooks</Link></Button>
        </div>
      </PageContainer>
    );
  }

  // router.replace() has already been called — null prevents a flash before navigation completes
  return null;
}

export default function WorkbookRoute() {
  const v3 = useV3();
  if (v3 && showBacklog) {
    return <WorkbookCover />;
  }
  return <WorkbookPage />;
}

