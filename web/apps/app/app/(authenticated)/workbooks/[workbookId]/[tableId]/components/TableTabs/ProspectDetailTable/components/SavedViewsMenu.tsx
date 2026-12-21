'use client';

import { useState } from "react";
import { Bookmark, ChevronDown, MoreHorizontal, Pencil, Plus, Trash2 } from "lucide-react";
import { Button } from "@repo/design-system/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@repo/design-system/components/ui/dropdown-menu";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@repo/design-system/components/ui/tooltip";
import { cn } from "@repo/design-system/lib/utils";
import type { FilterCondition } from "@/components/FilterBuilder";
import type { TableColumn, TableView } from "@/services/types";
import { quickViews } from "../toolbarLogic";
import { TOOLBAR_POPOVER_POSITION, TOOLBAR_POPOVER_SHELL, ToolbarPopoverFooter, ToolbarPopoverHeader } from "./ToolbarPopover";

export const SAVED_VIEWS_EMPTY = "No saved views yet. Apply a filter, then save it as a view.";

export interface SavedViewsMenuProps {
  views: TableView[];
  activeViewId: string | null;
  canSaveNewView: boolean;
  hasActiveFilters: boolean;
  canManageViews: boolean;
  columns: TableColumn[];
  filterConditions: FilterCondition[];
  filterOperator: 'and' | 'or';
  onApplyConditions: (conditions: FilterCondition[], operator: 'and' | 'or') => Promise<void> | void;
  onClearActiveView: () => void;
  onApply: (view: TableView) => void;
  onSaveCurrent: () => void;
  onRename: (view: TableView) => void;
  onDelete: (view: TableView) => void;
  menuOpen?: boolean;
  onMenuOpenChange?: (open: boolean) => void;
  hideTrigger?: boolean;
}

/** Why "Save current as view" is disabled, or null when it is enabled. */
export function saveViewBlockedReason(canSaveNewView: boolean, hasActiveFilters: boolean): string | null {
  if (!canSaveNewView) return "You can save up to 20 views. Delete one to save a new view.";
  if (!hasActiveFilters) return "Apply at least one filter first. A view saves the current filters and sort.";
  return null;
}

const sig = (cs: FilterCondition[]) =>
  cs.map((c) => JSON.stringify([c.columnId, c.operator, c.value ?? null, c.values ?? null, !!c.orGroup])).sort().join('|');
/** Same operator and same conditions, ignoring condition ids and order. */
const sameFilter = (a: FilterCondition[], aOp: string, b: FilterCondition[], bOp: string) =>
  aOp === bOp && sig(a) === sig(b);

export const SavedViewsMenu = ({
  views,
  activeViewId,
  canSaveNewView,
  hasActiveFilters,
  canManageViews,
  columns,
  filterConditions,
  filterOperator,
  onApplyConditions,
  onClearActiveView,
  onApply,
  onSaveCurrent,
  onRename,
  onDelete,
  menuOpen,
  onMenuOpenChange,
  hideTrigger = false,
}: SavedViewsMenuProps) => {
  const blockedReason = saveViewBlockedReason(canSaveNewView, hasActiveFilters);
  const quick = quickViews(columns);
  const [quickId, setQuickId] = useState<string | null>(null);
  // Derived: the quick view stays active only while the applied filters are still exactly its conditions.
  const activeQuick = quick.find((q) => q.id === quickId && sameFilter(q.conditions, q.operator, filterConditions, filterOperator));
  const activeSaved = views.find((v) => v.id === activeViewId);
  const label = activeSaved?.name ?? activeQuick?.label ?? 'All rows';
  const pickConditions = (id: string | null, conditions: FilterCondition[], operator: 'and' | 'or') => {
    setQuickId(id);
    onClearActiveView();
    void onApplyConditions(conditions, operator);
  };
  const saveItem = (
    <DropdownMenuItem
      disabled={blockedReason !== null}
      onSelect={onSaveCurrent}
      className="w-full text-primary focus:text-primary [&_svg]:!text-primary data-[disabled]:text-muted-foreground data-[disabled]:[&_svg]:!text-muted-foreground"
    >
      <Plus className="mr-2 h-3.5 w-3.5" />
      Save current as view
    </DropdownMenuItem>
  );
  return (
    <DropdownMenu modal={false} open={menuOpen} onOpenChange={onMenuOpenChange}>
      <DropdownMenuTrigger asChild>
        <Button variant="outline" size="sm" className={cn(hideTrigger && 'hidden')} title="Saved views">
          <Bookmark />
          <span className="max-w-[160px] truncate">{label}</span>
          <ChevronDown />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent {...TOOLBAR_POPOVER_POSITION} className={`w-80 ${TOOLBAR_POPOVER_SHELL}`}>
        <ToolbarPopoverHeader title="Views" />
        <div className="p-1">
          <DropdownMenuItem
            className="cursor-pointer"
            data-active={filterConditions.length === 0 && !activeSaved}
            onSelect={() => pickConditions(null, [], 'and')}
          >
            All rows
          </DropdownMenuItem>
          {quick.map((q) => (
            <DropdownMenuItem
              key={q.id}
              className="cursor-pointer"
              data-active={q.id === activeQuick?.id && !activeSaved}
              onSelect={() => pickConditions(q.id, q.conditions, q.operator)}
            >
              {q.label}
            </DropdownMenuItem>
          ))}
        </div>
        <DropdownMenuSeparator />
        {views.length === 0 && (
          <p className="px-3 py-3 text-sm text-muted-foreground">{SAVED_VIEWS_EMPTY}</p>
        )}
        <div className="p-1">
        {views.map((view) => (
          <div key={view.id} className="flex items-center gap-1 px-1">
            <DropdownMenuItem
              className="flex-1 cursor-pointer truncate"
              data-active={view.id === activeViewId}
              onSelect={() => { setQuickId(null); onApply(view); }}
            >
              {view.name}
            </DropdownMenuItem>
            {canManageViews && (
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-sm"
                    className="size-6"
                    aria-label={`Manage view ${view.name}`}
                    onClick={(e) => e.stopPropagation()}
                  >
                    <MoreHorizontal className="h-3.5 w-3.5 text-muted-foreground" />
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end">
                  <DropdownMenuItem onSelect={() => onRename(view)}>
                    <Pencil className="mr-2 h-3.5 w-3.5" />
                    Rename
                  </DropdownMenuItem>
                  <DropdownMenuItem
                    variant="destructive"
                    onSelect={() => onDelete(view)}
                  >
                    <Trash2 className="mr-2 h-3.5 w-3.5" />
                    Delete
                  </DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenu>
            )}
          </div>
        ))}
        </div>
        {canManageViews && (
          <ToolbarPopoverFooter className="flex-col items-stretch justify-start gap-0 p-1">
            {blockedReason ? (
              // A disabled item ignores the pointer, so the wrapper span carries the tooltip.
              <Tooltip>
                <TooltipTrigger asChild>
                  <span tabIndex={0} className="block w-full" aria-label={`Save current as view: ${blockedReason}`}>
                    {saveItem}
                  </span>
                </TooltipTrigger>
                <TooltipContent side="left" className="max-w-[220px]">
                  {blockedReason}
                </TooltipContent>
              </Tooltip>
            ) : (
              saveItem
            )}
            {blockedReason && <p className="px-2 pb-1 text-xs text-muted-foreground">{blockedReason}</p>}
          </ToolbarPopoverFooter>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  );
};
