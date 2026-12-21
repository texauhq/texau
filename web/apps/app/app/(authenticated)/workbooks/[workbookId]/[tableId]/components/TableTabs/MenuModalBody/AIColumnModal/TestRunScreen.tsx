'use client';

import React, { useState } from 'react';
import { Button } from '@repo/design-system/components/ui/button';
import { ChevronDown, ChevronUp, Clock, DollarSign, Loader2, RotateCcw, Zap } from 'lucide-react';
import type { TestResult, AIColumnFormData } from './types';
import type { TableColumn } from '@/services/types';
import { formatJson, truncateText } from './utils';
import styles from './TestRunScreen.module.css';

export interface TestRunScreenProps {
  testResult: TestResult;
  rowData: Record<string, any>;
  formData: AIColumnFormData;
  tableColumns: TableColumn[];
  onBack: () => void;
  onNext: () => void;
  onRegenerate: () => Promise<void>;
  isRegenerating?: boolean;
  onSaveAndRun?: () => Promise<void>;
  isSaving?: boolean;
}

export const TestRunScreen: React.FC<TestRunScreenProps> = ({
  testResult,
  rowData,
  formData,
  tableColumns,
  onBack,
  onNext,
  onRegenerate,
  isRegenerating = false,
  onSaveAndRun,
  isSaving = false,
}) => {
  const [isExpanded, setIsExpanded] = useState(false);

  // Get row identifier (first column value)
  const getRowIdentifier = (): string => {
    const firstCol = tableColumns[0];
    if (!firstCol || !rowData) return 'Unknown';

    const cellData = rowData[firstCol.id];
    const value = cellData?.value;

    // Handle object values by converting to string
    if (value === null || value === undefined) {
      return 'Row 1';
    }

    if (typeof value === 'object') {
      try {
        return JSON.stringify(value);
      } catch {
        return String(value);
      }
    }

    return String(value) || 'Row 1';
  };

  // Format content for display
  const getDisplayContent = (expanded: boolean): string => {
    let content: string;

    if (typeof testResult.content === 'string') {
      content = testResult.content;
    } else if (testResult.content === null || testResult.content === undefined) {
      content = '';
    } else {
      // Ensure formatJson always returns a string
      content = formatJson(testResult.content);
    }

    if (expanded) {
      return content;
    }

    return truncateText(content, 200);
  };

  // Format input (resolve column references in prompt)
  const getResolvedPrompt = (): string => {
    let prompt = formData.userPrompt;

    // Replace column IDs with actual values
    const regex = /\{\{([a-f0-9-]{36})\}\}/g;
    prompt = prompt.replace(regex, (match, columnId) => {
      const column = tableColumns.find((c) => c.id === columnId);
      const columnName = column?.displayName || column?.name || 'Unknown';
      const cellData = rowData[columnId];
      const rawValue = cellData?.value;

      // Handle object values by converting to string
      let value: string;
      if (rawValue === null || rawValue === undefined) {
        value = '';
      } else if (typeof rawValue === 'object') {
        try {
          value = JSON.stringify(rawValue);
        } catch {
          value = String(rawValue);
        }
      } else {
        value = String(rawValue);
      }

      return `"${value}" (from ${columnName})`;
    });

    return prompt;
  };

  const displayContent = getDisplayContent(isExpanded);
  const isContentTruncated = typeof testResult.content === 'string'
    ? testResult.content.length > 200
    : formatJson(testResult.content).length > 200;

  // Check if output is JSON - determines flow path
  const isJsonContent = testResult.contentType === 'json';

  return (
    <div className="flex flex-col h-full max-h-full">
      {/* Header */}
      <div className="pb-4 border-b shrink-0">
        <div className="flex items-center justify-between">
          <h2 className="text-lg font-semibold">Test Run</h2>
          <span className="text-sm text-muted-foreground">2/4</span>
        </div>
      </div>

      {/* Scrollable Content Area */}
      <div
        className={`flex-1 overflow-y-auto overflow-x-hidden min-h-0 px-1 ${styles.testRunScrollable}`}
        style={{
          scrollbarWidth: 'thin',
          scrollbarColor: 'rgba(156, 163, 175, 0.5) transparent',
        }}
      >
        {/* Stats Cards */}
        <div className="py-4 space-y-4">
          {/* <div className="bg-success/10 border border-success/24 rounded-lg p-4">
            <div className="flex items-center gap-3">
              <Clock className="h-5 w-5 text-success" />
              <div className="flex-1">
                <p className="text-sm text-muted-foreground">Avg runtime: <span className="font-semibold text-success">72s per row</span></p>
              </div>
              <DollarSign className="h-5 w-5 text-success" />
              <div>
                <p className="text-sm text-muted-foreground">Est. cost for 248 rows: <span className="font-semibold text-success">~3.72</span></p>
              </div>
            </div>
          </div> */}

          {/* Success/Warning/Failed Stats */}
          <div className="grid grid-cols-3 gap-4">
            <div className="bg-card border rounded-lg p-4 text-center">
              <div className="text-3xl font-bold text-success">1</div>
              <div className="text-sm text-muted-foreground mt-1">Successful</div>
            </div>
            <div className="bg-card border rounded-lg p-4 text-center">
              <div className="text-3xl font-bold text-muted-foreground">0</div>
              <div className="text-sm text-muted-foreground mt-1">Warnings</div>
            </div>
            <div className="bg-card border rounded-lg p-4 text-center">
              <div className="text-3xl font-bold text-muted-foreground">0</div>
              <div className="text-sm text-muted-foreground mt-1">Failed</div>
            </div>
          </div>
        </div>

        {/* Test Result Row */}
        <div className="border rounded-lg bg-card mb-4 overflow-hidden">
          {/* Row Header */}
          <div
            className="flex items-center justify-between p-4 cursor-pointer hover:bg-muted"
            onClick={() => setIsExpanded(!isExpanded)}
          >
            <div className="flex items-center gap-2">
              <div className="h-2 w-2 rounded-full bg-success" />
              <span className="font-medium">Row 1</span>
              {/* <span className="font-medium">Row 1: {getRowIdentifier()}</span> */}
            </div>
            {isExpanded ? (
              <ChevronUp className="h-5 w-5 text-muted-foreground" />
            ) : (
              <ChevronDown className="h-5 w-5 text-muted-foreground" />
            )}
          </div>

          {/* Expanded Content */}
          {isExpanded && (
            <div className="px-4 pb-4 space-y-4">
              {/* Input Section */}
              <div>
                <p className="text-sm font-medium text-foreground mb-2">Input</p>
                <div className="bg-muted rounded p-3 text-sm text-foreground">
                  "{getResolvedPrompt()}"
                </div>
              </div>

              {/* Output Section */}
              <div>
                <p className="text-sm font-medium text-foreground mb-2">Output</p>
                <div className="bg-muted rounded p-3 text-sm text-foreground whitespace-pre-wrap font-mono max-h-96 overflow-y-auto">
                  {displayContent}
                </div>
              </div>

              {/* Action Buttons */}
              <div className="flex gap-2 pt-2">
                {isContentTruncated && (
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={(e) => {
                      e.stopPropagation();
                      setIsExpanded(true);
                    }}
                    className="flex-1"
                  >
                    View full output
                  </Button>
                )}
                <Button
                  variant="outline"
                  size="sm"
                  onClick={async (e) => {
                    e.stopPropagation();
                    await onRegenerate();
                  }}
                  disabled={isRegenerating}
                  className="flex-1"
                >
                  {isRegenerating ? (
                    <>
                      <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                      Regenerating...
                    </>
                  ) : (
                    <>
                      <RotateCcw className="mr-2 h-4 w-4" />
                      Regenerate
                    </>
                  )}
                </Button>
              </div>
            </div>
          )}

          {/* Collapsed Preview */}
          {!isExpanded && (
            <div className="px-4 pb-4">
              <p className="text-sm text-muted-foreground">{truncateText(displayContent, 100)}</p>
            </div>
          )}
        </div>
      </div>

      {/* Footer - Always visible at bottom */}
      <div className="flex items-center justify-between pt-4 border-t shrink-0 bg-background">
        <Button variant="outline" onClick={onBack} disabled={isSaving}>
          Back
        </Button>
        {isJsonContent ? (
          <Button onClick={onNext}>
            Next
          </Button>
        ) : (
          <Button

            onClick={onSaveAndRun}
            disabled={isSaving || !onSaveAndRun}
          >
            {isSaving ? (
              <>
                <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                Saving...
              </>
            ) : (
              <>
                <Zap className="mr-2 h-4 w-4" />
                Create Column
              </>
            )}
          </Button>
        )}
      </div>
    </div>

  );
};
