'use client';

import { useWorkspace } from '@/hooks/useWorkspace';
import { aiLockedForPlan } from '@/billing/aiPlanLock';
import type { AiModel, PromptDetail, TableColumn } from '@/services/types';
import { useIntegrationsApi } from '@/services/integrationsApi';
import { useWorkspaceTablesApi } from '@/services/workspaceTablesApi';
import { useBillingSubscription } from '@/store/hooks/useBilling';
import { useBillingEnabled, useCapabilities } from '@/providers/CapabilitiesProvider';
import { getAvailableTableColumns } from '@/utils/tableUtils';
import { Button } from '@repo/design-system/components/ui/button';
import {
  DialogFooter,
  DialogHeader,
} from '@repo/design-system/components/ui/dialog';
import { toast } from '@repo/design-system/components/ui/sonner';
import { ArrowLeft, Loader2, Coins } from 'lucide-react';
import type React from 'react';
import { useEffect, useMemo, useState } from 'react';
import { AIColumnForm } from './AIColumnForm';
import { ConfigureOutputScreen } from './ConfigureOutputScreen';
import { SystemPromptPreview } from './SystemPromptPreview';
import { TestRunScreen } from './TestRunScreen';
import type {
  AIColumnFormData,
  ModalStep,
  OutputConfig,
  TestResult,
} from './types';
import { NoReferenceWarning } from './NoReferenceWarning';
import { getReferencedColumnIds, uuidPattern } from './triggerColumns';
import { pickDefaultModel } from './defaultModel';
import { detectContentType } from './utils';

const VAR_PATTERN = /\{\{([a-zA-Z0-9_ ]+)\}\}/g;
const UUID_PATTERN =
  /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

// Resolve {{variable_name}} placeholders to {{column-uuid}} by matching column display names
const resolveVariablesToColumnUuids = (
  prompt: string,
  columns: TableColumn[]
): string => {
  if (!prompt) {
    return prompt;
  }
  return prompt.replace(VAR_PATTERN, (match, varName) => {
    if (UUID_PATTERN.test(varName)) {
      return match;
    }
    const normalised = varName.trim().toLowerCase();
    const col = columns.find(
      (c) =>
        (c.displayName || '').toLowerCase() === normalised ||
        (c.name || '').toLowerCase() === normalised ||
        (c.columnName || '').toLowerCase() === normalised
    );
    return col ? `{{${col.id}}}` : match;
  });
};

export interface AIColumnModalProps {
  isOpen: boolean;
  onClose: () => void;
  tableId: string;
  tableColumns: TableColumn[];
  onSuccess: () => void;
  promptData?: PromptDetail | null;
  sampleRowData?: Record<string, any>;
  sampleRowId?: string;
  onBackToTemplates?: () => void;
}

function buildOutputColumnFormat(
  formData: Pick<AIColumnFormData, 'displayName' | 'outputColumnFormat' | 'outputType' | 'jsonSchema'>
): string | Record<string, unknown> {
  const isJson =
    formData.outputColumnFormat === 'json' || formData.outputType === 'json';
  if (isJson && formData.jsonSchema) {
    const schemaName =
      formData.displayName
        .trim()
        .toLowerCase()
        .replace(/[^a-z0-9_]+/g, '_')
        .replace(/^_+|_+$/g, '') || 'output';
    return {
      response_format: {
        type: 'json_schema',
        json_schema: {
          name: schemaName,
          schema: formData.jsonSchema,
        },
      },
    };
  }
  return formData.outputColumnFormat;
}

import { extractJsonSchemaFromOutputFormat } from './outputFormat';

export const AIColumnModal: React.FC<AIColumnModalProps> = ({
  isOpen,
  onClose,
  tableId,
  tableColumns,
  onSuccess,
  promptData,
  sampleRowData,
  sampleRowId,
  onBackToTemplates,
}) => {
  const {
    createColumn,
    isAuthReady,
    getAiModels,
    testAiColumn,
    generatePromptFromDescription,
    createPrompt,
    updatePrompt,
  } = useWorkspaceTablesApi();
  const { currentPlan } = useBillingSubscription();
  const billing = useBillingEnabled();
  const { aiProviders } = useCapabilities();
  const { currentWorkspace } = useWorkspace();
  const { getProviders } = useIntegrationsApi();

  // Trial, Free, Solo and Starter do not have these AI features
  const isStarterOrFree = aiLockedForPlan(billing, currentPlan);

  // Step management
  const [currentStep, setCurrentStep] = useState<ModalStep>('form');
  const [testResults, setTestResults] = useState<TestResult | null>(null);
  const [isRegenerating, setIsRegenerating] = useState(false);

  // AI Generation state
  const [isGeneratingDescription, setIsGeneratingDescription] = useState(false);
  const [hasGeneratedDescription, setHasGeneratedDescription] = useState(false);
  const [generatedPromptKey, setGeneratedPromptKey] = useState(0);

  // Web search state
  const [needsWebSearch, setNeedsWebSearch] = useState(false);

  // Form state
  const [isSaving, setIsSaving] = useState(false);
  const [isSavingPrompt, setIsSavingPrompt] = useState(false);
  const [savedPromptId, setSavedPromptId] = useState<string | null>(null);
  const [aiModels, setAiModels] = useState<AiModel[]>([]);
  const [testStatus, setTestStatus] = useState<
    'untested' | 'testing' | 'tested'
  >('untested');
  const [isFormValid, setIsFormValid] = useState(false);
  const [formData, setFormData] = useState<AIColumnFormData>({
    displayName: '',
    description: '',
    systemPrompt: '',
    userPrompt: '',
    modelId: '',
    maxOutputTokens: 500,
    temperature: '0.1',
    maxInputCharacter: 1000,
    outputColumnFormat: 'text',
    outputType: 'text',
    jsonSchema: null,
  });

  // Output configuration
  const [outputConfig, setOutputConfig] = useState<OutputConfig>({
    format: 'json',
    splitColumns: false,
    columnMappings: [],
    autoRunOnNewRows: true,
    reRunOnInputChange: false,
    singleColumnName: '',
  });

  // Track inputs from SystemPromptPreview
  const [promptTestInputs, setPromptTestInputs] = useState<
    Record<string, string>
  >({});

  // Fetch AI models
  useEffect(() => {
    let cancelled = false;
    const fetchModels = async () => {
      if (!isAuthReady || !isOpen) return;
      try {
        const response = await getAiModels();
        if (cancelled) return;
        const models = response.data || [];
        setAiModels(models);

        // Pick a default for a new column unless the user already chose one
        if (!promptData && !formData.modelId) {
          let runnable: Set<string> | null = null;
          if (!billing) {
            runnable = new Set(aiProviders);
            try {
              const res = await getProviders();
              for (const p of res.data ?? []) {
                if (p.isConnected) runnable.add(p.packageKey);
              }
            } catch {
              // fall back to env providers only
            }
          }
          if (cancelled) return;
          const gpt5Model = pickDefaultModel(models, runnable);
          if (gpt5Model) {
            setFormData((prev) =>
              prev.modelId
                ? prev
                : {
                    ...prev,
                    modelId: gpt5Model.id,
                    maxInputCharacter: gpt5Model.maxInputCharacter,
                    maxOutputTokens: gpt5Model.maxOutputTokens,
                  }
            );
          }
        }
      } catch (error) {
        console.error('Failed to fetch AI models:', error);
      }
    };
    fetchModels();
    return () => {
      cancelled = true;
    };
  }, [
    isAuthReady,
    isOpen,
    getAiModels,
    getProviders,
    billing,
    aiProviders,
    isStarterOrFree,
    promptData,
    currentPlan,
  ]);

  // Seed savedPromptId from an existing prompt when modal opens; clear it for new columns
  useEffect(() => {
    if (isOpen) {
      setSavedPromptId(promptData?.id ?? null);
    }
  }, [isOpen, promptData]);

  // Initialize form with prompt data if provided
  useEffect(() => {
    if (isOpen && promptData) {
      const hydrated = extractJsonSchemaFromOutputFormat(
        promptData.outputColumnFormat,
        promptData.outputType
      );
      setFormData({
        displayName: promptData.name ?? '',
        description: promptData.description ?? '',
        systemPrompt: promptData.systemPrompt ?? '',
        userPrompt: resolveVariablesToColumnUuids(
          promptData.userPrompt ?? '',
          tableColumns
        ),
        modelId: promptData.modelId ?? '',
        maxOutputTokens: promptData.maxOutputTokens ?? 500,
        temperature: promptData.temperature ?? '0.1',
        maxInputCharacter: promptData.maxInputCharacter ?? 1000,
        outputColumnFormat: hydrated.format,
        outputType: hydrated.jsonSchema ? 'json' : (promptData.outputType ?? 'text'),
        jsonSchema: hydrated.jsonSchema,
      });
      setPromptTestInputs({});
      setNeedsWebSearch(promptData.use_web_search ?? false);
    } else if (!isOpen) {
      // Reset form when modal closes
      setFormData({
        displayName: '',
        description: '',
        systemPrompt: '',
        userPrompt: '',
        modelId: '',
        maxOutputTokens: 500,
        temperature: '0.1',
        maxInputCharacter: 1000,
        outputColumnFormat: 'text',
        outputType: 'text',
        jsonSchema: null,
      });
      setTestStatus('untested');
      setCurrentStep('form');
      setTestResults(null);
      setOutputConfig({
        format: 'json',
        splitColumns: false,
        columnMappings: [],
        autoRunOnNewRows: true,
        reRunOnInputChange: false,
        singleColumnName: '',
      });
      setPromptTestInputs({});
      setHasGeneratedDescription(false);
      setGeneratedPromptKey(0);
      setNeedsWebSearch(false);
    }
  }, [isOpen, promptData, tableColumns]);

  // Reset test status when form data changes (except when testing)
  useEffect(() => {
    if (testStatus === 'tested') {
      setTestStatus('untested');
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [
    formData.systemPrompt,
    formData.userPrompt,
    formData.modelId,
    formData.maxInputCharacter,
    formData.maxOutputTokens,
  ]);

  // Validation - minimal validation to allow saving with partial data
  const isValid = useMemo(() => {
    // For system prompts, validate that the display name is not empty
    if (promptData?.source === 'system') {
      // Check if all required variables are mapped
      const requiredVariables = promptData.requiredVariables || [];
      const allVariablesMapped = requiredVariables.length === 0 ||
        requiredVariables.every(variableName => promptTestInputs[variableName]);

      return formData.displayName.trim().length > 0 && allVariablesMapped;
    }

    // For user prompts, only require minimal fields to enable save button
    // Allow saving even with partial data for better UX
    const selectedModel = aiModels.find((m) => m.id === formData.modelId);
    const maxTokensValid = selectedModel
      ? formData.maxOutputTokens > 0 &&
        formData.maxOutputTokens <= selectedModel.maxOutputTokens
      : formData.maxOutputTokens > 0;
    const maxInputCharsValid = selectedModel
      ? formData.maxInputCharacter > 0 &&
        formData.maxInputCharacter <= selectedModel.maxInputCharacter
      : formData.maxInputCharacter > 0;

    // Validate that displayName, modelId, userPrompt, and description are not empty
    const displayNameValid = formData.displayName.trim().length > 0;
    const modelIdValid = formData.modelId.trim().length > 0;
    const userPromptValid = formData.userPrompt.trim().length > 0;
    const descriptionValid = formData.description.trim().length > 0;

    return (
      maxTokensValid &&
      maxInputCharsValid &&
      displayNameValid &&
      modelIdValid &&
      userPromptValid &&
      descriptionValid
    );
  }, [formData, aiModels, promptData, promptTestInputs]);

  const buildValueMapping = (): Record<string, string> => {
    const columnIds = new Set(tableColumns.map((col) => col.id));
    const valueMapping: Record<string, string> = {};
    if (sampleRowData) {
      Object.entries(sampleRowData).forEach(([columnId, cell]) => {
        if (!columnIds.has(columnId)) return;
        const cellValue =
          cell && typeof cell === 'object' && 'value' in cell
            ? cell.value
            : cell;
        if (cellValue !== undefined && cellValue !== null) {
          valueMapping[columnId] = String(cellValue);
        }
      });
    }
    return valueMapping;
  };

  // Build ValueMapping for promptConfig (maps variable names to column UUIDs)
  const buildPromptValueMapping = (): Record<string, string> => {
    const valueMapping: Record<string, string> = {};

    // For system prompts, directly use promptTestInputs which has variable -> column UUID mappings
    if (promptData?.source === 'system' && promptTestInputs) {
      Object.entries(promptTestInputs).forEach(([variableName, columnId]) => {
        if (columnId && columnId.trim() !== '') {
          valueMapping[variableName] = columnId;
        }
      });
      return valueMapping;
    }

    // For user prompts, extract all {{column-uuid}} references from the userPrompt
    const userPrompt = formData.userPrompt;
    uuidPattern.lastIndex = 0;
    let match;
    const foundUuids = new Set<string>();

    while ((match = uuidPattern.exec(userPrompt)) !== null) {
      foundUuids.add(match[1]);
    }

    // For user prompts, map UUIDs directly using the column UUID as key
    foundUuids.forEach((uuid) => {
      valueMapping[uuid] = uuid;
    });

    return valueMapping;
  };

  const getTriggerIds = () =>
    promptData?.source === 'system'
      ? getReferencedColumnIds('', tableColumns, buildPromptValueMapping())
      : getReferencedColumnIds(formData.userPrompt, tableColumns);

  // Handle Description AI generation - generates both system and user prompts
  const handleGenerateFromDescription = async () => {
    if (!currentWorkspace?.id) return;
    if (!formData.description.trim()) {
      toast.error('Please enter a description first');
      return;
    }
    if (formData.description.trim().length < 10) {
      toast.error('Please enter at least 10 characters to generate prompts');
      return;
    }

    setIsGeneratingDescription(true);
    try {
      const availableColumns = getAvailableTableColumns(tableColumns).map(
        (col) => ({
          id: col.id,
          name: col.displayName || col.columnName || col.name || '',
          dataType: col.dataType || '',
          semanticType: col.dataSemanticType,
        })
      );

      const response = await generatePromptFromDescription(
        currentWorkspace.id,
        {
          description: formData.description,
          availableColumns,
          outputFormat: formData.outputType as 'json' | 'text',
          modelId: formData.modelId || undefined,
        }
      );

      // Replace variable names with actual column IDs in the user prompt
      let processedUserPrompt = response.data.userPrompt;

      // Map suggested mappings to replace {{variable_name}} with {{column_id}}
      // Preserve optional (?) status: {{var?}} -> {{columnId?}}
      response.data.suggestedMappings.forEach((mapping) => {
        // First try to match {{var?}}
        const variablePatternOptional = new RegExp(
          `\\{\\{${mapping.variableName}\\?\\}\\}`,
          'g'
        );
        // Then match {{var}}
        const variablePattern = new RegExp(
          `\\{\\{${mapping.variableName}\\}\\}`,
          'g'
        );

        // Replace optional patterns first
        processedUserPrompt = processedUserPrompt.replace(
          variablePatternOptional,
          `{{${mapping.columnId}?}}`
        );
        // Then replace required patterns
        processedUserPrompt = processedUserPrompt.replace(
          variablePattern,
          `{{${mapping.columnId}}}`
        );
      });

      // Update both system and user prompts and apply any recommended settings from the API
      setFormData((prev) => ({
        ...prev,
        systemPrompt: response.data.systemPrompt,
        userPrompt: processedUserPrompt,
        ...(response.data.temperature !== undefined && {
          temperature: response.data.temperature,
        }),
        ...(response.data.outputType && {
          outputType: response.data.outputType,
        }),
      }));
      setHasGeneratedDescription(true);

      // Force Slate editor to remount with new content
      setGeneratedPromptKey(prev => prev + 1);

      toast.success(
        `Prompts generated with ${response.data.suggestedMappings.length} column mapping(s)!`
      );
    } catch (error: any) {
      console.error('Failed to generate prompts from description:', error);
      toast.error(error?.message || 'Failed to generate prompts from description');
    } finally {
      setIsGeneratingDescription(false);
    }
  };

  const handleTest = async () => {
    // Additional validation for system prompts
    const isSystemPrompt = promptData?.source === 'system';
    // For system prompts, only require modelId (they don't have userPrompt)
    if (isSystemPrompt && !promptData?.modelId) {
      toast.error('System prompt data is incomplete: missing modelId');
      return;
    }

    // Use original userPrompt with {{variable}} patterns intact
    // For system prompts without userPrompt, use empty string
    let userPrompt = isSystemPrompt
      ? (promptData.userPrompt || '')
      : formData.userPrompt;

    // For system prompts, replace {{variable}} patterns with {{column-id}} based on mappings
    // Preserve optional (?) status: {{var?}} -> {{columnId?}}
    if (isSystemPrompt && promptTestInputs && Object.keys(promptTestInputs).length > 0) {
      Object.entries(promptTestInputs).forEach(([variableName, columnId]) => {
        if (columnId) {
          // First try to match {{var?}}
          const regexOptional = new RegExp(`\\{\\{${variableName}\\?\\}\\}`, 'g');
          // Then match {{var}}
          const regex = new RegExp(`\\{\\{${variableName}\\}\\}`, 'g');

          // Replace optional patterns first
          userPrompt = userPrompt.replace(regexOptional, `{{${columnId}?}}`);
          // Then replace required patterns
          userPrompt = userPrompt.replace(regex, `{{${columnId}}}`);
        }
      });
    }

    // Only require row data if the prompt actually references column values (including optional {{uuid?}})
    const hasColumnRefs =
      /\{\{([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})(?:\?)?\}\}/i.test(
        userPrompt
      );

    if (!isAuthReady || !tableId || (hasColumnRefs && !sampleRowId)) {
      toast.error('Missing required data for testing');
      return;
    }

    setTestStatus('testing');
    try {
      const valueMapping = buildValueMapping();

      // Check if all referenced columns have data
      if (hasColumnRefs) {
        uuidPattern.lastIndex = 0;
        let match;
        const missingColumns: string[] = [];

        while ((match = uuidPattern.exec(userPrompt)) !== null) {
          const colId = match[1];
          if (!(colId in valueMapping) || valueMapping[colId] === '') {
            // Find column name for better error message
            const column = tableColumns.find((col) => col.id === colId);
            if (column) {
              missingColumns.push(
                column.displayName || column.columnName || column.name || colId
              );
            }
          }
        }

        // If there are columns with no data, show error and don't call API
        if (missingColumns.length > 0) {
          setTestStatus('untested');
          toast.error(
            `No data found in first 10 rows for selected column(s): ${missingColumns.join(', ')}`
          );
          return;
        }
      }

      // For system prompts, transform ValueMapping to use variable names instead of column IDs
      let ValueMapping = valueMapping;
      if (isSystemPrompt && promptTestInputs && Object.keys(promptTestInputs).length > 0) {
        ValueMapping = {};
        Object.entries(promptTestInputs).forEach(([variableName, columnId]) => {
          if (columnId && valueMapping[columnId]) {
            ValueMapping[variableName] = valueMapping[columnId];
          }
        });
      }

      // Use promptData for system prompts, formData for user prompts
      const payload = isSystemPrompt
        ? {
            // For system prompts, only send minimal data with fixed userPrompt
            promptId: promptData.id,
            ValueMapping,
            modelId: promptData.modelId,
            source: 'system',
          }
        : {
            // For user prompts, send full configuration
            valueMapping,
            modelId: formData.modelId,
            systemPrompt: formData.systemPrompt,
            userPrompt: userPrompt,
            maxInputCharacter: formData.maxInputCharacter,
            maxOutputTokens: formData.maxOutputTokens,
            use_web_search: needsWebSearch,
            outputColumnFormat: buildOutputColumnFormat(formData),
            source: 'user',
          };

      const response = await testAiColumn(tableId, payload);

      // Extract content from response
      const result = response?.data?.results?.[0];
      if (!result) {
        throw new Error('Invalid response format');
      }

      const content = result.content;
      const contentType =
        typeof content === 'string' ? detectContentType(content) : 'json';

      // Store test results
      setTestResults({
        rowId: result.rowId,
        content: content,
        contentType: contentType,
        rawResponse: response,
      });

      // Only navigate to test-run step for system prompts
      // For custom AI columns, stay on the form and show results inline
      setTestStatus('tested');

      toast.success('Prompt test successful!');
    } catch (error: any) {
      console.error('Failed to test prompt:', error);
      toast.error(error?.message || 'Failed to test prompt. Please try again.');
      setTestStatus('untested');
    }
  };

  const handleRegenerate = async () => {
    if (!isAuthReady || !tableId || !sampleRowId) {
      toast.error('Missing required data for regenerating');
      return;
    }

    setIsRegenerating(true);
    try {
      // Use promptData for system prompts, formData for user prompts
      const isSystemPrompt = promptData?.source === 'system';
      const valueMapping = buildValueMapping();

      if (Object.keys(valueMapping).length === 0) {
        toast.error(
          'No data available in the sample row to regenerate with. Please add data to the table first.'
        );
        return;
      }

      // Get user prompt and replace variables for system prompts
      // For system prompts without userPrompt, use empty string
      let userPrompt = isSystemPrompt
        ? (promptData.userPrompt || '')
        : formData.userPrompt;

      // For system prompts, replace {{variable}} patterns with {{column-id}} based on mappings
      // Preserve optional (?) status: {{var?}} -> {{columnId?}}
      if (isSystemPrompt && promptTestInputs && Object.keys(promptTestInputs).length > 0) {
        Object.entries(promptTestInputs).forEach(([variableName, columnId]) => {
          if (columnId) {
            // First try to match {{var?}}
            const regexOptional = new RegExp(`\\{\\{${variableName}\\?\\}\\}`, 'g');
            // Then match {{var}}
            const regex = new RegExp(`\\{\\{${variableName}\\}\\}`, 'g');

            // Replace optional patterns first
            userPrompt = userPrompt.replace(regexOptional, `{{${columnId}?}}`);
            // Then replace required patterns
            userPrompt = userPrompt.replace(regex, `{{${columnId}}}`);
          }
        });
      }

      // For system prompts, transform ValueMapping to use variable names instead of column IDs
      let ValueMapping = valueMapping;
      if (isSystemPrompt && promptTestInputs && Object.keys(promptTestInputs).length > 0) {
        ValueMapping = {};
        Object.entries(promptTestInputs).forEach(([variableName, columnId]) => {
          if (columnId && valueMapping[columnId]) {
            ValueMapping[variableName] = valueMapping[columnId];
          }
        });
      }

      const payload = isSystemPrompt
        ? {
            // For system prompts, only send minimal data with fixed userPrompt
            promptId: promptData.id,
            ValueMapping,
            modelId: promptData.modelId,
            source: 'system',
          }
        : {
            // For user prompts, send full configuration
            valueMapping,
            modelId: formData.modelId,
            systemPrompt: formData.systemPrompt,
            userPrompt: userPrompt,
            maxInputCharacter: formData.maxInputCharacter,
            maxOutputTokens: formData.maxOutputTokens,
            use_web_search: needsWebSearch,
            outputColumnFormat: buildOutputColumnFormat(formData),
            source: 'user',
          };

      const response = await testAiColumn(tableId, payload);

      // Extract content from response
      const result = response?.data?.results?.[0];
      if (!result) {
        throw new Error('Invalid response format');
      }

      const content = result.content;
      const contentType =
        typeof content === 'string' ? detectContentType(content) : 'json';

      // Update test results
      setTestResults({
        rowId: result.rowId,
        content: content,
        contentType: contentType,
        rawResponse: response,
      });

      toast.success('Prompt regenerated successfully!');
    } catch (error: any) {
      console.error('Failed to regenerate prompt:', error);
      toast.error(
        error?.message || 'Failed to regenerate prompt. Please try again.'
      );
    } finally {
      setIsRegenerating(false);
    }
  };

  const handleSaveAndRun = async () => {
    if (!isAuthReady || !tableId) {
      return;
    }

    const isSystemPrompt = promptData?.source === 'system';

    setIsSaving(true);
    try {
      // Check if output is JSON and has column mappings configured
      const isJsonWithMappings =
        testResults?.contentType === 'json' &&
        outputConfig.splitColumns &&
        outputConfig.columnMappings.length > 0;

      // Transform column mappings into output_mapping object format (for JSON)
      const outputMapping = isJsonWithMappings
        ? outputConfig.columnMappings
            .filter((m) => m.enabled && m.targetColumnId)
            .reduce(
              (acc, mapping) => {
                if (mapping.targetColumnId) {
                  acc[mapping.jsonKey] = mapping.targetColumnId;
                }
                return acc;
              },
              {} as Record<string, string>
            )
        : {};

      // Replace {{variable}} patterns with {{column-id}} in userPrompt
      let userPrompt = isSystemPrompt
        ? promptData.userPrompt || ''
        : formData.userPrompt;

      // For system prompts, replace {{variable}} patterns with {{column-id}} based on mappings
      // Preserve optional (?) status: {{var?}} -> {{columnId?}}
      if (isSystemPrompt && userPrompt && promptTestInputs && Object.keys(promptTestInputs).length > 0) {
        Object.entries(promptTestInputs).forEach(([variableName, columnId]) => {
          if (columnId) {
            // First try to match {{var?}}
            const regexOptional = new RegExp(`\\{\\{${variableName}\\?\\}\\}`, 'g');
            // Then match {{var}}
            const regex = new RegExp(`\\{\\{${variableName}\\}\\}`, 'g');

            // Replace optional patterns first
            userPrompt = userPrompt.replace(regexOptional, `{{${columnId}?}}`);
            // Then replace required patterns
            userPrompt = userPrompt.replace(regex, `{{${columnId}}}`);
          }
        });
      }

      // Display name is editable even for system prompts; description stays the template's.
      const displayName = formData.displayName;
      const description = isSystemPrompt ? promptData.description : formData.description;
      const modelId = isSystemPrompt ? promptData.modelId : formData.modelId;
      const systemPrompt = isSystemPrompt
        ? promptData.systemPrompt || ''
        : formData.systemPrompt;
      const outputType = isSystemPrompt
        ? promptData.outputType
        : formData.outputType;
      const temperature = isSystemPrompt
        ? promptData.temperature || '0.1'
        : formData.temperature;
      const maxInputCharacter = isSystemPrompt
        ? promptData.maxInputCharacter
        : formData.maxInputCharacter;
      const maxOutputTokens = isSystemPrompt
        ? promptData.maxOutputTokens
        : formData.maxOutputTokens;

      // Resolve promptId: use savedPromptId, system prompt ID, or create new prompt
      let finalPromptId = promptData?.id;
      if (!isSystemPrompt && !savedPromptId && !finalPromptId && currentWorkspace?.id) {
        const newPrompt = await createPrompt(currentWorkspace.id, {
          name: displayName,
          description: description || '',
          modelId: modelId,
          systemPrompt: systemPrompt,
          userPrompt: userPrompt,
          outputType: outputType,
          temperature: temperature,
          maxInputCharacter: maxInputCharacter,
          maxOutputTokens: maxOutputTokens,
          outputColumnFormat: buildOutputColumnFormat(formData),
          tableId: tableId,
          use_web_search: needsWebSearch,
        });
        finalPromptId = newPrompt.id;
      } else if (savedPromptId) {
        finalPromptId = savedPromptId;
      }

      const payload = {
        displayName: outputConfig.singleColumnName || displayName,
        columnType: 'processor',
        dataType: testResults?.contentType === 'json' ? 'json' : 'text',
        ...(finalPromptId ? { promptId: finalPromptId } : {}),
        processorConfig: {
          input_mapping: isSystemPrompt ? buildPromptValueMapping() : {},
          output_mapping: outputMapping,
          run_settings: {
            auto_trigger: outputConfig.autoRunOnNewRows,
            depends_on: [],
            run_conditions: '',
            trigger_columns: outputConfig.reRunOnInputChange ? getTriggerIds() : [],
          },
          promptConfig: isSystemPrompt ? {
            // For system prompts, only send essential fields
            name: displayName,
            description: description,
            source: 'system',
          } : {
            // For user prompts, send all config fields
            name: displayName,
            description: description,
            source: 'user',
            modelId: modelId,
            userPrompt: userPrompt,
            systemPrompt: systemPrompt,
            outputColumnFormat: buildOutputColumnFormat(formData),
            outputType: outputType,
            temperature: temperature,
            maxInputCharacter: maxInputCharacter,
            maxOutputTokens: maxOutputTokens,
            use_web_search: needsWebSearch,
          },
        },
      };

      await createColumn(tableId, payload as any);
      toast.success(`AI Column '${displayName}' created successfully`);
      onClose();
      onSuccess();
    } catch (error: any) {
      console.error('Failed to create AI column:', error);
      toast.error(error?.message || 'Failed to create AI column');
    } finally {
      setIsSaving(false);
    }
  };

  const handleSavePrompt = async () => {
    if (!isAuthReady || !currentWorkspace?.id) return;

    const isSystemPrompt = promptData?.source === 'system';

    // Validate required fields with user-friendly messages
    const missingFields: string[] = [];
    if (!formData.displayName.trim()) missingFields.push('Display name');
    if (!formData.description.trim()) missingFields.push('Description');
    if (!formData.modelId.trim()) missingFields.push('AI Model');
    if (!formData.userPrompt.trim()) missingFields.push('User Prompt');
    if (missingFields.length > 0) {
      toast.error(
        `Please fill in the following required fields: ${missingFields.join(', ')}`
      );
      return;
    }

    setIsSavingPrompt(true);
    try {
      let userPrompt = isSystemPrompt
        ? promptData.userPrompt || ''
        : formData.userPrompt;

      // For system prompts, replace {{variable}} patterns with {{column-id}} based on mappings
      // Preserve optional (?) status: {{var?}} -> {{columnId?}}
      if (isSystemPrompt && userPrompt && promptTestInputs && Object.keys(promptTestInputs).length > 0) {
        Object.entries(promptTestInputs).forEach(([variableName, columnId]) => {
          if (columnId) {
            // First try to match {{var?}}
            const regexOptional = new RegExp(`\\{\\{${variableName}\\?\\}\\}`, 'g');
            // Then match {{var}}
            const regex = new RegExp(`\\{\\{${variableName}\\}\\}`, 'g');

            // Replace optional patterns first
            userPrompt = userPrompt.replace(regexOptional, `{{${columnId}?}}`);
            // Then replace required patterns
            userPrompt = userPrompt.replace(regex, `{{${columnId}}}`);
          }
        });
      }

      const name = isSystemPrompt ? promptData.name : formData.displayName;
      const description = isSystemPrompt
        ? promptData.description
        : formData.description || formData.displayName;
      const modelId = isSystemPrompt ? promptData.modelId : formData.modelId;
      const systemPrompt = isSystemPrompt
        ? promptData.systemPrompt || ''
        : formData.systemPrompt;
      const outputType = isSystemPrompt
        ? promptData.outputType
        : formData.outputType;
      const temperature = isSystemPrompt
        ? promptData.temperature || '0.1'
        : formData.temperature;
      const maxInputCharacter = isSystemPrompt
        ? promptData.maxInputCharacter
        : formData.maxInputCharacter;
      const maxOutputTokens = isSystemPrompt
        ? promptData.maxOutputTokens
        : formData.maxOutputTokens;

      const promptPayload = {
        name,
        description,
        modelId,
        userPrompt,
        systemPrompt,
        outputType,
        temperature,
        maxInputCharacter,
        maxOutputTokens,
        outputColumnFormat: buildOutputColumnFormat(formData),
        tableId,
        use_web_search: needsWebSearch,
      };

      if (savedPromptId) {
        await updatePrompt(currentWorkspace.id, savedPromptId, promptPayload);
        toast.success('Prompt updated successfully');
      } else {
        const prompt = await createPrompt(currentWorkspace.id, promptPayload);
        setSavedPromptId(prompt.id);
        toast.success('Prompt saved successfully');
      }
    } catch (error: any) {
      console.error('Failed to save prompt:', error);
      toast.error(error?.message || 'Failed to save prompt');
    } finally {
      setIsSavingPrompt(false);
    }
  };

  const handleSaveOnly = async () => {
    if (!isAuthReady || !tableId) {
      return;
    }

    const isSystemPrompt = promptData?.source === 'system';

    setIsSaving(true);
    try {
      // Replace {{variable}} patterns with {{column-id}} in userPrompt
      let userPrompt = isSystemPrompt
        ? promptData.userPrompt || ''
        : formData.userPrompt;

      // For system prompts, replace {{variable}} patterns with {{column-id}} based on mappings
      // Preserve optional (?) status: {{var?}} -> {{columnId?}}
      if (isSystemPrompt && userPrompt && promptTestInputs && Object.keys(promptTestInputs).length > 0) {
        Object.entries(promptTestInputs).forEach(([variableName, columnId]) => {
          if (columnId) {
            // First try to match {{var?}}
            const regexOptional = new RegExp(`\\{\\{${variableName}\\?\\}\\}`, 'g');
            // Then match {{var}}
            const regex = new RegExp(`\\{\\{${variableName}\\}\\}`, 'g');

            // Replace optional patterns first
            userPrompt = userPrompt.replace(regexOptional, `{{${columnId}?}}`);
            // Then replace required patterns
            userPrompt = userPrompt.replace(regex, `{{${columnId}}}`);
          }
        });
      }

      // Display name is editable even for system prompts; description stays the template's.
      const displayName = formData.displayName;
      const description = isSystemPrompt ? promptData.description : formData.description;
      const modelId = isSystemPrompt ? promptData.modelId : formData.modelId;
      const systemPrompt = isSystemPrompt
        ? promptData.systemPrompt || ''
        : formData.systemPrompt;
      const outputType = isSystemPrompt
        ? promptData.outputType
        : formData.outputType;
      const temperature = isSystemPrompt
        ? promptData.temperature || '0.1'
        : formData.temperature;
      const maxInputCharacter = isSystemPrompt
        ? promptData.maxInputCharacter
        : formData.maxInputCharacter;
      const maxOutputTokens = isSystemPrompt
        ? promptData.maxOutputTokens
        : formData.maxOutputTokens;

      // Resolve the promptId to use: user-saved prompt takes priority, then system prompt
      let resolvedPromptId =
        savedPromptId ??
        (isSystemPrompt && promptData?.id ? promptData.id : null);

      // If no prompt exists yet, create one first to ensure use_web_search is preserved
      if (!resolvedPromptId && !isSystemPrompt && currentWorkspace?.id) {
        const newPrompt = await createPrompt(currentWorkspace.id, {
          name: displayName,
          description: description || '',
          modelId: modelId,
          systemPrompt: systemPrompt,
          userPrompt: userPrompt,
          outputType: outputType,
          temperature: temperature,
          maxInputCharacter: maxInputCharacter,
          maxOutputTokens: maxOutputTokens,
          outputColumnFormat: buildOutputColumnFormat(formData),
          tableId: tableId,
          use_web_search: needsWebSearch,
        });
        resolvedPromptId = newPrompt.id;
      }

      const processorConfig: Record<string, any> = {
        input_mapping: isSystemPrompt ? buildPromptValueMapping() : {},
        output_mapping: {},
        run_settings: {
          auto_trigger: false,
          depends_on: [],
          run_conditions: '',
          trigger_columns: outputConfig.reRunOnInputChange ? getTriggerIds() : [],
        },
        promptConfig: isSystemPrompt ? {
          // For system prompts, only send essential fields
          name: displayName,
          description: description,
          source: 'system',
        } : {
          // For user prompts, send all config fields
          name: displayName,
          description: description,
          source: 'user',
          modelId: modelId,
          userPrompt: userPrompt,
          systemPrompt: systemPrompt,
          outputColumnFormat: buildOutputColumnFormat(formData),
          outputType: outputType,
          temperature: temperature,
          maxInputCharacter: maxInputCharacter,
          maxOutputTokens: maxOutputTokens,
          use_web_search: needsWebSearch,
        },
      };

      const payload = {
        displayName: displayName,
        columnType: 'processor',
        dataType: 'text',
        ...(resolvedPromptId ? { promptId: resolvedPromptId } : {}),
        processorConfig,
      };

      await createColumn(tableId, payload as any);
      toast.success(`AI Column '${displayName}' saved successfully`);
      onSuccess();
      onClose();
    } catch (error: any) {
      console.error('Failed to save AI column:', error);
      toast.error(error?.message || 'Failed to save AI column');
    } finally {
      setIsSaving(false);
    }
  };

  // Conditional rendering based on current step
  const renderCurrentStep = () => {
    // Check if this is a system prompt (read-only preview)
    const isSystemPrompt = promptData?.source === 'system';

    switch (currentStep) {
      case 'form':
        // For system prompts, show read-only preview
        if (isSystemPrompt && promptData) {
          return (
            <>
              <DialogHeader className="shrink-0 gap-2 border-b px-4 py-3">
                <div className="flex items-center gap-2">
                  {onBackToTemplates && (
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={onBackToTemplates}
                      className="px-1"
                      aria-label="Back"
                    >
                      <ArrowLeft className="h-4 w-4" />
                    </Button>
                  )}
                  <h2 className="font-semibold text-lg">System Prompt Preview</h2>
                  {/* Credits Badge */}
                  {billing && promptData?.creditCostEstimate !== undefined && (
                    <div className={`flex items-center gap-1 px-2.5 py-1 rounded-full text-xs font-semibold border ${promptData.creditCostEstimate > 0
                      ? 'bg-warning/10 text-warning border-warning/24'
                      : 'bg-success/10 text-success border-success/24'
                      }`}>
                      <Coins className="h-3.5 w-3.5" />
                      <span>{promptData.creditCostEstimate > 0 ? `${promptData.creditCostEstimate}/row` : 'Free'}</span>
                    </div>
                  )}
                </div>
                <p className="mt-1 text-muted-foreground text-sm">
                  Review this pre-configured AI column template
                </p>
              </DialogHeader>
              <div className="flex-1 overflow-y-auto px-4 py-4">
                <SystemPromptPreview
                  promptData={promptData}
                  tableColumns={tableColumns}
                  onInputsChange={setPromptTestInputs}
                  onTest={handleTest}
                  isTesting={testStatus === 'testing'}
                  testResult={testResults}
                  onRegenerate={handleRegenerate}
                  isRegenerating={isRegenerating}
                  initialTestInputs={promptTestInputs}
                  displayName={formData.displayName}
                  onDisplayNameChange={(value) =>
                    setFormData((prev) => ({ ...prev, displayName: value }))
                  }
                />
              </div>

              <DialogFooter className="shrink-0 border-t bg-background px-4 py-3">
                <div className="flex w-full flex-col gap-2">
                  <NoReferenceWarning ids={getTriggerIds()} />
                  <div className="flex w-full items-center justify-end gap-2">
                    <Button
                      onClick={handleSaveOnly}
                      disabled={!isValid || isSaving}
                    >
                      {isSaving ? (
                        <>
                          <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                          Creating...
                        </>
                      ) : (
                        'Create Column'
                      )}
                    </Button>
                  </div>
                </div>
              </DialogFooter>
            </>
          );
        }

        // For user prompts, show editable form
        return (
          <>
            <DialogHeader className="shrink-0 gap-2 border-b px-4 py-3">
              <div className="flex items-center gap-2">
                {onBackToTemplates && (
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={onBackToTemplates}
                    className="px-1"
                    aria-label="Back"
                  >
                    <ArrowLeft className="h-4 w-4" />
                  </Button>
                )}
                <h2 className="font-semibold text-lg">Create custom AI column</h2>
                {/* Credits Badge */}
                {(() => {
                  const selectedModel = aiModels.find(m => m.id === formData.modelId);
                  if (!billing || !selectedModel) return null;
                  
                  const baseCredits = selectedModel.creditCostEstimate || 0;
                  const totalCredits = needsWebSearch ? baseCredits + 1 : baseCredits;

                  return (
                    <div className={`flex items-center gap-1 px-2.5 py-1 rounded-full text-xs font-semibold border ${totalCredits > 0
                      ? 'bg-warning/10 text-warning border-warning/24'
                      : 'bg-success/10 text-success border-success/24'
                      }`}>
                      <Coins className="h-3.5 w-3.5" />
                      <span>{totalCredits > 0 ? `${totalCredits}/row` : 'Free'}</span>
                    </div>
                  );
                })()}
              </div>
              <p className="mt-1 text-muted-foreground text-sm">
                Create an AI-powered column with custom prompts
              </p>
            </DialogHeader>

            <div className="flex-1 overflow-y-auto px-4 py-4">
              <AIColumnForm
                formData={formData}
                onChange={setFormData}
                tableColumns={tableColumns}
                sampleRowData={sampleRowData}
                onValidationChange={setIsFormValid}
                onGenerateDescription={handleGenerateFromDescription}
                isGeneratingDescription={isGeneratingDescription}
                hasGeneratedDescription={hasGeneratedDescription}
                generatedPromptKey={generatedPromptKey}
                needsWebSearch={needsWebSearch}
                onWebSearchChange={setNeedsWebSearch}
                onTest={handleTest}
                isTesting={testStatus === 'testing'}
                testResult={testResults}
                onRegenerate={handleRegenerate}
                isRegenerating={isRegenerating}
                variableMappings={promptTestInputs}
                onVariableMappingsChange={setPromptTestInputs}
                source={promptData?.source || 'user'}
                aiModels={aiModels}
              />
            </div>

            <DialogFooter className="shrink-0 border-t bg-background px-4 py-3">
              <div className="flex w-full flex-col gap-2">
                <NoReferenceWarning ids={getTriggerIds()} />
                <div className="flex w-full items-center justify-end gap-2">
                  <Button
                    variant="outline"
                    onClick={handleSavePrompt}
                    disabled={
                      !isValid || !isFormValid || isSavingPrompt || isSaving
                    }
                  >
                    {isSavingPrompt ? (
                      <>
                        <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                        {savedPromptId ? 'Updating...' : 'Saving...'}
                      </>
                    ) : savedPromptId ? (
                      'Update Prompt'
                    ) : (
                      'Save Prompt'
                    )}
                  </Button>
                  <Button
                    onClick={handleSaveOnly}
                    disabled={
                      !isValid || !isFormValid || isSaving || isSavingPrompt
                    }
                  >
                    {isSaving ? (
                      <>
                        <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                        Creating...
                      </>
                    ) : (
                      'Create Column'
                    )}
                  </Button>
                </div>
              </div>
            </DialogFooter>
          </>
        );

      case 'test-run':
        return testResults && sampleRowData ? (
          <TestRunScreen
            testResult={testResults}
            rowData={sampleRowData}
            formData={formData}
            tableColumns={tableColumns}
            onBack={() => setCurrentStep('form')}
            onNext={() => setCurrentStep('configure-output')}
            onRegenerate={handleRegenerate}
            isRegenerating={isRegenerating}
            onSaveAndRun={handleSaveAndRun}
            isSaving={isSaving}
          />
        ) : null;

      case 'configure-output':
        return testResults ? (
          <ConfigureOutputScreen
            testResult={testResults}
            formData={formData}
            tableColumns={tableColumns}
            outputConfig={outputConfig}
            onConfigChange={setOutputConfig}
            onBack={() => setCurrentStep('test-run')}
            onSaveAndRun={handleSaveAndRun}
            isSaving={isSaving}
          />
        ) : null;

      default:
        return null;
    }
  };

  if (!isOpen) return null;
  return (
    <div className="flex h-full flex-col overflow-hidden">
      {renderCurrentStep()}
    </div>
  );
};
