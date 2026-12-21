'use client';

import React, { useState, useEffect, useMemo, useCallback, useRef } from 'react';
import { Label } from '@repo/design-system/components/ui/label';
import { Input } from '@repo/design-system/components/ui/input';
import { useWorkspaceTablesApi } from '@/services/workspaceTablesApi';
import { useActionChoicesWithAccount } from './useActionChoicesWithAccount';
import type { TableColumn, Action, ActionOutputParameter } from '@/services/types';
import { Info, Loader2, Lock, Trash2, Plus, Minus, Search } from 'lucide-react';
import { InputParameterField } from '../InputParameterField';
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from '@repo/design-system/components/ui/tooltip';
import { Switch } from '@repo/design-system/components/ui/switch';
import { toast } from '@repo/design-system/components/ui/sonner';

interface DataSourceColumnFormProps {
  formData: {
    displayName: string;
    datasourceConfig: {
      input_mapping: Record<string, string>;
      input_mapping_labels?: Record<string, string>;
      output_mapping: Record<string, boolean | { columnId: string; tableInstanceId: string }>;
      run_settings: {
        auto_trigger: boolean;
        depends_on: string[];
        run_conditions: string;
        trigger_columns: string[];
      };
    };
  };
  onFormDataChange: (data: any) => void;
  column: TableColumn;
  tableColumns?: TableColumn[];
  tableId: string;
  onValidationErrorsChange?: (errors: string[]) => void;
}

export const DataSourceColumnForm: React.FC<DataSourceColumnFormProps> = ({
  formData,
  onFormDataChange,
  column,
  tableId,
  onValidationErrorsChange,
}) => {
  const { getWorkspaceTable, getAction, createColumn, isAuthReady } = useWorkspaceTablesApi();
  const [tableColumns, setTableColumns] = useState<TableColumn[]>([]);
  const [isLoadingColumns, setIsLoadingColumns] = useState(false);
  const [actionData, setActionData] = useState<Action | null>(null);
  const [isLoadingAction, setIsLoadingAction] = useState(false);
  const [actionError, setActionError] = useState<string | null>(null);
  const [filterValidityByParam, setFilterValidityByParam] = useState<Record<string, boolean>>({});
  const initializedActionIdRef = useRef<string | null>(null);
  const initialOutputMappingRef = useRef<Record<string, boolean> | null>(null);
  const initializedOptionalParamsForActionRef = useRef<string | null>(null);

  // Optional input params panel state
  const [activeOptionalParams, setActiveOptionalParams] = useState<string[]>([]);
  const [isOptionalInputPanelOpen, setIsOptionalInputPanelOpen] = useState(false);
  const [isOutputPanelOpen, setIsOutputPanelOpen] = useState(false);
  const [outputSearchQuery, setOutputSearchQuery] = useState('');

  // Multi-output target table state
  const [targetTableName, setTargetTableName] = useState<string | null>(null);
  const [isCreatingOutput, setIsCreatingOutput] = useState(false);

  const hasActionId = Boolean(column.actionId);

  const isMultiOutputFormat = useMemo(() => {
    const mapping = column.datasourceConfig?.output_mapping || {};
    return Object.values(mapping).some(
      (v) => v && typeof v === 'object' && 'tableInstanceId' in (v as object)
    );
  }, [column.datasourceConfig?.output_mapping]);

  const multiOutputTargetTableId = useMemo(() => {
    if (!isMultiOutputFormat) return null;
    const mapping = column.datasourceConfig?.output_mapping || {};
    for (const v of Object.values(mapping)) {
      if (v && typeof v === 'object' && 'tableInstanceId' in (v as object)) {
        return (v as { tableInstanceId: string }).tableInstanceId;
      }
    }
    return null;
  }, [isMultiOutputFormat, column.datasourceConfig?.output_mapping]);

  useEffect(() => {
    if (!multiOutputTargetTableId || !isAuthReady) return;
    getWorkspaceTable(multiOutputTargetTableId)
      .then((resp) => setTargetTableName(resp.data.name || 'Target Table'))
      .catch(() => setTargetTableName('Target Table'));
  }, [multiOutputTargetTableId, isAuthReady, getWorkspaceTable]);

  const parseSchema = useCallback((schema: any): ActionOutputParameter[] => {
    if (Array.isArray(schema)) return schema;
    if (typeof schema === 'string') {
      try {
        const parsed = JSON.parse(schema);
        return Array.isArray(parsed) ? parsed : [];
      } catch {
        return [];
      }
    }
    return [];
  }, []);

  useEffect(() => {
    const fetchAction = async () => {
      if (!isAuthReady || !tableId || !column.actionId) {
        return;
      }

      try {
        setIsLoadingAction(true);
        setActionError(null);
        const response = await getAction(column.actionId, tableId);

        const actionDataFromApi = (response as any)?.data || response;

        const parsedAction = {
          ...actionDataFromApi,
          outputParameterSchema: parseSchema(actionDataFromApi.outputParameterSchema),
          inputParameterSchema: parseSchema(actionDataFromApi.inputParameterSchema),
        };

        setActionData(parsedAction);
      } catch (error) {
        console.error('Error fetching action:', error);
        setActionError(error instanceof Error ? error.message : 'Failed to fetch action details');
      } finally {
        setIsLoadingAction(false);
      }
    };

    fetchAction();
  }, [isAuthReady, tableId, column.actionId, getAction, parseSchema]);

  useEffect(() => {
    setFilterValidityByParam({});
  }, [actionData?.id]);

  useEffect(() => {
    const fetchColumns = async () => {
      if (!isAuthReady || !tableId) return;

      try {
        setIsLoadingColumns(true);
        const response = await getWorkspaceTable(tableId);
        setTableColumns(response.data.columns || []);
      } catch (error) {
        console.error('Error fetching table columns:', error);
      } finally {
        setIsLoadingColumns(false);
      }
    };

    fetchColumns();
  }, [isAuthReady, tableId, getWorkspaceTable]);

  useEffect(() => {
    if (!hasActionId || !actionData?.outputParameterSchema || !actionData.id) {
      return;
    }

    if (initializedActionIdRef.current === actionData.id) {
      return;
    }

    const outputSchema = actionData.outputParameterSchema;
    const currentMapping = formData.datasourceConfig.output_mapping || {};

    const isObjectValue = (v: unknown): v is { columnId: string; tableInstanceId: string } =>
      !!v && typeof v === 'object' && 'tableInstanceId' in (v as object);

    if (isMultiOutputFormat) {
      const initialMapping: Record<string, boolean> = {};
      outputSchema.forEach((output: ActionOutputParameter) => {
        if (output && output.name) {
          const v = currentMapping[output.name];
          initialMapping[output.name] = isObjectValue(v) || v === true;
        }
      });
      initialOutputMappingRef.current = initialMapping;
      initializedActionIdRef.current = actionData.id;
      return;
    }

    const newMapping: Record<string, boolean> = {};
    let needsInitialization = false;

    outputSchema.forEach((output: ActionOutputParameter) => {
      if (output && output.name) {
        const currentValue = currentMapping[output.name];

        if (typeof currentValue === 'string') {
          newMapping[output.name] = true;
          needsInitialization = true;
        } else if (currentValue === true) {
          newMapping[output.name] = true;
        } else if (currentValue === false) {
          newMapping[output.name] = false;
        } else {
          newMapping[output.name] = false;
          needsInitialization = true;
        }
      }
    });

    if (needsInitialization) {
      onFormDataChange({
        ...formData,
        datasourceConfig: {
          ...formData.datasourceConfig,
          output_mapping: newMapping,
        },
      });
      initialOutputMappingRef.current = { ...newMapping };
    } else {
      const currentInitialMapping: Record<string, boolean> = {};
      outputSchema.forEach((output: ActionOutputParameter) => {
        if (output && output.name) {
          const currentValue = currentMapping[output.name];
          currentInitialMapping[output.name] = currentValue === true;
        }
      });
      initialOutputMappingRef.current = currentInitialMapping;
    }

    initializedActionIdRef.current = actionData.id;
  }, [hasActionId, actionData?.id, actionData?.outputParameterSchema, formData, onFormDataChange, isMultiOutputFormat]);

  const outputCategories = useMemo(() => {
    if (!hasActionId || !actionData?.outputParameterSchema || !initialOutputMappingRef.current) {
      return {
        alreadyMapped: [],
        newlySelected: [],
        unselected: [],
      };
    }

    const currentMapping = formData.datasourceConfig.output_mapping || {};
    const initialMapping = initialOutputMappingRef.current;

    const alreadyMapped: ActionOutputParameter[] = [];
    const newlySelected: ActionOutputParameter[] = [];
    const unselected: ActionOutputParameter[] = [];

    actionData.outputParameterSchema.forEach((output: ActionOutputParameter) => {
      if (!output || !output.name) return;

      const outputName = output.name;
      const wasInitiallyMapped = initialMapping[outputName] === true;
      const currentValue = currentMapping[outputName];
      const isCurrentlyMapped =
        currentValue === true ||
        (typeof currentValue === 'string' && (currentValue as string).length > 0) ||
        (!!currentValue && typeof currentValue === 'object' && 'tableInstanceId' in (currentValue as object));

      if (wasInitiallyMapped) {
        alreadyMapped.push(output);
      } else if (isCurrentlyMapped) {
        newlySelected.push(output);
      } else {
        unselected.push(output);
      }
    });

    return { alreadyMapped, newlySelected, unselected };
  }, [hasActionId, actionData?.outputParameterSchema, formData.datasourceConfig.output_mapping]);

  const handleFilterParamValidity = useCallback((paramName: string, valid: boolean) => {
    setFilterValidityByParam((prev) => {
      if (prev[paramName] === valid) return prev;
      return { ...prev, [paramName]: valid };
    });
  }, []);

  const inputMappingValidationErrors = useMemo(() => {
    if (!actionData?.inputParameterSchema?.length) return [];
    const inputSchema = actionData.inputParameterSchema as any[];
    const mapping = formData.datasourceConfig.input_mapping || {};
    const errors: string[] = [];
    inputSchema.forEach((input: any) => {
      if (input && input.name && !input.optional) {
        const value = mapping[input.name];
        const trimmed = typeof value === 'string' ? value.trim() : '';
        if (!trimmed) {
          errors.push(`Required field: ${input.displayName || input.name}`);
        }
      }
      if (input?.type === 'filter' && filterValidityByParam[input.name] !== true) {
        errors.push(`Complete all filter rows for ${input.displayName || input.name}`);
      }
    });
    return errors;
  }, [actionData?.inputParameterSchema, formData.datasourceConfig.input_mapping, filterValidityByParam]);

  useEffect(() => {
    onValidationErrorsChange?.(inputMappingValidationErrors);
  }, [inputMappingValidationErrors, onValidationErrorsChange]);

  // Seed activeOptionalParams with any optional params that already have saved values
  useEffect(() => {
    if (!actionData?.id || !actionData?.inputParameterSchema?.length) return;
    if (initializedOptionalParamsForActionRef.current === actionData.id) return;
    initializedOptionalParamsForActionRef.current = actionData.id;
    const mapping = formData.datasourceConfig.input_mapping || {};
    const prefilledOptional = (actionData.inputParameterSchema as any[])
      .filter((p: any) => p.optional && mapping[p.name])
      .map((p: any) => p.name);
    if (prefilledOptional.length > 0) {
      setActiveOptionalParams(prev => [...new Set([...prev, ...prefilledOptional])]);
    }
  }, [actionData?.id, actionData?.inputParameterSchema, formData.datasourceConfig.input_mapping]);

  const handleDisplayNameChange = (value: string) => {
    onFormDataChange({
      ...formData,
      displayName: value,
    });
  };

  const updateInputMapping = (key: string, value: string) => {
    const newInputMapping = {
      ...formData.datasourceConfig.input_mapping,
      [key]: value,
    };
    onFormDataChange({
      ...formData,
      datasourceConfig: {
        ...formData.datasourceConfig,
        input_mapping: Object.fromEntries(
          Object.entries(newInputMapping).filter(([, value]) => value !== '')
        ),
      },
    });
  };

  const updateOutputMapping = (outputName: string, enabled: boolean) => {
    const currentMapping = formData.datasourceConfig.output_mapping || {};
    const initialMapping = initialOutputMappingRef.current || {};
    const wasInitiallyMapped = initialMapping[outputName] === true;

    if (wasInitiallyMapped) {
      return;
    }

    // Multi-output format: preserve object-valued entries, just delete the specific key
    if (isMultiOutputFormat && !enabled) {
      const newOutputMapping = { ...currentMapping };
      delete (newOutputMapping as any)[outputName];
      onFormDataChange({
        ...formData,
        datasourceConfig: {
          ...formData.datasourceConfig,
          output_mapping: newOutputMapping,
        },
      });
      return;
    }

    const newOutputMapping: Record<string, boolean> = {};
    Object.entries(currentMapping).forEach(([k, value]) => {
      if (typeof value === 'boolean') {
        newOutputMapping[k] = value;
      } else if (typeof value === 'string') {
        newOutputMapping[k] = true;
      }
    });

    if (actionData?.outputParameterSchema) {
      actionData.outputParameterSchema.forEach((output: ActionOutputParameter) => {
        if (output && output.name) {
          if (initialMapping[output.name] === true) {
            newOutputMapping[output.name] = true;
          } else if (output.name === outputName) {
            newOutputMapping[outputName] = enabled;
          } else if (newOutputMapping[output.name] === undefined) {
            newOutputMapping[output.name] = false;
          }
        }
      });
    } else {
      newOutputMapping[outputName] = enabled;
    }

    onFormDataChange({
      ...formData,
      datasourceConfig: {
        ...formData.datasourceConfig,
        output_mapping: newOutputMapping,
      },
    });
  };

  const addOptionalParam = (paramName: string) => {
    setActiveOptionalParams(prev => prev.includes(paramName) ? prev : [...prev, paramName]);
  };

  const removeOptionalParam = (paramName: string) => {
    setActiveOptionalParams(prev => prev.filter(p => p !== paramName));
    updateInputMapping(paramName, '');
  };

  const handleAddMultiOutputColumn = async (output: ActionOutputParameter) => {
    if (!multiOutputTargetTableId) return;
    setIsCreatingOutput(true);
    try {
      const colResp = await createColumn(multiOutputTargetTableId, {
        displayName: output.displayName || output.name,
        columnType: 'static',
        dataType: String((output as any).type || '').toLowerCase() === 'array' ? 'json' : 'text',
      } as any);
      onFormDataChange({
        ...formData,
        datasourceConfig: {
          ...formData.datasourceConfig,
          output_mapping: {
            ...formData.datasourceConfig.output_mapping,
            [output.name]: { columnId: colResp.data.id, tableInstanceId: multiOutputTargetTableId },
          },
        },
      });
      if (outputCategories.unselected.length === 1) setIsOutputPanelOpen(false);
    } catch {
      toast.error('Failed to create output column in target table');
    } finally {
      setIsCreatingOutput(false);
    }
  };

  const inputParamsFromSchema = hasActionId && actionData?.inputParameterSchema?.length
    ? (actionData.inputParameterSchema as any[])
    : null;

  const requiredInputParams = inputParamsFromSchema?.filter((p: any) => !p.optional) ?? [];
  const optionalInputParams = inputParamsFromSchema?.filter((p: any) => p.optional) ?? [];
  const shownOptionalParams = optionalInputParams.filter((p: any) => activeOptionalParams.includes(p.name));
  const hiddenOptionalParams = optionalInputParams.filter((p: any) => !activeOptionalParams.includes(p.name));

  const fetchActionChoicesWithAccount = useActionChoicesWithAccount(
    actionData?.id,
    actionData?.packageId,
    column?.accountId,
  );

  const renderInputField = (input: any, isOptionalRow?: boolean) => (
    <div key={input.name || input.displayName} className={isOptionalRow ? 'flex items-start gap-1.5' : ''}>
      <div className={isOptionalRow ? 'flex-1 min-w-0' : ''}>
        <div className="flex items-center gap-1.5 mb-1">
          <label className="text-xs text-muted-foreground">
            {input.displayName || input.name || 'Input'}
            {!input.optional && <span className="text-destructive ml-0.5">*</span>}
          </label>
        </div>
        <InputParameterField
          key={input.type === "dynamic_select" ? `${actionData?.id ?? ""}:${column?.accountId ?? ""}` : undefined}
          param={input}
          value={formData.datasourceConfig.input_mapping?.[input.name] ?? ''}
          onChange={(value) => updateInputMapping(input.name, value)}
          onFetchDynamicOptions={() => fetchActionChoicesWithAccount(input.name)}
          onFilterValidityChange={handleFilterParamValidity}
          dynamicSelectDisplayLabel={formData.datasourceConfig.input_mapping_labels?.[input.name]}
          inputId={`input-${input.name}`}
          placeholder={input.description ? String(input.description) : `Enter ${input.displayName || input.name}`}
          wrapperClassName="flex items-center gap-1.5"
          inputClassName="w-full"
          clearButtonTitle={input.type === 'filter' ? 'Clear all filters' : 'Clear selection'}
        />
        {input.description && (
          <p className="text-xs text-muted-foreground mt-0.5">{input.description}</p>
        )}
      </div>
      {isOptionalRow && (
        <button
          type="button"
          onClick={() => removeOptionalParam(input.name)}
          className="mt-5 h-9 w-9 flex items-center justify-center rounded border border-border text-muted-foreground hover:text-destructive hover:border-destructive/24 hover:bg-destructive/10 shrink-0 transition-colors"
          title="Remove field"
          aria-label="Remove field"
        >
          <Trash2 className="h-4 w-4" />
        </button>
      )}
    </div>
  );

  if (isLoadingColumns || (hasActionId && isLoadingAction)) {
    return (
      <div className="flex items-center justify-center py-8">
        <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
        <span className="ml-2 text-sm text-muted-foreground">Loading...</span>
      </div>
    );
  }

  return (
    <div className="space-y-6 py-4">
      {/* Display Name */}
      <div className="space-y-2">
        <div className="flex items-center gap-2">
          <Label htmlFor="displayName">Display name</Label>
          <TooltipProvider>
            <Tooltip>
              <TooltipTrigger asChild>
                <Info className="h-4 w-4 text-primary cursor-help" />
              </TooltipTrigger>
              <TooltipContent>
                <p>The name shown in the table header.</p>
              </TooltipContent>
            </Tooltip>
          </TooltipProvider>
        </div>
        <Input
          id="displayName"
          value={formData.displayName}
          onChange={(e) => handleDisplayNameChange(e.target.value)}
          placeholder="Enter display name"
        />
      </div>

      {/* Input Configuration */}
      <div className="space-y-4">
        <div className="flex items-center gap-2">
          <h3 className="text-sm font-semibold">Input Configuration</h3>
          <TooltipProvider>
            <Tooltip>
              <TooltipTrigger asChild>
                <Info className="h-4 w-4 text-primary cursor-help" />
              </TooltipTrigger>
              <TooltipContent>
                <p>Configure the input parameters for the data source action.</p>
              </TooltipContent>
            </Tooltip>
          </TooltipProvider>
        </div>
        {inputParamsFromSchema && inputParamsFromSchema.length > 0 ? (
          <div className="rounded-lg border border-border overflow-hidden">
            <div className="flex items-center justify-between px-3 py-2 bg-muted border-b border-border">
              <span className="text-sm font-medium text-foreground">Input mapping</span>
              {requiredInputParams.length > 0 && (
                <span className="text-xs text-muted-foreground">Required fields</span>
              )}
            </div>
            <div className="p-3 space-y-3">
              {requiredInputParams.map((input: any) => renderInputField(input, false))}

              {optionalInputParams.length > 0 && (requiredInputParams.length > 0 || shownOptionalParams.length > 0) && (
                <hr className="border-t border-dashed border-border" />
              )}

              {shownOptionalParams.map((input: any) => renderInputField(input, true))}

              {hiddenOptionalParams.length > 0 && (
                <button
                  onClick={() => setIsOptionalInputPanelOpen(v => !v)}
                  className="inline-flex items-center gap-1 text-xs text-primary border border-dashed border-primary/24 rounded-full px-3 py-1.5 hover:bg-accent transition-colors"
                >
                  {isOptionalInputPanelOpen
                    ? <><Minus className="h-3 w-3" />Hide fields</>
                    : <><Plus className="h-3 w-3" />Add more input fields</>
                  }
                </button>
              )}

              {isOptionalInputPanelOpen && hiddenOptionalParams.length > 0 && (
                <div className="rounded-lg border border-border bg-muted p-3 space-y-2">
                  <p className="text-xs font-medium uppercase tracking-wide text-muted-foreground">Optional fields</p>
                  <div className="flex flex-wrap gap-1.5">
                    {hiddenOptionalParams.map((input: any) => (
                      <button
                        key={input.name}
                        onClick={() => {
                          addOptionalParam(input.name);
                          if (hiddenOptionalParams.length === 1) setIsOptionalInputPanelOpen(false);
                        }}
                        className="inline-flex items-center gap-1 text-xs border border-border rounded-full px-2.5 py-1 bg-card text-muted-foreground hover:border-primary hover:text-primary hover:bg-accent transition-colors"
                      >
                        <Plus className="h-3 w-3" />
                        {input.displayName || input.name}
                      </button>
                    ))}
                  </div>
                </div>
              )}
            </div>
          </div>
        ) : Object.keys(formData.datasourceConfig.input_mapping || {}).length === 0 ? (
          <p className="text-sm text-muted-foreground">No input mappings configured</p>
        ) : (
          <div className="rounded-lg border border-border overflow-hidden">
            <div className="px-3 py-2 bg-muted border-b border-border">
              <span className="text-sm font-medium text-foreground">Input mapping</span>
            </div>
            <div className="p-3 space-y-3">
              {Object.entries(formData.datasourceConfig.input_mapping || {}).map(([fieldName, value]) => (
                <div key={fieldName}>
                  <div className="flex items-center gap-1.5 mb-1">
                    <label className="text-xs text-muted-foreground">
                      {fieldName.split('_').map((w) => w.charAt(0).toUpperCase() + w.slice(1)).join(' ')}
                    </label>
                  </div>
                  <div className="flex items-center gap-1.5">
                    <Input
                      id={`input-fallback-${fieldName}`}
                      value={value}
                      onChange={(e) => updateInputMapping(fieldName, e.target.value)}
                      placeholder={`Enter ${fieldName}`}
                      className="flex-1"
                    />
                    {value && (
                      <button
                        type="button"
                        onClick={() => updateInputMapping(fieldName, '')}
                        className="h-9 w-9 flex items-center justify-center rounded border border-border text-muted-foreground hover:text-destructive hover:border-destructive/24 hover:bg-destructive/10 shrink-0 transition-colors"
                        title="Clear"
                        aria-label="Clear"
                      >
                        <Trash2 className="h-4 w-4" />
                      </button>
                    )}
                  </div>
                </div>
              ))}
            </div>
          </div>
        )}
      </div>

      {/* Output Mapping */}
      <div className="space-y-4">
        <div className="flex items-center gap-2">
          <h3 className="text-sm font-semibold">Output Mapping</h3>
          <TooltipProvider>
            <Tooltip>
              <TooltipTrigger asChild>
                <Info className="h-4 w-4 text-primary cursor-help" />
              </TooltipTrigger>
              <TooltipContent>
                {hasActionId ? (
                  <p>Select which output fields from the action should be enabled. Mapped outputs (saved) are locked. New selections appear in the editable section below.</p>
                ) : (
                  <p>Select which output fields to include in your table.</p>
                )}
              </TooltipContent>
            </Tooltip>
          </TooltipProvider>
        </div>

        {hasActionId ? (
          <>
            {actionError ? (
              <div className="p-3 bg-destructive/10 border border-destructive/24 rounded-md">
                <p className="text-sm text-destructive">{actionError}</p>
                <p className="text-xs text-destructive mt-1">Falling back to view-only mode.</p>
              </div>
            ) : actionData?.outputParameterSchema && actionData.outputParameterSchema.length > 0 ? (
              <div className="rounded-lg border border-border overflow-hidden">
                <div className="flex items-center justify-between px-3 py-2 bg-muted border-b border-border">
                  <span className="text-sm font-medium text-foreground">Output columns</span>
                  <span className="text-xs text-muted-foreground">
                    {outputCategories.alreadyMapped.length + outputCategories.newlySelected.length} column
                    {(outputCategories.alreadyMapped.length + outputCategories.newlySelected.length) !== 1 ? 's' : ''}
                  </span>
                </div>
                <div className="p-3 space-y-3">
                  {isMultiOutputFormat && (
                    <div className="flex items-center gap-2 rounded-md border border-primary/24 bg-accent px-3 py-2">
                      <Info className="h-3.5 w-3.5 text-primary shrink-0" />
                      <span className="text-xs text-primary">
                        Output columns are mapped to table:{' '}
                        <span className="font-semibold">{targetTableName ?? 'Loading…'}</span>
                      </span>
                    </div>
                  )}

                  {(outputCategories.alreadyMapped.length > 0 || outputCategories.newlySelected.length > 0) && (
                    <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
                      {outputCategories.alreadyMapped.map((output: ActionOutputParameter) => {
                        if (!output || !output.name) return null;
                        return (
                          <div
                            key={output.name}
                            className="flex items-center justify-between gap-2 rounded-lg border border-primary/24 bg-accent px-3 py-2"
                          >
                            <span className="text-sm text-foreground truncate">{output.displayName || output.name}</span>
                            <Lock className="h-3 w-3 text-primary shrink-0" />
                          </div>
                        );
                      })}
                      {outputCategories.newlySelected.map((output: ActionOutputParameter) => {
                        if (!output || !output.name) return null;
                        return (
                          <div
                            key={output.name}
                            className="flex items-center justify-between gap-2 rounded-lg border border-border bg-card px-3 py-2"
                          >
                            <div className="flex flex-col min-w-0">
                              <span className="text-sm text-foreground truncate">{output.displayName || output.name}</span>
                              {isMultiOutputFormat && (
                                <span className="text-xs text-primary">→ {targetTableName ?? '…'}</span>
                              )}
                            </div>
                            <button
                              type="button"
                              onClick={() => updateOutputMapping(output.name, false)}
                              className="h-5 w-5 flex items-center justify-center rounded border border-border text-muted-foreground hover:text-destructive hover:border-destructive/24 hover:bg-destructive/10 shrink-0 transition-colors"
                              title="Remove"
                              aria-label={`Remove ${output.displayName || output.name}`}
                            >
                              <Trash2 className="h-3 w-3" />
                            </button>
                          </div>
                        );
                      })}
                    </div>
                  )}

                  {outputCategories.unselected.length > 0 && (
                    <button
                      onClick={() => { setIsOutputPanelOpen(v => !v); setOutputSearchQuery(''); }}
                      disabled={isCreatingOutput}
                      className="inline-flex items-center gap-1 text-xs text-primary border border-dashed border-primary/24 rounded-full px-3 py-1.5 hover:bg-accent transition-colors disabled:opacity-50"
                    >
                      {isOutputPanelOpen
                        ? <><Minus className="h-3 w-3" />Hide fields</>
                        : <><Plus className="h-3 w-3" />Add more output fields</>
                      }
                    </button>
                  )}

                  {isOutputPanelOpen && outputCategories.unselected.length > 0 && (
                    <div className="rounded-lg border border-border bg-muted p-3 space-y-2">
                      {isMultiOutputFormat && (
                        <p className="text-xs text-primary">
                          Selecting an output will create a new column in <span className="font-semibold">{targetTableName ?? '…'}</span>
                        </p>
                      )}
                      <div className="flex items-center justify-between gap-2">
                        <p className="text-xs font-medium uppercase tracking-wide text-muted-foreground">Available outputs</p>
                        <div className="relative">
                          <Search className="absolute left-2 top-1/2 -translate-y-1/2 h-3 w-3 text-muted-foreground pointer-events-none" />
                          <input
                            type="text"
                            value={outputSearchQuery}
                            onChange={(e) => setOutputSearchQuery(e.target.value)}
                            placeholder="Search..."
                            className="h-6 pl-6 pr-2 text-xs border border-border rounded-md bg-card focus:outline-none focus:border-primary/24 w-28"
                          />
                        </div>
                      </div>
                      <div className="flex flex-wrap gap-1.5">
                        {outputCategories.unselected
                          .filter((output: ActionOutputParameter) => !outputSearchQuery || (output.displayName || output.name).toLowerCase().includes(outputSearchQuery.toLowerCase()))
                          .map((output: ActionOutputParameter) => {
                          if (!output || !output.name) return null;
                          return (
                            <button
                              key={output.name}
                              disabled={isCreatingOutput}
                              onClick={() => {
                                if (isMultiOutputFormat) {
                                  handleAddMultiOutputColumn(output);
                                } else {
                                  updateOutputMapping(output.name, true);
                                  if (outputCategories.unselected.length === 1) setIsOutputPanelOpen(false);
                                }
                              }}
                              className="inline-flex items-center gap-1 text-xs border border-border rounded-full px-2.5 py-1 bg-card text-muted-foreground hover:border-primary hover:text-primary hover:bg-accent transition-colors disabled:opacity-50 disabled:cursor-not-allowed"
                            >
                              {isCreatingOutput ? <Loader2 className="h-3 w-3 animate-spin" /> : <Plus className="h-3 w-3" />}
                              {output.displayName || output.name}
                            </button>
                          );
                        })}
                      </div>
                    </div>
                  )}
                </div>
              </div>
            ) : (
              <p className="text-sm text-muted-foreground">No output parameters available for this action.</p>
            )}
          </>
        ) : (
          <>
            {Object.keys(formData.datasourceConfig.output_mapping || {}).length === 0 ? (
              <p className="text-sm text-muted-foreground">No output mappings configured</p>
            ) : (
              <div className="rounded-lg border border-border overflow-hidden">
                <div className="px-3 py-2 bg-muted border-b border-border">
                  <span className="text-sm font-medium text-foreground">Output columns</span>
                </div>
                <div className="p-3 grid grid-cols-1 sm:grid-cols-2 gap-2">
                  {Object.entries(formData.datasourceConfig.output_mapping || {}).map(([paramName, value]) => {
                    const isChecked = value === true;
                    return (
                      <button
                        key={paramName}
                        onClick={() =>
                          onFormDataChange({
                            ...formData,
                            datasourceConfig: {
                              ...formData.datasourceConfig,
                              output_mapping: {
                                ...formData.datasourceConfig.output_mapping,
                                [paramName]: !isChecked,
                              },
                            },
                          })
                        }
                        className={`flex items-center justify-between gap-2 rounded-lg border px-3 py-2 text-left transition-colors ${
                          isChecked
                            ? 'border-primary/24 bg-accent text-foreground'
                            : 'border-border bg-card text-muted-foreground hover:border-primary/24 hover:bg-accent/50'
                        }`}
                      >
                        <span className="text-sm truncate">
                          {paramName.split('_').map((w) => w.charAt(0).toUpperCase() + w.slice(1)).join(' ')}
                        </span>
                        {isChecked && <Lock className="h-3 w-3 text-primary shrink-0" />}
                      </button>
                    );
                  })}
                </div>
              </div>
            )}
            {Object.values(formData.datasourceConfig.output_mapping || {}).filter((v) => v === true).length === 0 && (
              <p className="text-xs text-warning">Please select at least one output column</p>
            )}
          </>
        )}
      </div>

      {/* Auto trigger - before Run Conditions (in parent) */}
      <div className="mt-4 flex items-center justify-between rounded-lg border p-4">
        <div className="space-y-0.5">
          <Label htmlFor="datasource-auto-trigger" className="text-sm font-medium">
            Auto trigger
          </Label>
          <p className="text-xs text-muted-foreground">
            Enabling this ensures that any update to this column automatically triggers execution of all subsequent columns in sequence.
          </p>
        </div>
        <Switch
          id="datasource-auto-trigger"
          className="data-[state=checked]:bg-primary"
          checked={formData.datasourceConfig?.run_settings?.auto_trigger ?? false}
          onCheckedChange={(checked) =>
            onFormDataChange({
              ...formData,
              datasourceConfig: {
                ...formData.datasourceConfig,
                run_settings: {
                  ...formData.datasourceConfig.run_settings,
                  auto_trigger: checked,
                },
              },
            })
          }
        />
      </div>
    </div>
  );
};
