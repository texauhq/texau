'use client';

import React, { useState, useEffect } from 'react';
import { Button } from '@repo/design-system/components/ui/button';
import { Label } from '@repo/design-system/components/ui/label';
import { Info, Loader2, Zap } from 'lucide-react';
import type { TestResult, OutputConfig, ColumnMapping, AIColumnFormData } from './types';
import type { TableColumn } from '@/services/types';
import { extractJsonKeys, toTitleCase } from './utils';
import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue,
} from '@repo/design-system/components/ui/select';

export interface ConfigureOutputScreenProps {
    testResult: TestResult;
    formData: AIColumnFormData;
    tableColumns: TableColumn[];
    outputConfig: OutputConfig;
    onConfigChange: (config: OutputConfig) => void;
    onBack: () => void;
    onSaveAndRun: () => Promise<void>;
    isSaving?: boolean;
}

export const ConfigureOutputScreen: React.FC<ConfigureOutputScreenProps> = ({
    testResult,
    formData,
    tableColumns,
    outputConfig,
    onConfigChange,
    onBack,
    onSaveAndRun,
    isSaving = false,
}) => {
    const [validationErrors, setValidationErrors] = useState<string[]>([]);

    const isJsonContent = testResult.contentType === 'json';

    // Initialize column mappings from JSON keys
    useEffect(() => {
        if (isJsonContent && outputConfig.columnMappings.length === 0) {
            const content = typeof testResult.content === 'string'
                ? JSON.parse(testResult.content)
                : testResult.content;

            const keys = extractJsonKeys(content);
            const mappings: ColumnMapping[] = keys.map((key) => ({
                jsonKey: key,
                columnName: toTitleCase(key),
                targetType: 'existing',
                enabled: true,
                targetColumnId: undefined,
            }));

            onConfigChange({
                ...outputConfig,
                columnMappings: mappings,
                format: 'json',
            });
        }
    }, [isJsonContent, testResult.content]);

    // Validate column mappings
    useEffect(() => {
        const errors: string[] = [];
        const enabledMappings = outputConfig.columnMappings.filter((m) => m.enabled);

        // Check if all mappings have a target column selected
        const hasUnmappedColumns = enabledMappings.some((m) => !m.targetColumnId);
        if (hasUnmappedColumns) {
            errors.push('Please select a target column for all JSON keys');
        }

        // Check for duplicate column selections
        const selectedColumnIds = enabledMappings
            .filter((m) => m.targetColumnId)
            .map((m) => m.targetColumnId);
        const uniqueIds = new Set(selectedColumnIds);
        if (selectedColumnIds.length !== uniqueIds.size) {
            errors.push('Each JSON key must map to a different column');
        }

        setValidationErrors(errors);
    }, [outputConfig.columnMappings]);

    const handleMappingChange = (index: number, field: keyof ColumnMapping, value: any) => {
        const newMappings = [...outputConfig.columnMappings];
        newMappings[index] = {
            ...newMappings[index],
            [field]: value,
        };

        onConfigChange({
            ...outputConfig,
            columnMappings: newMappings,
        });
    };

    const isValid = validationErrors.length === 0 &&
        (outputConfig.splitColumns ? outputConfig.columnMappings.length > 0 : !!outputConfig.singleColumnName);

    return (
        <div className="flex flex-col h-full overflow-auto max-h-full">
            {/* Header */}
            <div className="pb-4 border-b shrink-0">
                <div className="flex items-center justify-between">
                    <h2 className="text-lg font-semibold">Configure Output</h2>
                    <span className="text-sm text-muted-foreground">4/4</span>
                </div>
            </div>

            {/* Content - Scrollable */}
            <div className="flex-1 overflow-y-auto min-h-0 py-4 space-y-6">
                {/* Info Banner */}
                <div className="flex items-start gap-2 bg-accent border border-primary/24 rounded-md p-3">
                    <Info className="h-4 w-4 text-primary shrink-0 mt-0.5" />
                    <p className="text-sm text-primary">Test on sample rows before running on all rows</p>
                </div>

                {/* Output Format Section (JSON only) */}
                {isJsonContent && (
                    <div className="space-y-4">
                        <h3 className="text-sm font-semibold">Output Format:</h3>

                        {/* Split into separate columns */}
                        <div
                            className={`border rounded-lg p-4 cursor-pointer transition-colors ${outputConfig.splitColumns ? 'border-primary bg-accent' : 'border-border'
                                }`}
                            onClick={() => onConfigChange({ ...outputConfig, splitColumns: true })}
                        >
                            <div className="flex items-start gap-3">
                                <div className="mt-0.5">
                                    <div
                                        className={`w-4 h-4 rounded-full border-2 flex items-center justify-center ${outputConfig.splitColumns ? 'border-primary' : 'border-border'
                                            }`}
                                    >
                                        {outputConfig.splitColumns && (
                                            <div className="w-2 h-2 rounded-full bg-primary" />
                                        )}
                                    </div>
                                </div>
                                <div className="flex-1">
                                    <div className="flex items-center gap-2">
                                        <span className="font-medium">Split into separate columns</span>
                                        <span className="text-xs bg-accent text-primary px-2 py-0.5 rounded">
                                            Recommended
                                        </span>
                                    </div>
                                    <p className="text-sm text-muted-foreground mt-1">Each JSON field becomes a column</p>
                                </div>
                            </div>
                        </div>

                        {/* Save as single JSON column */}
                        <div
                            className={`border rounded-lg p-4 cursor-pointer transition-colors ${!outputConfig.splitColumns ? 'border-primary bg-accent' : 'border-border'
                                }`}
                            onClick={() => onConfigChange({ ...outputConfig, splitColumns: false })}
                        >
                            <div className="flex items-start gap-3">
                                <div className="mt-0.5">
                                    <div
                                        className={`w-4 h-4 rounded-full border-2 flex items-center justify-center ${!outputConfig.splitColumns ? 'border-primary' : 'border-border'
                                            }`}
                                    >
                                        {!outputConfig.splitColumns && (
                                            <div className="w-2 h-2 rounded-full bg-primary" />
                                        )}
                                    </div>
                                </div>
                                <div className="flex-1">
                                    <span className="font-medium">Save as single JSON column</span>
                                    <p className="text-sm text-muted-foreground mt-1">
                                        Full output in one column (for advanced users)
                                    </p>
                                </div>
                            </div>
                        </div>
                    </div>
                )}

                {/* Column Mapping Section */}
                {isJsonContent && outputConfig.splitColumns && (
                    <div className="space-y-4">
                        <div className="flex items-center justify-between">
                            <h3 className="text-sm font-semibold">Map JSON keys to columns:</h3>
                            <span className="text-xs text-muted-foreground">
                                {outputConfig.columnMappings.length} key{outputConfig.columnMappings.length !== 1 ? 's' : ''} detected
                            </span>
                        </div>

                        {validationErrors.length > 0 && (
                            <div className="bg-destructive/10 border border-destructive/24 rounded p-3 space-y-1">
                                {validationErrors.map((error, idx) => (
                                    <p key={idx} className="text-sm text-destructive">• {error}</p>
                                ))}
                            </div>
                        )}

                        <div className="space-y-3">
                            {outputConfig.columnMappings.map((mapping, index) => (
                                <div key={mapping.jsonKey} className="border rounded-lg p-3 bg-card">
                                    <div className="grid grid-cols-2 gap-4 items-center">
                                        <div>
                                            <Label className="text-xs text-muted-foreground mb-1 block">JSON Key</Label>
                                            <p className="text-sm font-mono font-medium">{mapping.jsonKey}</p>
                                        </div>
                                        <div>
                                            <Label className="text-xs text-muted-foreground mb-1 block">Map to Column</Label>
                                            <Select
                                                value={mapping.targetColumnId || ''}
                                                onValueChange={(value) =>
                                                    handleMappingChange(index, 'targetColumnId', value)
                                                }
                                            >
                                                <SelectTrigger>
                                                    <SelectValue placeholder="Select a column" />
                                                </SelectTrigger>
                                                <SelectContent>
                                                    {tableColumns.map((col) => (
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

                {/* Single Column Name (for non-split JSON or text) */}
                {/* {(!isJsonContent || !outputConfig.splitColumns) && (
                    <div className="space-y-2">
                        <Label htmlFor="singleColumnName">Save to column: *</Label>
                        <Input
                            id="singleColumnName"
                            value={outputConfig.singleColumnName || formData.displayName}
                            onChange={(e) =>
                                onConfigChange({
                                    ...outputConfig,
                                    singleColumnName: e.target.value,
                                })
                            }
                            placeholder="Enter column name"
                        />
                    </div>
                )} */}

                {/* Auto-run Settings */}
                {/* <div className="space-y-4">
                    <h3 className="text-sm font-semibold">Auto-run settings:</h3>

                    <div
                        className={`border rounded-lg p-4 cursor-pointer transition-colors ${outputConfig.autoRunOnNewRows ? 'border-primary/24 bg-accent' : 'border-border'
                            }`}
                        onClick={() =>
                            onConfigChange({
                                ...outputConfig,
                                autoRunOnNewRows: !outputConfig.autoRunOnNewRows,
                            })
                        }
                    >
                        <div className="flex items-start gap-3">
                            <Checkbox checked={outputConfig.autoRunOnNewRows} className="mt-0.5" />
                            <div className="flex-1">
                                <p className="font-medium">Run automatically when new rows are added</p>
                                <p className="text-sm text-muted-foreground mt-1">
                                    This AI will process new rows as they arrive in your table
                                </p>
                            </div>
                        </div>
                    </div>

                    <div
                        className={`border rounded-lg p-4 cursor-pointer transition-colors ${outputConfig.reRunOnInputChange ? 'border-primary/24 bg-accent' : 'border-border'
                            }`}
                        onClick={() =>
                            onConfigChange({
                                ...outputConfig,
                                reRunOnInputChange: !outputConfig.reRunOnInputChange,
                            })
                        }
                    >
                        <div className="flex items-start gap-3">
                            <Checkbox checked={outputConfig.reRunOnInputChange} className="mt-0.5" />
                            <div className="flex-1">
                                <p className="font-medium">Re-run if input data changes</p>
                                <p className="text-sm text-muted-foreground mt-1">
                                    Automatically update results when mapped columns are modified
                                </p>
                            </div>
                        </div>
                    </div>
                </div> */}
            </div>

            {/* Footer */}
            <div className="flex items-center justify-between pt-4 border-t shrink-0 bg-background">
                <Button variant="outline" onClick={onBack} disabled={isSaving}>
                    Back
                </Button>
                <Button

                    onClick={onSaveAndRun}
                    disabled={!isValid || isSaving}
                >
                    {isSaving ? (
                        <>
                            <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                            Saving...
                        </>
                    ) : (
                        <>
                            <Zap className="mr-2 h-4 w-4" />
                            Save and run
                        </>
                    )}
                </Button>
            </div>
        </div>
    );
};
