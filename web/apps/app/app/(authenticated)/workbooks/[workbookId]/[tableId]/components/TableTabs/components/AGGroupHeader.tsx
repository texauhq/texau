/**
 * AG Grid Group Header Component
 *
 * Renders a group header above grouped columns,
 * styled to look distinct from the main table.
 */

import type { IHeaderGroupParams } from 'ag-grid-community';
import { AlertTriangle, ChevronsRight, CornerRightDown } from 'lucide-react';
import type React from 'react';
import { memo, useCallback, useEffect, useState } from 'react';
import { useV3 } from '@/providers/V3Provider';
import { Tooltip, TooltipContent, TooltipTrigger } from '@repo/design-system/components/ui/tooltip';

interface AGGroupHeaderProps extends IHeaderGroupParams {
  progress?: string;
  hasBrokenMapping?: boolean;
}

/**
 * Column group header component
 * Renders as a distinct header bar above grouped columns
 */
export const AGGroupHeader = memo((params: AGGroupHeaderProps) => {
  const v3 = useV3();
  const { displayName, api, columnGroup, hasBrokenMapping } = params;

  // Get group name from displayName prop, headerName, or column group
  const groupName = displayName ||
    columnGroup?.getProvidedColumnGroup()?.getColGroupDef()?.headerName ||
    'Group';

  // Get the provided column group for expand/collapse operations
  const providedGroup = columnGroup?.getProvidedColumnGroup();
  const groupId = providedGroup?.getGroupId();

  // Track expanded state locally so React can re-render when it changes
  const [isExpanded, setIsExpanded] = useState<boolean>(() => {
    return providedGroup?.isExpanded() ?? true;
  });

  // Listen for column group state changes from AG Grid
  useEffect(() => {
    if (!api) {
      return;
    }

    const onColumnGroupOpened = () => {
      // Re-check the expanded state when any group changes
      const currentExpanded = providedGroup?.isExpanded() ?? true;
      setIsExpanded(currentExpanded);
    };

    // Subscribe to the columnGroupOpened event
    api.addEventListener('columnGroupOpened', onColumnGroupOpened);

    // Cleanup listener on unmount
    return () => {
      api.removeEventListener('columnGroupOpened', onColumnGroupOpened);
    };
  }, [api, providedGroup]);

  // Handle expand/collapse toggle
  const handleToggle = useCallback((e: React.MouseEvent) => {
    e.stopPropagation();
    e.preventDefault();

    if (!api || !groupId) {
      return;
    }

    const newExpandedState = !isExpanded;

    // Use groupId string for more reliable operation
    api.setColumnGroupOpened(groupId, newExpandedState);
  }, [api, groupId, isExpanded]);

  return (
    <div className="relative hover:cursor-pointer flex h-full w-full items-center gap-2" onClick={handleToggle}>
      {/* Blue accent bar indicator at top - thicker for better visibility */}


      <CornerRightDown size={12} className="shrink-0 text-muted-foreground" strokeWidth={2} />

      <span
        className={`min-w-0 truncate font-medium text-xs ${v3 ? "" : "uppercase tracking-wide"}`}
        title={typeof groupName === "string" ? groupName.replace(/waterfall/gi, "").trim() : String(groupName)}
      >
        {typeof groupName === "string"
          ? groupName.replace(/waterfall/gi, "").trim()
          : groupName}
      </span>

      {hasBrokenMapping && (
        <Tooltip>
          <TooltipTrigger asChild>
            <button
              type="button"
              aria-label="Broken input mapping in waterfall child"
              onClick={(e) => e.stopPropagation()}
              className="flex size-4 shrink-0 cursor-default items-center justify-center"
            >
              <AlertTriangle className="size-4 text-destructive" />
            </button>
          </TooltipTrigger>
          <TooltipContent>
            <p>The waterfall group has broken input mapping. Edit waterfall group to remap.</p>
          </TooltipContent>
        </Tooltip>
      )}

      <button
        type="button"
        onClick={handleToggle}
        className="ml-auto shrink-0 flex items-center justify-center rounded p-1 bg-border"
        aria-label={isExpanded ? 'Collapse group' : 'Expand group'}
        aria-expanded={isExpanded}
      >
        <ChevronsRight
          size={12}
          className="text-muted-foreground transition-transform duration-200"
          style={{
            transform: isExpanded ? 'rotate(180deg)' : 'rotate(0deg)',
          }}
          strokeWidth={2}
        />
      </button>
    </div>
  );
});

AGGroupHeader.displayName = 'AGGroupHeader';