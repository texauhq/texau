'use client';

import type { TableColumn } from '@/services/types';
import { Button } from '@repo/design-system/components/ui/button';
import { Input } from '@repo/design-system/components/ui/input';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@repo/design-system/components/ui/select';
import { ChevronDown, Plus, Trash2 } from 'lucide-react';
import React, { useEffect, useState } from 'react';
import { HierarchicalAutoComplete } from '@repo/design-system/components/ui/HierarchicalAutoComplete';

export type ConditionOperator =
  | 'is'
  | 'is_not'
  | 'contains'
  | 'not_contains'
  | 'starts_with'
  | 'ends_with'
  | 'is_empty'
  | 'is_not_empty'
  | 'is_any_of'
  | 'is_none_of'
  | 'greater_than'
  | 'less_than'
  | 'greater_or_equal'
  | 'less_or_equal'
  | 'between'
  | 'when'
  | 'before'
  | 'after'
  | 'failed';

export interface FilterCondition {
  id: string;
  columnId: string;
  operator: ConditionOperator;
  value?: string;
  values?: string[];
  /** Part of the one OR group (quick or saved view); every other rule is ANDed with that group. */
  orGroup?: boolean;
}

type OperatorOption = { value: ConditionOperator; label: string };

/** Operators for text/string columns (also the default for unknown types). */
const TEXT_OPERATORS: OperatorOption[] = [
  { value: 'is', label: 'equal to' },
  { value: 'is_not', label: 'not equal to' },
  { value: 'contains', label: 'contains' },
  { value: 'is_any_of', label: 'is any of' },
  { value: 'not_contains', label: 'does not contain' },
  { value: 'is_none_of', label: 'is none of' },
  { value: 'is_empty', label: 'is empty' },
  { value: 'is_not_empty', label: 'is not empty' },
];

/** Operators for numeric columns. */
const NUMBER_OPERATORS: OperatorOption[] = [
  { value: 'is', label: 'equal to' },
  { value: 'is_not', label: 'not equal to' },
  { value: 'greater_than', label: 'greater than' },
  { value: 'greater_or_equal', label: 'greater or equal to' },
  { value: 'less_than', label: 'less than' },
  { value: 'less_or_equal', label: 'less or equal to' },
  { value: 'is_empty', label: 'is empty' },
  { value: 'is_not_empty', label: 'is not empty' },
];

/** Operators for date columns (same comparison set as numbers). */
const DATE_OPERATORS: OperatorOption[] = NUMBER_OPERATORS;

/** Operators for boolean columns — value is chosen via a True/False selector. */
const BOOLEAN_OPERATORS: OperatorOption[] = [
  { value: 'is', label: 'equal to' },
  { value: 'is_not', label: 'not equal to' },
  { value: 'is_empty', label: 'is empty' },
  { value: 'is_not_empty', label: 'is not empty' },
];

/** Operators that don't take a value (the value input is hidden). */
export const NO_VALUE_OPERATORS = new Set<ConditionOperator>(['is_empty', 'is_not_empty', 'failed']);

/** Operators that accept a comma-separated list of values. */
export const MULTI_VALUE_OPERATORS = new Set<ConditionOperator>(['is_any_of', 'is_none_of']);

export function FilterValues({ condition, onChange }: {
  condition: FilterCondition;
  onChange: (patch: Partial<FilterCondition>) => void;
}) {
  const [fields, setFields] = useState(() =>
    condition.values?.length ? condition.values : condition.value?.split(',') ?? ['']
  );

  function updateFields(next: string[]) {
    setFields(next.length > 0 ? next : ['']);
    onChange({ value: undefined, values: next.map((part) => part.trim()).filter(Boolean) });
  }

  return (
    <div className="flex min-w-0 flex-1 items-start gap-1">
      <div className="min-w-0 flex-1 space-y-1">
        {fields.map((field, index) => (
          <div className="flex items-center gap-1" key={index}>
            <Input
              aria-label={`Value ${index + 1}`}
              placeholder="Comma-separated values"
              inputClassName="h-8"
              value={field}
              onChange={(event) => {
                const next = [...fields];
                next.splice(index, 1, ...event.target.value.split(','));
                updateFields(next);
              }}
              onPaste={(event) => {
                const pasted = event.clipboardData.getData('text');
                if (!/[,\r\n\t]/.test(pasted)) return;
                event.preventDefault();
                const next = [...fields];
                next.splice(index, 1, ...pasted.split(/[,\r\n\t]+/).filter((part) => part.trim()));
                updateFields(next);
              }}
            />
            {fields.length > 1 && (
              <Button type="button" size="icon" variant="ghost" aria-label={`Remove value ${index + 1}`}
                onClick={() => updateFields(fields.filter((_, i) => i !== index))}
              >
                <Trash2 />
              </Button>
            )}
          </div>
        ))}
      </div>
      <Button type="button" size="icon" variant="ghost" aria-label="Add value" onClick={() => setFields([...fields, ''])}>
        <Plus />
      </Button>
    </div>
  );
}


/** Returns the operator options available for a column's data type. `failed` stays off every menu. */
export const operatorsFor = (dataType?: string): OperatorOption[] => {
  switch (dataType) {
    case 'number':
      return NUMBER_OPERATORS;
    case 'date':
      return DATE_OPERATORS;
    case 'boolean':
      return BOOLEAN_OPERATORS;
    default:
      return TEXT_OPERATORS;
  }
};

export interface FilterBuilderProps {
  columns: TableColumn[];
  onChange: (conditions: FilterCondition[], operator: 'and' | 'or') => void;
  initialConditions?: FilterCondition[];
  initialOperator?: 'and' | 'or';
  loading?: boolean;
  tableId?: string;
  label?: string;
  /** Pop-up use: no own title (the shell has one) and a compact empty state. */
  hideLabel?: boolean;
  className?: string;
}

export const FilterBuilder: React.FC<FilterBuilderProps> = ({
  columns,
  onChange,
  initialConditions = [],
  initialOperator = 'and',
  loading = false,
  tableId,
  label = 'Filter',
  hideLabel = false,
  className,
}) => {
  const [conditions, setConditions] = useState<FilterCondition[]>(initialConditions);
  const [filterOperator, setFilterOperator] = useState<'and' | 'or'>(initialOperator);
  const isInitialMount = React.useRef(true);

  // Fast columnId -> column lookup for resolving each condition's data type.
  const columnById = React.useMemo(
    () => new Map(columns.map((col) => [col.id, col])),
    [columns]
  );

  // Sync internal state with props when they change externally
  useEffect(() => {
    setConditions(initialConditions);
  }, [initialConditions]);

  useEffect(() => {
    setFilterOperator(initialOperator);
  }, [initialOperator]);

  // Notify parent of changes (skip initial mount)
  useEffect(() => {
    if (isInitialMount.current) {
      isInitialMount.current = false;
      return;
    }
    onChange(conditions, filterOperator);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [conditions, filterOperator]);

  const handleAddCondition = () => {
    const newCondition: FilterCondition = {
      id: Date.now().toString() + Math.random().toString(36).substring(2, 11),
      columnId: columns[0]?.id || '',
      operator: 'is',
      value: '',
    };
    setConditions([...conditions, newCondition]);
  };

  const handleDeleteCondition = (conditionId: string) => {
    setConditions(conditions.filter((c) => c.id !== conditionId));
  };

  const handleUpdateCondition = (conditionId: string, updates: Partial<FilterCondition>) => {
    setConditions(
      conditions.map((c) => (c.id === conditionId ? { ...c, ...updates } : c))
    );
  };


  return (
    <div className={className}>
      <div className="flex flex-col gap-3">
        {!hideLabel && (
          <label
            className="font-semibold text-foreground text-sm"
          >
            {label}
          </label>
        )}

        {loading && (
          <div className="flex items-center justify-center py-4">
            <span className="text-muted-foreground text-sm">
              Loading columns...
            </span>
          </div>
        )}

        {!loading && !tableId && (
          <div className="flex items-center justify-center py-4">
            <span className="text-muted-foreground text-sm">
              No table selected. Filters require a table.
            </span>
          </div>
        )}

        {!loading && tableId && columns.length === 0 && (
          <div className="flex items-center justify-center py-4">
            <span className="text-muted-foreground text-sm">
              No columns found in this table.
            </span>
          </div>
        )}

        {!loading && tableId && columns.length > 0 && (
          <div className="flex flex-col gap-4">
            {conditions.length === 0 && hideLabel ? (
              <div className="flex flex-col items-start gap-2">
                <span className="text-muted-foreground text-sm">No filters yet.</span>
                <Button type="button" variant="outline" size="sm" onClick={handleAddCondition}>
                  <Plus className="text-muted-foreground" />
                  Add filter
                </Button>
              </div>
            ) : conditions.length === 0 ? (
              <Button
                type="button"
                variant="outline"
                onClick={handleAddCondition}
                className="gap-1"
              >
                <Plus className="text-muted-foreground" />
                <span>
                  Add filter
                </span>
              </Button>
            ) : (
              <div className="flex flex-col gap-3">
                {conditions.map((condition, index) => {
                  const selectedColumn = columnById.get(condition.columnId);
                  const dataType = selectedColumn?.dataType;
                  const operatorOptions = operatorsFor(dataType);
                  const showValueInput = !NO_VALUE_OPERATORS.has(condition.operator);
                  const isBooleanColumn = dataType === 'boolean';
                  const isMultiValue = MULTI_VALUE_OPERATORS.has(condition.operator);
                  const valueInputType =
                    dataType === 'number' ? 'number' : dataType === 'date' ? 'date' : 'text';

                  return (
                  <div
                    key={condition.id}
                    className={hideLabel ? "grid grid-cols-[2.75rem_2fr_1.5fr_2fr_auto] items-center gap-2 rounded-lg border border-border p-2" : "flex flex-col gap-2 rounded-lg border border-border p-3"}
                  >
                    <div className={hideLabel ? "contents" : "flex items-center justify-between"}>
                      {index === 0 ? (
                        <span className="text-foreground text-sm">
                          Where
                        </span>
                      ) : (
                        <button
                          type="button"
                          onClick={() => {
                            const newOperator = filterOperator === 'and' ? 'or' : 'and';
                            setFilterOperator(newOperator);
                          }}
                          className="flex items-center gap-1 text-foreground text-sm hover:text-primary transition-colors"
                        >
                          <span>{filterOperator === 'or' ? 'Or' : 'And'}</span>
                          <ChevronDown className="h-3 w-3" />
                        </button>
                      )}
                      <Button
                        type="button"
                        variant="ghost"
                        size="icon-sm"
                        aria-label="Delete condition"
                        className={hideLabel ? "col-start-5 row-start-1" : undefined}
                        onClick={() => handleDeleteCondition(condition.id)}
                      >
                        <Trash2 className="h-4 w-4 text-destructive" />
                      </Button>
                    </div>
                    <HierarchicalAutoComplete
                      placeholder="Select column"
                      value={condition.columnId}
                      onChange={(value) => {
                        // When the column changes, keep the current operator only if it's still
                        // valid for the new column's data type; otherwise fall back to the first
                        // option. Clear the value since its meaning depends on the data type.
                        const nextColumn = columnById.get(value);
                        const nextOperators = operatorsFor(nextColumn?.dataType);
                        const operatorStillValid = nextOperators.some(
                          (op) => op.value === condition.operator
                        );
                        handleUpdateCondition(condition.id, {
                          columnId: value,
                          operator: operatorStillValid ? condition.operator : nextOperators[0].value,
                          // Clear both value shapes: their meaning depends on the data type/operator,
                          // and a stale `values` (from a saved multi-value filter) would otherwise leak.
                          value: '',
                          values: undefined,
                        });
                      }}
                      options={columns}
                      getDisplayName={(col: TableColumn) => col.displayName || col.columnName || col.name}
                      autoDisableProcessorsWithoutPrompt={false}
                      className="h-auto"
                    />
                    <div className={hideLabel ? "contents" : "flex items-center gap-2"}>
                      <Select
                        value={condition.operator}
                        onValueChange={(value) => {
                          const nextOperator = value as ConditionOperator;
                          // Clear whichever value shape the new operator doesn't use so stale input
                          // isn't sent: no-value operators take neither; single-value operators drop
                          // `values`; multi-value operators drop the single `value`.
                          let valueUpdates: Partial<FilterCondition>;
                          if (NO_VALUE_OPERATORS.has(nextOperator)) {
                            valueUpdates = { value: '', values: undefined };
                          } else if (MULTI_VALUE_OPERATORS.has(nextOperator)) {
                            valueUpdates = { value: '' };
                          } else {
                            valueUpdates = { values: undefined };
                          }
                          handleUpdateCondition(condition.id, {
                            operator: nextOperator,
                            ...valueUpdates,
                          });
                        }}
                      >
                        <SelectTrigger className="flex-1">
                          {condition.operator === 'failed' ? (
                            <span className="text-foreground text-sm">
                              failed
                            </span>
                          ) : (
                            <SelectValue className="text-foreground text-sm" />
                          )}
                        </SelectTrigger>
                        <SelectContent>
                          {operatorOptions.map((option) => (
                            <SelectItem key={option.value} value={option.value}>
                              <span className="text-foreground text-sm">
                                {option.label}
                              </span>
                            </SelectItem>
                          ))}
                        </SelectContent>
                      </Select>
                      {showValueInput && isBooleanColumn ? (
                        <Select
                          value={condition.value || ''}
                          onValueChange={(value) => {
                            handleUpdateCondition(condition.id, { value });
                          }}
                        >
                          <SelectTrigger className="flex-1">
                            <SelectValue
                              placeholder="Select"
                              className="text-foreground text-sm"
                            />
                          </SelectTrigger>
                          <SelectContent>
                            <SelectItem value="true">
                              <span className="text-foreground text-sm">
                                True
                              </span>
                            </SelectItem>
                            <SelectItem value="false">
                              <span className="text-foreground text-sm">
                                False
                              </span>
                            </SelectItem>
                          </SelectContent>
                        </Select>
                      ) : showValueInput && isMultiValue ? (
                        <FilterValues key={`${condition.columnId}:${condition.operator}`} condition={condition} onChange={(patch) => handleUpdateCondition(condition.id, patch)} />
                      ) : showValueInput ? (
                        <Input
                          type={valueInputType}
                          value={condition.value || ''}
                          onChange={(e) => {
                            handleUpdateCondition(condition.id, { value: e.target.value });
                          }}
                          placeholder="Enter value"
                          className="flex-1"
                        />
                      ) : null}
                    </div>
                  </div>
                  );
                })}

                <div className="flex items-start gap-2 pt-1">
                  <Button
                    type="button"
                    variant="outline"
                    size={hideLabel ? "sm" : undefined}
                    onClick={handleAddCondition}
                    className="gap-1"
                  >
                    <Plus className="text-muted-foreground" />
                    <span>
                      Add condition
                    </span>
                  </Button>
                </div>
              </div>
            )}
          </div>
        )}
      </div>
    </div>
  );
};
