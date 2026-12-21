'use client';

import React, { useState, useEffect, useMemo, useCallback, useRef } from 'react';
import { Label } from '@repo/design-system/components/ui/label';
import { Input } from '@repo/design-system/components/ui/input';
import { Textarea } from '@repo/design-system/components/ui/textarea';
import { Button } from '@repo/design-system/components/ui/button';
import { useWorkspaceTablesApi } from '@/services/workspaceTablesApi';
import {
  extractFormulaGenerationError,
  useFormulasApi,
} from '@/services/formulasApi';
import type { TableColumn } from '@/services/types';
import { Loader2, Lock, Info, AlertCircle, Sparkles, Wand2 } from 'lucide-react';
import { toast } from '@repo/design-system/components/ui/sonner';
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from '@repo/design-system/components/ui/tooltip';
import { SlateColumnBadgeEditor } from './ColumnBadgeEditor/SlateColumnBadgeEditor';
import { Switch } from '@repo/design-system/components/ui/switch';

interface DerivedColumnFormProps {
  formData: {
    displayName: string;
    description: string;
    dataType: string;
    derivedConfig: {
      formula: string;
      run_settings: {
        auto_trigger: boolean;
        depends_on: string[];
        run_conditions: string | null;
        trigger_columns: string[];
      };
    };
  };
  onChange: (data: any) => void;
  column?: TableColumn;  // Optional for creation mode
  tableId: string;
  onValidationErrorsChange?: (errors: string[]) => void;
}

export const DerivedColumnForm: React.FC<DerivedColumnFormProps> = ({
  formData,
  onChange,
  column,
  tableId,
  onValidationErrorsChange,
}) => {
  const { getWorkspaceTable, validateFormula: validateTableFormula, isAuthReady: isTablesAuthReady } = useWorkspaceTablesApi();
  const { generateFormula: generateAiFormula, isAuthReady: isFormulasAuthReady } = useFormulasApi();

  // Both auth states must be ready
  const isAuthReady = isTablesAuthReady && isFormulasAuthReady;
  const [tableColumns, setTableColumns] = useState<TableColumn[]>([]);
  const [isLoadingColumns, setIsLoadingColumns] = useState(false);
  const [isValidating, setIsValidating] = useState(false);
  const [validationErrors, setValidationErrors] = useState<string[]>([]);
  const [isFormulaValid, setIsFormulaValid] = useState(false);
  const [validationMessage, setValidationMessage] = useState('');

  // AI Formula Generation states
  const [aiPrompt, setAiPrompt] = useState('');
  const [isGenerating, setIsGenerating] = useState(false);
  const [generatedExplanation, setGeneratedExplanation] = useState('');

  // Ref to track validation timeout
  const validationTimeoutRef = useRef<NodeJS.Timeout | null>(null);

  // Ref to track latest formData to avoid stale closure issues
  const formDataRef = useRef(formData);
  useEffect(() => {
    formDataRef.current = formData;
  }, [formData]);

  // Key to force SlateColumnBadgeEditor remount when formula changes
  const [formulaEditorKey, setFormulaEditorKey] = useState(0);

  // Check if we're in creation mode (no existing column)
  const isCreationMode = !column;

  // Filter columns to exclude the current column being edited
  // When editing, the current column should not be available for selection
  const availableColumns = useMemo(() => {
    if (isCreationMode) {
      // In creation mode, all columns are available
      return tableColumns;
    }
    // In edit mode, exclude the current column
    return tableColumns.filter((col) => col.id !== column?.id);
  }, [tableColumns, column, isCreationMode]);

  // Fetch table columns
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

  // Helper to get column name by ID
  const getColumnNameById = (columnId: string) => {
    const col = availableColumns.find((c) => c.id === columnId);
    return col?.displayName || col?.name || col?.columnName || columnId;
  };

  // Column detection function - detects {{columnId}} patterns (UUIDs)
  const detectColumns = (formula: string): string[] => {
    if (!formula) return [];
    // Match {{columnId}} or {{columnId?}} where columnId is a UUID (36 characters with hyphens)
    const regex = /\{\{([a-f0-9-]{36})\}?\}\}/g;
    const matches = [];
    let match;
    while ((match = regex.exec(formula)) !== null) {
      matches.push(match[1]); // Extract the columnId
    }
    return [...new Set(matches)]; // Remove duplicates
  };

  // Get detected columns from formula
  const detectedColumns = useMemo(() => {
    if (!formData.derivedConfig.formula) return [];
    return detectColumns(formData.derivedConfig.formula);
  }, [formData.derivedConfig.formula]);

  // Debounced formula validation
  const validateFormulaDebounced = useCallback(
    async (formula: string) => {
      // Clear any existing timeout
      if (validationTimeoutRef.current) {
        clearTimeout(validationTimeoutRef.current);
      }

      // Don't validate empty formulas
      if (!formula.trim()) {
        setValidationErrors([]);
        setValidationMessage('');
        onValidationErrorsChange?.([]);
        setIsValidating(false);
        setIsFormulaValid(false);
        return;
      }

      // Don't validate if formula ends with '/' (user is selecting a column)
      if (formula.trim().endsWith('/')) {
        setValidationErrors([]);
        setValidationMessage('');
        onValidationErrorsChange?.([]);
        setIsValidating(false);
        setIsFormulaValid(false);
        return;
      }

      // Set loading state immediately
      setIsValidating(true);
      setValidationErrors([]);
      setValidationMessage('');
      setIsFormulaValid(false);

      // Create new timeout for validation (500ms debounce)
      validationTimeoutRef.current = setTimeout(async () => {
        try {
          const result = await validateTableFormula(tableId, formula);
          // Check if formula is valid based on API response
          if (result.data.valid) {
            setValidationErrors([]);
            setValidationMessage('');
            onValidationErrorsChange?.([]);
            setIsFormulaValid(true);
          } else {
            setIsFormulaValid(false);
            // Extract error messages from the errors array
            if (result.data.errors && result.data.errors.length > 0) {
              const errorMessages = result.data.errors.map(err => err.message);
              setValidationErrors(errorMessages);
              onValidationErrorsChange?.(errorMessages);
            } else {
              // Fallback to generic error if no specific errors provided
              const errors = ['Invalid formula syntax'];
              setValidationErrors(errors);
              onValidationErrorsChange?.(errors);
            }
            // Set the validation message from the response
            setValidationMessage((result as any).data.message || 'Formula validation failed');
          }
        } catch (error: any) {
          setIsFormulaValid(false);
          // If validation fails, try to extract errors from response
          const responseErrors = error?.response?.data?.data?.errors;
          if (responseErrors && Array.isArray(responseErrors) && responseErrors.length > 0) {
            const errorMessages = responseErrors.map((err: any) => err.message);
            setValidationErrors(errorMessages);
            onValidationErrorsChange?.(errorMessages);
          } else {
            // Fallback to generic error message
            const errorMessage = error?.response?.data?.message || error?.message || 'Invalid formula';
            const errors = [errorMessage];
            setValidationErrors(errors);
            onValidationErrorsChange?.(errors);
          }
          // Set the validation message from the error response
          setValidationMessage(error?.response?.data?.message || 'Formula validation failed');
        } finally {
          setIsValidating(false);
        }
      }, 500);
    },
    [tableId, validateTableFormula]
  );

  // Cleanup timeout on unmount
  useEffect(() => {
    return () => {
      if (validationTimeoutRef.current) {
        clearTimeout(validationTimeoutRef.current);
      }
    };
  }, []);

  // Trigger validation when formula changes
  useEffect(() => {
    validateFormulaDebounced(formData.derivedConfig.formula);
  }, [formData.derivedConfig.formula, validateFormulaDebounced]);

  const handleDisplayNameChange = (value: string) => {
    const currentFormData = formDataRef.current;
    onChange({
      ...currentFormData,
      displayName: value,
    });
  };

  const handleFormulaChange = (value: string) => {
    const currentFormData = formDataRef.current;
    onChange({
      ...currentFormData,
      derivedConfig: {
        ...currentFormData.derivedConfig,
        formula: value,
      },
    });
  };

  // Handle AI prompt change
  const handleAiPromptChange = useCallback((value: string) => {
    setAiPrompt(value);
  }, []);

  // Handle generate formula
  const handleGenerateFormula = useCallback(async () => {
    if (!aiPrompt.trim()) {
      toast.error('Please describe the formula you want');
      return;
    }

    if (!isAuthReady) {
      toast.error('Authentication not ready');
      return;
    }

    setIsGenerating(true);
    setGeneratedExplanation('');

    try {
      // Create an object mapping all column names to their UUIDs
      const availableColumnsObj: Record<string, string> = {};
      availableColumns.forEach((col) => {
        const colName = col.columnName || col.name || col.displayName || col.id;
        availableColumnsObj[colName] = col.id;
      });

      const { data } = await generateAiFormula({
        prompt: aiPrompt,
        availableColumns: availableColumnsObj,
        table_instance_id: tableId,
      });

      setGeneratedExplanation(data.explanation || '');

      // Update the formula using the latest formData from ref
      const currentFormData = formDataRef.current;
      onChange({
        ...currentFormData,
        derivedConfig: {
          ...currentFormData.derivedConfig,
          formula: data.formula,
        },
      });

      // Force remount of formula editor
      setFormulaEditorKey(prev => prev + 1);

      toast.success('Formula generated successfully');
    } catch (error: unknown) {
      const { message } = extractFormulaGenerationError(error);
      toast.error(message);
    } finally {
      setIsGenerating(false);
    }
  }, [aiPrompt, isAuthReady, availableColumns, tableId, generateAiFormula, onChange]);

  if (isLoadingColumns) {
    return (
      <div className="flex items-center justify-center py-8">
        <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
        <span className="ml-2 text-sm text-muted-foreground">Loading...</span>
      </div>
    );
  }

  return (
    <div className="space-y-6 py-4">
      {/* Display Name - Editable */}
      <div className="space-y-2">
        <div className="flex items-center gap-2">
          <Label htmlFor="displayName">Display name <span className="text-destructive">*</span></Label>
          <TooltipProvider>
            <Tooltip>
              <TooltipTrigger asChild>
                <Info className="h-4 w-4 text-primary cursor-help" />
              </TooltipTrigger>
              <TooltipContent>
                <p>The name shown in the table header. This is what users see when viewing the table.</p>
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

      {/* AI Prompt Section */}
      <div className="space-y-2">
        <Label className="text-sm">Describe the formula you want</Label>
        <div className="relative">
          <SlateColumnBadgeEditor
            value={aiPrompt}
            onChange={handleAiPromptChange}
            columns={availableColumns}
            placeholder="Get the first name from column 'Full Name', remove all special characters..."
            className="min-h-[70px] pr-3 pb-8"
          />
          <div className="pointer-events-none absolute right-3 bottom-2 text-primary">
            <Wand2 className="h-3.5 w-3.5" />
          </div>
        </div>
        <div className="flex items-center justify-between">
          <p className="text-muted-foreground text-xs">
            Type{' '}
            <kbd className="rounded bg-muted px-1 py-0.5 font-mono text-xs">/</kbd> to
            insert column
          </p>
          <Button
            size="sm"
            onClick={handleGenerateFormula}
            disabled={isGenerating || !aiPrompt.trim()}
            className="h-8"
          >
            {isGenerating ? (
              <>
                <Loader2 className="h-3.5 w-3.5 animate-spin" />
                Generating...
              </>
            ) : (
              'Generate formula'
            )}
          </Button>
        </div>
      </div>

      {/* Generated Explanation */}
      {generatedExplanation && (
        <div className="rounded-lg border border-success/24 bg-success/10 p-3">
          <div className="flex items-start gap-2">
            <Sparkles className="mt-0.5 h-4 w-4 shrink-0 text-success" />
            <p className="text-success text-sm">{generatedExplanation}</p>
          </div>
        </div>
      )}

      {/* Data Type - Editable */}
      {/* <div className="space-y-2">
        <div className="flex items-center gap-2">
          <Label htmlFor="dataType">Data type</Label>
          <TooltipProvider>
            <Tooltip>
              <TooltipTrigger asChild>
                <Info className="h-4 w-4 text-primary cursor-help" />
              </TooltipTrigger>
              <TooltipContent>
                <p>The type of data this formula will output (text, number, boolean, or date).</p>
              </TooltipContent>
            </Tooltip>
          </TooltipProvider>
        </div>
        <Select value={formData.dataType} onValueChange={handleDataTypeChange}>
          <SelectTrigger id="dataType">
            <SelectValue placeholder="Select data type" />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="text">Text</SelectItem>
            <SelectItem value="number">Number</SelectItem>
            <SelectItem value="boolean">Boolean</SelectItem>
            <SelectItem value="date">Date</SelectItem>
          </SelectContent>
        </Select>
      </div> */}

      {/* Formula Editor */}
      <div className="space-y-2">
        <div className="flex items-center gap-2">
          <Label htmlFor="formula">Formula</Label>
          <TooltipProvider>
            <Tooltip>
              <TooltipTrigger asChild>
                <Info className="h-4 w-4 text-primary cursor-help" />
              </TooltipTrigger>
              <TooltipContent>
                <p>Excel-like formula to calculate values. Use / to insert column references.</p>
              </TooltipContent>
            </Tooltip>
          </TooltipProvider>
          {isValidating && (
            <Loader2 className="h-4 w-4 animate-spin text-primary" />
          )}
        </div>
        <div className={validationErrors.length > 0 ? 'rounded-md border-2 border-destructive' : ''}>
          <SlateColumnBadgeEditor
            key={formulaEditorKey}
            value={formData.derivedConfig.formula}
            onChange={handleFormulaChange}
            columns={availableColumns}
            placeholder="Enter formula, type / to insert columns"
            className="resize-none min-h-[100px]"
          />
        </div>
        {/* Validation Status */}
        {isValidating && (
          <div className="flex items-center gap-2 text-muted-foreground text-xs">
            <Loader2 className="h-3.5 w-3.5 animate-spin" />
            <span>Validating formula...</span>
          </div>
        )}
        {isFormulaValid && !isValidating && (
          <div className="flex items-center gap-2 text-success text-xs">
            <span className="flex h-4 w-4 items-center justify-center rounded-full bg-success/10">
              ✓
            </span>
            <span>Formula is valid</span>
          </div>
        )}
        {validationErrors.length > 0 && !isValidating && (
          <div className="flex items-start gap-2 text-destructive text-xs">
            <AlertCircle className="mt-0.5 h-3.5 w-3.5 shrink-0" />
            <span>{validationMessage || validationErrors[0]}</span>
          </div>
        )}
        <div className="flex items-start justify-between text-xs">
          <span className="text-muted-foreground">
            {formData.derivedConfig.formula?.length || 0} characters
          </span>
          {detectedColumns.length > 0 && (
            <span className="text-muted-foreground">
              {detectedColumns.length} column{detectedColumns.length !== 1 ? 's' : ''} detected
            </span>
          )}
        </div>
      </div>

      {/* Detected Columns */}
      {detectedColumns.length > 0 && (
        <div className="space-y-2">
          <Label className="text-sm font-medium">Detected Columns</Label>
          <div className="flex flex-wrap gap-2">
            {detectedColumns.map((columnId) => (
              <span
                key={columnId}
                className="px-2 py-1 text-xs bg-accent text-primary rounded border border-primary/24"
              >
                {getColumnNameById(columnId)}
              </span>
            ))}
          </div>
        </div>
      )}

      {/* Auto trigger - before Run Conditions */}
      {!isCreationMode && (
        <div className="flex items-center justify-between rounded-lg border p-4">
          <div className="space-y-0.5">
            <Label htmlFor="derived-auto-trigger" className="text-sm font-medium">
              Auto trigger
            </Label>
            <p className="text-xs text-muted-foreground">
              Enabling this ensures that any update to this column automatically triggers execution of all subsequent columns in sequence.
            </p>
          </div>
          <Switch
            id="derived-auto-trigger"
            className="data-[state=checked]:bg-primary"
            checked={formData.derivedConfig?.run_settings?.auto_trigger ?? false}
            onCheckedChange={(checked) =>
              onChange({
                ...formData,
                derivedConfig: {
                  ...formData.derivedConfig,
                  run_settings: {
                    ...formData.derivedConfig?.run_settings,
                    auto_trigger: checked,
                  },
                },
              })
            }
          />
        </div>
      )}

      {/* Run Settings Section - View Only (only show in edit mode) */}
      {!isCreationMode && (
        <div className="space-y-4">
          <div className="flex items-center gap-2">
            <h3 className="text-sm font-semibold">Run Settings</h3>
            <TooltipProvider>
              <Tooltip>
                <TooltipTrigger asChild>
                  <Info className="h-4 w-4 text-primary cursor-help" />
                </TooltipTrigger>
                <TooltipContent>
                  <p>Configuration that determines when this formula runs. These settings are auto-detected from the formula.</p>
                </TooltipContent>
              </Tooltip>
            </TooltipProvider>
            <Lock className="h-3 w-3 text-primary" />
            <span className="text-xs text-primary">(View only)</span>
          </div>

          <div className="space-y-4 bg-accent rounded-md p-3">
            {/* Depends On */}
            <div className="space-y-2">
              <div className="flex items-center gap-2">
                <Label className="text-sm text-primary">Depends On</Label>
                <TooltipProvider>
                  <Tooltip>
                    <TooltipTrigger asChild>
                      <Info className="h-3 w-3 text-primary cursor-help" />
                    </TooltipTrigger>
                    <TooltipContent>
                      <p>Columns that this formula depends on. The formula will wait for these columns to have values before executing.</p>
                    </TooltipContent>
                  </Tooltip>
                </TooltipProvider>
              </div>
              {formData.derivedConfig.run_settings.depends_on.length === 0 ? (
                <p className="text-sm text-muted-foreground">No dependencies configured</p>
              ) : (
                <div className="flex flex-wrap gap-2">
                  {formData.derivedConfig.run_settings.depends_on.map((colId) => (
                    <span
                      key={colId}
                      className="px-2 py-1 text-xs bg-accent text-primary rounded"
                    >
                      {getColumnNameById(colId)}
                    </span>
                  ))}
                </div>
              )}
            </div>

            {/* Trigger Columns */}
            <div className="space-y-2">
              <div className="flex items-center gap-2">
                <Label className="text-sm text-primary">Trigger Columns</Label>
                <TooltipProvider>
                  <Tooltip>
                    <TooltipTrigger asChild>
                      <Info className="h-3 w-3 text-primary cursor-help" />
                    </TooltipTrigger>
                    <TooltipContent>
                      <p>Columns that trigger this formula to run when their values change. This formula will automatically execute when any of these columns are updated.</p>
                    </TooltipContent>
                  </Tooltip>
                </TooltipProvider>
              </div>
              {formData.derivedConfig.run_settings.trigger_columns.length === 0 ? (
                <p className="text-sm text-muted-foreground">No trigger columns configured</p>
              ) : (
                <div className="flex flex-wrap gap-2">
                  {formData.derivedConfig.run_settings.trigger_columns.map((colId) => (
                    <span
                      key={colId}
                      className="px-2 py-1 text-xs bg-accent text-primary rounded"
                    >
                      {getColumnNameById(colId)}
                    </span>
                  ))}
                </div>
              )}
            </div>
          </div>
        </div>
      )}
    </div>
  );
};
