'use client';

import React, { useState, useMemo, useEffect, useCallback, useRef } from 'react';
import { Label } from '@repo/design-system/components/ui/label';
import { Input } from '@repo/design-system/components/ui/input';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@repo/design-system/components/ui/select';
import { Button } from '@repo/design-system/components/ui/button';
import { Play, RotateCw, X, Loader2 } from 'lucide-react';
import type { PromptDetail, TableColumn } from '@/services/types';

interface TestResult {
  rowId: string;
  content: string | object;
  contentType: 'json' | 'text';
  rawResponse: any;
}

interface SystemPromptPreviewProps {
  promptData: PromptDetail;
  tableColumns: TableColumn[];
  onInputsChange?: (inputs: Record<string, string>) => void;
  onTest?: () => void;
  isTesting?: boolean;
  testResult?: TestResult | null;
  onRegenerate?: () => void;
  isRegenerating?: boolean;
  /** Initial test inputs from parent state */
  initialTestInputs?: Record<string, string>;
  /** Editable column display name (per-column, defaults to the template name). */
  displayName?: string;
  onDisplayNameChange?: (value: string) => void;
}

export const SystemPromptPreview: React.FC<SystemPromptPreviewProps> = ({
  promptData,
  tableColumns,
  onInputsChange,
  onTest,
  isTesting = false,
  testResult,
  onRegenerate,
  isRegenerating = false,
  initialTestInputs = {},
  displayName,
  onDisplayNameChange,
}) => {
  // Input values for {{variable}} patterns - initialize from parent state
  const [testInputs, setTestInputs] = useState<Record<string, string>>(initialTestInputs);
  const [showResult, setShowResult] = useState(false);

  // Track previous initialTestInputs to detect when keys change
  const prevInitialTestKeysRef = useRef<Set<string>>(new Set(Object.keys(initialTestInputs)));
  const prevPromptIdRef = useRef<string | undefined>(promptData?.id);
  const isInitializedRef = useRef(false);

  // Sync local state with parent's initialTestInputs when prompt changes or when new variables are mapped
  useEffect(() => {
    const currentKeys = new Set(Object.keys(initialTestInputs));
    const prevKeys = prevInitialTestKeysRef.current;
    const prevPromptId = prevPromptIdRef.current;

    // Check if keys have changed (new variables mapped)
    const keysChanged =
      currentKeys.size !== prevKeys.size ||
      ![...currentKeys].every(key => prevKeys.has(key));

    // Check if prompt ID changed
    const promptChanged = promptData?.id !== prevPromptId;

    // Always update on prompt ID change
    // Also update when new variables are mapped
    // Also update on initial render if parent has values
    const shouldUpdate =
      promptChanged ||                                  // Prompt changed
      keysChanged ||                                    // New variables mapped
      (!isInitializedRef.current && currentKeys.size > 0); // Initial load with values

    if (shouldUpdate && promptData?.id) {
      setTestInputs(initialTestInputs);
      prevInitialTestKeysRef.current = currentKeys;
      prevPromptIdRef.current = promptData?.id;
      isInitializedRef.current = true;
    }
  }, [promptData?.id, initialTestInputs]);

  // Show result when testResult is available
  useEffect(() => {
    if (testResult) {
      setShowResult(true);
    }
  }, [testResult]);

  // Filter columns to only show static and derived column types
  const filteredColumns = useMemo(() => {
    return tableColumns.filter((col) => {
      const columnType = col.columnType || col.type;
      return columnType === "static" || columnType === "derived";
    });
  }, [tableColumns]);

  // Extract named variables from userPrompt (e.g., {{job_title}})
  const extractVariables = useCallback((prompt: string): string[] => {
    if (!prompt) return [];
    // Match {{variable_name}} where variable_name can be alphanumeric with underscores
    const regex = /\{\{([a-zA-Z0-9_]+)\}\}/g;
    const matches: string[] = [];
    let match;
    while ((match = regex.exec(prompt)) !== null) {
      if (!matches.includes(match[1])) {
        matches.push(match[1]);
      }
    }
    return matches;
  }, []);

  // Convert variable name to friendly label
  const getVariableLabel = useCallback((variableName: string): string => {
    // Convert snake_case or camelCase to Title Case
    return variableName
      .replace(/_/g, ' ')
      .replace(/([A-Z])/g, ' $1')
      .trim()
      .split(' ')
      .map((word) => word.charAt(0).toUpperCase() + word.slice(1).toLowerCase())
      .join(' ');
  }, []);

  // Extract variables from userPrompt
  const promptVariables = useMemo(() => {
    // For system prompts, use requiredVariables from backend if available
    if (promptData?.source === 'system' && promptData?.requiredVariables && promptData.requiredVariables.length > 0) {
      return promptData.requiredVariables;
    }
    // Fallback to extracting from userPrompt for backward compatibility
    if (!promptData?.userPrompt) {
      return [];
    }
    return extractVariables(promptData.userPrompt);
  }, [promptData?.userPrompt, promptData?.source, promptData?.requiredVariables, extractVariables]);

  // Check if all variables are mapped
  const allVariablesMapped = useMemo(() => {
    if (promptVariables.length === 0) return true;
    return promptVariables.every(variableName => testInputs[variableName]);
  }, [promptVariables, testInputs]);

  return (
    <div className="space-y-6 pt-2">
      {/* Display Name - editable per-column (defaults to the template name). */}
      <div className="space-y-2">
        <Label htmlFor="system-prompt-display-name" className="text-foreground font-medium">
          Display name <span className="text-destructive">*</span>
        </Label>
        <Input
          id="system-prompt-display-name"
          value={displayName ?? promptData.name}
          onChange={(e) => onDisplayNameChange?.(e.target.value)}
          placeholder="Enter display name"
        />
      </div>

      {/* Description - read-only, inherited from the system prompt template. */}
      <div className="space-y-2">
        <Label className="text-foreground font-medium">Description</Label>
        <div className="mt-2 p-3 bg-muted border rounded-lg text-foreground cursor-not-allowed">
          {promptData.description}
        </div>
      </div>

      {/* Inputs Section - Show only when variables are detected */}
      {promptVariables.length > 0 && (
        <div className="space-y-3">
          <div className="flex items-center justify-between">
            <Label className="text-sm font-semibold">Inputs</Label>
            <span className="text-xs text-muted-foreground">
              {promptVariables.length} variable{promptVariables.length !== 1 ? 's' : ''} detected
            </span>
          </div>
          <p className="text-xs text-muted-foreground">
            Map each variable to a table column
          </p>
          <div className="border rounded-lg divide-y">
            {promptVariables.map((variableName) => (
              <div key={variableName} className="p-3 hover:bg-muted transition-colors">
                <div className="flex items-center gap-3">
                  <div className="flex-1 space-y-2">
                    <div className="flex items-center gap-2">
                      <span className="text-sm font-medium text-foreground">
                        {getVariableLabel(variableName)}
                      </span>
                      <span className="text-xs text-muted-foreground">
                        {'{{'}{variableName}{'}}'}
                      </span>
                    </div>
                    <Select
                      value={testInputs[variableName] || ''}
                      onValueChange={(value) => {
                        const newInputs = { ...testInputs, [variableName]: value };
                        setTestInputs(newInputs);
                        onInputsChange?.(newInputs);
                      }}
                    >
                      <SelectTrigger className="h-9 w-full">
                        <SelectValue placeholder="Select a column" />
                      </SelectTrigger>
                      <SelectContent
                        side="bottom"
                        sideOffset={4}
                        position="item-aligned"
                        align="start"
                        avoidCollisions={false}
                        collisionPadding={10}
                        className="z-100"
                      >
                        {filteredColumns.map((col) => (
                          <SelectItem key={col.id} value={col.id}>
                            {col.displayName || col.name}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  </div>
                </div>
              </div>
            ))}
          </div>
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
              (() => {
                // For system prompts, only check modelId and variable mapping
                // For user prompts, also check userPrompt exists
                const isSystemPrompt = promptData?.source === 'system';
                return isTesting ||
                  !promptData?.modelId ||
                  (!isSystemPrompt && !promptData?.userPrompt?.trim()) ||
                  (promptVariables.length > 0 && !allVariablesMapped);
              })()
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
    </div>
  );
};
