'use client';

import React, { useState, useMemo, useRef, useEffect } from 'react';
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@repo/design-system/components/ui/collapsible';
import { ChevronDown } from 'lucide-react';
import { FilterBuilder, type FilterCondition } from '@/components/FilterBuilder';
import type { TableColumn, RunConditions } from '@/services/types';

export interface RunConditionSectionProps {
  tableId: string;
  tableColumns: TableColumn[];
  currentColumnOrder: number;
  initialRunConditions?: RunConditions | null;
  onChange: (runConditions: RunConditions | null) => void;
  disabled?: boolean;
}

// Stable empty array reference to prevent re-renders
const EMPTY_CONDITIONS: FilterCondition[] = [];

export const RunConditionSection: React.FC<RunConditionSectionProps> = ({
  tableId,
  tableColumns,
  currentColumnOrder,
  initialRunConditions,
  onChange,
  disabled = false,
}) => {
  const [isOpen, setIsOpen] = useState(
    Boolean(initialRunConditions?.conditions?.length)
  );
  const isInitializedRef = useRef(false);

  // Reset initialization flag when initial run conditions change
  useEffect(() => {
    isInitializedRef.current = false;
  }, [initialRunConditions]);

  // Expand section when initial conditions are populated (e.g. when editing a webhook with run conditions)
  useEffect(() => {
    if (initialRunConditions?.conditions?.length) {
      setIsOpen(true);
    }
  }, [initialRunConditions]);

  // Convert RunConditions to FilterConditions format - recompute when prop changes
  const stableInitialConditions = useMemo(() => {
    if (!initialRunConditions?.conditions?.length) {
      return EMPTY_CONDITIONS;
    }
    return initialRunConditions.conditions.map((c, i) => ({
      id: String(i),
      columnId: c.columnId,
      operator: c.operator as FilterCondition['operator'],
      value: c.value,
    }));
  }, [initialRunConditions]);

  const stableInitialOperator = useMemo(() => {
    return initialRunConditions?.operator || 'and';
  }, [initialRunConditions]);

  // Filter columns to only show those with columnOrder less than current
  const availableColumns = useMemo(() => {
    return tableColumns
      .filter((col) => {
        const colOrder = col.columnOrder ?? Number.MAX_SAFE_INTEGER;
        return colOrder < currentColumnOrder;
      })
      .sort((a, b) => (a.columnOrder || 0) - (b.columnOrder || 0));
  }, [tableColumns, currentColumnOrder]);

  // Handle changes from FilterBuilder
  const handleFilterChange = (conditions: FilterCondition[], operator: 'and' | 'or') => {
    // Skip the first call from FilterBuilder's initial mount if data hasn't changed
    if (!isInitializedRef.current) {
      isInitializedRef.current = true;
      const isSameAsInitial =
        operator === stableInitialOperator &&
        conditions.length === stableInitialConditions.length &&
        conditions.every((c, i) => {
          const initial = stableInitialConditions[i];
          return (
            initial &&
            c.columnId === initial.columnId &&
            c.operator === initial.operator &&
            (c.value || '') === (initial.value || '')
          );
        });
      if (isSameAsInitial) {
        return;
      }
    }

    // If no conditions, pass null
    if (conditions.length === 0) {
      onChange(null);
      return;
    }

    // Transform FilterCondition to RunConditions format (strip the 'id' field)
    const runConditions: RunConditions = {
      conditions: conditions.map((c) => ({
        columnId: c.columnId,
        operator: c.operator,
        value: c.value || '',
      })),
      operator,
    };

    onChange(runConditions);
  };

  return (
    <div className="border border-border rounded-lg">
      <Collapsible open={isOpen} onOpenChange={setIsOpen}>
        <CollapsibleTrigger asChild>
          <button
            type="button"
            disabled={disabled}
            className="w-full flex items-center justify-between px-4 py-3 hover:bg-muted transition-colors disabled:opacity-50 disabled:cursor-not-allowed"
          >
            <h3 className="text-sm font-semibold text-foreground">Run condition</h3>
            <ChevronDown
              className={`h-4 w-4 text-muted-foreground transition-transform ${
                isOpen ? 'transform rotate-180' : ''
              }`}
            />
          </button>
        </CollapsibleTrigger>
        <CollapsibleContent>
          <div className="px-4 pt-3 pb-3">
            <p className="text-xs text-muted-foreground mb-3">
              Define conditions that must be met for this column to execute.
            </p>
            {availableColumns.length === 0 ? (
              <div className="flex items-center justify-center py-4 text-xs text-muted-foreground">
                No columns available. Columns can only reference columns that come before them.
              </div>
            ) : (
              <FilterBuilder
                columns={availableColumns}
                onChange={handleFilterChange}
                initialConditions={stableInitialConditions}
                initialOperator={stableInitialOperator}
                tableId={tableId}
                label="Filter"
              />
            )}
          </div>
        </CollapsibleContent>
      </Collapsible>
    </div>
  );
};
