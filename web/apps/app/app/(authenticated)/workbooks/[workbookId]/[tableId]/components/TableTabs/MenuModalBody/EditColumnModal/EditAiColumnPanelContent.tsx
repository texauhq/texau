'use client';

import { useBillingEnabled } from '@/providers/CapabilitiesProvider';

import type { AiModel, RunConditions, TableColumn } from '@/services/types';
import { useWorkspaceTablesApi } from '@/services/workspaceTablesApi';
import { Button } from '@repo/design-system/components/ui/button';
import { toast } from '@repo/design-system/components/ui/sonner';
import { Coins, Loader2 } from 'lucide-react';
import type React from 'react';
import { useEffect, useMemo, useState } from 'react';
import { RunConditionSection } from '../RunConditionSection';
import { ProcessorConfigForm } from './ProcessorConfigForm';

interface EditAiColumnPanelContentProps {
  column: TableColumn;
  tableId: string;
  onClose: () => void;
  onSuccess?: () => void;
  sampleRowData?: Record<string, unknown>;
}

/**
 * Side-panel content for editing an AI (prompt-backed processor) column — the
 * side-panel equivalent of the AI branch of the legacy EditColumnModal dialog.
 * AI columns are `processor` columns with a prompt config (no action_id), so they
 * can't use EditActionColumnPanelContent (which loads an action by id). This reuses
 * the same ProcessorConfigForm + RunConditionSection and mirrors EditColumnModal's
 * init/save logic so both entry points produce identical payloads.
 */
export const EditAiColumnPanelContent: React.FC<EditAiColumnPanelContentProps> = ({
  column,
  tableId,
  onClose,
  onSuccess,
  sampleRowData,
}) => {
  const billing = useBillingEnabled();
  const { updateColumn, isAuthReady, getWorkspaceTable, getAiModels } =
    useWorkspaceTablesApi();
  const [isSaving, setIsSaving] = useState(false);
  const [formData, setFormData] = useState<any>(null);
  const [allTableColumns, setAllTableColumns] = useState<TableColumn[]>([]);
  const [areColumnsLoaded, setAreColumnsLoaded] = useState(false);
  const [runConditions, setRunConditions] = useState<RunConditions | null>(null);
  const [isRunConditionsInitialized, setIsRunConditionsInitialized] =
    useState(false);
  const [validationErrors, setValidationErrors] = useState<string[]>([]);
  const [aiModels, setAiModels] = useState<AiModel[]>([]);

  // Fetch table columns (needed by the run-condition section and mapping UI).
  useEffect(() => {
    const fetchColumns = async () => {
      if (!isAuthReady || !tableId) return;
      try {
        const response = await getWorkspaceTable(tableId);
        setAllTableColumns(response.data.columns || []);
        setAreColumnsLoaded(true);
      } catch (error) {
        console.error('Failed to fetch table columns:', error);
      }
    };
    fetchColumns();
  }, [isAuthReady, tableId, getWorkspaceTable]);

  // Fetch AI models for the model picker / credit badge.
  useEffect(() => {
    const fetchModels = async () => {
      if (!isAuthReady) return;
      try {
        const response = await getAiModels();
        setAiModels(response.data || []);
      } catch (error) {
        console.error('Failed to fetch AI models:', error);
      }
    };
    fetchModels();
  }, [isAuthReady, getAiModels]);

  // Initialize form data from the column (AI branch of EditColumnModal).
  useEffect(() => {
    if (!column?.processorConfig) return;

    setIsRunConditionsInitialized(false);
    setRunConditions(null);
    setValidationErrors([]);

    // System prompts store description at the root of processorConfig and carry a
    // prompt id but no inline prompt_config; user prompts carry prompt_config.
    const isSystemPrompt = Boolean(
      (column.processorConfig.promptId ||
        column.processorConfig.prompt_id ||
        column.processorConfig.prompt_name) &&
        !column.processorConfig.prompt_config
    );

    setFormData({
      displayName: column.displayName || column.name || '',
      description: isSystemPrompt
        ? column.processorConfig.description || column.description || ''
        : column.processorConfig.prompt_config?.description ||
          column.description ||
          '',
      processorConfig: {
        action_id: column.processorConfig.action_id || column.actionId || '',
        input_mapping: column.processorConfig.input_mapping || {},
        output_mapping: column.processorConfig.output_mapping || {},
        ...(column.processorConfig.prompt_config
          ? {
              prompt_config: {
                description:
                  column.processorConfig.prompt_config.description || '',
                system_prompt:
                  column.processorConfig.prompt_config.system_prompt || '',
                user_prompt:
                  column.processorConfig.prompt_config.user_prompt || '',
                model_id: column.processorConfig.prompt_config.model_id || '',
                temperature:
                  column.processorConfig.prompt_config.temperature || '0.7',
                max_input_character:
                  column.processorConfig.prompt_config.max_input_character ||
                  1000,
                max_output_tokens:
                  column.processorConfig.prompt_config.max_output_tokens || 500,
                output_column_format:
                  column.processorConfig.prompt_config.output_column_format ||
                  'text',
                output_type:
                  column.processorConfig.prompt_config.output_type || 'text',
                use_web_search:
                  column.processorConfig.prompt_config.use_web_search ?? false,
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

    // Load existing run_conditions if present (object or JSON string).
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
          if (parsed && typeof parsed === 'object' && 'conditions' in parsed) {
            setRunConditions(parsed as RunConditions);
          }
        } catch {
          // not JSON, leave runConditions as null
        }
      }
    }
    setIsRunConditionsInitialized(true);
  }, [column]);

  const isSaveDisabled = useMemo(() => {
    if (isSaving || !formData || !formData.displayName?.trim()) return true;
    if (validationErrors.length > 0) return true;
    return false;
  }, [isSaving, formData, validationErrors.length]);

  const handleSave = async () => {
    if (!column || !isAuthReady || !tableId || !formData) return;

    setIsSaving(true);
    try {
      const isSystemPrompt = Boolean(
        (column.processorConfig?.promptId ||
          column.processorConfig?.prompt_id ||
          column.processorConfig?.prompt_name) &&
          !column.processorConfig?.prompt_config
      );

      const updatePayload: any = { displayName: formData.displayName };

      if (isSystemPrompt) {
        // System prompt: description lives at the root of processorConfig.
        updatePayload.processorConfig = {
          ...column.processorConfig,
          input_mapping: formData.processorConfig.input_mapping || {},
          output_mapping: formData.processorConfig.output_mapping || {},
          description: formData.description,
          run_settings: {
            ...column.processorConfig?.run_settings,
            auto_trigger:
              formData.processorConfig.run_settings?.auto_trigger ?? false,
            run_conditions: runConditions || { conditions: [], operator: 'and' },
          },
        };
      } else if (formData.processorConfig.prompt_config) {
        // User AI column: description lives inside prompt_config.
        updatePayload.processorConfig = {
          input_mapping: column.processorConfig?.input_mapping || {},
          output_mapping: column.processorConfig?.output_mapping || {},
          source: column.processorConfig?.source,
          prompt_config: {
            description:
              formData.processorConfig.prompt_config.description ||
              formData.description,
            system_prompt: formData.processorConfig.prompt_config.system_prompt,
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
            run_conditions: runConditions || { conditions: [], operator: 'and' },
          },
        };

        // For user-source AI columns, drop the prompt id/name so edits stick
        // locally instead of being reverted to the shared prompt template.
        if (column.processorConfig?.source === 'user') {
          delete (updatePayload.processorConfig as any).prompt_id;
          delete (updatePayload.processorConfig as any).prompt_name;
        } else {
          (updatePayload.processorConfig as any).prompt_id =
            column.processorConfig?.prompt_id || column.processorConfig?.promptId;
          (updatePayload.processorConfig as any).prompt_name =
            column.processorConfig?.prompt_name;
        }
      }

      await updateColumn(tableId, column.id, updatePayload);
      toast.success('Column updated successfully');
      onClose();
      onSuccess?.();
    } catch (error) {
      console.error('Failed to update column:', error);
      // Error is automatically toasted by API client
    } finally {
      setIsSaving(false);
    }
  };

  // Optional credit badge, mirroring EditColumnModal's title badge.
  const creditBadge = (() => {
    const modelId = formData?.processorConfig?.prompt_config?.model_id;
    if (!billing || !modelId) return null;
    const selectedModel = aiModels.find((m) => m.id === modelId);
    if (!selectedModel) return null;
    const baseCredits = selectedModel.creditCostEstimate || 0;
    const needsWebSearch =
      formData.processorConfig.prompt_config.use_web_search ?? false;
    const totalCredits = needsWebSearch ? baseCredits + 1 : baseCredits;
    return (
      <div
        className={`flex w-fit items-center gap-1 rounded-full border px-2.5 py-1 text-xs font-semibold ${
          totalCredits > 0
            ? 'border-warning/24 bg-warning/10 text-warning'
            : 'border-success/24 bg-success/10 text-success'
        }`}
      >
        <Coins className="h-3.5 w-3.5" />
        <span>{totalCredits > 0 ? `${totalCredits}/row` : 'Free'}</span>
      </div>
    );
  })();

  if (!formData) {
    return (
      <div className="flex flex-1 items-center justify-center py-12">
        <Loader2 className="h-5 w-5 animate-spin text-muted-foreground" />
      </div>
    );
  }

  return (
    <div className="flex h-full flex-col">
      <div className="min-h-0 flex-1 overflow-y-auto px-4 pb-6">
        {creditBadge && <div className="pt-3">{creditBadge}</div>}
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
      </div>
      <div className="flex items-center justify-end gap-2 border-t px-4 py-3">
        <Button variant="outline" onClick={onClose} disabled={isSaving}>
          Cancel
        </Button>
        <Button onClick={handleSave} disabled={isSaveDisabled}>
          {isSaving ? (
            <>
              <Loader2 className="mr-2 h-4 w-4 animate-spin" />
              Saving...
            </>
          ) : (
            'Save changes'
          )}
        </Button>
      </div>
    </div>
  );
};
