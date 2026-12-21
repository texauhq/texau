'use client';

import React, { useState } from 'react';
import { Button } from '@repo/design-system/components/ui/button';
import { ChevronDown, ChevronUp, Loader2, RotateCcw, Zap } from 'lucide-react';
import { formatJson, truncateText, detectContentType } from '../../../workbooks/[workbookId]/[tableId]/components/TableTabs/MenuModalBody/AIColumnModal/utils';
import styles from './TestResultScreen.module.css';

export interface PromptTestResult {
  content: string | object;
  contentType?: 'text' | 'json';
  rawResponse?: any;
}

export interface TestResultScreenProps {
  testResult: PromptTestResult;
  inputValues: Record<string, string>;
  systemPrompt: string;
  userPrompt: string;
  onBack: () => void;
  onRegenerate: () => Promise<void>;
  isRegenerating?: boolean;
  onSaveAndRun: () => Promise<void>;
  isSaving?: boolean;
}

export const TestResultScreen: React.FC<TestResultScreenProps> = ({
  testResult,
  inputValues,
  systemPrompt,
  userPrompt,
  onBack,
  onRegenerate,
  isRegenerating = false,
  onSaveAndRun,
  isSaving = false,
}) => {
  const [isExpanded, setIsExpanded] = useState(false);

  // Format content for display
  const getDisplayContent = (expanded: boolean): string => {
    let content: string;

    if (typeof testResult.content === 'string') {
      content = testResult.content;
    } else if (testResult.content === null || testResult.content === undefined) {
      content = '';
    } else {
      content = formatJson(testResult.content);
    }

    if (expanded) {
      return content;
    }

    return truncateText(content, 200);
  };

  // Replace {{uuid}} or {{uuid?}} variables with actual input values
  const getResolvedPrompt = (prompt: string): string => {
    let resolvedPrompt = prompt;

    Object.entries(inputValues).forEach(([variableId, value]) => {
      // Replace both {{uuid}} and {{uuid?}} patterns
      const regexOptional = new RegExp(`\\{\\{${variableId}\\?\\}\\}`, 'g');
      const regexRequired = new RegExp(`\\{\\{${variableId}\\}\\}`, 'g');
      resolvedPrompt = resolvedPrompt.replace(regexOptional, `"${value}"`);
      resolvedPrompt = resolvedPrompt.replace(regexRequired, `"${value}"`);
    });

    return resolvedPrompt;
  };

  const displayContent = getDisplayContent(isExpanded);
  const isContentTruncated = typeof testResult.content === 'string'
    ? testResult.content.length > 200
    : formatJson(testResult.content).length > 200;

  const contentType = testResult.contentType || detectContentType(typeof testResult.content === 'string' ? testResult.content : JSON.stringify(testResult.content));

  return (
    <div className="flex flex-col h-full max-h-full">
      {/* Header */}
      <div className="pb-4 border-b shrink-0">
        <div className="flex items-center justify-between">
          <h2 className="text-lg font-semibold">Test Result</h2>
          <span className="text-sm text-muted-foreground">AI Output</span>
        </div>
      </div>

      {/* Scrollable Content Area */}
      <div
        className={`flex-1 overflow-y-auto overflow-x-hidden min-h-0 px-1 ${styles.testResultScrollable}`}
        style={{
          scrollbarWidth: 'thin',
          scrollbarColor: 'rgba(156, 163, 175, 0.5) transparent',
        }}
      >
        {/* Stats Cards */}
        <div className="py-4 space-y-4">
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

        {/* Test Result */}
        <div className="border rounded-lg bg-card mb-4 overflow-hidden">
          {/* Row Header */}
          <div
            className="flex items-center justify-between p-4 cursor-pointer hover:bg-muted"
            onClick={() => setIsExpanded(!isExpanded)}
          >
            <div className="flex items-center gap-2">
              <div className="h-2 w-2 rounded-full bg-success" />
              <span className="font-medium">Test Output</span>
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
              {/* Input Section - System Prompt */}
              {systemPrompt && (
                <div>
                  <p className="text-sm font-medium text-foreground mb-2">System Prompt</p>
                  <div className="bg-muted rounded p-3 text-sm text-foreground whitespace-pre-wrap">
                    {systemPrompt}
                  </div>
                </div>
              )}

              {/* Input Section - User Prompt */}
              <div>
                <p className="text-sm font-medium text-foreground mb-2">User Prompt</p>
                <div className="bg-muted rounded p-3 text-sm text-foreground whitespace-pre-wrap">
                  {getResolvedPrompt(userPrompt)}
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
          Back to Edit
        </Button>
        <Button

          onClick={onSaveAndRun}
          disabled={isSaving}
        >
          {isSaving ? (
            <>
              <Loader2 className="mr-2 h-4 w-4 animate-spin" />
              Saving...
            </>
          ) : (
            <>
              <Zap className="mr-2 h-4 w-4" />
              Save changes
            </>
          )}
        </Button>
      </div>
    </div>

  );
};
