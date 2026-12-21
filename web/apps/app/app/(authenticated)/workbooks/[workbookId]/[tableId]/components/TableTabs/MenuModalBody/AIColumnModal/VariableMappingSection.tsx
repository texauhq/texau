'use client';

import React, { useMemo, useCallback } from 'react';
import { Label } from '@repo/design-system/components/ui/label';
import { HierarchicalAutoComplete } from '@repo/design-system/components/ui/HierarchicalAutoComplete';
import type { TableColumn } from '@/services/types';

interface VariableMappingSectionProps {
  /** The prompt text containing {{variable}} placeholders */
  prompt: string;
  /** Available table columns to map variables to */
  tableColumns: TableColumn[];
  /** Current mapping of variable names to column IDs */
  variableMappings: Record<string, string>;
  /** Callback when mappings change - receives updated mappings AND the updated prompt text */
  onMappingsChange: (mappings: Record<string, string>, updatedPrompt: string) => void;
  /** Original variable names detected (to preserve them after replacement) */
  originalVariables?: string[];
  /** Required variables from backend (for system prompts) */
  requiredVariables?: string[];
  /** Optional variables from backend (for system prompts) */
  optionalVariables?: string[];
  /** Optional CSS class name */
  className?: string;
  /** Optional list of column IDs to exclude (prevents self-mapping) */
  excludeColumnIds?: string[];
}

/**
 * Extract named variables from prompt (e.g., {{job_title}} or {{job_title?}})
 * Excludes UUID-style references which are handled separately
 * Also excludes variables that are already mapped (shown as {{column-uuid}} in prompt)
 * Returns objects with variable name and optional status
 */
const extractVariablesWithOptional = (
  prompt: string,
  variableMappings: Record<string, string> = {}
): Array<{ name: string; isOptional: boolean }> => {
  if (!prompt) return [];
  // Match {{variable_name}} or {{variable_name?}} where variable_name can be alphanumeric with underscores and spaces
  // The non-greedy match ensures we capture the name before any optional ?
  const varRegex = /\{\{([a-zA-Z0-9_ ]+?)(\?)?\}\}/g;
  const uuidPattern =
    /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

  // Get set of mapped column IDs to exclude
  const mappedColumnIds = new Set(Object.values(variableMappings).filter(Boolean));

  const matches: Array<{ name: string; isOptional: boolean }> = [];
  let match;
  while ((match = varRegex.exec(prompt)) !== null) {
    const varName = match[1].trim();
    const isOptional = match[2] === '?';
    // Exclude UUID patterns and already mapped variables (which now show as {{column-uuid}})
    if (
      !uuidPattern.test(varName) &&
      !matches.find(m => m.name === varName) &&
      !mappedColumnIds.has(varName) // Exclude if this is a mapped column ID
    ) {
      matches.push({ name: varName, isOptional });
    }
  }
  return matches;
};

/**
 * Extract named variables from prompt (e.g., {{job_title}})
 * Excludes UUID-style references which are handled separately
 * Also excludes variables that are already mapped (shown as {{column-uuid}} in prompt)
 * Legacy function for backward compatibility - just returns variable names
 */
const extractVariables = (
  prompt: string,
  variableMappings: Record<string, string> = {}
): string[] => {
  return extractVariablesWithOptional(prompt, variableMappings).map(v => v.name);
};

/**
 * Convert variable name to friendly label (e.g., "job_title" → "Job Title")
 */
const getVariableLabel = (variableName: string): string => {
  return variableName
    .replace(/_/g, ' ')
    .replace(/([A-Z])/g, ' $1')
    .trim()
    .split(' ')
    .map((word) => word.charAt(0).toUpperCase() + word.slice(1).toLowerCase())
    .join(' ');
};

/**
 * VariableMappingSection - A reusable component for mapping {{variable}} placeholders to table columns
 *
 * This component:
 * 1. Detects {{variable}} patterns in the prompt (excluding UUID column references)
 * 2. Displays a mapping UI for each detected variable
 * 3. Allows users to select which table column to use for each variable
 *
 * @example
 * ```tsx
 * <VariableMappingSection
 *   prompt="Analyze {{first_name}} and {{company_name}}"
 *   tableColumns={columns}
 *   variableMappings={{ first_name: 'col-123', company_name: '' }}
 *   onMappingsChange={(mappings) => console.log(mappings)}
 * />
 * ```
 */
export const VariableMappingSection: React.FC<VariableMappingSectionProps> = ({
  prompt,
  tableColumns,
  variableMappings,
  onMappingsChange,
  originalVariables,
  requiredVariables,
  optionalVariables,
  className = '',
  excludeColumnIds = [],
}) => {
  // Extract variables from prompt with their optional status
  const promptVariablesWithOptional = useMemo(() => {
    // Priority 1: Use requiredVariables + optionalVariables from backend (for system prompts)
    const hasRequiredVars = requiredVariables && requiredVariables.length > 0;
    const hasOptionalVars = optionalVariables && optionalVariables.length > 0;
    if (hasRequiredVars || hasOptionalVars) {
      return [
        ...(requiredVariables || []).map(name => ({ name, isOptional: false })),
        ...(optionalVariables || []).map(name => ({ name, isOptional: true })),
      ];
    }
    // Priority 2: Use provided originalVariables (for custom prompts with variable preservation)
    // Treat as required by default for backward compatibility
    if (originalVariables && originalVariables.length > 0) {
      return originalVariables.map(name => ({ name, isOptional: false }));
    }
    // Priority 3: Extract from prompt text with optional status (fallback for backward compatibility)
    return extractVariablesWithOptional(prompt, {});
  }, [prompt, originalVariables, requiredVariables, optionalVariables]);

  // Extract just variable names for backward compatibility
  const promptVariables = useMemo(() => {
    return promptVariablesWithOptional.map(v => v.name);
  }, [promptVariablesWithOptional]);

  // Create a map of variable name -> isOptional
  const variableOptionalMap = useMemo(() => {
    const map = new Map<string, boolean>();
    promptVariablesWithOptional.forEach(({ name, isOptional }) => {
      map.set(name, isOptional);
    });
    return map;
  }, [promptVariablesWithOptional]);

  // Filter columns to only show static, derived, and processor column types
  // (HierarchicalAutoComplete will handle disabling processors without prompts)
  const filteredColumns = useMemo(() => {
    return tableColumns.filter((col) => {
      const columnType = col.columnType || col.type;
      const isExcluded = excludeColumnIds.includes(col.id);

      return (
        !isExcluded &&
        (columnType === 'static' ||
          columnType === 'derived' ||
          columnType === 'processor')
      );
    });
  }, [tableColumns]);

  // Handle mapping change for a specific variable
  const handleMappingChange = useCallback(
    (variableName: string, columnId: string) => {
      const newMappings = {
        ...variableMappings,
        [variableName]: columnId,
      };

      // Use CURRENT prompt, not the stale originalPromptTemplate
      let updatedPrompt = prompt;

      // Apply all variable mappings to the template
      // Check CURRENT state of prompt for {{var?}} vs {{var}}, not the cached map
      Object.entries(newMappings).forEach(([varName, mappedColumnId]) => {
        if (mappedColumnId) {
          const escapedVarName = varName.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

          // Check if {{var?}} exists in the CURRENT prompt
          const optionalPattern = new RegExp(`\\{\\{${escapedVarName}\\?\\}\\}`, 'g');
          const hasOptional = optionalPattern.test(updatedPrompt);

          if (hasOptional) {
            // Replace {{var?}} with {{columnId?}}
            updatedPrompt = updatedPrompt.replace(
              optionalPattern,
              `{{${mappedColumnId}?}}`
            );
          } else {
            // Replace {{var}} with {{columnId}} (no ? = required)
            const requiredPattern = new RegExp(`\\{\\{${escapedVarName}\\}\\}`, 'g');
            updatedPrompt = updatedPrompt.replace(
              requiredPattern,
              `{{${mappedColumnId}}}`
            );
          }
        }
      });

      onMappingsChange(newMappings, updatedPrompt);
    },
    [variableMappings, onMappingsChange, prompt]
  );

  // Don't render if no variables detected
  if (promptVariables.length === 0) {
    return null;
  }

  return (
    <div className={`space-y-3 ${className}`}>
      <div className="flex items-center justify-between">
        <Label className="text-sm font-semibold">Inputs</Label>
        <span className="text-xs text-muted-foreground">
          {promptVariables.length} variable
          {promptVariables.length !== 1 ? 's' : ''} detected
        </span>
      </div>
      <p className="text-xs text-muted-foreground">
        Map each variable to a table column
      </p>
      <div className="border rounded-lg divide-y">
        {promptVariables.map((variableName) => {
          const currentMapping = variableMappings[variableName] || '';
          const isMapped = Boolean(currentMapping);
          const isOptional = variableOptionalMap.get(variableName) || false;

          // Get the mapped column name for display
          const mappedColumnName = isMapped
            ? (tableColumns.find((c) => c.id === currentMapping)
                ?.displayName ||
              tableColumns.find((c) => c.id === currentMapping)?.name ||
              tableColumns.find((c) => c.id === currentMapping)?.columnName)
            : null;

          return (
            <div
              key={variableName}
              className="p-3 hover:bg-muted transition-colors"
            >
              <div className="flex items-center gap-3">
                <div className="flex-1 space-y-2">
                  <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
                    <span className="text-sm font-medium text-foreground">
                      {getVariableLabel(variableName)}
                    </span>
                    <span className="text-xs text-muted-foreground break-all">
                      {'{{'}
                      {variableName}
                      {isOptional && '?'}
                      {'}}'}
                    </span>
                    {isOptional && (
                      <span className="text-xs bg-muted text-muted-foreground px-2 py-0.5 rounded">
                        Optional
                      </span>
                    )}
                    {isMapped && (
                      <span className="text-xs text-success shrink-0">
                        ✓ Mapped to {mappedColumnName}
                      </span>
                    )}
                  </div>
                  <HierarchicalAutoComplete
                    placeholder="Select a column"
                    value={currentMapping}
                    onChange={(value) =>
                      handleMappingChange(variableName, value)
                    }
                    options={filteredColumns}
                    autoDisableProcessorsWithoutPrompt={true}
                    className="flex-1"
                  />
                </div>
              </div>
            </div>
          );
        })}
      </div>
    </div>
  );
};

/**
 * Hook to detect and track variable mappings from a prompt
 *
 * @example
 * ```tsx
 * const { variables, mappings, setMapping, isFullyMapped } = useVariableMappings(prompt);
 * ```
 */
export const useVariableMappings = (
  prompt: string,
  initialMappings: Record<string, string> = {}
) => {
  const variables = useMemo(() => extractVariables(prompt), [prompt]);
  const [mappings, setMappings] = React.useState<Record<string, string>>(
    initialMappings
  );

  const setMapping = useCallback((variableName: string, columnId: string) => {
    setMappings((prev) => ({
      ...prev,
      [variableName]: columnId,
    }));
  }, []);

  const isFullyMapped = useMemo(() => {
    return variables.length > 0 && variables.every((v) => mappings[v]);
  }, [variables, mappings]);

  return {
    variables,
    mappings,
    setMapping,
    setMappings,
    isFullyMapped,
  };
};
