import React, { useCallback, useEffect, useRef, useState } from 'react';
import { Input } from '@repo/design-system/components/ui/input';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@repo/design-system/components/ui/select';
import { DynamicSelect, type DynamicSelectOption } from '@repo/design-system/components/ui/dynamic-select';
import { MultiSelect } from '@repo/design-system/components/ui/multi-select';
import { parseMultiSelectValue, serializeMultiSelectValue } from '@/lib/multiSelectValue';
import { Button } from '@repo/design-system/components/ui/button';
import { Plus, Trash2, X } from 'lucide-react';
import {
  type FilterClause,
  type FilterJoiner,
  MAX_FILTER_CLAUSES,
  addClause,
  isFilterModelSatisfied,
  parseFilterExpression,
  removeClauseAt,
  serializeFilterModel,
} from './filterCompound';

type Option = {
  label: string;
  value: string;
};

interface InputParameterFieldProps {
  param: any;
  value: string;
  onChange: (value: string) => void;
  /** When `param.type === 'filter'`, called whenever row completeness changes (for Save button gating). */
  onFilterValidityChange?: (paramName: string, valid: boolean) => void;
  onFetchDynamicOptions?: () => Promise<{ data: { choices: DynamicSelectOption[] } }>;
  dynamicSelectDisplayLabel?: string;
  inputId?: string;
  placeholder?: string;
  wrapperClassName?: string;
  inputClassName?: string;
  clearButtonTitle?: string;
}

const FilterClauseRow = ({
  param,
  clause,
  onClauseChange,
  showRemove,
  onRemove,
}: {
  param: any;
  clause: FilterClause;
  onClauseChange: (next: FilterClause) => void;
  showRemove: boolean;
  onRemove?: () => void;
}) => {
  const fieldOptions: Option[] = param.field ?? [];
  const operatorOptions: Option[] = param.operator ?? [];

  return (
    <div className="flex items-center gap-2 w-full min-w-0 rounded-lg border border-border bg-muted px-3 py-2">
      <Select
        value={clause.field}
        onValueChange={(nextField) => onClauseChange({ ...clause, field: nextField })}
        disabled={!fieldOptions.length}
      >
        <SelectTrigger className="w-[160px] shrink-0 bg-background border-border text-sm">
          <SelectValue placeholder={fieldOptions.length ? 'Field' : 'No fields'} />
        </SelectTrigger>
        <SelectContent>
          {fieldOptions.length ? (
            fieldOptions.map((option) => (
              <SelectItem key={option.value} value={option.value}>
                {option.label ?? option.value}
              </SelectItem>
            ))
          ) : (
            <div className="px-2 py-1.5 text-sm text-muted-foreground">No fields available</div>
          )}
        </SelectContent>
      </Select>

      <Select
        value={clause.operator}
        onValueChange={(nextOperator) => onClauseChange({ ...clause, operator: nextOperator })}
        disabled={!operatorOptions.length}
      >
        <SelectTrigger className="w-[140px] shrink-0 bg-background border-border text-sm">
          <SelectValue placeholder={operatorOptions.length ? 'Operator' : 'No operators'} />
        </SelectTrigger>
        <SelectContent>
          {operatorOptions.length ? (
            operatorOptions.map((option) => (
              <SelectItem key={option.value} value={option.value}>
                {option.label ?? option.value}
              </SelectItem>
            ))
          ) : (
            <div className="px-2 py-1.5 text-sm text-muted-foreground">No operators available</div>
          )}
        </SelectContent>
      </Select>

      <Input
        value={clause.value}
        placeholder="Enter value"
        onChange={(e) => onClauseChange({ ...clause, value: e.target.value })}
        className="flex-1 min-w-0 bg-background border-border text-sm"
      />
      {showRemove ? (
        <Button
          type="button"
          variant="ghost"
          size="sm"
          onClick={onRemove}
          className="h-7 w-7 p-0 shrink-0"
          title="Remove filter"
          aria-label="Remove filter"
        >
          <Trash2 className="h-3.5 w-3.5" aria-hidden />
        </Button>
      ) : (
        <div className="h-7 w-7 shrink-0" />
      )}
    </div>
  );
};

const MultiFilterInput = ({
  param,
  value,
  onChange,
  clearButtonNode,
  onFilterValidityChange,
}: {
  param: any;
  value: string;
  onChange: (value: string) => void;
  clearButtonNode?: React.ReactNode;
  onFilterValidityChange?: (paramName: string, valid: boolean) => void;
}) => {
  const lastEmittedRef = useRef(value);
  const [model, setModel] = useState(() => parseFilterExpression(value));

  useEffect(() => {
    if (value !== lastEmittedRef.current) {
      setModel(parseFilterExpression(value));
      lastEmittedRef.current = value;
    }
  }, [value]);

  useEffect(() => {
    const valid = isFilterModelSatisfied(model.clauses, Boolean(param.optional));
    onFilterValidityChange?.(param.name, valid);
  }, [model, param.optional, onFilterValidityChange, param.name]);

  const commit = useCallback(
    (nextClauses: FilterClause[], nextJoiners: FilterJoiner[]) => {
      setModel({ clauses: nextClauses, joiners: nextJoiners });
      const s = serializeFilterModel(nextClauses, nextJoiners);
      lastEmittedRef.current = s;
      onChange(s);
    },
    [onChange]
  );

  const { clauses, joiners } = model;

  const updateClause = useCallback(
    (index: number, next: FilterClause) => {
      const nextClauses = model.clauses.map((c, i) => (i === index ? next : c));
      commit(nextClauses, model.joiners);
    },
    [model, commit]
  );

  const updateJoiner = useCallback(
    (index: number, next: FilterJoiner) => {
      const nextJoiners = model.joiners.map((j, i) => (i === index ? next : j));
      commit(model.clauses, nextJoiners);
    },
    [model, commit]
  );

  const handleRemove = useCallback(
    (index: number) => {
      const { clauses: nc, joiners: nj } = removeClauseAt(model.clauses, model.joiners, index);
      commit(nc, nj);
    },
    [model, commit]
  );

  const handleAdd = useCallback(() => {
    const { clauses: nc, joiners: nj } = addClause(model.clauses, model.joiners);
    commit(nc, nj);
  }, [model, commit]);

  const canAddMore = clauses.length < MAX_FILTER_CLAUSES;

  return (
    <div className="flex flex-col gap-0 w-full min-w-0">
      {clauses.map((clause, index) => (
        <React.Fragment key={index}>
          {index > 0 && (
            <div className="flex items-center gap-3 py-1.5 px-1">
              <div className="flex-1 h-px bg-border" />
              <Select
                value={joiners[index - 1] ?? 'and'}
                onValueChange={(v) => updateJoiner(index - 1, v as FilterJoiner)}
              >
                <SelectTrigger className="h-7 w-[76px] text-xs font-semibold border-border bg-card shadow-none rounded-md px-3">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="and">AND</SelectItem>
                  <SelectItem value="or">OR</SelectItem>
                </SelectContent>
              </Select>
              <div className="flex-1 h-px bg-border" />
            </div>
          )}
          <FilterClauseRow
            param={param}
            clause={clause}
            onClauseChange={(next) => updateClause(index, next)}
            showRemove={clauses.length > 1}
            onRemove={() => handleRemove(index)}
          />
        </React.Fragment>
      ))}
      <div className="flex flex-wrap items-center gap-2 pt-3">
        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={handleAdd}
          disabled={!canAddMore}
          className="h-8 gap-1.5 border-border text-sm"
        >
          <Plus className="h-3.5 w-3.5" />
          Add filter
        </Button>
        {clearButtonNode}
        {!canAddMore && <span className="text-xs text-muted-foreground">Maximum {MAX_FILTER_CLAUSES} filters</span>}
      </div>
    </div>
  );
};

export const InputParameterField: React.FC<InputParameterFieldProps> = ({
  param,
  value,
  onChange,
  onFilterValidityChange,
  onFetchDynamicOptions,
  dynamicSelectDisplayLabel,
  inputId,
  placeholder,
  wrapperClassName = 'flex flex-1 items-center gap-2',
  inputClassName = 'flex-1',
  clearButtonTitle = 'Clear',
}) => {
  const showClearButton = Boolean(value);

  const renderClearButton = () => (
    <Button
      type="button"
      variant="outline"
      size="sm"
      onClick={() => onChange('')}
      className="h-9 w-9 p-0 border-border shrink-0"
      title={clearButtonTitle}
    >
      <X className="h-4 w-4 text-muted-foreground" />
    </Button>
  );

  if (param?.type === 'filter') {
    return (
      <MultiFilterInput
        param={param}
        value={value}
        onChange={onChange}
        clearButtonNode={null}
        onFilterValidityChange={onFilterValidityChange}
      />
    );
  }

  if (param?.type === 'multi_select') {
    const selectedValues = parseMultiSelectValue(value);
    const options: Option[] = (param?.choices ?? []).map((choice: Option) => ({
      value: choice.value,
      label: choice.label ?? choice.value,
    }));

    return (
      <div className={wrapperClassName}>
        <MultiSelect
          options={options}
          value={selectedValues}
          onChange={(next) => onChange(serializeMultiSelectValue(next))}
          placeholder={placeholder ?? 'Select options'}
          className="flex-1 min-w-0 rounded-md border border-border bg-background px-3 py-2"
        />
        {showClearButton && renderClearButton()}
      </div>
    );
  }

  if (param?.type === 'select') {
    return (
      <div className={wrapperClassName}>
        <Select
          value={value}
          onValueChange={onChange}
          disabled={!param?.choices?.length}
        >
          <SelectTrigger className="flex-1">
            <SelectValue placeholder={param?.choices?.length ? 'Select option' : 'No options available'} />
          </SelectTrigger>
          <SelectContent>
            {param?.choices?.length ? (
              param.choices.map((choice: Option) => (
                <SelectItem key={choice.value} value={choice.value}>
                  {choice.label ?? choice.value}
                </SelectItem>
              ))
            ) : (
              <div className="px-2 py-1.5 text-sm text-muted-foreground">No options available</div>
            )}
          </SelectContent>
        </Select>
      </div>
    );
  }

  if (param?.type === 'dynamic_select' && param?.selectConfig) {
    if (!onFetchDynamicOptions) {
      return (
        <div className={wrapperClassName}>
          <Input
            id={inputId}
            value={value}
            onChange={(e) => onChange(e.target.value)}
            placeholder={placeholder}
            className={inputClassName}
          />
          {showClearButton && renderClearButton()}
        </div>
      );
    }

    return (
      <div className={wrapperClassName}>
        <DynamicSelect
          fetchOptions={onFetchDynamicOptions}
          value={value}
          onValueChange={onChange}
          placeholder="Select option"
          size="default"
          className="flex-1"
          displayLabel={dynamicSelectDisplayLabel}
        />
        {showClearButton && renderClearButton()}
      </div>
    );
  }

  return (
    <div className={wrapperClassName}>
      <Input
        id={inputId}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        placeholder={placeholder}
        className={inputClassName}
      />
      {showClearButton && renderClearButton()}
    </div>
  );
};
