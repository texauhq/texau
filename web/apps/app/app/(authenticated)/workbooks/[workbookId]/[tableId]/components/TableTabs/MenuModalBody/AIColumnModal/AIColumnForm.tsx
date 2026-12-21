'use client';

import { useBillingEnabled } from '@/providers/CapabilitiesProvider';
import { aiLockedForPlan } from '@/billing/aiPlanLock';
import type { AiModel, TableColumn } from '@/services/types';
import { useWorkspaceTablesApi } from '@/services/workspaceTablesApi';
import { useBillingSubscription } from '@/store/hooks/useBilling';
import { Button } from '@repo/design-system/components/ui/button';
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
import { Switch } from '@repo/design-system/components/ui/switch';
import { Textarea } from '@repo/design-system/components/ui/textarea';
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from '@repo/design-system/components/ui/tooltip';
import { Info, Loader2, Sparkles, Coins } from 'lucide-react';
import { Play, RotateCw, X } from 'lucide-react';
import type React from 'react';
import { useEffect, useMemo, useRef, useState } from 'react';
import { SlateColumnBadgeEditor } from '../EditColumnModal/ColumnBadgeEditor';
import { JsonSchemaBuilder } from './JsonSchemaBuilder';
import { VariableMappingSection } from './VariableMappingSection';

interface TestResult {
  rowId: string;
  content: string | object;
  contentType: 'json' | 'text';
  rawResponse: any;
}

// Detect UUID column references: {{8-4-4-4-12}} or {{8-4-4-4-12?}}
const detectColumns = (prompt: string): string[] => {
  if (!prompt) {
    return [];
  }
  // Match {{uuid}} or {{uuid?}} - extract just the UUID without the ?
  const regex =
    /\{\{([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})(?:\?)?\}\}/gi;
  return [...new Set([...prompt.matchAll(regex)].map((m) => m[1]))];
};

// Detect named variable references: {{variable_name}} or {{variable_name?}} (non-UUID)
const detectVariables = (prompt: string): string[] => {
  if (!prompt) {
    return [];
  }
  const uuidPattern =
    /\{\{[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}(?:\?)?\}\}/gi;
  const withoutUuids = prompt.replace(uuidPattern, '');
  // Match {{variable_name}} or {{variable_name?}} - capture name before optional ?
  const varRegex = /\{\{([a-zA-Z0-9_ ]+?)(\?)?\}\}/g;
  const seen = new Set<string>();
  return [...withoutUuids.matchAll(varRegex)]
    .map((m) => m[1]) // Get the variable name (group 1), the ? is in group 2 if present
    .filter((v) => {
      if (seen.has(v)) {
        return false;
      }
      seen.add(v);
      return true;
    });
};

interface AIColumnFormProps {
  formData: {
    displayName: string;
    description: string;
    systemPrompt: string;
    userPrompt: string;
    modelId: string;
    maxOutputTokens: number;
    temperature: string;
    maxInputCharacter: number;
    outputColumnFormat: string;
    outputType: string;
    jsonSchema?: Record<string, unknown> | null;
  };
  onChange: (data: any) => void;
  tableColumns: TableColumn[];
  sampleRowData?: Record<string, any>;
  onValidationChange?: (isValid: boolean) => void;
  // AI Generation props
  onGenerateDescription?: () => void;
  isGeneratingDescription?: boolean;
  hasGeneratedDescription?: boolean;
  generatedPromptKey?: number;
  // Web Search props
  needsWebSearch?: boolean;
  onWebSearchChange?: (value: boolean) => void;
  // Test props
  onTest?: () => void;
  isTesting?: boolean;
  testResult?: TestResult | null;
  onRegenerate?: () => void;
  isRegenerating?: boolean;
  // Variable Mapping props
  variableMappings?: Record<string, string>;
  onVariableMappingsChange?: (mappings: Record<string, string>) => void;
  // Source prop to determine if description is required
  source?: 'user' | 'system';
  aiModels?: AiModel[];
  /** Optional list of column IDs to exclude (prevents self-mapping) */
  excludeColumnIds?: string[];
}

export const AIColumnForm: React.FC<AIColumnFormProps> = ({
  formData,
  onChange,
  tableColumns,
  sampleRowData,
  onValidationChange,
  onGenerateDescription,
  isGeneratingDescription = false,
  hasGeneratedDescription = false,
  generatedPromptKey = 0,
  needsWebSearch = false,
  onWebSearchChange,
  onTest,
  isTesting = false,
  testResult,
  onRegenerate,
  isRegenerating = false,
  variableMappings = {},
  onVariableMappingsChange,
  source = 'user',
  aiModels = [],
  excludeColumnIds = [],
}) => {
  const { isAuthReady } = useWorkspaceTablesApi();
  const { currentPlan } = useBillingSubscription();
  const billing = useBillingEnabled();
  const [showResult, setShowResult] = useState(false);

  // Track original variable names to preserve them after replacement with column IDs
  const [originalVariables, setOriginalVariables] = useState<string[]>([]);
  // Track the original prompt template before any variable replacements
  const [originalPromptTemplate, setOriginalPromptTemplate] = useState<string>('');
  // Force remount when variable mappings change (for Slate editor to pick up new content)
  const [mappingUpdateKey, setMappingUpdateKey] = useState(0);
  // Track if we've already captured the template for these variables
  const hasCapturedTemplateRef = useRef(false);
  // Track previous values to prevent infinite loops
  const prevUserPromptRef = useRef<string>('');
  const prevDetectedVarsRef = useRef<string[]>([]);
  const isUpdatingRef = useRef(false);
  const isStarterOrFree = aiLockedForPlan(billing, currentPlan);

  // Detect UUID column references: {{8-4-4-4-12}}
  const detectColumns = (prompt: string): string[] => {
    if (!prompt) return [];
    const regex =
      /\{\{([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})(?:\?)?\}\}/gi;
    const matches: string[] = [];
    for (const match of prompt.matchAll(regex)) {
      matches.push(match[1]);
    }
    return [...new Set(matches)];
  };

  // Detect columns from user prompt only
  // Exclude mapped variable column IDs to prevent duplicate badges
  const detectedColumns = useMemo(() => {
    const allDetected = detectColumns(formData.userPrompt);
    // Get all mapped column IDs
    const mappedColumnIds = new Set(
      Object.values(variableMappings).filter(Boolean)
    );
    // Exclude mapped columns from detectedColumns to avoid duplicates
    return allDetected.filter((colId) => !mappedColumnIds.has(colId));
  }, [formData.userPrompt, variableMappings]);

  // Count how many original variables are NOT yet mapped
  const unmappedVariables = useMemo(() => {
    return originalVariables.filter((varName) => !variableMappings[varName]);
  }, [originalVariables, variableMappings]);

  // Count how many original variables ARE mapped
  const mappedVariables = useMemo(() => {
    return originalVariables.filter((varName) => variableMappings[varName]);
  }, [originalVariables, variableMappings]);

  // Total inputs = detectedColumns (already UUID refs) + mapped variables (now UUID refs)
  const totalInputs = useMemo(() => {
    return detectedColumns.length + mappedVariables.length;
  }, [detectedColumns.length, mappedVariables.length]);

  // Single unified effect to handle variable tracking and template management
  // Uses refs to prevent infinite loops
  useEffect(() => {
    // Prevent recursive updates
    if (isUpdatingRef.current) {
      isUpdatingRef.current = false;
      return;
    }

    const currentPrompt = formData.userPrompt || '';
    const currentDetected = detectVariables(currentPrompt);
    const currentDetectedCols = detectColumns(currentPrompt);

    // Filter out variables that are no longer in the prompt (either as variables or mapped columns)
    const hasAnyVariables = currentDetected.length > 0 || Object.keys(variableMappings).some(v => currentDetectedCols.includes(variableMappings[v]));

    // Handle empty prompt or no variables
    if (!hasAnyVariables) {
      if (originalVariables.length > 0 || originalPromptTemplate || Object.keys(variableMappings).length > 0) {
        isUpdatingRef.current = true;
        setOriginalVariables([]);
        setOriginalPromptTemplate('');
        hasCapturedTemplateRef.current = false;
        if (onVariableMappingsChange && Object.keys(variableMappings).length > 0) {
          onVariableMappingsChange({});
        }
      }
      prevUserPromptRef.current = currentPrompt;
      prevDetectedVarsRef.current = currentDetected;
      return;
    }

    // Check if prompt actually changed
    const promptChanged = prevUserPromptRef.current !== currentPrompt;
    const detectedChanged = JSON.stringify(prevDetectedVarsRef.current) !== JSON.stringify(currentDetected);

    if (!promptChanged && !detectedChanged && hasCapturedTemplateRef.current) {
      return; // Nothing changed, skip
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
      if (removedVariables.length > 0 && onVariableMappingsChange) {
        const updatedMappings = { ...variableMappings };
        let hasChanges = false;
        removedVariables.forEach(varName => {
          if (updatedMappings[varName]) {
            delete updatedMappings[varName];
            hasChanges = true;
          }
        });
        if (hasChanges) {
          onVariableMappingsChange(updatedMappings);
        }
      }
    }

    // Update refs
    prevUserPromptRef.current = currentPrompt;
    prevDetectedVarsRef.current = currentDetected;
    // Only depend on formData.userPrompt and variableMappings (not originalVariables or detectedVariables)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [formData.userPrompt, variableMappings]);

  // Detect named variables from user prompt ({{variable_name}} style, non-UUID)
  const detectedVariables = useMemo(() => {
    return detectVariables(formData.userPrompt);
  }, [formData.userPrompt]);

  // Validate columns have data in first row
  const emptyColumns = useMemo(() => {
    if (!sampleRowData || detectedColumns.length === 0) return [];

    return detectedColumns.filter((columnId) => {
      const cellData = sampleRowData[columnId];
      if (!cellData) {
        return true;
      }
      // Handle both { value: ... } objects and raw primitive values
      const value =
        typeof cellData === 'object' && 'value' in cellData
          ? (cellData as Record<string, unknown>).value
          : cellData;
      return (
        value === null ||
        value === undefined ||
        (typeof value === 'string' && value.trim() === '')
      );
    });
  }, [detectedColumns, sampleRowData]);

  // Notify parent about validation state
  useEffect(() => {
    if (onValidationChange) {
      // Form is invalid if there are unmapped variables
      const isValid = unmappedVariables.length === 0;
      onValidationChange(isValid);
    }
  }, [onValidationChange, unmappedVariables]);

  // Show result when testResult is available
  useEffect(() => {
    if (testResult) {
      setShowResult(true);
    }
  }, [testResult]);

  // When web search is toggled on, check if current model supports it; if not, auto-select first compatible model
  useEffect(() => {
    if (!needsWebSearch || !formData.modelId || aiModels.length === 0) return;
    const currentModel = aiModels.find((m) => m.id === formData.modelId);
    if (currentModel && !currentModel.isWebSearchAvailable) {
      const firstWebSearchModel = aiModels.find(
        (m) => m.isActive && m.isWebSearchAvailable
      );
      if (firstWebSearchModel) {
        onChange({
          ...formData,
          modelId: firstWebSearchModel.id,
          maxInputCharacter: firstWebSearchModel.maxInputCharacter,
          maxOutputTokens: firstWebSearchModel.maxOutputTokens,
        });
      }
    }
  }, [needsWebSearch, formData.modelId, aiModels, onChange]);

  // Handle form field changes
  const handleChange = (field: string, value: any) => {
    onChange({
      ...formData,
      [field]: value,
    });
  };

  const selectedModel = aiModels.find((m) => m.id === formData.modelId);

  // Calculate character limits based on selected model (divide maxInputCharacter by 2)
  const maxSystemPromptLimit = useMemo(() => {
    if (!selectedModel?.maxInputCharacter) return 1000;
    return Math.floor(selectedModel.maxInputCharacter / 2);
  }, [selectedModel]);

  const maxUserPromptLimit = useMemo(() => {
    if (!selectedModel?.maxInputCharacter) return 1000;
    return Math.floor(selectedModel.maxInputCharacter / 2);
  }, [selectedModel]);

  // Estimate resolved character count by replacing {{column-id}} with actual sample values
  const estimateResolvedLength = (prompt: string): number => {
    if (!prompt || !sampleRowData) return prompt?.length || 0;
    const uuidPattern =
      /\{\{([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})(?:\?)?\}\}/gi;
    let resolved = prompt;
    for (const match of prompt.matchAll(uuidPattern)) {
      const colId = match[1];
      const cellData = sampleRowData[colId];
      const value =
        cellData && typeof cellData === 'object' && 'value' in cellData
          ? cellData.value
          : cellData;
      // Only replace when we have an actual value — no data means leave the placeholder
      // so its length is still counted rather than deflating the estimate to 0
      if (value !== null && value !== undefined && value !== '') {
        resolved = resolved.replaceAll(match[0], String(value));
      }
    }
    return resolved.length;
  };

  const estimatedUserPromptLength = useMemo(() => {
    return estimateResolvedLength(formData.userPrompt);
  }, [formData.userPrompt, sampleRowData]);

  // Get temperature label
  const getTemperatureLabel = (temp: string): string => {
    const num = Number.parseFloat(temp);
    if (num <= 0.3) return 'Precise';
    if (num <= 0.7) return 'Balanced';
    if (num <= 1.0) return 'Creative';
    return 'Very Creative';
  };

  return (
    <div className="space-y-4 py-2">
      {/* Display Name */}
      <div className="space-y-1.5">
        <div className="flex items-center gap-2">
          <Label htmlFor="displayName" className="text-sm">
            Display name <span className="text-destructive">*</span>
          </Label>
          <TooltipProvider>
            <Tooltip>
              <TooltipTrigger asChild>
                <Info className="h-3.5 w-3.5 cursor-help text-primary" />
              </TooltipTrigger>
              <TooltipContent>
                <p>The name of the AI column as it will appear in your table</p>
              </TooltipContent>
            </Tooltip>
          </TooltipProvider>
        </div>
        <Input
          id="displayName"
          value={formData.displayName}
          onChange={(e) => handleChange('displayName', e.target.value)}
          placeholder="e.g., AI Analysis"
          className="h-9"
        />
      </div>

      {/* AI Model Selection */}
      <div className="space-y-1.5">
        <Label htmlFor="modelId">
          AI Model <span className="text-destructive">*</span>
        </Label>
        {currentPlan && isStarterOrFree ? (
          // For Starter/Free plans: Show locked model display
          <div>
            <div
              className="inline-flex h-9 cursor-not-allowed items-center justify-between rounded-md border border-border bg-muted px-3 py-2"
              title="Your plan is locked to GPT-5 Mini"
            >
              <span className="text-foreground text-sm">
                {selectedModel?.name || 'GPT-5 Mini'}
              </span>
              <Info className="ml-2 h-3.5 w-3.5 text-muted-foreground" />
            </div>
            <p className="mt-1.5 text-muted-foreground text-xs">
              {currentPlan.title} plan locked to GPT-5 Mini
            </p>
          </div>
        ) : (
          // For Teams+ plans: Show dropdown
          <Select
            value={formData.modelId}
            onValueChange={(value) => {
              const model = aiModels.find((m) => m.id === value);
              onChange({
                ...formData,
                modelId: value,
                ...(model
                  ? {
                    maxInputCharacter: model.maxInputCharacter,
                    maxOutputTokens: model.maxOutputTokens,
                  }
                  : {}),
              });
            }}
          >
            <SelectTrigger
              id="modelId"
              className="w-fit"
            >
              <SelectValue placeholder="Select AI model" />
            </SelectTrigger>
            <SelectContent>
              {aiModels
                .filter((m) => {
                  // Filter by active status
                  if (!m.isActive) return false;
                  // If web search is enabled, only show models that support it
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
                      {billing && (() => {
                        const baseCredits = model.creditCostEstimate || 0;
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
        )}
      </div>

      {/* Web Search Toggle */}
      {onWebSearchChange && (
        <div className="space-y-2">
          <div className="flex items-center justify-between">
            <Label
              htmlFor="webSearch"
              className={`text-sm ${isStarterOrFree ? 'text-muted-foreground' : ''}`}
            >
              Does this prompt need to search the web?
            </Label>
            <TooltipProvider>
              <Tooltip>
                <TooltipTrigger asChild>
                  <span>
                    <Switch
                      id="webSearch"
                      checked={needsWebSearch}
                      onCheckedChange={onWebSearchChange}
                      disabled={isStarterOrFree}
                    />
                  </span>
                </TooltipTrigger>
                {isStarterOrFree && (
                  <TooltipContent>
                    <p>Not available in this plan</p>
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

      {/* Description */}
      <div className="space-y-1.5">
        <div className="flex items-center gap-2">
          <Label htmlFor="description" className="text-sm">
            Description{source === 'user' && <span className="text-destructive">*</span>}
          </Label>
          <TooltipProvider>
            <Tooltip>
              <TooltipTrigger asChild>
                <Info className="h-3.5 w-3.5 cursor-help text-primary" />
              </TooltipTrigger>
              <TooltipContent>
                <p>Description for this AI column</p>
              </TooltipContent>
            </Tooltip>
          </TooltipProvider>
        </div>
        <Textarea
          id="description"
          value={formData.description}
          onChange={(e) => handleChange('description', e.target.value)}
          placeholder="e.g., Analyzes text data and extracts insights"
          className="min-h-[60px]"
          maxLength={1000}
          required={source === 'user'}
        />
        <div className="flex items-center justify-between">
          <div className="text-muted-foreground text-xs">
            {formData.description?.length || 0} / 1000 characters
          </div>
          {/* Generate Button with Tooltip */}
          {onGenerateDescription && (
            <TooltipProvider>
              <Tooltip>
                <TooltipTrigger asChild>
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    onClick={onGenerateDescription}
                    disabled={
                      !formData.description?.trim() || isGeneratingDescription
                    }
                    className="h-7"
                  >
                    {isGeneratingDescription ? (
                      <>
                        <Loader2 className="mr-1.5 h-3 w-3 animate-spin" />{' '}
                        Generating...
                      </>
                    ) : (
                      <>
                        <Sparkles className="mr-1.5 h-3 w-3" />{' '}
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
          )}
        </div>
      </div>
      {!isStarterOrFree && (
        <div className="space-y-1.5">
          <div className="flex items-center gap-2">
            <Label htmlFor="systemPrompt" className="text-sm">
              System Prompt
            </Label>
            <TooltipProvider>
              <Tooltip>
                <TooltipTrigger asChild>
                  <Info className="h-3.5 w-3.5 cursor-help text-primary" />
                </TooltipTrigger>
                <TooltipContent>
                  <p>Instructions that define the AI's role and behavior.</p>
                </TooltipContent>
              </Tooltip>
            </TooltipProvider>
          </div>
          <Textarea
            id="systemPrompt"
            value={formData.systemPrompt}
            onChange={(e) => {
              const value = e.target.value;
              // Simply update - maxLength prop will handle the limit
              handleChange('systemPrompt', value);
            }}
            placeholder="e.g., You are an expert analyst."
            className="min-h-20"
            maxLength={maxSystemPromptLimit}
          />
          <div className="flex items-center justify-start">
            <div className="text-muted-foreground text-xs">
              {formData.systemPrompt?.length || 0} /{' '}
              {maxSystemPromptLimit.toLocaleString()} characters
            </div>
            {formData.systemPrompt?.length >=
              Math.max(0, maxSystemPromptLimit - 50) && (
                <span className="ml-2 text-warning text-xs">
                  {formData.systemPrompt.length >= maxSystemPromptLimit
                    ? 'Character limit reached'
                    : 'Approaching limit'}
                </span>
              )}
          </div>
        </div>
      )}

      {/* User Prompt */}
      <div className="space-y-1.5">
        <div className="flex items-center gap-2">
          <Label htmlFor="userPrompt" className="text-sm">
            User Prompt <span className="text-destructive">*</span>
          </Label>
          <TooltipProvider>
            <Tooltip>
              <TooltipTrigger asChild>
                <Info className="h-3.5 w-3.5 cursor-help text-primary" />
              </TooltipTrigger>
              <TooltipContent>
                <p>
                  The main instructions for the AI. Type / to insert column
                  references.
                </p>
              </TooltipContent>
            </Tooltip>
          </TooltipProvider>
        </div>
        <SlateColumnBadgeEditor
          key={`${mappingUpdateKey}-${generatedPromptKey}`}
          value={formData.userPrompt}
          onChange={(value: string) => handleChange('userPrompt', value)}
          columns={tableColumns}
          placeholder="e.g., Analyze this data. Type / to insert columns"
          className="min-h-20"
          maxLength={maxUserPromptLimit}
          showRequiredToggle={true}
        />
        <div className="flex items-center justify-start">
          <div className="text-muted-foreground text-xs">
            {detectedColumns.length > 0 &&
              estimatedUserPromptLength !== (formData.userPrompt?.length || 0) ? (
              <>
                ~{estimatedUserPromptLength.toLocaleString()} /{' '}
                {maxUserPromptLimit.toLocaleString()} characters (estimated with
                column values)
              </>
            ) : (
              <>
                {formData.userPrompt?.length || 0} /{' '}
                {maxUserPromptLimit.toLocaleString()} characters
              </>
            )}
          </div>
          {estimatedUserPromptLength >=
            Math.max(0, maxUserPromptLimit - 50) && (
              <span className="ml-2 text-warning text-xs">
                {estimatedUserPromptLength >= maxUserPromptLimit
                  ? 'Estimated character limit reached'
                  : 'Approaching limit'}
              </span>
            )}
        </div>
      </div>

      {/* Variable Mapping Section — Show for {{variable}} style placeholders */}
      {originalVariables.length > 0 && onVariableMappingsChange && (
        <VariableMappingSection
          prompt={originalPromptTemplate || formData.userPrompt}
          tableColumns={tableColumns}
          variableMappings={variableMappings}
          originalVariables={originalVariables}
          onMappingsChange={(mappings, updatedPrompt) => {
            // First update the mappings
            onVariableMappingsChange(mappings);
            // Update the userPrompt with {{column-uuid}} instead of {{variable_name}}
            handleChange('userPrompt', updatedPrompt);
            // Force Slate editor remount to pick up the new content with badges
            // Use setTimeout to ensure React processes the state update first
            setTimeout(() => {
              setMappingUpdateKey(prev => prev + 1);
            }, 0);
          }}
          excludeColumnIds={excludeColumnIds}
        />
      )}

      {/* Input reference banner — shown when prompt references columns or has variables */}
      {(detectedColumns.length > 0 || originalVariables.length > 0) && (
        <div className="space-y-1.5 rounded-md border border-primary/24 bg-accent px-3 py-2">
          <div className="flex flex-wrap gap-1">
            {detectedColumns.map((colId) => {
              const col = tableColumns.find((c) => c.id === colId);
              const name =
                col?.displayName || col?.name || col?.columnName || colId;
              const isEmpty = emptyColumns.includes(colId);
              return (
                <span
                  key={colId}
                  className={`inline-flex items-center rounded px-1.5 py-0.5 font-medium text-xs ${isEmpty
                      ? 'bg-warning/10 text-warning'
                      : 'bg-accent text-primary'
                    }`}
                >
                  {name}
                  {isEmpty && ' (no data)'}
                </span>
              );
            })}
            {mappedVariables.map((varName) => {
              const columnId = variableMappings[varName];
              const col = tableColumns.find((c) => c.id === columnId);
              const name = col?.displayName || col?.name || col?.columnName || varName;
              return (
                <span
                  key={varName}
                  className="inline-flex items-center rounded bg-success/10 px-1.5 py-0.5 font-medium text-success text-xs"
                >
                  {name} ✓
                </span>
              );
            })}
            {detectedVariables.map((varName) => (
              <span
                key={varName}
                className="inline-flex items-center rounded bg-accent px-1.5 py-0.5 font-medium text-primary text-xs"
              >
                {'{{'}
                {varName}
                {'}}'}
              </span>
            ))}
          </div>
          <p className="font-medium text-primary text-xs">
            {totalInputs} input
            {totalInputs !== 1 ? 's' : ''} referenced in this prompt
          </p>
          {unmappedVariables.length > 0 && (
            <p className="text-destructive text-xs">
              {unmappedVariables.length} variable
              {unmappedVariables.length !== 1 ? 's' : ''} need mapping
            </p>
          )}
          {emptyColumns.length > 0 && (
            <p className="text-warning text-xs">
              {emptyColumns.length} column
              {emptyColumns.length !== 1 ? 's have' : ' has'} no data in the
              sample row, the AI may receive an empty value.
            </p>
          )}
        </div>
      )}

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
                      Controls randomness in AI responses. Lower values are more
                      precise and deterministic, higher values are more
                      creative.
                    </p>
                  </TooltipContent>
                </Tooltip>
              </TooltipProvider>
            </div>
            <span className="text-muted-foreground text-sm">
              {formData.temperature || '0.1'}
            </span>
          </div>
          <Slider
            value={[Number.parseFloat(formData.temperature || '0.1')]}
            onValueChange={(values) =>
              handleChange('temperature', values[0].toString())
            }
            min={0}
            max={2}
            step={0.1}
            className="w-full"
          />
          <p className="text-muted-foreground text-xs">
            {getTemperatureLabel(formData.temperature || '0.1')}
          </p>
        </div>
      )}

      {/* Test Button */}
      {onTest && (
        <div className="space-y-3">
          <Button
            variant="outline"
            onClick={() => {
              setShowResult(true);
              onTest();
            }}
            disabled={
              isTesting ||
              !formData.modelId ||
              !formData.userPrompt.trim() ||
              unmappedVariables.length > 0
            }
            className="w-full"
          >
            {isTesting ? (
              <>
                <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                Testing...
              </>
            ) : (
              <>
                <Play className="mr-2 h-4 w-4" />
                Test Prompt
              </>
            )}
          </Button>

          {/* Test Results */}
          {showResult && testResult && (
            <div className="space-y-2">
              <div className="flex items-center justify-between">
                <Label className="font-medium text-foreground">Test Result</Label>
                <div className="flex items-center gap-2">
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() => {
                      setShowResult(false);
                    }}
                    disabled={isTesting || isRegenerating}
                    className="h-8"
                    aria-label="Close test results"
                  >
                    <X className="h-4 w-4" />
                  </Button>
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() => {
                      onRegenerate?.();
                    }}
                    disabled={isTesting || isRegenerating}
                    className="h-8"
                  >
                    {isRegenerating ? (
                      <>
                        <Loader2 className="mr-1.5 h-3.5 w-3.5 animate-spin" />
                        Regenerating...
                      </>
                    ) : (
                      <>
                        <RotateCw className="mr-1.5 h-3.5 w-3.5" />
                        Regenerate
                      </>
                    )}
                  </Button>
                </div>
              </div>
              <div className="max-h-96 overflow-auto rounded-lg border bg-muted p-4">
                {testResult.contentType === 'json' ? (
                  <pre className="whitespace-pre-wrap font-mono text-foreground text-xs">
                    {typeof testResult.content === 'string'
                      ? testResult.content
                      : JSON.stringify(testResult.content, null, 2)}
                  </pre>
                ) : (
                  <div className="whitespace-pre-wrap text-foreground text-sm">
                    {typeof testResult.content === 'string'
                      ? testResult.content
                      : JSON.stringify(testResult.content)}
                  </div>
                )}
              </div>
            </div>
          )}
        </div>
      )}

      {/* Output Column Format */}
      <div className="space-y-2">
        <div className="flex items-center gap-2">
          <Label htmlFor="outputColumnFormat">Output Format</Label>
          <TooltipProvider>
            <Tooltip>
              <TooltipTrigger asChild>
                <Info className="h-4 w-4 text-primary cursor-help" />
              </TooltipTrigger>
              <TooltipContent>
                <p>The format of the output data (Text or structured JSON).</p>
              </TooltipContent>
            </Tooltip>
          </TooltipProvider>
        </div>
        <Select
          value={formData.outputColumnFormat === 'json' || formData.outputType === 'json' ? 'json' : 'text'}
          onValueChange={(value) => {
            onChange({
              ...formData,
              outputColumnFormat: value,
              outputType: value,
            });
          }}
        >
          <SelectTrigger id="outputColumnFormat">
            <SelectValue placeholder="Select format" />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="text">Text</SelectItem>
            <SelectItem value="json">JSON</SelectItem>
          </SelectContent>
        </Select>
      </div>
      {(formData.outputColumnFormat === 'json' || formData.outputType === 'json') && (
        <JsonSchemaBuilder
          value={formData.jsonSchema ?? null}
          onChange={(schema) => handleChange('jsonSchema', schema)}
        />
      )}
    </div>
  );
};
