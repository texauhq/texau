'use client';

import type { AiModel, RunConditions, TableColumn } from '@/services/types';
import { useWorkspaceTablesApi } from '@/services/workspaceTablesApi';
import { useUser } from '@/store/hooks/useUser';
import { useActiveWorkspace } from '@/hooks/useActiveWorkspace';
import { Button } from '@repo/design-system/components/ui/button';
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@repo/design-system/components/ui/dialog';
import { toast } from '@repo/design-system/components/ui/sonner';
import { Coins, Loader2 } from 'lucide-react';
import type React from 'react';
import { useEffect, useMemo, useState } from 'react';
import { RunConditionSection } from '../RunConditionSection';
import { DataSourceColumnForm } from './DataSourceColumnForm';
import { DerivedColumnForm } from './DerivedColumnForm';
import { ProcessorConfigForm } from './ProcessorConfigForm';
import { StaticColumnForm } from './StaticColumnForm';
import { WaterfallColumnForm } from './WaterfallColumnForm';
import { runJobIds } from '@/lib/runPlan';

// Helper function to check if a column is a waterfall column
// Consistent with useAgColumnDefs.tsx waterfall detection logic
const isWaterfallColumn = (column: TableColumn | null): boolean => {
  if (!column) return false;
  return (
    column.columnType === 'derived' &&
    Boolean(column.waterfallGroupId || column.waterfallGroup?.id)
  );
};

/** Returns true if any value in an output_mapping is the multi-output object format. */
function isMultiOutputMapping(
  mapping: Record<string, unknown> | undefined
): boolean {
  if (!mapping) return false;
  return Object.values(mapping).some(
    (v) => v && typeof v === 'object' && 'tableInstanceId' in (v as object)
  );
}

/** Normalize output_mapping to booleans so we always send boolean format (string UUID = was mapped → true). */
function normalizeOutputMappingToBooleans(
  mapping: Record<string, string | boolean> | undefined
): Record<string, boolean> {
  if (!mapping || typeof mapping !== 'object') return {};
  return Object.fromEntries(
    Object.entries(mapping).map(([key, value]) => [
      key,
      typeof value === 'string' ? true : Boolean(value),
    ])
  );
}

export interface EditColumnModalProps {
  isOpen: boolean;
  onClose: () => void;
  column: TableColumn | null;
  tableId: string;
  onSuccess?: () => void;
  onPollTableRows?: (
    pollInterval: number,
    targetType: string,
    targetIds: string[],
    jobId?: string | string[]
  ) => void;
  sampleRowData?: Record<string, unknown>;
}

export const EditColumnModal: React.FC<EditColumnModalProps> = ({
  isOpen,
  onClose,
  column,
  tableId,
  onSuccess,
  onPollTableRows,
  sampleRowData,
}) => {
  const { updateColumn, isAuthReady, getWorkspaceTable, runTable, getAiModels } =
    useWorkspaceTablesApi();
  const { user } = useUser();
  const activeWorkspace = useActiveWorkspace();
  const [isSaving, setIsSaving] = useState(false);
  const [formData, setFormData] = useState<any>(null);
  const [allTableColumns, setAllTableColumns] = useState<TableColumn[]>([]);
  const [areColumnsLoaded, setAreColumnsLoaded] = useState(false);
  const [runConditions, setRunConditions] = useState<RunConditions | null>(
    null
  );
  const [isRunConditionsInitialized, setIsRunConditionsInitialized] =
    useState(false);
  const [validationErrors, setValidationErrors] = useState<string[]>([]);
  const [aiModels, setAiModels] = useState<AiModel[]>([]);

  const isAiColumn = useMemo(() => {
    if (column?.columnType !== 'processor' || !column.processorConfig)
      return false;
    return Boolean(
      column.processorConfig.prompt_config ||
        column.processorConfig.promptId ||
        column.processorConfig.prompt_id ||
        column.processorConfig.prompt_name
    );
  }, [column]);

  // Fetch table columns
  useEffect(() => {
    const fetchColumns = async () => {
      if (!isAuthReady || !tableId || !isOpen) return;
      try {
        const response = await getWorkspaceTable(tableId);
        setAllTableColumns(response.data.columns || []);
        setAreColumnsLoaded(true);
      } catch (error) {
        console.error('Failed to fetch table columns:', error);
      }
    };
    fetchColumns();
  }, [isAuthReady, tableId, isOpen, getWorkspaceTable]);

  // Fetch AI models
  useEffect(() => {
    const fetchModels = async () => {
      if (!isAuthReady || !isOpen || !isAiColumn) return;
      try {
        const response = await getAiModels();
        setAiModels(response.data || []);
      } catch (error) {
        console.error('Failed to fetch AI models:', error);
      }
    };
    fetchModels();
  }, [isAuthReady, isOpen, isAiColumn, getAiModels]);

  // Initialize form data when column changes
  useEffect(() => {
    if (column) {
      // Reset run conditions initialization flag and state
      setIsRunConditionsInitialized(false);
      setRunConditions(null);
      setValidationErrors([]);

      // For waterfall columns, wait for columns to be loaded
      if (isWaterfallColumn(column)) {
        if (!areColumnsLoaded) {
          // Wait for columns to load before initializing waterfall column
          return;
        }
        // Waterfall column - find first child column
        const childColumn = allTableColumns.find(
          (col) => col.parentColumnId === column.id
        );

        if (!childColumn?.processorConfig) {
          console.error('No child column found for waterfall column');
          setFormData(null);
          return;
        }

        // const childInputMapping = childColumn.processorConfig.input_mapping || {};
        // Use waterfallGroupId from direct property or nested waterfallGroup.id
        const waterfallGroupId =
          column.waterfallGroupId || column.waterfallGroup?.id;
        setFormData({
          displayName: column.displayName || column.name || '',
          description: column.description || '',
          processorConfig: {
            // input_mapping: childInputMapping,
            run_settings: {
              ...(childColumn.processorConfig.run_settings || {}),
              auto_trigger:
                childColumn.processorConfig.run_settings?.auto_trigger ?? false,
            },
          },
          waterfallGroupId: waterfallGroupId,
        });

        // Load existing run_conditions from child column if they exist. Support object or JSON string.
        // const existingRunConditions = childColumn.processorConfig.run_settings?.run_conditions;
        const existingRunConditions =
          column.derivedConfig?.run_settings?.run_conditions;
        if (existingRunConditions) {
          if (
            typeof existingRunConditions === 'object' &&
            'conditions' in existingRunConditions
          ) {
            setRunConditions(existingRunConditions as RunConditions);
          } else if (typeof existingRunConditions === 'string') {
            try {
              const parsed = JSON.parse(existingRunConditions);
              if (
                parsed &&
                typeof parsed === 'object' &&
                'conditions' in parsed
              ) {
                setRunConditions(parsed as RunConditions);
              }
            } catch {
              // not JSON, leave runConditions as null
            }
          }
        }
        // Mark run conditions as initialized for waterfall columns
        setIsRunConditionsInitialized(true);
        return;
      }

      if (column.columnType === 'static') {
        setFormData({
          displayName: column.displayName || column.name || '',
          dataType: column.dataType || 'text',
        });
      } else if (column.columnType === 'processor' && column.processorConfig) {
        // Detect AI columns (both user prompts with prompt_config and system prompts with promptId)
        // Check both camelCase (promptId from backend) and snake_case (prompt_id used in save)
        const isAiColumn = Boolean(
          column.processorConfig.prompt_config ||
          column.processorConfig.promptId ||
          column.processorConfig.prompt_id ||
          column.processorConfig.prompt_name
        );
        // Check if it's a system prompt (has promptId but no prompt_config)
        const isSystemPrompt = Boolean(
          (column.processorConfig.promptId ||
           column.processorConfig.prompt_id ||
           column.processorConfig.prompt_name) &&
          !column.processorConfig.prompt_config
        );

        setFormData({
          displayName: column.displayName || column.name || '',
          description: isAiColumn
            ? (isSystemPrompt
                ? (column.processorConfig.description || column.description || '')
                : (column.processorConfig.prompt_config?.description || column.description || ''))
            : (column.description || ''),
          processorConfig: {
            action_id:
              column.processorConfig.action_id || column.actionId || '',
            input_mapping: column.processorConfig.input_mapping || {},
            output_mapping: column.processorConfig.output_mapping || {},
            ...(isAiColumn && column.processorConfig.prompt_config
              ? {
                prompt_config: {
                  description:
                    column.processorConfig.prompt_config.description || '',
                  system_prompt:
                    column.processorConfig.prompt_config.system_prompt || '',
                  user_prompt:
                    column.processorConfig.prompt_config.user_prompt || '',
                  model_id:
                    column.processorConfig.prompt_config.model_id || '',
                  temperature:
                    column.processorConfig.prompt_config.temperature || '0.7',
                  max_input_character:
                    column.processorConfig.prompt_config
                      .max_input_character || 1000,
                  max_output_tokens:
                    column.processorConfig.prompt_config.max_output_tokens ||
                    500,
                  output_column_format:
                    column.processorConfig.prompt_config
                      .output_column_format || 'text',
                  output_type:
                    column.processorConfig.prompt_config.output_type ||
                    'text',
                  use_web_search:
                    column.processorConfig.prompt_config.use_web_search ??
                    false,
                },
              }
              : {}),
            run_settings: {
              auto_trigger:
                column.processorConfig.run_settings?.auto_trigger ?? false,
              depends_on: column.processorConfig.run_settings?.depends_on || [],
              run_conditions:
                column.processorConfig.run_settings?.run_conditions || '',
              trigger_columns:
                column.processorConfig.run_settings?.trigger_columns || [],
            },
          },
        });

        // Load existing run_conditions if they exist. Support object or JSON string.
        const existingRunConditions =
          column.processorConfig.run_settings?.run_conditions;
        if (existingRunConditions) {
          if (
            typeof existingRunConditions === 'object' &&
            'conditions' in existingRunConditions
          ) {
            setRunConditions(existingRunConditions as RunConditions);
          } else if (typeof existingRunConditions === 'string') {
            try {
              const parsed = JSON.parse(existingRunConditions);
              if (
                parsed &&
                typeof parsed === 'object' &&
                'conditions' in parsed
              ) {
                setRunConditions(parsed as RunConditions);
              }
            } catch {
              // not JSON, leave runConditions as null
            }
          }
        }
        // Mark run conditions as initialized for processor columns
        setIsRunConditionsInitialized(true);
      } else if (column.columnType === 'derived' && column.derivedConfig) {
        setFormData({
          displayName: column.displayName || column.name || '',
          description: column.description || '',
          dataType: column.dataType || 'text',
          derivedConfig: {
            formula: column.derivedConfig.formula || '',
            run_settings: {
              auto_trigger:
                column.derivedConfig.run_settings?.auto_trigger ?? false,
              depends_on: column.derivedConfig.run_settings?.depends_on || [],
              run_conditions:
                column.derivedConfig.run_settings?.run_conditions || null,
              trigger_columns:
                column.derivedConfig.run_settings?.trigger_columns || [],
            },
          },
        });

        // Load existing run_conditions if they exist. Support object or JSON string.
        const existingRunConditions =
          column.derivedConfig?.run_settings?.run_conditions;
        if (existingRunConditions) {
          if (
            typeof existingRunConditions === 'object' &&
            'conditions' in existingRunConditions
          ) {
            setRunConditions(existingRunConditions as RunConditions);
          } else if (typeof existingRunConditions === 'string') {
            try {
              const parsed = JSON.parse(existingRunConditions);
              if (
                parsed &&
                typeof parsed === 'object' &&
                'conditions' in parsed
              ) {
                setRunConditions(parsed as RunConditions);
              }
            } catch {
              // not JSON, leave runConditions as null
            }
          }
        }
        // Mark run conditions as initialized for derived columns
        setIsRunConditionsInitialized(true);
      } else if (
        column.columnType === 'datasource' &&
        column.datasourceConfig
      ) {
        setFormData({
          displayName: column.displayName || column.name || '',
          datasourceConfig: {
            action_id:
              column.datasourceConfig?.action_id || column.actionId || '',
            input_mapping: column.datasourceConfig?.input_mapping || {},
            output_mapping: column.datasourceConfig?.output_mapping || {},
            run_settings: {
              auto_trigger:
                column.datasourceConfig?.run_settings?.auto_trigger ?? false,
              depends_on:
                column.datasourceConfig?.run_settings?.depends_on || [],
              run_conditions:
                column.datasourceConfig?.run_settings?.run_conditions || '',
              trigger_columns:
                column.datasourceConfig?.run_settings?.trigger_columns || [],
            },
          },
        });

        // Load existing run_conditions if they exist. Support object or JSON string.
        const existingRunConditions =
          column.datasourceConfig?.run_settings?.run_conditions;
        if (existingRunConditions) {
          if (
            typeof existingRunConditions === 'object' &&
            'conditions' in existingRunConditions
          ) {
            setRunConditions(existingRunConditions as RunConditions);
          } else if (typeof existingRunConditions === 'string') {
            try {
              const parsed = JSON.parse(existingRunConditions);
              if (
                parsed &&
                typeof parsed === 'object' &&
                'conditions' in parsed
              ) {
                setRunConditions(parsed as RunConditions);
              }
            } catch {
              // not JSON, leave runConditions as null
            }
          }
        }
        // Mark run conditions as initialized for datasource columns
        setIsRunConditionsInitialized(true);
      }
    }
  }, [column, allTableColumns, areColumnsLoaded]);

  const handleSave = async () => {
    if (!column || !isAuthReady || !tableId) {
      return;
    }

    setIsSaving(true);
    try {
      const updatePayload: any = {};

      if (column.columnType === 'static') {
        updatePayload.displayName = formData.displayName;
        updatePayload.dataType = formData.dataType;
      } else if (column.columnType === 'processor') {
        // Detect AI columns (both user prompts with prompt_config and system prompts with promptId)
        // Check both camelCase (promptId from backend) and snake_case (prompt_id used in save)
        const isAiColumn = Boolean(
          column.processorConfig?.prompt_config ||
          column.processorConfig?.promptId ||
          column.processorConfig?.prompt_id ||
          column.processorConfig?.prompt_name
        );
        // Check if it's a system prompt (has promptId but no prompt_config)
        const isSystemPrompt = Boolean(
          (column.processorConfig?.promptId ||
           column.processorConfig?.prompt_id ||
           column.processorConfig?.prompt_name) &&
          !column.processorConfig?.prompt_config
        );
        const hasActionId = Boolean(column.actionId);

        // Update display name
        updatePayload.displayName = formData.displayName;

        // Handle system prompts separately - description is at root level of processorConfig
        if (isSystemPrompt) {
          updatePayload.processorConfig = {
            ...column.processorConfig,
            input_mapping: formData.processorConfig.input_mapping || {},
            output_mapping: formData.processorConfig.output_mapping || {},
            description: formData.description,
            run_settings: {
              ...column.processorConfig?.run_settings,
              auto_trigger:
                formData.processorConfig.run_settings?.auto_trigger ?? false,
              run_conditions: runConditions || {
                conditions: [],
                operator: 'and',
              },
            },
          };
        } else if (isAiColumn && formData.processorConfig.prompt_config) {
          // For user AI columns, description is in prompt_config.description (already set above)
          // Update prompt_config
          updatePayload.processorConfig = {
            input_mapping: column.processorConfig.input_mapping || {},
            output_mapping: column.processorConfig.output_mapping || {},
            source: column.processorConfig.source,
            prompt_config: {
              description: formData.processorConfig.prompt_config.description || formData.description,
              system_prompt:
                formData.processorConfig.prompt_config.system_prompt,
              user_prompt: formData.processorConfig.prompt_config.user_prompt,
              model_id: formData.processorConfig.prompt_config.model_id,
              temperature: formData.processorConfig.prompt_config.temperature,
              max_input_character:
                formData.processorConfig.prompt_config.max_input_character,
              max_output_tokens:
                formData.processorConfig.prompt_config.max_output_tokens,
              output_column_format:
                formData.processorConfig.prompt_config.output_column_format,
              output_type: formData.processorConfig.prompt_config.output_type,
              use_web_search:
                formData.processorConfig.prompt_config.use_web_search ?? false,
            },
            run_settings: {
              ...column.processorConfig?.run_settings,
              auto_trigger:
                formData.processorConfig.run_settings?.auto_trigger ?? false,
              run_conditions: runConditions || {
                conditions: [],
                operator: 'and',
              },
            },
          };

          // Remove prompt_id and prompt_name for user-source AI columns to allow local overrides
          // This prevents the backend from reverting changes to the original prompt template values
          if (column.processorConfig?.source === 'user') {
            delete (updatePayload.processorConfig as any).prompt_id;
            delete (updatePayload.processorConfig as any).prompt_name;
          } else {
            // For system prompts, keep the prompt_id (handle both camelCase and snake_case)
            (updatePayload.processorConfig as any).prompt_id = column.processorConfig.prompt_id || column.processorConfig.promptId;
            (updatePayload.processorConfig as any).prompt_name = column.processorConfig.prompt_name;
          }
        } else {
          // For action columns and regular processors, handle here
          // For regular processors, description is at root level
          if (!isAiColumn) {
            updatePayload.description = formData.description;
          }

          // For action columns, include output_mapping; for regular processors, update input_mapping
          if (hasActionId) {
            const currentOutputMapping = formData.processorConfig.output_mapping || {};
            const multiOutput = isMultiOutputMapping(currentOutputMapping);

            // For multi-output columns, preserve { columnId, tableInstanceId } object format.
            // For regular action columns, normalize to boolean format.
            const outputMappingPayload = multiOutput
              ? currentOutputMapping
              : normalizeOutputMappingToBooleans(currentOutputMapping as Record<string, string | boolean>);

            updatePayload.processorConfig = {
              ...column.processorConfig,
              input_mapping: Object.fromEntries(
                Object.entries(formData.processorConfig.input_mapping).filter(
                  ([, value]) => value !== ''
                )
              ),
              output_mapping: outputMappingPayload,
              run_settings: {
                ...column.processorConfig.run_settings,
                auto_trigger:
                  formData.processorConfig.run_settings?.auto_trigger ?? false,
                run_conditions: runConditions || {
                  conditions: [],
                  operator: 'and',
                },
              },
            };
          } else {
            // Only update input_mapping for regular processors, preserve everything else from original
            updatePayload.processorConfig = {
              ...column.processorConfig,
              input_mapping: formData.processorConfig.input_mapping,
              run_settings: {
                ...column.processorConfig.run_settings,
                auto_trigger:
                  formData.processorConfig.run_settings?.auto_trigger ?? false,
                run_conditions: runConditions || {
                  conditions: [],
                  operator: 'and',
                },
              },
            };
          }
        }
      } else if (isWaterfallColumn(column)) {
        // Waterfall column update
        updatePayload.derivedConfig = {
          input_mapping: formData.processorConfig.input_mapping,
          run_settings: {
            ...formData.processorConfig.run_settings,
            run_conditions: runConditions ?? {
              conditions: [],
              operator: 'and',
            },
          },
        };
        // Use waterfallGroupId from formData (which was initialized from column.waterfallGroupId || column.waterfallGroup?.id)
        updatePayload.waterfallGroupId = formData.waterfallGroupId;
      } else if (column.columnType === 'derived') {
        updatePayload.displayName = formData.displayName;
        updatePayload.description = formData.description;
        updatePayload.dataType = formData.dataType;
        updatePayload.derivedConfig = {
          ...column.derivedConfig,
          formula: formData.derivedConfig.formula,
          run_settings: {
            ...column.derivedConfig.run_settings,
            auto_trigger:
              formData.derivedConfig.run_settings?.auto_trigger ?? false,
            run_conditions: runConditions || null,
          },
        };
      } else if (column.columnType === 'datasource') {
        // Always send boolean format for output_mapping (normalize in case form had UUIDs from backend)
        const datasourceOutputMapping = formData.datasourceConfig.output_mapping || {};
        const datasourceMultiOutput = isMultiOutputMapping(datasourceOutputMapping);
        const outputMappingPayload = datasourceMultiOutput
          ? datasourceOutputMapping
          : normalizeOutputMappingToBooleans(datasourceOutputMapping as Record<string, string | boolean>);
        updatePayload.displayName = formData.displayName;
        updatePayload.datasourceConfig = {
          ...column.datasourceConfig,
          input_mapping: formData.datasourceConfig.input_mapping,
          output_mapping: outputMappingPayload,
          run_settings: {
            ...column.datasourceConfig.run_settings,
            auto_trigger:
              formData.datasourceConfig.run_settings?.auto_trigger ?? false,
            run_conditions: runConditions || {
              conditions: [],
              operator: 'and',
            },
          },
        };
      }

      await updateColumn(tableId, column.id, updatePayload);
      toast.success('Column updated successfully');

      if (
        column.columnType === 'datasource' &&
        onPollTableRows &&
        activeWorkspace?.orgId &&
        user?.id
      ) {
        try {
          const runData = {
            organizationId: activeWorkspace.orgId,
            userId: user.id,
            targetType: 'column',
            columnIds: [column.id],
            jobType: 'table_execution',
          };
          const runResponse = await runTable(tableId, runData);
          // A run over many rows is one job per batch; the column runs until all end.
          const jobIds = runJobIds(runResponse);
          if (jobIds.length > 0) {
            onPollTableRows(2000, 'jobColumn', [column.id], jobIds);
            toast.success(
              `Running column: ${column.displayName || column.name}...`
            );
          }
        } catch (runError: unknown) {
          console.error('Failed to run column:', runError);
          toast.error('Failed to run column. Column was updated.');
        }
      }

      onClose();
      if (onSuccess) {
        onSuccess();
      }
    } catch (error: any) {
      console.error('Failed to update column:', error);
      // Error is automatically toasted by API client
    } finally {
      setIsSaving(false);
    }
  };

  // Compute column type flags before any conditional returns
  const isStatic = column?.columnType === 'static';
  const isProcessor = column?.columnType === 'processor';
  const isDerived = column?.columnType === 'derived';
  const isWaterfallColumnValue = column ? isWaterfallColumn(column) : false;
  const isDatasource = column?.columnType === 'datasource';

  const saveIssue = !formData
    ? 'Loading the column settings…'
    : !formData.displayName?.trim()
      ? 'Enter a column name.'
      : (isProcessor || isDerived || isDatasource || isWaterfallColumnValue)
        ? validationErrors[0]
        : undefined;
  const isSaveDisabled = isSaving || Boolean(saveIssue);

  // Early return after all hooks have been called
  if (!column) {
    return null;
  }

  return (
    <Dialog open={isOpen} onOpenChange={onClose}>
      <DialogContent className="flex max-h-[min(90dvh,var(--dialog-available-height))] flex-col overflow-hidden sm:max-w-[800px]">
        <DialogHeader>
          <DialogTitle>
            <div className="flex items-center gap-3">
              <span>Edit column: {column.displayName || column.name}</span>
              {(() => {
                if (!isAiColumn || !formData?.processorConfig?.prompt_config)
                  return null;
                const modelId = formData.processorConfig.prompt_config.model_id;
                const selectedModel = aiModels.find((m) => m.id === modelId);
                if (!selectedModel) return null;

                const baseCredits = selectedModel.creditCostEstimate || 0;
                const needsWebSearch =
                  formData.processorConfig.prompt_config.use_web_search ??
                  false;
                const totalCredits = needsWebSearch
                  ? baseCredits + 1
                  : baseCredits;

                return (
                  <div
                    className={`flex items-center gap-1 rounded-full border px-2.5 py-1 text-xs font-semibold ${
                      totalCredits > 0
                        ? 'border-warning/24 bg-warning/10 text-warning'
                        : 'border-success/24 bg-success/10 text-success'
                    }`}
                  >
                    <Coins className="h-3.5 w-3.5" />
                    <span>
                      {totalCredits > 0 ? `${totalCredits}/row` : 'Free'}
                    </span>
                  </div>
                );
              })()}
            </div>
          </DialogTitle>
        </DialogHeader>

        <div className="flex-1 overflow-y-auto px-1 pb-8">
          {isStatic && formData && column && (
            <StaticColumnForm
              formData={formData}
              onChange={setFormData}
              column={column}
              tableId={tableId}
            />
          )}
          {isProcessor && formData && (
            <>
              <ProcessorConfigForm
                formData={formData}
                onChange={setFormData}
                column={column}
                tableId={tableId}
                onValidationErrorsChange={setValidationErrors}
                sampleRowData={sampleRowData}
                aiModels={aiModels}
              />
              {areColumnsLoaded && isRunConditionsInitialized && (
                <div className="mt-4">
                  <RunConditionSection
                    key={`run-condition-${column.id}`}
                    tableId={tableId}
                    tableColumns={allTableColumns}
                    currentColumnOrder={column.columnOrder || 0}
                    initialRunConditions={runConditions}
                    onChange={setRunConditions}
                  />
                </div>
              )}
            </>
          )}
          {isWaterfallColumnValue &&
            formData &&
            areColumnsLoaded &&
            isRunConditionsInitialized && (
              <WaterfallColumnForm
                formData={formData}
                onChange={setFormData}
                column={column}
                tableId={tableId}
                tableColumns={allTableColumns}
                initialRunConditions={runConditions}
                onRunConditionsChange={setRunConditions}
                onValidationErrorsChange={setValidationErrors}
              />
            )}
          {isDerived && !isWaterfallColumnValue && formData && (
            <>
              <DerivedColumnForm
                formData={formData}
                onChange={setFormData}
                column={column}
                tableId={tableId}
                onValidationErrorsChange={setValidationErrors}
              />
              {areColumnsLoaded && isRunConditionsInitialized && (
                <div className="mt-4">
                  <RunConditionSection
                    key={`run-condition-${column.id}`}
                    tableId={tableId}
                    tableColumns={allTableColumns}
                    currentColumnOrder={column.columnOrder || 0}
                    initialRunConditions={runConditions}
                    onChange={setRunConditions}
                  />
                </div>
              )}
            </>
          )}
          {isDatasource && formData && (
            <>
              <DataSourceColumnForm
                formData={formData}
                onFormDataChange={setFormData}
                column={column}
                tableId={tableId}
                onValidationErrorsChange={setValidationErrors}
              />
              {areColumnsLoaded && isRunConditionsInitialized && (
                <div className="mt-4">
                  <RunConditionSection
                    key={`run-condition-${column.id}`}
                    tableId={tableId}
                    tableColumns={allTableColumns}
                    currentColumnOrder={column.columnOrder || 0}
                    initialRunConditions={runConditions}
                    onChange={setRunConditions}
                  />
                </div>
              )}
            </>
          )}
        </div>

        {saveIssue && <p id="column-save-issue" className="text-sm text-muted-foreground">{saveIssue}</p>}
        <DialogFooter>
          <Button variant="outline" onClick={onClose} disabled={isSaving}>
            Cancel
          </Button>
          <Button
            onClick={handleSave}
            disabled={isSaveDisabled}
            aria-describedby={saveIssue ? "column-save-issue" : undefined}
          >
            {isSaving ? (
              <>
                <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                Saving...
              </>
            ) : (
              'Save changes'
            )}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
};
