"use client";

import { Suspense } from "react";
import { TableSkeleton } from "./components/TableSkeleton";
import { WorkspaceTableTabs } from "./components/TableTabs/WorkspaceTableTabs";

export default function WorkbookTablePage() {
  return (
    <Suspense fallback={<TableSkeleton />}>
      <WorkspaceTableTabs />
    </Suspense>
  );
}

