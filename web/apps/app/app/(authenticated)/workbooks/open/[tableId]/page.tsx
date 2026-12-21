'use client';

import { clearHref } from "@/lib/gettingStarted";
import { selectActiveWorkspaceId } from "@/store/selectors";
import { useTablesApi } from "@/services/tablesApi";
import { useParams, useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { useSelector } from "react-redux";
import { TableSkeleton } from "../../[workbookId]/[tableId]/components/TableSkeleton";

export default function OpenTablePage() {
  const router = useRouter();
  const params = useParams<{ tableId: string }>();
  const tableId = params.tableId;
  const { getTable, isAuthReady } = useTablesApi();
  const workspaceId = useSelector(selectActiveWorkspaceId);

  const [isLoading, setIsLoading] = useState(true);

  useEffect(() => {
    let cancelled = false;

    async function run() {
      if (!isAuthReady) return;
      try {
        const res = await getTable(tableId);
        const workbookId = res.data.workbookId;
        if (!workbookId) {
          // Backend is expected to backfill workbookId on legacy tables,
          // but if missing, fall back to /workbooks list.
          router.replace("/workbooks");
          return;
        }
        router.replace(`/workbooks/${workbookId}/${tableId}${window.location.search}`);
      } catch (e) {
        if ((e as { status?: number })?.status === 404) clearHref(workspaceId ?? "", tableId);
        throw e;
      } finally {
        if (!cancelled) setIsLoading(false);
      }
    }

    run();
    return () => {
      cancelled = true;
    };
  }, [getTable, isAuthReady, router, tableId, workspaceId]);

  if (isLoading) {
    return (
      <div className="flex h-full min-h-0 flex-col">
        <div className="flex-1 overflow-hidden bg-background">
          <TableSkeleton />
        </div>
      </div>
    );
  }

  return null;
}
