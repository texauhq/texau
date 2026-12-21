"use client";

import { useSelector } from "react-redux";
import { selectActiveWorkspace } from "@/store/selectors";
import type { Workspace } from "@/store/types";

/**
 * Returns the currently active workspace from Redux (`activeWorkspaceId`),
 * or `null` until workspace state is initialized.
 */
export function useActiveWorkspace(): Workspace | null {
  return useSelector(selectActiveWorkspace);
}
