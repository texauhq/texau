'use client';

import type { TableColumn } from '@/services/types';
import { useWorkspaceTablesApi } from '@/services/workspaceTablesApi';
import {
  extractFormulaGenerationError,
  useFormulasApi,
} from '@/services/formulasApi';
import { Badge } from '@repo/design-system/components/ui/badge';
import { Button } from '@repo/design-system/components/ui/button';
import { AlertCircle } from 'lucide-react';
import {
  DialogFooter,
  DialogHeader,
} from '@repo/design-system/components/ui/dialog';
import { Input } from '@repo/design-system/components/ui/input';
import { Label } from '@repo/design-system/components/ui/label';
import { toast } from '@repo/design-system/components/ui/sonner';
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from '@repo/design-system/components/ui/tooltip';
import { cn } from '@repo/design-system/lib/utils';
import { Loader2, Sparkles, Wand2 } from 'lucide-react';
// import { ExternalLink } from 'lucide-react';
import type React from 'react';
import { useCallback, useEffect, useId, useMemo, useRef, useState } from 'react';
import { SlateColumnBadgeEditor } from './EditColumnModal/ColumnBadgeEditor/SlateColumnBadgeEditor';
import { evaluateFormulaPreview } from './formulaPreview';
import { FormulaReferencePanel } from './FormulaReferencePanel';

export interface CreateFormulaColumnModalProps {
  isOpen: boolean;
  onClose: () => void;
  tableId: string;
  referenceColumnId?: string | null;
  insertPosition?: 'left' | 'right';
  columnOrder: number;
  onSuccess?: () => void;
}

interface PromptTextProps {
  text: string;
}

const PromptText: React.FC<PromptTextProps> = ({ text }) => {
  // Ensure text is always a string
  const safeText = typeof text === 'string' ? text : String(text);
  const parts = safeText.split(/(\{\{[^}]+\}\})/g);

  return (
    <>
      {parts.map((part, idx) => {
        // Ensure part is always a string
        const safePart = typeof part === 'string' ? part : String(part);
        if (safePart.startsWith('{{') && safePart.endsWith('}}')) {
          const columnName = safePart.slice(2, -2);
          return (
            <span
              key={`col-${idx}`}
              className="mx-0.5 inline-flex items-center rounded bg-accent px-1 py-0.5 font-medium text-xs text-primary"
            >
              {columnName}
            </span>
          );
        }
        return <span key={`text-${idx}`}>{safePart}</span>;
      })}
    </>
  );
};

// Info section for when no suggested prompts exist
const FormulaInfoSection: React.FC = () => (
  <div className="space-y-4">
    <div className="rounded-lg border border-accent bg-accent/50 p-4">
      <h4 className="mb-2 font-medium text-foreground text-sm">What are formulas?</h4>
      <p className="text-muted-foreground text-xs leading-relaxed">
        Formulas let you create new columns by transforming existing data. Use them to extract,
        combine, or manipulate values from other columns.
      </p>
    </div>

    <div className="space-y-3">
      <h4 className="font-medium text-foreground text-sm">Common use cases</h4>
      <ul className="space-y-2 text-muted-foreground text-xs">
        <li className="flex items-start gap-2">
          <span className="mt-1.5 h-1 w-1 shrink-0 rounded-full bg-primary" />
          <span>Extract domains from email addresses</span>
        </li>
        <li className="flex items-start gap-2">
          <span className="mt-1.5 h-1 w-1 shrink-0 rounded-full bg-primary" />
          <span>Combine first and last names</span>
        </li>
        <li className="flex items-start gap-2">
          <span className="mt-1.5 h-1 w-1 shrink-0 rounded-full bg-primary" />
          <span>Calculate date differences</span>
        </li>
        <li className="flex items-start gap-2">
          <span className="mt-1.5 h-1 w-1 shrink-0 rounded-full bg-primary" />
          <span>Format and clean text values</span>
        </li>
        <li className="flex items-start gap-2">
          <span className="mt-1.5 h-1 w-1 shrink-0 rounded-full bg-primary" />
          <span>Generate random numbers</span>
        </li>
      </ul>
    </div>

    <div className="rounded-lg border border-border bg-muted p-3">
      <p className="text-muted-foreground text-xs">
        <strong className="text-foreground">Tip:</strong> Type{' '}
        <kbd className="rounded bg-background px-1 py-0.5 font-mono text-xs shadow-sm">/</kbd> in the
        prompt field to insert column references.
      </p>
    </div>
  </div>
);

export const CreateFormulaColumnModal: React.FC<CreateFormulaColumnModalProps> = ({
  isOpen,
  onClose,
  tableId,
  columnOrder,
  onSuccess,
}) => {
  const { createColumn, getWorkspaceTable, getTableRows, isAuthReady: isTablesAuthReady } = useWorkspaceTablesApi();
  const { generateFormula, validateFormula, isAuthReady: isFormulasAuthReady } = useFormulasApi();

  // Both auth states must be ready
  const isAuthReady = isTablesAuthReady && isFormulasAuthReady;
  const [isCreating, setIsCreating] = useState(false);
  const [isGenerating, setIsGenerating] = useState(false);
  const [tableColumns, setTableColumns] = useState<TableColumn[]>([]);
  const [sampleRow, setSampleRow] = useState<Record<string, unknown> | null>(null);
  const [isLoadingColumns, setIsLoadingColumns] = useState(false);

  const [aiPrompt, setAiPrompt] = useState('');
  const [suggestedPrompts, setSuggestedPrompts] = useState<string[]>([]);
  const [generatedExplanation, setGeneratedExplanation] = useState('');
  const [errorSuggestions, setErrorSuggestions] = useState<string[]>([]);
  const [errorMessage, setErrorMessage] = useState('');
  const [isManuallyValidatedSuccessfully, setIsManuallyValidatedSuccessfully] = useState(false);
  const [isFormulaGeneratedSuccessfully, setIsFormulaGeneratedSuccessfully] = useState(false);
  // Separate state for AI-generated formula to prevent bleeding into manual formula field
  const [generatedFormula, setGeneratedFormula] = useState('');
  // State for manual formula validation
  const [manualValidationStatus, setManualValidationStatus] = useState<'idle' | 'validating' | 'valid' | 'invalid'>('idle');
  const [manualValidationError, setManualValidationError] = useState<string>('');
  // Key to force editor remount when AI generates a new formula
  const [editorKey, setEditorKey] = useState(0);
  const [isReferenceOpen, setIsReferenceOpen] = useState(false);
  const referenceId = useId();
  const editorId = useId();
  const formulaHelpRef = useRef<HTMLButtonElement>(null);

  const [formData, setFormData] = useState({
    displayName: '',
    dataType: 'text',
    derivedConfig: {
      formula: '',
      run_settings: {
        auto_trigger: false,  
        depends_on: [] as string[],
        run_conditions: null as string | null,
        trigger_columns: [] as string[],
      },
    },
  });

  // Check if formula was generated (to make manual formula optional)
  const hasGeneratedFormula =
    formData.derivedConfig?.formula?.trim().length > 0 && (generatedExplanation?.length ?? 0) > 0;

  useEffect(() => {
    const fetchColumns = async () => {
      if (!isAuthReady || !tableId || !isOpen) {
        return;
      }

      try {
        setIsLoadingColumns(true);
        const response = await getWorkspaceTable(tableId);
        setTableColumns(response.data.columns || []);
        try {
          const rowsResp = await getTableRows(tableId, 1, 1);
          setSampleRow(rowsResp.data?.[0] ?? null);
        } catch {
          setSampleRow(null);
        }
      } catch (_error) {
        // Error handled silently
      } finally {
        setIsLoadingColumns(false);
      }
    };

    fetchColumns();
  }, [isAuthReady, tableId, getWorkspaceTable, getTableRows, isOpen]);

  const formulaPreview = useMemo(
    () =>
      evaluateFormulaPreview(
        formData.derivedConfig?.formula || '',
        tableColumns,
        sampleRow
      ),
    [formData.derivedConfig?.formula, sampleRow, tableColumns]
  );

  // Auto-validate manual formula with debounce
  useEffect(() => {
    const formula = formData.derivedConfig?.formula?.trim();

    // Skip validation if formula is empty, but reset validation state
    if (!formula) {
      setManualValidationStatus('idle');
      setManualValidationError('');
      setIsManuallyValidatedSuccessfully(false);
      return;
    }

    // Reset to idle state
    setManualValidationStatus('idle');
    setManualValidationError('');

    let cancelled = false;
    const timeoutId = setTimeout(async () => {
      if (!isAuthReady || !formula) {
        return;
      }

      setManualValidationStatus('validating');

      try {
        const { data } = await validateFormula(tableId, formula);
        if (cancelled) return;

        if (data.valid) {
          setManualValidationStatus('valid');
          setIsManuallyValidatedSuccessfully(true);
          setManualValidationError('');
        } else {
          setManualValidationStatus('invalid');
          setIsManuallyValidatedSuccessfully(false);
          setManualValidationError(data.message || 'Formula validation failed');
        }
      } catch (error: unknown) {
        if (cancelled) return;
        setManualValidationStatus('invalid');
        setIsManuallyValidatedSuccessfully(false);
        const errorMsg = error instanceof Error ? error.message : 'Formula validation failed';
        setManualValidationError(errorMsg);
      }
    }, 800); // 800ms debounce

    return () => {
      cancelled = true;
      clearTimeout(timeoutId);
    };
  }, [formData.derivedConfig?.formula, isAuthReady, tableId, validateFormula]);

  // Handler for formula field changes (used by manual formula editor and AI generation)
  const handleFormulaChange = useCallback((value: string, skipValidationReset = false) => {
    setFormData((prev) => ({
      ...prev,
      derivedConfig: {
        ...prev.derivedConfig,
        run_settings: prev.derivedConfig?.run_settings || {
          auto_trigger: false,
          depends_on: [],
          run_conditions: null,
          trigger_columns: [],
        },
        formula: value,
      },
    }));
    // Reset validation flags when user edits the formula (unless skipped)
    if (!skipValidationReset) {
      setIsManuallyValidatedSuccessfully(false);
      setIsFormulaGeneratedSuccessfully(false);
      setManualValidationStatus('idle');
      setManualValidationError('');
    }
  }, []);

  const closeReference = () => {
    setIsReferenceOpen(false);
    requestAnimationFrame(() => formulaHelpRef.current?.focus({ preventScroll: true }));
  };

  const handleUseExample = (formula: string, close: boolean) => {
    if (close) setIsReferenceOpen(false);
    if (formula !== formData.derivedConfig.formula) {
      handleFormulaChange(formula);
      setGeneratedExplanation('');
      setEditorKey((key) => key + 1);
    }
    requestAnimationFrame(() => document.getElementById(editorId)?.focus());
  };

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
    setErrorSuggestions([]);
    setErrorMessage('');
    setIsManuallyValidatedSuccessfully(false);
    setIsFormulaGeneratedSuccessfully(false);

    try {
      // Create an object mapping all column names to their UUIDs
      const availableColumnsObj: Record<string, string> = {};
      tableColumns.forEach((col) => {
        const colName = col.columnName || col.name || col.displayName || col.id;
        availableColumnsObj[colName] = col.id;
      });

      const { data } = await generateFormula({
        prompt: aiPrompt,
        availableColumns: availableColumnsObj,
        table_instance_id: tableId,
      });

      setGeneratedExplanation(data.explanation || '');
      setSuggestedPrompts(data.suggestedPrompts || []);

      // Store the generated formula in separate state (not in manual formula field)
      setGeneratedFormula(data.formula);
      // Also populate the manual formula field with the generated formula
      // Set directly without handleFormulaChange to avoid resetting the success flag
      setFormData((prev) => ({
        ...prev,
        derivedConfig: {
          ...prev.derivedConfig,
          run_settings: prev.derivedConfig?.run_settings || {
            auto_trigger: false,
            depends_on: [],
            run_conditions: null,
            trigger_columns: [],
          },
          formula: data.formula,
        },
      }));
      setIsFormulaGeneratedSuccessfully(true);
      // Increment editor key to force remount and display the new formula
      setEditorKey(prev => prev + 1);

      toast.success('Formula generated successfully');
    } catch (error: unknown) {
      const { message: errorMsg, suggestions } =
        extractFormulaGenerationError(error);

      if (suggestions && suggestions.length > 0) {
        setErrorSuggestions(suggestions);
        setErrorMessage(errorMsg);
      } else {
        setErrorMessage(errorMsg);
        toast.error(errorMsg);
      }

      // Ensure generation flag is false on error
      setIsFormulaGeneratedSuccessfully(false);
    } finally {
      setIsGenerating(false);
    }
  }, [aiPrompt, isAuthReady, tableColumns, tableId, generateFormula]);

  const handleUseSuggestedPrompt = useCallback((prompt: string) => {
    setAiPrompt(prompt);
  }, []);

  const resetForm = useCallback(() => {
    setIsReferenceOpen(false);
    setFormData({
      displayName: '',
      dataType: 'text',
      derivedConfig: {
        formula: '',
        run_settings: {
          auto_trigger: false,
          depends_on: [],
          run_conditions: null,
          trigger_columns: [],
        },
      },
    });
    setAiPrompt('');
    setSuggestedPrompts([]);
    setGeneratedExplanation('');
    setErrorSuggestions([]);
    setErrorMessage('');
    setIsManuallyValidatedSuccessfully(false);
    setIsFormulaGeneratedSuccessfully(false);
    setGeneratedFormula('');
    setManualValidationStatus('idle');
    setManualValidationError('');
    setEditorKey(0);
  }, []);

  const handleCreate = useCallback(async () => {
    if (!isAuthReady || !tableId) {
      return;
    }

    if (!formData.displayName.trim()) {
      toast.error('Display name is required');
      return;
    }

    // Determine which formula to use based on which flow succeeded
    let formulaToUse = '';
    if (isFormulaGeneratedSuccessfully) {
      formulaToUse = generatedFormula;
    } else if (isManuallyValidatedSuccessfully) {
      formulaToUse = formData.derivedConfig?.formula || '';
    }

    if (!formulaToUse?.trim()) {
      toast.error('Formula is required');
      return;
    }

    setIsCreating(true);
    try {
      const timestamp = Date.now();
      const random = Math.floor(Math.random() * 1000);
      const columnName = `formula_${timestamp}_${random}`;

      const createPayload = {
        displayName: formData.displayName,
        columnName,
        columnType: 'derived' as const,
        dataType: formData.dataType,
        columnOrder,
        derivedConfig: {
          formula: formulaToUse,
        },
      };

      await createColumn(tableId, createPayload);
      toast.success('Formula column created successfully');
      onClose();
      resetForm();

      if (onSuccess) {
        onSuccess();
      }
    } catch (_error) {
      // Error is automatically toasted by API client
    } finally {
      setIsCreating(false);
    }
  }, [
    isAuthReady,
    tableId,
    formData,
    generatedFormula,
    isFormulaGeneratedSuccessfully,
    isManuallyValidatedSuccessfully,
    columnOrder,
    createColumn,
    onClose,
    onSuccess,
    resetForm,
  ]);

  const handleDisplayNameChange = useCallback((value: string) => {
    setFormData((prev) => ({
      ...prev,
      displayName: value,
    }));
  }, []);

  // Handle AI prompt change - convert column badge format to readable format
  const handleAiPromptChange = useCallback((value: string) => {
    setAiPrompt(value);
    // Clear error suggestions when user modifies the prompt
    setErrorSuggestions([]);
    setErrorMessage('');
  }, []);

  // Create Column button is enabled when:
  // 1. Display name is filled
  // 2. Either formula was generated successfully OR manual formula was validated successfully
  const isCreateColumnEnabled =
    !!formData.displayName.trim() &&
    (isFormulaGeneratedSuccessfully || isManuallyValidatedSuccessfully);

  if (!isOpen) return null;

  if (isLoadingColumns) {
    return (
      <div className="flex h-full flex-col overflow-hidden">
        <DialogHeader className="shrink-0 border-b px-4 py-3">
          <h2 className="font-semibold text-lg">Formula generator</h2>
          <p className="text-muted-foreground text-sm">Loading table columns...</p>
        </DialogHeader>
        <div className="flex items-center justify-center py-16">
          <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
          <span className="ml-2 text-muted-foreground text-sm">Loading...</span>
        </div>
      </div>
    );
  }

  return (
    <div className="flex h-full flex-col overflow-hidden">
      <DialogHeader className="shrink-0 gap-2 border-b px-4 py-3">
        <h2 className="font-semibold text-lg">Formula generator</h2>
        <p className="text-muted-foreground text-sm">
          Create formula columns by describing what you want or writing your own formula
        </p>
      </DialogHeader>

      <div className="flex-1 overflow-y-auto">
        <div className="grid grid-cols-1 gap-6 px-4 py-4">
          {/* Left Column - Form */}
          <div className="space-y-5">
              {/* Column Name */}
              <div className="space-y-1.5">
                <Label htmlFor="displayName" className="text-sm">
                  Column Name *
                </Label>
                <Input
                  id="displayName"
                  value={formData.displayName}
                  onChange={(e) => handleDisplayNameChange(e.target.value)}
                  placeholder="Enter column name"
                  className="h-9"
                />
              </div>

              {/* AI Prompt Section */}
              <div className="space-y-2">
                <Label className="text-sm">Describe the formula you want</Label>
                <div className="relative">
                  <SlateColumnBadgeEditor
                    value={aiPrompt}
                    onChange={handleAiPromptChange}
                    columns={tableColumns}
                    placeholder='Get the first name from column "Full Name", remove all special characters...'
                    className="min-h-[100px] pr-3 pb-10"
                  />
                  <div className="pointer-events-none absolute right-3 bottom-3 text-primary">
                    <Wand2 className="h-4 w-4" />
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

              {/* Generation Error & Suggestions */}
              {(errorMessage || errorSuggestions.length > 0) && (
                <div className="rounded-lg border border-warning/24 bg-warning/10 p-4">
                  <div className="flex items-start gap-2">
                    <AlertCircle className="mt-0.5 h-4 w-4 shrink-0 text-warning" />
                    <div className="flex-1 space-y-1">
                      {errorMessage && (
                        <p className="font-medium text-warning text-sm">{errorMessage}</p>
                      )}
                      {errorSuggestions.length > 0 && (
                        <ul className="space-y-1">
                          {errorSuggestions.map((suggestion, index) => (
                            <li
                              key={`suggestion-${index}`}
                              className="flex items-start gap-2 text-warning text-sm"
                            >
                              <span>{suggestion}</span>
                            </li>
                          ))}
                        </ul>
                      )}
                    </div>
                  </div>
                </div>
              )}

              {/* Manual Formula Section */}
              <div className="space-y-2">
                <div className="flex items-center gap-2">
                  <Label className="text-sm">
                    {hasGeneratedFormula
                      ? 'Generated formula (editable)'
                      : 'Or write your own formula'}
                  </Label>
                </div>
                <button
                  ref={formulaHelpRef}
                  type="button"
                  className="cursor-pointer text-sm text-primary hover:underline"
                  aria-expanded={isReferenceOpen}
                  aria-controls={isReferenceOpen ? referenceId : undefined}
                  onClick={() => setIsReferenceOpen((open) => !open)}
                >
                  How to write a formula
                </button>
                <SlateColumnBadgeEditor
                  key={editorKey}
                  id={editorId}
                  ariaLabel="Formula"
                  value={formData.derivedConfig?.formula || ''}
                  onChange={(value) => {
                    // Skip validation reset if value hasn't changed (e.g., on remount)
                    const shouldSkipReset = value === formData.derivedConfig?.formula;
                    handleFormulaChange(value, shouldSkipReset);
                  }}
                  columns={tableColumns}
                  placeholder='"Hello " + {{First Name}}'
                  className="min-h-20"
                />
                {/* Validation Status */}
                {manualValidationStatus === 'validating' && (
                  <div className="flex items-center gap-2 text-muted-foreground text-xs">
                    <Loader2 className="h-3.5 w-3.5 animate-spin" />
                    <span>Validating formula...</span>
                  </div>
                )}
                {manualValidationStatus === 'valid' && (
                  <div className="flex items-center gap-2 text-success text-xs">
                    <span className="flex h-4 w-4 items-center justify-center rounded-full bg-success/10">
                      ✓
                    </span>
                    <span>Formula is valid</span>
                  </div>
                )}
                {manualValidationStatus === 'invalid' && manualValidationError && (
                  <div className="flex items-start gap-2 text-destructive text-xs">
                    <AlertCircle className="mt-0.5 h-3.5 w-3.5 shrink-0" />
                    <span>{manualValidationError}</span>
                  </div>
                )}
                {formData.derivedConfig?.formula?.trim() ? (
                  <div
                    data-testid="formula-live-preview"
                    className="rounded-md border border-border bg-muted/40 px-2.5 py-1.5 text-xs"
                  >
                    <span className="font-medium text-muted-foreground">
                      {formulaPreview.hasSample ? 'Preview (Row 1): ' : 'Preview: '}
                    </span>
                    <span className="font-mono text-foreground">
                      {formulaPreview.preview}
                    </span>
                  </div>
                ) : null}
                <div className="flex items-center justify-between">
                  <p className="text-muted-foreground text-xs">
                    Type <kbd className="rounded bg-muted px-1 py-0.5 font-mono text-xs">/</kbd>{' '}
                    to insert column
                  </p>
                </div>
              </div>
            </div>

            {/* Right Column - Suggested Prompts or Info */}
            <div className="space-y-3">
              {suggestedPrompts.length > 0 ? (
                <>
                  <Label className="text-sm">Suggested prompts</Label>
                  <div className="space-y-2">
                    {suggestedPrompts.map((prompt, index) => (
                      <TooltipProvider key={`prompt-${index}`}>
                        <Tooltip>
                          <TooltipTrigger asChild>
                            <button
                              type="button"
                              onClick={() => handleUseSuggestedPrompt(prompt)}
                              className={cn(
                                'group relative w-full cursor-pointer rounded-lg border border-border bg-card p-2.5 text-left',
                                'transition-all duration-200 hover:border-primary/24 hover:bg-accent/50'
                              )}
                            >
                              <p className="pr-14 text-muted-foreground text-xs leading-relaxed">
                                <span className="font-medium text-muted-foreground">{index + 1}. </span>
                                <PromptText text={prompt} />
                              </p>
                              <Badge
                                variant="secondary"
                                className={cn(
                                  '-translate-y-1/2 absolute top-1/2 right-2',
                                  'opacity-0 transition-opacity group-hover:opacity-100',
                                  'bg-accent text-xs text-primary hover:bg-primary/24'
                                )}
                              >
                                Use this
                              </Badge>
                            </button>
                          </TooltipTrigger>
                          <TooltipContent side="left">
                            <p>Click to use this prompt</p>
                          </TooltipContent>
                        </Tooltip>
                      </TooltipProvider>
                    ))}
                  </div>
                </>
              ) : (
                <FormulaInfoSection />
              )}
            </div>
          </div>
        </div>

      <DialogFooter className="shrink-0 border-t bg-background px-4 py-3">
        <Button
          size="sm"
          onClick={handleCreate}
          disabled={isCreating || !isCreateColumnEnabled}
        >
          {isCreating ? (
            <>
              <Loader2 className="h-3.5 w-3.5 animate-spin" />
              Creating...
            </>
          ) : (
            'Create Column'
          )}
        </Button>
      </DialogFooter>
      {isReferenceOpen && (
        <FormulaReferencePanel
          id={referenceId}
          hasDraft={Boolean(formData.derivedConfig.formula.trim())}
          disabled={isGenerating || isCreating}
          onClose={closeReference}
          onUseExample={handleUseExample}
        />
      )}
    </div>
  );
};
