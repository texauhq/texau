'use client';

import { useWorkspace } from '@/hooks/useWorkspace';
import { aiLockedForPlan } from '@/billing/aiPlanLock';
import type {
  Action,
  ActionOutputParameter,
  AiModel,
  TableColumn,
} from '@/services/types';
import { useWorkspaceTablesApi } from '@/services/workspaceTablesApi';
import { useActionChoicesWithAccount } from './useActionChoicesWithAccount';
import { useBillingSubscription } from '@/store/hooks/useBilling';
import { useBillingEnabled } from '@/providers/CapabilitiesProvider';
import { HierarchicalAutoComplete } from '@repo/design-system/components/ui/HierarchicalAutoComplete';
import { Button } from '@repo/design-system/components/ui/button';
import { DynamicSelect } from '@repo/design-system/components/ui/dynamic-select';
import { MultiSelect } from '@repo/design-system/components/ui/multi-select';
import { parseMultiSelectValue, serializeMultiSelectValue } from '@/lib/multiSelectValue';
import { Input } from '@repo/design-system/components/ui/input';
import { Label } from '@repo/design-system/components/ui/label';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@repo/design-system/components/ui/select';
import { Slider } from '@repo/design-system/components/ui/slider';
import { toast } from '@repo/design-system/components/ui/sonner';
import { Switch } from '@repo/design-system/components/ui/switch';
import { Textarea } from '@repo/design-system/components/ui/textarea';
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from '@repo/design-system/components/ui/tooltip';
import { Info, Loader2, Lock, Sparkles, Coins, Trash2, Plus, Minus, Search } from 'lucide-react';
import type React from 'react';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { validateWebSearchRequirement } from '../utils/webSearchValidation';
import { JsonSchemaBuilder } from '../AIColumnModal/JsonSchemaBuilder';
import { SlateColumnBadgeEditor } from './ColumnBadgeEditor/SlateColumnBadgeEditor';
import { isTemplateInput, toEditorValue } from './ColumnBadgeEditor/serialization';
import { VariableMappingSection } from '../AIColumnModal/VariableMappingSection';

interface ProcessorConfigFormProps {
  formData: {
    displayName: string;
    description: string;
    processorConfig: {
      input_mapping: Record<string, string>;
      /** Optional labels for input_mapping values (e.g. for dynamic_select display before options load) */
      input_mapping_labels?: Record<string, string>;
      output_mapping: Record<string, string | boolean | { columnId: string; tableInstanceId: string }>;
      prompt_config?: {
        system_prompt: string;
        user_prompt: string;
        model_id: string;
        temperature: string;
        max_input_character: number;
        max_output_tokens: number;
        output_column_format: string | Record<string, string>;
        output_type: string;
        use_web_search: boolean;
      };
      run_settings: {
        auto_trigger: boolean;
        depends_on: string[];
        run_conditions: string;
        trigger_columns: string[];
      };
    };
  };
  onChange: (data: any) => void;
  column: TableColumn;
  tableId: string;
  onValidationErrorsChange?: (errors: string[]) => void;
  sampleRowData?: Record<string, unknown>;
  aiModels?: AiModel[];
}

export const ProcessorConfigForm: React.FC<ProcessorConfigFormProps> = ({
  formData,
  onChange,
  column,
  tableId,
  onValidationErrorsChange,
  sampleRowData,
  aiModels = [],
}) => {
  const {
    getWorkspaceTable,
    getAction,
    createColumn,
    isAuthReady,
    generatePromptFromDescription,
  } = useWorkspaceTablesApi();
  const { currentPlan } = useBillingSubscription();
  const billing = useBillingEnabled();
  const { currentWorkspace } = useWorkspace();
  const [tableColumns, setTableColumns] = useState<TableColumn[]>([]);
  const [isLoadingColumns, setIsLoadingColumns] = useState(false);
  const [actionData, setActionData] = useState<Action | null>(null);
  const [isLoadingAction, setIsLoadingAction] = useState(false);
  const [actionError, setActionError] = useState<string | null>(null);
  const initializedActionIdRef = useRef<string | null>(null);
  const initialOutputMappingRef = useRef<Record<string, boolean> | null>(null);
  const [initialOutputMappingVersion, setInitialOutputMappingVersion] = useState(0);
  const initializedOptionalParamsForActionRef = useRef<string | null>(null);

  // AI Generation state
  const [isGeneratingDescription, setIsGeneratingDescription] = useState(false);
  const [hasGeneratedDescription, setHasGeneratedDescription] = useState(false);
  const needsWebSearch =
    formData.processorConfig.prompt_config?.use_web_search ?? false;
  const [editorKey, setEditorKey] = useState(0);

  // Optional input params panel state
  const [activeOptionalParams, setActiveOptionalParams] = useState<string[]>([]);
  const [isOptionalInputPanelOpen, setIsOptionalInputPanelOpen] = useState(false);
  const [isOutputPanelOpen, setIsOutputPanelOpen] = useState(false);
  const [outputSearchQuery, setOutputSearchQuery] = useState('');

  // Multi-output target table state
  const [targetTableName, setTargetTableName] = useState<string | null>(null);
  const [isCreatingOutput, setIsCreatingOutput] = useState(false);

  // Variable Mapping States
  const [originalVariables, setOriginalVariables] = useState<string[]>([]);
  const [variableMappings, setVariableMappings] = useState<Record<string, string>>({});
  const [originalPromptTemplate, setOriginalPromptTemplate] = useState<string>('');
  const hasCapturedTemplateRef = useRef(false);
  const prevUserPromptRef = useRef<string>('');
  const prevDetectedVarsRef = useRef<string[]>([]);
  const isUpdatingRef = useRef(false);

  // Detect named variable references: {{variable_name}} or {{variable_name?}} (non-UUID)
  const detectVariables = useCallback((prompt: string): string[] => {
    if (!prompt) return [];
    const uuidPattern =
      /\{\{[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}(?:\?)?\}\}/gi;
    const withoutUuids = prompt.replace(uuidPattern, '');
    const varRegex = /\{\{([a-zA-Z0-9_ ]+?)(\?)?\}\}/g;
    const seen = new Set<string>();
    return [...withoutUuids.matchAll(varRegex)]
      .map((m) => m[1])
      .filter((v) => {
        if (seen.has(v)) return false;
        seen.add(v);
        return true;
      });
  }, []);

  // Detect UUID column references: {{8-4-4-4-12}} (handles optional question mark)
  const detectColumns = useCallback((prompt: string): string[] => {
    if (!prompt) return [];
    const regex =
      /\{\{([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})(?:\?)?\}\}/gi;
    const matches: string[] = [];
    for (const match of prompt.matchAll(regex)) {
      matches.push(match[1]);
    }
    return [...new Set(matches)];
  }, []);

  // Single unified effect to handle variable tracking and template management
  useEffect(() => {
    // Only apply for AI columns with user prompt
    if (!formData.processorConfig?.prompt_config) return;

    if (isUpdatingRef.current) {
      isUpdatingRef.current = false;
      return;
    }

    const currentPrompt = formData.processorConfig.prompt_config.user_prompt || '';
    const currentDetected = detectVariables(currentPrompt);
    const currentDetectedCols = detectColumns(currentPrompt);

    // Filter out variables that are no longer in the prompt (either as variables or mapped columns)
    const hasAnyVariables = currentDetected.length > 0 || Object.keys(variableMappings).some(v => currentDetectedCols.includes(variableMappings[v]));

    if (!hasAnyVariables) {
      if (originalVariables.length > 0 || originalPromptTemplate || Object.keys(variableMappings).length > 0) {
        isUpdatingRef.current = true;
        setOriginalVariables([]);
        setOriginalPromptTemplate('');
        hasCapturedTemplateRef.current = false;
        if (Object.keys(variableMappings).length > 0) {
          setVariableMappings({});
        }
      }
      prevUserPromptRef.current = currentPrompt;
      prevDetectedVarsRef.current = currentDetected;
      return;
    }

    const promptChanged = prevUserPromptRef.current !== currentPrompt;
    const detectedChanged = JSON.stringify(prevDetectedVarsRef.current) !== JSON.stringify(currentDetected);

    if (!promptChanged && !detectedChanged && hasCapturedTemplateRef.current) {
      return;
    }

    // Get all variables that are currently active
    const activeVariables = originalVariables.filter(v =>
      currentDetected.includes(v) || (variableMappings[v] && currentDetectedCols.includes(variableMappings[v]))
    );
    const newDetected = currentDetected.filter(v => !originalVariables.includes(v));
    const nextOriginalVariables = [...activeVariables, ...newDetected];

    const varsChanged = JSON.stringify(nextOriginalVariables) !== JSON.stringify(originalVariables);
    const templateChanged = originalPromptTemplate !== currentPrompt;

    if (varsChanged || templateChanged || !hasCapturedTemplateRef.current) {
      isUpdatingRef.current = true;
      if (varsChanged) setOriginalVariables(nextOriginalVariables);
      if (templateChanged || !hasCapturedTemplateRef.current) {
        setOriginalPromptTemplate(currentPrompt);
      }
      hasCapturedTemplateRef.current = true;

      // Clean up removed variable mappings
      const removedVariables = originalVariables.filter(v => !nextOriginalVariables.includes(v));
      if (removedVariables.length > 0) {
        const updatedMappings = { ...variableMappings };
        let hasChanges = false;
        removedVariables.forEach(varName => {
          if (updatedMappings[varName]) {
            delete updatedMappings[varName];
            hasChanges = true;
          }
        });
        if (hasChanges) {
          setVariableMappings(updatedMappings);
        }
      }
    }

    prevUserPromptRef.current = currentPrompt;
    prevDetectedVarsRef.current = currentDetected;
  }, [formData.processorConfig.prompt_config?.user_prompt, variableMappings, originalVariables, originalPromptTemplate, detectVariables]);

  const unmappedVariables = useMemo(() => {
    return originalVariables.filter((varName) => !variableMappings[varName]);
  }, [originalVariables, variableMappings]);




  // Detect if this is an AI column (both user prompts with prompt_config and system prompts with promptId)
  // Check both camelCase (promptId from backend) and snake_case (prompt_id used in save)
  const isAiColumn = Boolean(
    column.processorConfig?.prompt_config ||
    column.processorConfig?.promptId ||
    column.processorConfig?.prompt_id ||
    column.processorConfig?.prompt_name
  );

  // Detect if this is a system prompt (has promptId/prompt_id/prompt_name but no prompt_config)
  const isSystemPrompt = Boolean(
    isAiColumn &&
    (column.processorConfig?.promptId ||
      column.processorConfig?.prompt_id ||
      column.processorConfig?.prompt_name) &&
    !column.processorConfig?.prompt_config
  );

  // Detect if this column has an actionId
  const hasActionId = Boolean(column.actionId);

  // Detect multi-output format: output_mapping values are { columnId, tableInstanceId }
  const isMultiOutputFormat = useMemo(() => {
    const mapping = column.processorConfig?.output_mapping || {};
    return Object.values(mapping).some(
      (v) => v && typeof v === 'object' && 'tableInstanceId' in (v as object)
    );
  }, [column.processorConfig?.output_mapping]);

  const multiOutputTargetTableId = useMemo(() => {
    if (!isMultiOutputFormat) return null;
    const mapping = column.processorConfig?.output_mapping || {};
    for (const v of Object.values(mapping)) {
      if (v && typeof v === 'object' && 'tableInstanceId' in (v as object)) {
        return (v as { tableInstanceId: string }).tableInstanceId;
      }
    }
    return null;
  }, [isMultiOutputFormat, column.processorConfig?.output_mapping]);

  // Fetch target table name when multi-output format is detected
  useEffect(() => {
    if (!multiOutputTargetTableId || !isAuthReady) return;
    getWorkspaceTable(multiOutputTargetTableId)
      .then((resp) => setTargetTableName(resp.data.name || 'Target Table'))
      .catch(() => setTargetTableName('Target Table'));
  }, [multiOutputTargetTableId, isAuthReady, getWorkspaceTable]);

  // Trial, Free, Solo and Starter do not have these AI features
  const isStarterOrFree = aiLockedForPlan(billing, currentPlan);

  // Utility function to parse JSON schema strings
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

  // Fetch action data when column has actionId
  useEffect(() => {
    const fetchAction = async () => {
      if (!isAuthReady || !tableId || !column.actionId) {
        return;
      }

      try {
        setIsLoadingAction(true);
        setActionError(null);
        const response = await getAction(column.actionId, tableId);

        // Handle nested response structure
        const actionData = (response as any)?.data || response;

        // Parse outputParameterSchema and inputParameterSchema if they are strings
        const parsedAction = {
          ...actionData,
          outputParameterSchema: parseSchema(actionData.outputParameterSchema),
          inputParameterSchema: parseSchema(actionData.inputParameterSchema),
        };

        setActionData(parsedAction);
      } catch (error) {
        console.error('Error fetching action:', error);
        setActionError(
          error instanceof Error
            ? error.message
            : 'Failed to fetch action details'
        );
      } finally {
        setIsLoadingAction(false);
      }
    };

    fetchAction();
  }, [isAuthReady, tableId, column.actionId, getAction, parseSchema]);

  const fetchActionChoicesWithAccount = useActionChoicesWithAccount(
    actionData?.id,
    actionData?.packageId,
    column?.accountId,
  );

  // Fetch table columns
  useEffect(() => {
    const fetchColumns = async () => {
      if (!isAuthReady || !tableId) return;

      try {
        setIsLoadingColumns(true);
        const response = await getWorkspaceTable(tableId);
        // Don't filter columns - let HierarchicalAutoComplete handle filtering and disabling
        setTableColumns(response.data.columns || []);
      } catch (error) {
        console.error('Error fetching table columns:', error);
      } finally {
        setIsLoadingColumns(false);
      }
    };

    fetchColumns();
  }, [isAuthReady, tableId, getWorkspaceTable]);

  // When web search is toggled on, check if current model supports it; if not, auto-select first compatible model
  useEffect(() => {
    if (
      !isAiColumn ||
      !needsWebSearch ||
      !formData.processorConfig.prompt_config?.model_id ||
      aiModels.length === 0
    )
      return;
    const currentModel = aiModels.find(
      (m) => m.id === formData.processorConfig.prompt_config?.model_id
    );
    if (currentModel && !currentModel.isWebSearchAvailable) {
      const firstWebSearchModel = aiModels.find(
        (m) => m.isActive && m.isWebSearchAvailable
      );
      if (firstWebSearchModel) {
        onChange({
          ...formData,
          processorConfig: {
            ...formData.processorConfig,
            prompt_config: {
              ...formData.processorConfig.prompt_config!,
              model_id: firstWebSearchModel.id,
              max_input_character: firstWebSearchModel.maxInputCharacter,
              max_output_tokens: firstWebSearchModel.maxOutputTokens,
            },
          },
        });
      }
    }
  }, [
    needsWebSearch,
    isAiColumn,
    formData.processorConfig.prompt_config?.model_id,
    aiModels,
    onChange,
  ]);

  const handleDisplayNameChange = (value: string) => {
    onChange({
      ...formData,
      displayName: value,
    });
  };

  const handleDescriptionChange = (value: string) => {
    // For user AI columns (with prompt_config), update both formData.description and prompt_config.description
    // For system AI columns (with promptId but no prompt_config), only update formData.description
    // For regular columns, only update formData.description
    const isUserAiColumn = isAiColumn && formData.processorConfig.prompt_config;
    const isSystemAiColumn = isAiColumn &&
      (column.processorConfig?.promptId || column.processorConfig?.prompt_name) &&
      !formData.processorConfig.prompt_config;

    if (isUserAiColumn) {
      onChange({
        ...formData,
        description: value,
        processorConfig: {
          ...formData.processorConfig,
          prompt_config: {
            ...formData.processorConfig.prompt_config,
            description: value,
          },
        },
      });
    } else {
      // For system AI columns and regular columns, only update formData.description
      onChange({
        ...formData,
        description: value,
      });
    }
  };

  const updateInputMapping = (key: string, columnId: string) => {
    const newInputMapping = {
      ...formData.processorConfig.input_mapping,
      [key]: columnId,
    };
    onChange({
      ...formData,
      processorConfig: {
        ...formData.processorConfig,
        input_mapping: newInputMapping,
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
      onChange({
        ...formData,
        processorConfig: {
          ...formData.processorConfig,
          output_mapping: {
            ...formData.processorConfig.output_mapping,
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

  // Helper to get column name by ID
  const getColumnNameById = (columnId: string) => {
    const col = tableColumns.find((c) => c.id === columnId);
    return col?.displayName || col?.name || col?.columnName || columnId;
  };



  // Get detected columns from user_prompt
  const detectedColumns = useMemo(() => {
    if (!isAiColumn || !formData.processorConfig.prompt_config?.user_prompt)
      return [];
    return detectColumns(formData.processorConfig.prompt_config.user_prompt);
  }, [isAiColumn, formData.processorConfig.prompt_config?.user_prompt]);

  // Update prompt_config field
  const patchPromptConfig = (patch: Record<string, any>) => {
    if (!formData.processorConfig.prompt_config) return;

    onChange({
      ...formData,
      processorConfig: {
        ...formData.processorConfig,
        prompt_config: {
          ...formData.processorConfig.prompt_config,
          ...patch,
        },
      },
    });
  };

  const updatePromptConfig = (field: string, value: any) => {
    patchPromptConfig({ [field]: value });
  };

  // Get selected model
  const selectedModel = useMemo(() => {
    if (!isAiColumn || !formData.processorConfig.prompt_config?.model_id)
      return null;
    return aiModels.find(
      (m) => m.id === formData.processorConfig.prompt_config?.model_id
    );
  }, [isAiColumn, aiModels, formData.processorConfig.prompt_config?.model_id]);

  // Calculate character limits based on selected model (divide maxInputCharacter by 2)
  const maxSystemPromptLimit = useMemo(() => {
    if (!selectedModel?.maxInputCharacter) return 1000;
    return Math.floor(selectedModel.maxInputCharacter / 2);
  }, [selectedModel]);

  const maxUserPromptLimit = useMemo(() => {
    if (!selectedModel?.maxInputCharacter) return 1000;
    return Math.floor(selectedModel.maxInputCharacter / 2);
  }, [selectedModel]);

  // Filter tableColumns to exclude the current column being edited (prevents self-mapping)
  const filteredTableColumns = useMemo(() => {
    return tableColumns.filter((col) => col.id !== column.id);
  }, [tableColumns, column.id]);

  // Estimate resolved character count by replacing {{column-id}} with actual sample values
  const estimatedUserPromptLength = useMemo(() => {
    const prompt = formData.processorConfig.prompt_config?.user_prompt;
    if (!prompt || !sampleRowData || detectedColumns.length === 0) {
      return prompt?.length || 0;
    }
    const uuidPattern =
      /\{\{([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})(?:\?)?\}\}/gi;
    let resolved = prompt;
    for (const match of prompt.matchAll(uuidPattern)) {
      const colId = match[1];
      const cellData = sampleRowData[colId];
      const value =
        cellData && typeof cellData === 'object' && 'value' in cellData
          ? (cellData as Record<string, unknown>).value
          : cellData;
      if (value !== null && value !== undefined && value !== '') {
        resolved = resolved.replaceAll(match[0], String(value));
      }
    }
    return resolved.length;
  }, [
    formData.processorConfig.prompt_config?.user_prompt,
    sampleRowData,
    detectedColumns,
  ]);

  // Get temperature label
  const getTemperatureLabel = (temp: string): string => {
    const num = Number.parseFloat(temp);
    if (num <= 0.3) return 'Precise';
    if (num <= 0.7) return 'Balanced';
    if (num <= 1.0) return 'Creative';
    return 'Very Creative';
  };

  // Handle Description AI generation - generates both system and user prompts
  const handleGenerateFromDescription = async () => {
    if (!formData.description?.trim() || !currentWorkspace?.id) {
      toast.error('Please enter a description first');
      return;
    }

    if (formData.description.trim().length < 10) {
      toast.error('Please enter at least 10 characters to generate prompts');
      return;
    }

    if (!validateWebSearchRequirement([formData.description], needsWebSearch)) {
      return;
    }

    setIsGeneratingDescription(true);
    try {
      const availableColumns = tableColumns.map((col) => ({
        id: col.id,
        name: col.displayName || col.columnName || col.name || '',
        dataType: col.dataType || '',
        semanticType: col.dataSemanticType,
      }));

      const response = await generatePromptFromDescription(
        currentWorkspace.id,
        {
          description: formData.description,
          availableColumns,
          outputFormat: (promptConfig?.output_type as 'json' | 'text') || 'text',
          modelId: promptConfig?.model_id || undefined,
        }
      );

      // Replace variable names with actual column IDs in the user prompt
      let processedUserPrompt = response.data.userPrompt;
      response.data.suggestedMappings.forEach((mapping) => {
        const variablePattern = new RegExp(
          `\\{\\{${mapping.variableName}\\}\\}`,
          'g'
        );
        processedUserPrompt = processedUserPrompt.replace(
          variablePattern,
          `{{${mapping.columnId}}}`
        );
      });

      // Batch update all fields at once to avoid state race conditions
      onChange({
        ...formData,
        processorConfig: {
          ...formData.processorConfig,
          prompt_config: {
            ...formData.processorConfig.prompt_config!,
            system_prompt: response.data.systemPrompt,
            user_prompt: processedUserPrompt,
            ...(response.data.temperature !== undefined && {
              temperature: response.data.temperature,
            }),
            ...(response.data.outputType && {
              output_type: response.data.outputType,
            }),
          },
        },
      });

      setHasGeneratedDescription(true);

      // Force re-render of SlateColumnBadgeEditor by changing key
      setEditorKey((prev) => prev + 1);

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

  // Initialize output mapping when action data is first loaded
  // Transform old format (string IDs) to new format (boolean)
  useEffect(() => {
    if (!hasActionId || !actionData?.outputParameterSchema || !actionData.id) {
      return;
    }

    // Only initialize once per action
    if (initializedActionIdRef.current === actionData.id) {
      return;
    }

    const outputSchema = actionData.outputParameterSchema;
    const currentMapping = formData.processorConfig.output_mapping || {};

    const isObjectValue = (v: unknown): v is { columnId: string; tableInstanceId: string } =>
      !!v && typeof v === 'object' && 'tableInstanceId' in (v as object);

    // For multi-output format (object values), skip boolean conversion entirely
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
      setInitialOutputMappingVersion(v => v + 1);
      return;
    }

    const newMapping: Record<string, boolean> = {};

    // Check if we need to initialize (if any output from schema is missing or in old format)
    let needsInitialization = false;

    outputSchema.forEach((output: ActionOutputParameter) => {
      if (output && output.name) {
        const currentValue = currentMapping[output.name];

        // If current value is a string (old format), we need to convert
        if (typeof currentValue === 'string') {
          newMapping[output.name] = true; // Old format: was mapped
          needsInitialization = true;
        } else if (currentValue === true) {
          newMapping[output.name] = true; // New format: already mapped
        } else if (currentValue === false) {
          newMapping[output.name] = false; // Explicitly not mapped
        } else {
          // Missing from mapping, add as false
          newMapping[output.name] = false;
          needsInitialization = true;
        }
      }
    });

    // Only update if initialization is needed
    if (needsInitialization) {
      onChange({
        ...formData,
        processorConfig: {
          ...formData.processorConfig,
          output_mapping: newMapping,
        },
      });
      // Capture initial state after initialization
      initialOutputMappingRef.current = { ...newMapping };
    } else {
      // Capture initial state from current mapping (already initialized)
      const currentInitialMapping: Record<string, boolean> = {};
      outputSchema.forEach((output: ActionOutputParameter) => {
        if (output && output.name) {
          const currentValue = currentMapping[output.name];
          currentInitialMapping[output.name] = currentValue === true;
        }
      });
      initialOutputMappingRef.current = currentInitialMapping;
    }

    // Mark this action as initialized
    initializedActionIdRef.current = actionData.id;
  }, [
    hasActionId,
    actionData?.id,
    actionData?.outputParameterSchema,
    formData,
    onChange,
    isMultiOutputFormat,
  ]);

  // Categorize outputs into already mapped, newly selected, and unselected
  const outputCategories = useMemo(() => {
    if (
      !hasActionId ||
      !actionData?.outputParameterSchema ||
      !initialOutputMappingRef.current
    ) {
      return {
        alreadyMapped: [],
        newlySelected: [],
        unselected: [],
      };
    }

    const currentMapping = formData.processorConfig.output_mapping || {};
    const initialMapping = initialOutputMappingRef.current;

    const alreadyMapped: ActionOutputParameter[] = [];
    const newlySelected: ActionOutputParameter[] = [];
    const unselected: ActionOutputParameter[] = [];

    actionData.outputParameterSchema.forEach(
      (output: ActionOutputParameter) => {
        if (!output || !output.name) return;

        const outputName = output.name;
        const wasInitiallyMapped = initialMapping[outputName] === true;
        // Handle boolean, string (old format), and object (multi-output) values
        const currentValue = currentMapping[outputName];
        const isCurrentlyMapped =
          currentValue === true ||
          (typeof currentValue === 'string' && currentValue.length > 0) ||
          (!!currentValue && typeof currentValue === 'object' && 'tableInstanceId' in (currentValue as object));

        if (wasInitiallyMapped) {
          // Was already saved/mapped - locked
          alreadyMapped.push(output);
        } else if (isCurrentlyMapped) {
          // Newly selected (not in initial, but now true)
          newlySelected.push(output);
        } else {
          // Unselected
          unselected.push(output);
        }
      }
    );

    return { alreadyMapped, newlySelected, unselected };
  }, [
    hasActionId,
    actionData?.outputParameterSchema,
    formData.processorConfig.output_mapping,
    initialOutputMappingVersion,
  ]);

  // Handler to update output mapping when checkbox changes
  const updateOutputMapping = (outputName: string, enabled: boolean) => {
    const currentMapping = formData.processorConfig.output_mapping || {};
    const initialMapping = initialOutputMappingRef.current || {};
    const wasInitiallyMapped = initialMapping[outputName] === true;

    // Don't allow changes to outputs that were already mapped (saved)
    if (wasInitiallyMapped) {
      return;
    }

    // Multi-output format: preserve object-valued entries, just delete the specific key
    if (isMultiOutputFormat && !enabled) {
      const newOutputMapping = { ...currentMapping };
      delete (newOutputMapping as any)[outputName];
      onChange({
        ...formData,
        processorConfig: {
          ...formData.processorConfig,
          output_mapping: newOutputMapping,
        },
      });
      return;
    }

    // Build complete mapping with all outputs
    // Convert current mapping to boolean-only format
    const newOutputMapping: Record<string, boolean> = {};
    Object.entries(currentMapping).forEach(([key, value]) => {
      // Convert string values (old format) to boolean, or keep boolean values
      if (typeof value === 'boolean') {
        newOutputMapping[key] = value;
      } else if (typeof value === 'string') {
        // Old format: string means it was mapped
        newOutputMapping[key] = true;
      }
    });

    // Ensure all outputs from schema are included
    if (actionData?.outputParameterSchema) {
      actionData.outputParameterSchema.forEach(
        (output: ActionOutputParameter) => {
          if (output && output.name) {
            // Preserve initial mapped outputs
            if (initialMapping[output.name] === true) {
              newOutputMapping[output.name] = true;
            } else if (output.name === outputName) {
              // Update the changed output
              newOutputMapping[outputName] = enabled;
            } else if (newOutputMapping[output.name] === undefined) {
              // Include other outputs that weren't in current mapping
              newOutputMapping[output.name] = false;
            }
          }
        }
      );
    } else {
      // Fallback: just update the specific output
      newOutputMapping[outputName] = enabled;
    }

    onChange({
      ...formData,
      processorConfig: {
        ...formData.processorConfig,
        output_mapping: newOutputMapping,
      },
    });
  };

  // Input mapping validation when action schema is available (must run before any early return to satisfy rules of hooks)
  const inputMappingValidationErrors = useMemo(() => {
    const errors: string[] = [];
    if (hasActionId && actionData?.inputParameterSchema?.length) {
      const inputSchema = actionData.inputParameterSchema as any[];
      const mapping = formData.processorConfig.input_mapping || {};
      inputSchema.forEach((input: any) => {
        if (input && input.name && !input.optional) {
          const value = mapping[input.name];
          const trimmed = typeof value === 'string' ? value.trim() : '';
          if (!trimmed) {
            errors.push(`Required field: ${input.displayName || input.name}`);
          }
        }
      });
    }
    if (unmappedVariables.length > 0) {
      errors.push(`Please map all variables in the user prompt: ${unmappedVariables.join(', ')}`);
    }
    return errors;
  }, [
    hasActionId,
    actionData?.inputParameterSchema,
    formData.processorConfig.input_mapping,
    unmappedVariables
  ]);

  useEffect(() => {
    onValidationErrorsChange?.(inputMappingValidationErrors);
  }, [inputMappingValidationErrors, onValidationErrorsChange]);

  // Seed activeOptionalParams with any optional params that already have saved values
  useEffect(() => {
    if (!actionData?.id || !actionData?.inputParameterSchema?.length) return;
    if (initializedOptionalParamsForActionRef.current === actionData.id) return;
    initializedOptionalParamsForActionRef.current = actionData.id;
    const mapping = formData.processorConfig.input_mapping || {};
    const prefilledOptional = (actionData.inputParameterSchema as any[])
      .filter((p: any) => p.optional && mapping[p.name])
      .map((p: any) => p.name);
    if (prefilledOptional.length > 0) {
      setActiveOptionalParams(prev => [...new Set([...prev, ...prefilledOptional])]);
    }
  }, [actionData?.id, actionData?.inputParameterSchema, formData.processorConfig.input_mapping]);

  const inputMappingEntries = Object.entries(
    formData.processorConfig.input_mapping || {}
  );
  const inputParamsFromSchema =
    hasActionId && actionData?.inputParameterSchema?.length
      ? (actionData.inputParameterSchema as any[])
      : null;
  const outputMappingEntries = Object.entries(
    formData.processorConfig.output_mapping || {}
  );
  const promptConfig = formData.processorConfig.prompt_config;

  const requiredInputParams = inputParamsFromSchema?.filter((p: any) => !p.optional) ?? [];
  const optionalInputParams = inputParamsFromSchema?.filter((p: any) => p.optional) ?? [];
  const shownOptionalParams = optionalInputParams.filter((p: any) => activeOptionalParams.includes(p.name));
  const hiddenOptionalParams = optionalInputParams.filter((p: any) => !activeOptionalParams.includes(p.name));

  const renderInputField = (input: any, isOptionalRow?: boolean, index?: number) => {
    const key = input.name || input.displayName || `input-${index ?? 'unknown'}`;
    let control: React.ReactNode;

    if (input.type === 'multi_select') {
      const rawVal = formData.processorConfig.input_mapping?.[input.name] ?? '';
      control = (
        <div className="flex items-center gap-1.5">
          <MultiSelect
            options={(input.choices ?? []).map((choice: { label?: string; value: string }) => ({
              value: choice.value,
              label: choice.label ?? choice.value,
            }))}
            value={parseMultiSelectValue(rawVal)}
            onChange={(next) => updateInputMapping(input.name, serializeMultiSelectValue(next))}
            placeholder="Select options"
            className="flex-1 min-w-0 rounded-md border border-border bg-background px-3 py-2"
          />
          {rawVal && !isOptionalRow && (
            <button
              type="button"
              onClick={() => updateInputMapping(input.name, '')}
              className="h-9 w-9 flex items-center justify-center rounded border border-border text-muted-foreground hover:text-destructive hover:border-destructive/24 hover:bg-destructive/10 shrink-0 transition-colors"
              title="Clear selection"
              aria-label="Clear selection"
            >
              <Trash2 className="h-4 w-4" />
            </button>
          )}
        </div>
      );
    } else if (input.type === 'select') {
      control = (
        <div className="flex items-center gap-1.5">
          <Select
            value={formData.processorConfig.input_mapping?.[input.name] ?? ''}
            onValueChange={(value) => updateInputMapping(input.name, value)}
            disabled={!input.choices?.length}
          >
            <SelectTrigger className="w-full">
              <SelectValue placeholder={input.choices?.length ? 'Select option' : 'No options available'} />
            </SelectTrigger>
            <SelectContent>
              {input.choices?.length ? (
                input.choices.map((choice: { label: string; value: string }) => (
                  <SelectItem key={choice.value} value={choice.value}>
                    {choice.label ?? choice.value}
                  </SelectItem>
                ))
              ) : (
                <div className="px-2 py-1.5 text-sm text-muted-foreground">No options available</div>
              )}
            </SelectContent>
          </Select>
          {formData.processorConfig.input_mapping?.[input.name] && !isOptionalRow && (
            <button
              type="button"
              onClick={() => updateInputMapping(input.name, '')}
              className="h-9 w-9 flex items-center justify-center rounded border border-border text-muted-foreground hover:text-destructive hover:border-destructive/24 hover:bg-destructive/10 shrink-0 transition-colors"
              title="Clear selection"
              aria-label="Clear selection"
            >
              <Trash2 className="h-4 w-4" />
            </button>
          )}
        </div>
      );
    } else if (input.type === 'dynamic_select' && input.selectConfig) {
      control = (
        <div className="space-y-1.5">
          <div className="flex items-center gap-1.5">
            <DynamicSelect
              key={`${actionData?.id ?? ""}:${column?.accountId ?? ""}:${input.name}`}
              fetchOptions={() => fetchActionChoicesWithAccount(input.name)}
              value={formData.processorConfig.input_mapping?.[input.name] ?? ''}
              onValueChange={(value) => updateInputMapping(input.name, value)}
              placeholder="Select option"
              size="default"
              className="w-full"
            />
            {formData.processorConfig.input_mapping?.[input.name] && !isOptionalRow && (
              <button
                type="button"
                onClick={() => updateInputMapping(input.name, '')}
                className="h-9 w-9 flex items-center justify-center rounded border border-border text-muted-foreground hover:text-destructive hover:border-destructive/24 hover:bg-destructive/10 shrink-0 transition-colors"
                title="Clear selection"
                aria-label="Clear selection"
              >
                <Trash2 className="h-4 w-4" />
              </button>
            )}
          </div>
          {input.input_type === 'direct' && (
            <Input
              value={formData.processorConfig.input_mapping?.[input.name] ?? ''}
              onChange={(e) => updateInputMapping(input.name, e.target.value)}
              onBlur={(e) => updateInputMapping(input.name, e.target.value.trim())}
              aria-label={`Type a value for ${input.displayName || input.name}`}
              placeholder="Or type an ID"
            />
          )}
        </div>
      );
    } else if (isTemplateInput(input)) {
      control = (
        <SlateColumnBadgeEditor
          id={`direct-${input.name}`}
          ariaLabel={`Value for ${input.displayName || input.name}`}
          value={toEditorValue(formData.processorConfig.input_mapping?.[input.name] ?? '', filteredTableColumns)}
          onChange={(value) => updateInputMapping(input.name, value)}
          columns={filteredTableColumns}
          placeholder="Type a value, or press / to insert a column"
          showRequiredToggle
        />
      );
    } else {
      control = (
        <div className="flex items-center gap-1.5">
          <HierarchicalAutoComplete
            placeholder="Select column"
            value={formData.processorConfig.input_mapping?.[input.name] ?? ''}
            onChange={(value) => updateInputMapping(input.name, value)}
            options={filteredTableColumns}
            autoDisableProcessorsWithoutPrompt={true}
            className="flex-1"
          />
          {formData.processorConfig.input_mapping?.[input.name] && !isOptionalRow && (
            <button
              type="button"
              onClick={() => updateInputMapping(input.name, '')}
              className="h-9 w-9 flex items-center justify-center rounded border border-border text-muted-foreground hover:text-destructive hover:border-destructive/24 hover:bg-destructive/10 shrink-0 transition-colors"
              title="Clear mapping"
              aria-label="Clear mapping"
            >
              <Trash2 className="h-4 w-4" />
            </button>
          )}
        </div>
      );
    }

    return (
      <div key={key} className={isOptionalRow ? 'flex items-start gap-1.5' : ''}>
        <div className={isOptionalRow ? 'flex-1 min-w-0' : ''}>
          <div className="flex items-center gap-1.5 mb-1">
            <label className="text-xs text-muted-foreground">
              {input.displayName || input.name || 'Input'}
              {!input.optional && <span className="text-destructive ml-0.5">*</span>}
            </label>
          </div>
          {control}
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
  };

  if (
    isLoadingColumns ||
    (hasActionId && isLoadingAction)
  ) {
    return (
      <div className="flex items-center justify-center py-8">
        <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
        <span className="ml-2 text-muted-foreground text-sm">Loading...</span>
      </div>
    );
  }

  return (
    <div className="space-y-6 py-4">
      {/* Display Name - editable for both user and system prompt AI columns.
          The display name is a per-column table header, so it can always be changed. */}
      <div className="space-y-2">
        <div className="flex items-center gap-2">
          <Label htmlFor="displayName">
            Display name <span className="text-destructive">*</span>
          </Label>
          <TooltipProvider>
            <Tooltip>
              <TooltipTrigger asChild>
                <Info className="h-4 w-4 cursor-help text-primary" />
              </TooltipTrigger>
              <TooltipContent>
                <p>
                  The name shown in the table header. This is what users see
                  when viewing the table.
                </p>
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

      {/* AI Model Selection - Only for AI columns */}
      {isAiColumn && promptConfig && (
        <div className="space-y-2">
          <div className="flex items-center gap-2">
            <Label htmlFor="model_id">
              AI Model <span className="text-destructive">*</span>
            </Label>
            <TooltipProvider>
              <Tooltip>
                <TooltipTrigger asChild>
                  <Info className="h-4 w-4 cursor-help text-primary" />
                </TooltipTrigger>
                <TooltipContent>
                  <p>
                    Select the AI model to use for processing. Different
                    models have different capabilities and costs.
                  </p>
                </TooltipContent>
              </Tooltip>
            </TooltipProvider>
          </div>
          <Select
            value={promptConfig.model_id || ''}
            onValueChange={(value) => {
              const model = aiModels.find((m) => m.id === value);
              if (model) {
                onChange({
                  ...formData,
                  processorConfig: {
                    ...formData.processorConfig,
                    prompt_config: {
                      ...formData.processorConfig.prompt_config!,
                      model_id: value,
                      max_input_character: model.maxInputCharacter,
                      max_output_tokens: model.maxOutputTokens,
                    },
                  },
                });
              }
            }}
            disabled={isStarterOrFree}
          >
            <SelectTrigger
              id="model_id"
              className={
                isStarterOrFree
                  ? 'cursor-not-allowed bg-muted w-full'
                  : 'w-fit'
              }
            >
              <SelectValue placeholder="Select AI model" />
            </SelectTrigger>
            <SelectContent>
              {aiModels
                .filter((m) => {
                  if (!m.isActive) return false;
                  if (needsWebSearch && !m.isWebSearchAvailable) return false;
                  return true;
                })
                .map((model) => (
                  <SelectItem
                    key={model.id}
                    value={model.id}
                    className="[&>span:last-child]:flex-1"
                  >
                    <span className="flex items-center w-full gap-4">
                      <span className="truncate flex-1">{model.name}</span>
                      {(() => {
                        const baseCredits = model.creditCostEstimate || 0;
                        const needsWebSearch =
                          formData.processorConfig?.prompt_config
                            ?.use_web_search ?? false;
                        const totalCredits = needsWebSearch
                          ? baseCredits + 1
                          : baseCredits;
                        return (
                          <span className="ml-auto flex flex-none items-center justify-center gap-1 text-xs font-bold text-primary bg-accent/50 w-12 py-0.5 rounded-full border border-accent/50 shrink-0">
                            <Coins className="h-2.5 w-2.5" />
                            <span>{totalCredits}</span>
                          </span>
                        );
                      })()}
                    </span>
                  </SelectItem>
                ))}
            </SelectContent>
          </Select>
          {currentPlan && isStarterOrFree && selectedModel && (
            <p className="font-medium text-warning text-xs">
              Starter plan locked to GPT-5 Mini
            </p>
          )}
        </div>
      )}

      {/* Web Search Toggle - Only for AI columns */}
      {isAiColumn && promptConfig && (
        <div className="space-y-2">
          <div className="flex items-center justify-between">
            <Label
              htmlFor="needs-web-search"
              className={`font-medium text-sm ${isStarterOrFree ? 'text-muted-foreground' : ''}`}
            >
              Does this prompt need to search the web?
              {isStarterOrFree && (
                <TooltipProvider>
                  <Tooltip>
                    <TooltipTrigger asChild>
                      <span className="ml-1 inline-flex cursor-help">
                        <Info className="h-3.5 w-3.5 text-muted-foreground" />
                      </span>
                    </TooltipTrigger>
                    <TooltipContent>
                      <p className="max-w-xs">
                        Web search is locked on {currentPlan?.title || 'Starter'} plan.
                        Upgrade to Teams plan or higher to enable web search.
                      </p>
                    </TooltipContent>
                  </Tooltip>
                </TooltipProvider>
              )}
            </Label>
            <TooltipProvider>
              <Tooltip>
                <TooltipTrigger asChild>
                  <span>
                    <Switch
                      id="needs-web-search"
                      className="data-[state=checked]:bg-primary"
                      checked={needsWebSearch}
                      onCheckedChange={(checked) =>
                        updatePromptConfig('use_web_search', checked)
                      }
                      disabled={isStarterOrFree}
                    />
                  </span>
                </TooltipTrigger>
                {isStarterOrFree && (
                  <TooltipContent>
                    <p>
                      Web search is locked on {currentPlan?.title || 'Starter'} plan.
                      Upgrade to Teams plan or higher to enable web search.
                    </p>
                  </TooltipContent>
                )}
              </Tooltip>
            </TooltipProvider>
          </div>
          {needsWebSearch && !isStarterOrFree && (
            <p className="text-muted-foreground text-xs">
              Web search enabled. The AI will access real-time information from
              the internet.
            </p>
          )}
        </div>
      )}

      {/* Description - Only for AI columns */}
      {isAiColumn && (
        <div className="space-y-2">
          {isSystemPrompt ? (
            <>
              <Label className="text-foreground font-medium">Description</Label>
              <div className="mt-2 p-3 bg-muted border rounded-lg text-foreground cursor-not-allowed">
                {formData.description}
              </div>
            </>
          ) : (
            <>
              <div className="flex items-center gap-2">
                <Label htmlFor="description">Description</Label>
                <TooltipProvider>
                  <Tooltip>
                    <TooltipTrigger asChild>
                      <Info className="h-4 w-4 cursor-help text-primary" />
                    </TooltipTrigger>
                    <TooltipContent>
                      <p>
                        A brief description of this AI column to help users understand
                        its purpose.
                      </p>
                    </TooltipContent>
                  </Tooltip>
                </TooltipProvider>
              </div>
              <Textarea
                id="description"
                value={formData.description}
                onChange={(e) => handleDescriptionChange(e.target.value)}
                placeholder="Enter a description for this AI column"
                className="min-h-[60px] resize-none"
                maxLength={1000}
              />
              <div className="flex items-center justify-between">
                <div className="text-muted-foreground text-xs">
                  {formData.description?.length || 0} / 1000 characters
                </div>
                <TooltipProvider>
                  <Tooltip>
                    <TooltipTrigger asChild>
                      <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        onClick={handleGenerateFromDescription}
                        disabled={
                          !formData.description?.trim() || isGeneratingDescription
                        }
                        className="h-7"
                      >
                        {isGeneratingDescription ? (
                          <>
                            <Loader2 className="mr-1.5 h-3 w-3 animate-spin" />
                            Generating...
                          </>
                        ) : (
                          <>
                            <Sparkles className="mr-1.5 h-3 w-3" />
                            {hasGeneratedDescription ? 'Regenerate' : 'Generate'}
                          </>
                        )}
                      </Button>
                    </TooltipTrigger>
                    <TooltipContent>
                      <p>
                        Uses the current description to generate system and user
                        prompts
                      </p>
                    </TooltipContent>
                  </Tooltip>
                </TooltipProvider>
              </div>
            </>
          )}
        </div>
      )}

      {/* AI Settings Section - Only for AI columns */}
      {isAiColumn && promptConfig && (
        <div className="space-y-6">
          <div>
            <h3 className="mb-4 font-semibold text-sm">AI Configuration</h3>
          </div>

          {/* Temperature — hidden for Solo/Starter plans */}
          {!isStarterOrFree && (
            <div className="space-y-2">
              <div className="flex items-center justify-between">
                <div className="flex items-center gap-2">
                  <Label htmlFor="temperature">Temperature</Label>
                  <TooltipProvider>
                    <Tooltip>
                      <TooltipTrigger asChild>
                        <Info className="h-4 w-4 cursor-help text-primary" />
                      </TooltipTrigger>
                      <TooltipContent>
                        <p>
                          Controls randomness in AI responses. Lower values are
                          more precise and deterministic, higher values are more
                          creative.
                        </p>
                      </TooltipContent>
                    </Tooltip>
                  </TooltipProvider>
                </div>
                <span className="text-muted-foreground text-sm">
                  {promptConfig.temperature || '0.7'}
                </span>
              </div>
              <Slider
                value={[Number.parseFloat(promptConfig.temperature || '0.7')]}
                onValueChange={(values) =>
                  updatePromptConfig('temperature', values[0].toString())
                }
                min={0}
                max={2}
                step={0.1}
                className="w-full"
              />
              <p className="text-muted-foreground text-xs">
                {getTemperatureLabel(promptConfig.temperature || '0.7')}
              </p>
            </div>
          )}

          {/* System Prompt */}
          {!isStarterOrFree && (
            <div className="space-y-2">
              <div className="flex items-center gap-2">
                <Label htmlFor="system_prompt">System Prompt</Label>
                <TooltipProvider>
                  <Tooltip>
                    <TooltipTrigger asChild>
                      <Info className="h-4 w-4 cursor-help text-primary" />
                    </TooltipTrigger>
                    <TooltipContent>
                      <p>
                        Instructions that define the AI's role and behavior.
                        This sets the context for how the AI should respond.
                      </p>
                    </TooltipContent>
                  </Tooltip>
                </TooltipProvider>
              </div>
              <Textarea
                id="system_prompt"
                value={promptConfig.system_prompt || ''}
                onChange={(e) =>
                  updatePromptConfig('system_prompt', e.target.value)
                }
                placeholder="Enter system prompt"
                rows={4}
                className="resize-none"
                maxLength={maxSystemPromptLimit}
              />
              <div className="flex items-center justify-start">
                <div className="text-muted-foreground text-xs">
                  {(promptConfig.system_prompt || '')?.length || 0} /{' '}
                  {maxSystemPromptLimit.toLocaleString()} characters
                </div>
                {(promptConfig.system_prompt || '')?.length >=
                  Math.max(0, maxSystemPromptLimit - 50) && (
                    <span className="ml-2 text-warning text-xs">
                      {(promptConfig.system_prompt || '')?.length >=
                        maxSystemPromptLimit
                        ? 'Character limit reached'
                        : 'Approaching limit'}
                    </span>
                  )}
              </div>
            </div>
          )}

          {/* User Prompt */}
          <div className="space-y-2">
            <div className="flex items-center gap-2">
              <Label htmlFor="user_prompt">User Prompt</Label>
              <TooltipProvider>
                <Tooltip>
                  <TooltipTrigger asChild>
                    <Info className="h-4 w-4 cursor-help text-primary" />
                  </TooltipTrigger>
                  <TooltipContent>
                    <p>
                      The main prompt that will be sent to the AI. Use{' '}
                      {'{{variable_name}}'} to reference table columns.
                    </p>
                  </TooltipContent>
                </Tooltip>
              </TooltipProvider>
            </div>
            <SlateColumnBadgeEditor
              key={editorKey}
              value={promptConfig.user_prompt || ''}
              onChange={(value: string) =>
                updatePromptConfig('user_prompt', value)
              }
              columns={tableColumns}
              placeholder="Enter main instructions, type / to insert columns"
              className="resize-none"
              maxLength={maxUserPromptLimit}
              showRequiredToggle={isAiColumn}
            />
            <div className="flex items-center justify-start text-muted-foreground text-xs">
              <span>
                {detectedColumns.length > 0 ? (
                  <>
                    ~{estimatedUserPromptLength.toLocaleString()} /{' '}
                    {maxUserPromptLimit.toLocaleString()} characters (estimated
                    with column values)
                  </>
                ) : (
                  <>
                    {(promptConfig.user_prompt || '').length || 0} /{' '}
                    {maxUserPromptLimit.toLocaleString()} characters
                  </>
                )}
              </span>
              {estimatedUserPromptLength >=
                Math.max(0, maxUserPromptLimit - 50) && (
                  <span className="ml-2 text-warning">
                    {estimatedUserPromptLength >= maxUserPromptLimit
                      ? 'Estimated character limit reached'
                      : 'Approaching limit'}
                  </span>
                )}
              {detectedColumns.length > 0 && (
                <span className="ml-2">
                  {detectedColumns.length} column
                  {detectedColumns.length !== 1 ? 's' : ''} detected
                </span>
              )}
            </div>
            {originalVariables.length > 0 && (
              <div className="mt-4">
                <VariableMappingSection
                  prompt={originalPromptTemplate || promptConfig.user_prompt || ''}
                  tableColumns={tableColumns}
                  variableMappings={variableMappings}
                  originalVariables={originalVariables}
                  onMappingsChange={(mappings, updatedPrompt) => {
                    setVariableMappings(mappings);
                    updatePromptConfig('user_prompt', updatedPrompt);
                    setTimeout(() => {
                      setEditorKey(prev => prev + 1);
                    }, 0);
                  }}
                  excludeColumnIds={[column.id]}
                />
              </div>
            )}
          </div>

          {/* Output Column Format */}
          {(() => {
            const rawFormat = promptConfig.output_column_format as unknown;
            const jsonSchemaFromFormat =
              typeof rawFormat === 'object' &&
              rawFormat !== null &&
              'response_format' in rawFormat &&
              typeof (rawFormat as { response_format?: { json_schema?: { schema?: unknown } } })
                .response_format?.json_schema?.schema === 'object'
                ? ((
                    rawFormat as {
                      response_format: { json_schema: { schema: Record<string, unknown> } };
                    }
                  ).response_format.json_schema.schema)
                : null;
            const isEmptyObject =
              typeof rawFormat === 'object' &&
              rawFormat !== null &&
              Object.keys(rawFormat).length === 0;
            const isSchemaOrString =
              typeof rawFormat === 'string' ||
              rawFormat === undefined ||
              rawFormat === null ||
              isEmptyObject ||
              jsonSchemaFromFormat !== null;
            const selectedFormat =
              jsonSchemaFromFormat !== null ||
              rawFormat === 'json' ||
              (isEmptyObject && promptConfig.output_type === 'json')
                ? 'json'
                : 'text';

            if (isSchemaOrString) {
              return (
                <div className="space-y-3">
                  <div className="space-y-2">
                    <div className="flex items-center gap-2">
                      <Label htmlFor="output_column_format">
                        Output Column Format
                      </Label>
                      <TooltipProvider>
                        <Tooltip>
                          <TooltipTrigger asChild>
                            <Info className="h-4 w-4 cursor-help text-primary" />
                          </TooltipTrigger>
                          <TooltipContent>
                            <p>The format of the output data (JSON, text, etc.).</p>
                          </TooltipContent>
                        </Tooltip>
                      </TooltipProvider>
                    </div>
                    <Select
                      value={selectedFormat}
                      onValueChange={(value) =>
                        patchPromptConfig({
                          output_column_format: value,
                          output_type: value === 'json' ? 'json' : 'text',
                        })
                      }
                    >
                      <SelectTrigger id="output_column_format">
                        <SelectValue placeholder="Select format" />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem value="text">Text</SelectItem>
                        <SelectItem value="json">JSON</SelectItem>
                      </SelectContent>
                    </Select>
                  </div>
                  {selectedFormat === 'json' && (
                    <JsonSchemaBuilder
                      value={jsonSchemaFromFormat}
                      onChange={(nextSchema) => {
                        if (!nextSchema) {
                          patchPromptConfig({
                            output_column_format: 'json',
                            output_type: 'json',
                          });
                          return;
                        }
                        const schemaName =
                          (column.displayName || column.name || 'output')
                            .trim()
                            .toLowerCase()
                            .replace(/[^a-z0-9_]+/g, '_')
                            .replace(/^_+|_+$/g, '') || 'output';
                        patchPromptConfig({
                          output_column_format: {
                            response_format: {
                              type: 'json_schema',
                              json_schema: {
                                name: schemaName,
                                schema: nextSchema,
                              },
                            },
                          },
                          output_type: 'json',
                        });
                      }}
                    />
                  )}
                </div>
              );
            }

            return (
              <div className="space-y-2 border-t pt-4">
                <div className="flex items-center gap-2">
                  <Label>Output Column Format</Label>
                  <TooltipProvider>
                    <Tooltip>
                      <TooltipTrigger asChild>
                        <Info className="h-4 w-4 cursor-help text-primary" />
                      </TooltipTrigger>
                      <TooltipContent>
                        <p>
                          Using JSON column mapping. Configure the mappings below.
                        </p>
                      </TooltipContent>
                    </Tooltip>
                  </TooltipProvider>
                </div>
                <div className="rounded-md border border-primary/24 bg-accent px-3 py-2">
                  <span className="font-medium text-primary text-sm">
                    Split JSON into columns
                  </span>
                  <p className="mt-1 text-primary text-xs">
                    {Object.keys(promptConfig.output_column_format).length} JSON
                    key
                    {Object.keys(promptConfig.output_column_format).length !== 1
                      ? 's'
                      : ''}{' '}
                    mapped
                  </p>
                </div>
              </div>
            );
          })()}

          {/* JSON Column Mapping - Only show if output_column_format is a non-empty plain column-mapping object */}
          {promptConfig.output_column_format &&
            typeof promptConfig.output_column_format === 'object' &&
            Object.keys(promptConfig.output_column_format).length > 0 &&
            !('response_format' in promptConfig.output_column_format) && (
              <div className="space-y-4 ">
                <div className="flex items-center gap-2">
                  <h4 className="font-semibold text-sm">JSON Column Mapping</h4>
                  <TooltipProvider>
                    <Tooltip>
                      <TooltipTrigger asChild>
                        <Info className="h-4 w-4 cursor-help text-primary" />
                      </TooltipTrigger>
                      <TooltipContent>
                        <p>
                          Map JSON keys from AI output to table columns. Each
                          JSON key will be stored in the selected column.
                        </p>
                      </TooltipContent>
                    </Tooltip>
                  </TooltipProvider>
                </div>
                <div className="space-y-3">
                  {Object.entries(promptConfig.output_column_format).map(
                    ([jsonKey, columnId]) => (
                      <div
                        key={jsonKey}
                        className="grid grid-cols-2 items-center gap-4 rounded-lg border bg-card p-3"
                      >
                        <div>
                          <Label className="mb-1 block text-muted-foreground text-xs">
                            JSON Key
                          </Label>
                          <p className="font-medium font-mono text-sm">
                            {jsonKey}
                          </p>
                        </div>
                        <div>
                          <Label className="mb-1 block text-muted-foreground text-xs">
                            Map to Column
                          </Label>
                          <Select
                            value={columnId}
                            onValueChange={(value) => {
                              const newMapping = {
                                ...(promptConfig.output_column_format as Record<
                                  string,
                                  string
                                >),
                                [jsonKey]: value,
                              };
                              updatePromptConfig(
                                'output_column_format',
                                newMapping
                              );
                            }}
                          >
                            <SelectTrigger>
                              <SelectValue placeholder="Select a column" />
                            </SelectTrigger>
                            <SelectContent>
                              {tableColumns
                                .filter((col) => col.id !== column.id)
                                .map((col) => (
                                  <SelectItem key={col.id} value={col.id}>
                                    {col.displayName ||
                                      col.name ||
                                      col.columnName}
                                  </SelectItem>
                                ))}
                            </SelectContent>
                          </Select>
                        </div>
                      </div>
                    )
                  )}
                </div>
              </div>
            )}
        </div>
      )}

      {/* Input Mapping Section - Editable for regular processors, visible for system prompts */}
      {(!isAiColumn || isSystemPrompt) && (
        <div className="space-y-4">
          <div className="flex items-center gap-2">
            <h3 className="font-semibold text-sm">Input Mapping</h3>
            <TooltipProvider>
              <Tooltip>
                <TooltipTrigger asChild>
                  <Info className="h-4 w-4 cursor-help text-primary" />
                </TooltipTrigger>
                <TooltipContent>
                  <p>
                    Maps processor input fields to table columns. Select which
                    columns provide data for each input field required by this
                    processor.
                  </p>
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
                {requiredInputParams.map((input: any, index: number) => renderInputField(input, false, index))}

                {optionalInputParams.length > 0 && (requiredInputParams.length > 0 || shownOptionalParams.length > 0) && (
                  <hr className="border-t border-dashed border-border" />
                )}

                {shownOptionalParams.map((input: any, index: number) => renderInputField(input, true, index))}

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
                            if (hiddenOptionalParams.length === 1) {
                              setIsOptionalInputPanelOpen(false);
                            }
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
          ) : inputMappingEntries.length === 0 ? (
            <p className="text-muted-foreground text-sm">
              No input mappings configured
            </p>
          ) : (
            <div className="rounded-lg border border-border overflow-hidden">
              <div className="px-3 py-2 bg-muted border-b border-border">
                <span className="text-sm font-medium text-foreground">Input mapping</span>
              </div>
              <div className="p-3 space-y-3">
                {inputMappingEntries.map(([fieldName, columnId]) => (
                  <div key={fieldName}>
                    <div className="flex items-center gap-1.5 mb-1">
                      <label className="text-xs text-muted-foreground">{fieldName}</label>
                    </div>
                    <div className="flex items-center gap-1.5">
                      <HierarchicalAutoComplete
                        placeholder="Select column"
                        value={columnId}
                        onChange={(value) => updateInputMapping(fieldName, value)}
                        options={filteredTableColumns}
                        autoDisableProcessorsWithoutPrompt={true}
                        className="flex-1"
                      />
                      {columnId && (
                        <button
                          type="button"
                          onClick={() => updateInputMapping(fieldName, '')}
                          className="h-9 w-9 flex items-center justify-center rounded border border-border text-muted-foreground hover:text-destructive hover:border-destructive/24 hover:bg-destructive/10 shrink-0 transition-colors"
                          title="Clear mapping"
                          aria-label="Clear mapping"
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
      )}

      {/* Output Mapping Section - Editable for action columns, Hidden for AI */}
      {!isAiColumn && (
        <div className="space-y-4">
          <div className="flex items-center gap-2">
            <h3 className="font-semibold text-sm">Output Mapping</h3>
            <TooltipProvider>
              <Tooltip>
                <TooltipTrigger asChild>
                  <Info className="h-4 w-4 cursor-help text-primary" />
                </TooltipTrigger>
                <TooltipContent>
                  {hasActionId ? (
                    <p>
                      Select which output fields from the action should be
                      enabled. Mapped outputs (saved) are locked in a separate
                      section. New selections appear in the editable section
                      below.
                    </p>
                  ) : (
                    <p>
                      Shows which processor output fields are mapped to table
                      columns. The arrow indicates the output field name and its
                      corresponding column.
                    </p>
                  )}
                </TooltipContent>
              </Tooltip>
            </TooltipProvider>
            {!hasActionId && (
              <>
                <Lock className="h-3 w-3 text-primary" />
                <span className="text-primary text-xs">(View only)</span>
              </>
            )}
          </div>

          {hasActionId ? (
            // Editable output mapping for action columns
            <>
              {actionError ? (
                <div className="rounded-md border border-destructive/24 bg-destructive/10 p-3">
                  <p className="text-destructive text-sm">{actionError}</p>
                  <p className="mt-1 text-destructive text-xs">
                    Falling back to view-only mode.
                  </p>
                </div>
              ) : actionData?.outputParameterSchema &&
                actionData.outputParameterSchema.length > 0 ? (
                <div className="rounded-lg border border-border overflow-hidden">
                  <div className="flex items-center justify-between px-3 py-2 bg-muted border-b border-border">
                    <span className="text-sm font-medium text-foreground">Output columns</span>
                    <span className="text-xs text-muted-foreground">
                      {outputCategories.alreadyMapped.length + outputCategories.newlySelected.length} column
                      {(outputCategories.alreadyMapped.length + outputCategories.newlySelected.length) !== 1 ? 's' : ''}
                    </span>
                  </div>
                  <div className="p-3 space-y-3">
                    {/* Target table badge for multi-output */}
                    {isMultiOutputFormat && (
                      <div className="flex items-center gap-2 rounded-md border border-primary/24 bg-accent px-3 py-2">
                        <Info className="h-3.5 w-3.5 text-primary shrink-0" />
                        <span className="text-xs text-primary">
                          Output columns are mapped to table:{' '}
                          <span className="font-semibold">
                            {targetTableName ?? 'Loading…'}
                          </span>
                        </span>
                      </div>
                    )}

                    {/* Selected outputs grid - alreadyMapped (locked) + newlySelected */}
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

                    {/* Add output fields button */}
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

                    {/* Output chip panel */}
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
                                    if (outputCategories.unselected.length === 1) {
                                      setIsOutputPanelOpen(false);
                                    }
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
                <p className="text-muted-foreground text-sm">
                  No output parameters available for this action.
                </p>
              )}
            </>
          ) : (
            // View-only output mapping for non-action columns
            <>
              {outputMappingEntries.length === 0 ? (
                <p className="text-muted-foreground text-sm">
                  No output mappings configured
                </p>
              ) : (
                <div className="space-y-2 rounded-md bg-accent p-3">
                  {outputMappingEntries.map(([fieldName, value]) => {
                    // Handle both old format (string) and new format (boolean)
                    const columnId = typeof value === 'string' ? value : null;
                    return columnId ? (
                      <div key={fieldName} className="flex items-center gap-2">
                        <span className="font-medium text-primary text-sm">
                          {fieldName}
                        </span>
                        <span className="text-primary text-sm">→</span>
                        <span className="text-primary text-sm">
                          {getColumnNameById(columnId)}
                        </span>
                      </div>
                    ) : null;
                  })}
                </div>
              )}
            </>
          )}
        </div>
      )}

      {/* Auto trigger - before Run Conditions (edited in parent) */}
      <div className="flex items-center justify-between rounded-lg border p-4">
        <div className="space-y-0.5">
          <Label
            htmlFor="processor-auto-trigger"
            className="font-medium text-sm"
          >
            Auto trigger
          </Label>
          <p className="text-muted-foreground text-xs">
            When enabled, this action and all downstream actions trigger automatically whenever the input column receives new data.
          </p>
        </div>
        <Switch
          id="processor-auto-trigger"
          className="data-[state=checked]:bg-primary"
          checked={
            formData.processorConfig?.run_settings?.auto_trigger ?? false
          }
          onCheckedChange={(checked) =>
            onChange({
              ...formData,
              processorConfig: {
                ...formData.processorConfig,
                run_settings: {
                  ...formData.processorConfig?.run_settings,
                  auto_trigger: checked,
                },
              },
            })
          }
        />
      </div>

      {/* Run Settings Section - View Only (only for regular processors) */}
      {!isAiColumn && (
        <div className="space-y-4">
          <div className="flex items-center gap-2">
            <h3 className="font-semibold text-sm">Run Settings</h3>
            <TooltipProvider>
              <Tooltip>
                <TooltipTrigger asChild>
                  <Info className="h-4 w-4 cursor-help text-primary" />
                </TooltipTrigger>
                <TooltipContent>
                  <p>
                    Configuration that determines when and how this processor
                    runs, including dependencies and trigger conditions.
                  </p>
                </TooltipContent>
              </Tooltip>
            </TooltipProvider>
            <Lock className="h-3 w-3 text-primary" />
            <span className="text-primary text-xs">(View only)</span>
          </div>

          <div className="space-y-4 rounded-md bg-accent p-3">
            {/* Auto Trigger */}
            {/* <div className="flex items-center gap-3">
            <Checkbox
              id="auto_trigger"
              checked={formData.processorConfig.run_settings.auto_trigger}
              disabled
              className="opacity-60"
            />
            <Label htmlFor="auto_trigger" className="text-sm text-primary">
              Auto Trigger
            </Label>
          </div> */}

            {/* Depends On */}
            <div className="space-y-2">
              <div className="flex items-center gap-2">
                <Label className="text-primary text-sm">Depends On</Label>
                <TooltipProvider>
                  <Tooltip>
                    <TooltipTrigger asChild>
                      <Info className="h-3 w-3 cursor-help text-primary" />
                    </TooltipTrigger>
                    <TooltipContent>
                      <p>
                        Columns that this processor depends on. The processor
                        will wait for these columns to have values before
                        executing.
                      </p>
                    </TooltipContent>
                  </Tooltip>
                </TooltipProvider>
              </div>
              {formData.processorConfig.run_settings.depends_on.length === 0 ? (
                <p className="text-muted-foreground text-sm">
                  No dependencies configured
                </p>
              ) : (
                <div className="flex flex-wrap gap-2">
                  {formData.processorConfig.run_settings.depends_on.map(
                    (colId) => (
                      <span
                        key={colId}
                        className="rounded bg-accent px-2 py-1 text-primary text-xs"
                      >
                        {getColumnNameById(colId)}
                      </span>
                    )
                  )}
                </div>
              )}
            </div>

            {/* Trigger Columns */}
            <div className="space-y-2">
              <div className="flex items-center gap-2">
                <Label className="text-primary text-sm">Trigger Columns</Label>
                <TooltipProvider>
                  <Tooltip>
                    <TooltipTrigger asChild>
                      <Info className="h-3 w-3 cursor-help text-primary" />
                    </TooltipTrigger>
                    <TooltipContent>
                      <p>
                        Columns that trigger this processor to run when their
                        values change. This processor will automatically execute
                        when any of these columns are updated.
                      </p>
                    </TooltipContent>
                  </Tooltip>
                </TooltipProvider>
              </div>
              {formData.processorConfig.run_settings.trigger_columns.length ===
                0 ? (
                <p className="text-muted-foreground text-sm">
                  No trigger columns configured
                </p>
              ) : (
                <div className="flex flex-wrap gap-2">
                  {formData.processorConfig.run_settings.trigger_columns.map(
                    (colId) => (
                      <span
                        key={colId}
                        className="rounded bg-accent px-2 py-1 text-primary text-xs"
                      >
                        {getColumnNameById(colId)}
                      </span>
                    )
                  )}
                </div>
              )}
            </div>

            {/* Run Conditions */}
            {/* <div className="space-y-2">
            <Label className="text-sm text-primary">Run conditions</Label>
            <p className="text-sm text-primary bg-card p-2 rounded border border-primary/24 min-h-[40px]">
              {formData.processorConfig.run_settings.run_conditions || 'No conditions configured'}
            </p>
          </div> */}
          </div>
        </div>
      )}
    </div>
  );
};
