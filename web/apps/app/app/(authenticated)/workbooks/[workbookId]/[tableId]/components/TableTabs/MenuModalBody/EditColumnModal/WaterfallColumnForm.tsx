'use client';

import React, { useState, useEffect, useMemo } from 'react';
import { Label } from '@repo/design-system/components/ui/label';
import { Input } from '@repo/design-system/components/ui/input';
import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue,
} from '@repo/design-system/components/ui/select';
import { HierarchicalAutoComplete } from '@repo/design-system/components/ui/HierarchicalAutoComplete';
import { useWorkspaceTablesApi } from '@/services/workspaceTablesApi';
import type { TableColumn } from '@/services/types';
import { Info } from 'lucide-react';
import { Switch } from '@repo/design-system/components/ui/switch';
import {
    Tooltip,
    TooltipContent,
    TooltipProvider,
    TooltipTrigger,
} from '@repo/design-system/components/ui/tooltip';
import { RunConditionSection } from '../RunConditionSection';
import type { RunConditions } from '@/services/types';
import ShowProviderSequence from '@/app/(authenticated)/components/ShowProviderSequence';

interface WaterfallColumnFormProps {
    formData: {
        displayName: string;
        processorConfig: {
            input_mapping: Record<string, string>;
            run_settings: any;
        };
        waterfallGroupId: string;
    };
    onChange: (data: any) => void;
    column: TableColumn;
    tableId: string;
    tableColumns: TableColumn[];
    initialRunConditions?: RunConditions | null;
    onRunConditionsChange?: (runConditions: RunConditions | null) => void;
    onValidationErrorsChange?: (errors: string[]) => void;
}

export const WaterfallColumnForm: React.FC<WaterfallColumnFormProps> = ({
    formData,
    onChange,
    column,
    tableId,
    tableColumns,
    initialRunConditions,
    onRunConditionsChange,
    onValidationErrorsChange,
}) => {
    const { isAuthReady, getWaterfallGroup } = useWorkspaceTablesApi();
    const [providerSequence, setProviderSequence] = useState<Array<{
        actionId: string;
        actionName: string;
        iconUrl?: string;
        sequenceOrder: number;
        packageName: string;
    }>>([]);
    const [aggregatedInputMapping, setAggregatedInputMapping] = useState<Record<string, string> | null>(null);
    const [isLoadingGroup, setIsLoadingGroup] = useState(false);
    const [groupLoadError, setGroupLoadError] = useState<string | null>(null);

    useEffect(() => {
        if (!column?.waterfallGroupId || !isAuthReady) {
            setProviderSequence([]);
            setAggregatedInputMapping(null);
            setIsLoadingGroup(false);
            setGroupLoadError(null);
            return;
        }

        const fetchWaterfallGroup = async () => {
            setIsLoadingGroup(true);
            setGroupLoadError(null);
            try {
                const response = await getWaterfallGroup(tableId, column.waterfallGroupId as string);
                setProviderSequence(
                    response.data.actionSequenceDetails.map((detail) => ({
                        actionId: detail.actionId,
                        actionName: detail.actionName,
                        iconUrl: detail.iconUrl,
                        sequenceOrder: detail.sequenceOrder,
                        packageName: detail.packageName || '',
                    })),
                );
                setAggregatedInputMapping(response.data.aggregatedInputMapping || {});
            } catch (error) {
                setGroupLoadError(
                    error instanceof Error ? error.message : 'Failed to load waterfall group.'
                );
            } finally {
                setIsLoadingGroup(false);
            }
        };

        fetchWaterfallGroup();
    }, [column?.waterfallGroupId, tableId, getWaterfallGroup, isAuthReady]);

    // Use aggregatedInputMapping from API as the source of truth
    const inputMapping = useMemo(() => {
        if (aggregatedInputMapping) {
            return { ...aggregatedInputMapping, ...formData.processorConfig.input_mapping };
        }
        return formData.processorConfig.input_mapping || {};
    }, [aggregatedInputMapping, formData.processorConfig.input_mapping]);

    const updateInputMapping = (key: string, value: string) => {
        const baseMapping = aggregatedInputMapping || {};
        const newInputMapping = {
            ...baseMapping,
            ...formData.processorConfig.input_mapping,
            [key]: value,
        };
        onChange({
            ...formData,
            processorConfig: {
                ...formData.processorConfig,
                input_mapping: Object.fromEntries(
                    Object.entries(newInputMapping).filter(([, value]) => value !== '')
                ),
            },
        });
    };

    const inputMappingValidationErrors = useMemo(() => {
        if (!aggregatedInputMapping || typeof aggregatedInputMapping !== 'object') return [];
        const mapping = inputMapping as Record<string, string>;
        const errors: string[] = [];
        Object.keys(aggregatedInputMapping).forEach((key) => {
            const value = mapping[key];
            const trimmed = typeof value === 'string' ? value.trim() : '';
            if (!trimmed) errors.push(`Required field: ${key}`);
        });
        return errors;
    }, [aggregatedInputMapping, inputMapping]);

    useEffect(() => {
        onValidationErrorsChange?.(inputMappingValidationErrors);
    }, [inputMappingValidationErrors, onValidationErrorsChange]);

    const waterfallGroup = column.waterfallGroup;

    if (isLoadingGroup) {
        return <p className="py-4 text-sm text-muted-foreground">Loading waterfall configuration…</p>;
    }

    if (groupLoadError) {
        return <p className="py-4 text-sm text-destructive" role="alert">{groupLoadError}</p>;
    }

    if (aggregatedInputMapping === null) {
        return null;
    }

    return (
        <div className="space-y-6 py-4">
            {/* Display Name */}
            <div className="space-y-2">
                <div className="flex items-center gap-2">
                    <Label htmlFor="displayName">Display name</Label>
                    <TooltipProvider>
                        <Tooltip>
                            <TooltipTrigger asChild>
                                <Info className="h-4 w-4 text-primary cursor-help" />
                            </TooltipTrigger>
                            <TooltipContent>
                                <p>The name shown in the table header.</p>
                            </TooltipContent>
                        </Tooltip>
                    </TooltipProvider>
                </div>
                <Input
                    id="displayName"
                    value={formData.displayName}
                    onChange={(e) => onChange({ ...formData, displayName: e.target.value })}
                    placeholder="Enter display name"
                />
            </div>

            {providerSequence.length > 0 && (
                <ShowProviderSequence providerSequence={providerSequence} />
            )}

            {/* Waterfall Group Information (Read-only) */}
            {waterfallGroup && (
                <div className="space-y-4 border rounded-lg p-4 bg-muted">
                    <div className="flex items-center gap-2">
                        <h3 className="text-sm font-semibold">Waterfall Group Configuration</h3>
                        <TooltipProvider>
                            <Tooltip>
                                <TooltipTrigger asChild>
                                    <Info className="h-4 w-4 text-primary cursor-help" />
                                </TooltipTrigger>
                                <TooltipContent>
                                    <p>Waterfall group settings are configured separately and cannot be edited here.</p>
                                </TooltipContent>
                            </Tooltip>
                        </TooltipProvider>
                    </div>
                    <div className="space-y-2 text-sm">
                        <div className="flex justify-between">
                            <span className="text-muted-foreground">Name:</span>
                            <span className="font-medium">{waterfallGroup.name}</span>
                        </div>
                        {waterfallGroup.description && (
                            <div className="flex flex-col gap-1">
                                <span className="text-muted-foreground">Description:</span>
                                <span className="font-medium">{waterfallGroup.description}</span>
                            </div>
                        )}
                    </div>
                </div>
            )}

            {/* Input Configuration */}
            <div className="space-y-4">
                <div className="flex items-center gap-2">
                    <h3 className="text-sm font-semibold">Input Configuration</h3>
                    <TooltipProvider>
                        <Tooltip>
                            <TooltipTrigger asChild>
                                <Info className="h-4 w-4 text-primary cursor-help" />
                            </TooltipTrigger>
                            <TooltipContent>
                                <p>Configure the input parameters for the waterfall action.</p>
                            </TooltipContent>
                        </Tooltip>
                    </TooltipProvider>
                </div>

                {Object.keys(inputMapping || {}).length === 0 ? (
                    <p className="text-sm text-muted-foreground">No input mappings configured</p>
                ) : (
                    <div className="space-y-3">
                        {Object.entries(inputMapping || {}).map(([fieldName, rawValue]) => {
                            const value = rawValue as string;
                            const displayName = fieldName.split('_').map((word) => word.charAt(0).toUpperCase() + word.slice(1)).join(' ');
                            const isRequired = !displayName.toLowerCase().includes('linkedin url')
                            return (
                                <div key={fieldName} className="flex items-center gap-3">
                                    <Label className="w-32 text-sm" htmlFor={`input-${fieldName}`}>
                                        {displayName}
                                        {isRequired && <span className="text-destructive ml-1">*</span>}
                                    </Label>
                                    <div className="flex flex-1 items-center gap-2">
                                        <HierarchicalAutoComplete
                                            placeholder="Select column"
                                            value={value}
                                            onChange={(newValue) => updateInputMapping(fieldName, newValue)}
                                            options={tableColumns}
                                            autoDisableProcessorsWithoutPrompt={true}
                                            className="flex-1"
                                        />
                                    </div>
                                </div>
                            );
                        })}
                    </div>
                )}
            </div>

            {/* Auto trigger - before Run Conditions */}
            <div className="flex items-center justify-between rounded-lg border p-4">
                <div className="space-y-0.5">
                    <Label htmlFor="waterfall-auto-trigger" className="text-sm font-medium">
                        Auto trigger
                    </Label>
                    <p className="text-xs text-muted-foreground">
                        Enabling this ensures that any update to this column automatically triggers execution of all subsequent columns in sequence.
                    </p>
                </div>
                <Switch
                    id="waterfall-auto-trigger"
                    className="data-[state=checked]:bg-primary"
                    checked={formData.processorConfig?.run_settings?.auto_trigger ?? false}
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

            {/* Run condition for this column */}
            {tableColumns.length > 0 && (
                <div className="mt-4 space-y-2">
                    <div className="flex items-center gap-2">
                        <h3 className="text-sm font-semibold">Run condition for this column</h3>
                        <TooltipProvider>
                            <Tooltip>
                                <TooltipTrigger asChild>
                                    <Info className="h-4 w-4 text-primary cursor-help" />
                                </TooltipTrigger>
                                <TooltipContent>
                                    <p>Optionally run this column only when conditions on earlier columns are met.</p>
                                </TooltipContent>
                            </Tooltip>
                        </TooltipProvider>
                    </div>
                    <RunConditionSection
                        tableId={tableId}
                        tableColumns={tableColumns}
                        currentColumnOrder={column.columnOrder || 0}
                        initialRunConditions={initialRunConditions ?? null}
                        onChange={onRunConditionsChange ?? (() => {})}
                    />
                </div>
            )}
        </div>
    );
};
