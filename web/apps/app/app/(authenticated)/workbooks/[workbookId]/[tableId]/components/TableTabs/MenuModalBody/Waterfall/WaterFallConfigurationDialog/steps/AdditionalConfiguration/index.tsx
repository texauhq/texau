import { useState, useEffect, useMemo } from 'react';
import { useParams } from 'next/navigation';
import { Trash2, Plus, Info } from 'lucide-react';
import { Switch } from '@repo/design-system/components/ui/switch';
import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue,
} from '@repo/design-system/components/ui/select';
import { Button } from '@repo/design-system/components/ui/button';
import { useTableColumns } from '@/hooks/useTableColumns';
import { Action, WaterfallData, WaterfallActionSequence, TableColumn } from '@/services/types';
import { cn } from '@repo/design-system/lib/utils';

/**
 * Partial type for waterfall configuration.
 * Represents fields that can be updated during the configuration process.
 *
 * @typedef {Object} WaterfallConfig
 * @property {WaterfallActionSequence[]} waterFallActionSequences - Array of action sequences for the waterfall.
 */
type WaterfallConfig = Partial<WaterfallData> & {
    waterFallActionSequences: WaterfallActionSequence[];
};

/**
 * Props for the AdditionalConfiguration component.
 *
 * @typedef {Object} AdditionalConfigurationProps
 * @property {Action[]} selectedProviders - Array of selected provider actions.
 * @property {WaterfallConfig} waterfallConfig - Current waterfall configuration state.
 * @property {(updates: Partial<WaterfallConfig>) => void} updateWaterfallConfig - Function to update the waterfall configuration.
 */
type AdditionalConfigurationProps = {
    selectedProviders: Action[];
    waterfallConfig: WaterfallConfig;
    updateWaterfallConfig: (updates: Partial<WaterfallConfig>) => void;
};

/**
 * Available condition operators for advanced configuration conditions.
 *
 * @typedef {('is_empty' | 'not_empty' | 'equals' | 'contains' | 'not_equals' | 'not_contains')} ConditionOperator
 */
type ConditionOperator = 'is_empty' | 'not_empty' | 'equals' | 'contains' | 'not_equals' | 'not_contains';

/**
 * Represents a single condition in the advanced configuration.
 *
 * @typedef {Object} Condition
 * @property {string} id - Unique identifier for the condition.
 * @property {string} columnId - ID of the table column to evaluate.
 * @property {ConditionOperator} operator - The operator to use for the condition evaluation.
 */
type Condition = {
    id: string;
    columnId: string;
    operator: ConditionOperator;
};

/**
 * Available condition operators with their display labels.
 *
 * @type {{ value: ConditionOperator; label: string }[]}
 */
const OPERATORS: { value: ConditionOperator; label: string }[] = [
    { value: 'is_empty', label: 'Is empty' },
    { value: 'not_empty', label: 'Not empty' },
    { value: 'equals', label: 'Equals' },
    { value: 'contains', label: 'Contains' },
    { value: 'not_equals', label: 'Not equals' },
    { value: 'not_contains', label: 'Not contains' },
];

/**
 * AdditionalConfiguration component.
 *
 * Step 3 of the waterfall configuration dialog. Allows users to configure:
 * - Auto-enrichment of new rows: Automatically enrich new data added to the table
 * - Advanced conditions: Set up conditions that must be met before enrichment triggers
 *
 * The component manages local state for auto-enrichment and conditions, and syncs
 * these values to the parent waterfall configuration through the updateWaterfallConfig callback.
 *
 * Conditions use an AND logic (all conditions must be met). Users can add multiple
 * conditions and configure column-based operators (is empty, not empty, equals, contains, etc.).
 *
 * @param {AdditionalConfigurationProps} props - The component props.
 * @param {Action[]} props.selectedProviders - Array of selected provider actions.
 * @param {WaterfallConfig} props.waterfallConfig - Current waterfall configuration state.
 * @param {(updates: Partial<WaterfallConfig>) => void} props.updateWaterfallConfig - Function to update the waterfall configuration.
 * @returns {JSX.Element} The rendered additional configuration step component.
 *
 * @example
 * ```tsx
 * <AdditionalConfiguration
 *   selectedProviders={providers}
 *   waterfallConfig={config}
 *   updateWaterfallConfig={updateConfig}
 * />
 * ```
 */
export const AdditionalConfiguration = ({
    selectedProviders,
    waterfallConfig,
    updateWaterfallConfig,
}: AdditionalConfigurationProps) => {
    const { tableId } = useParams();
    const { columns: tableColumns, isLoading } = useTableColumns(
        typeof tableId === 'string' ? tableId : null
    );

    // Initialize local state from waterfallConfig
    const [autoEnrichNewRows, setAutoEnrichNewRows] = useState<boolean>(
        waterfallConfig.additionalSettings?.autoEnrichNewRows ?? false
    );

    const [conditions, setConditions] = useState<Condition[]>(() => {
        // Initialize from conditionConfig if it exists
        if (waterfallConfig.conditionConfig?.conditions && Array.isArray(waterfallConfig.conditionConfig.conditions)) {
            return waterfallConfig.conditionConfig.conditions.map((cond: any, index: number) => ({
                id: cond.id || `condition-${index}`,
                columnId: cond.columnId || cond.columnName || '',
                operator: cond.operator || 'not_empty',
            }));
        }
        // Default: one empty condition
        return [
            {
                id: 'condition-0',
                columnId: '',
                operator: 'not_empty' as ConditionOperator,
            },
        ];
    });

    // Update waterfallConfig when local state changes
    useEffect(() => {
        updateWaterfallConfig({
            additionalSettings: {
                ...(waterfallConfig.additionalSettings || {}),
                autoEnrichNewRows,
            },
            conditionConfig: conditions.length > 0 && conditions[0].columnId
                ? {
                    logic: 'AND',
                    conditions: conditions.map(cond => ({
                        id: cond.id,
                        columnId: cond.columnId,
                        operator: cond.operator,
                    })),
                }
                : null,
        });
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [autoEnrichNewRows, conditions]);

    /**
     * Handles toggling the auto-enrich new rows setting.
     *
     * @param {boolean} checked - Whether auto-enrich is enabled.
     */
    const handleToggleAutoEnrich = (checked: boolean) => {
        setAutoEnrichNewRows(checked);
    };

    /**
     * Adds a new condition to the conditions list.
     * Creates a new condition with a unique ID and default values.
     */
    const handleAddCondition = () => {
        const newCondition: Condition = {
            id: `condition-${Date.now()}`,
            columnId: '',
            operator: 'not_empty',
        };
        setConditions([...conditions, newCondition]);
    };

    /**
     * Deletes a condition from the conditions list.
     * Prevents deletion if only one condition remains.
     *
     * @param {string} conditionId - The ID of the condition to delete.
     */
    const handleDeleteCondition = (conditionId: string) => {
        if (conditions.length > 1) {
            setConditions(conditions.filter(cond => cond.id !== conditionId));
        }
    };

    /**
     * Updates a specific field of a condition.
     *
     * @param {string} conditionId - The ID of the condition to update.
     * @param {'columnId' | 'operator'} field - The field to update.
     * @param {string} value - The new value for the field.
     */
    const handleUpdateCondition = (conditionId: string, field: 'columnId' | 'operator', value: string) => {
        setConditions(
            conditions.map(cond =>
                cond.id === conditionId
                    ? {
                        ...cond,
                        [field]: value,
                    }
                    : cond
            )
        );
    };

    /**
     * Gets the display name for a column by its ID.
     * Falls back to column name, columnName, or the ID itself if not found.
     *
     * @param {string} columnId - The ID of the column.
     * @returns {string} The display name of the column.
     */
    const getColumnDisplayName = (columnId: string): string => {
        const column = tableColumns.find(col => col.id === columnId || col.name === columnId);
        return column?.displayName || column?.name || column?.columnName || columnId;
    };

    return (
        <div className="space-y-4">
            {/* Header */}
            <div className="text-center">
                <span className="text-md font-semibold text-foreground ">Additional Configurations</span>
                <p className="text-sm text-muted-foreground">
                    Set up automatic enrichment and conditions for new records (optional)
                </p>
            </div>

            {/* Auto enrich new rows section */}
            <div className="bg-card border-2 rounded-lg p-4">
                <div className="flex items-start justify-between ">
                    <div className="flex-1">
                        <div className="flex items-center gap-2 mb-2">
                            <h4 className="text-base font-semibold text-foreground ">Auto enrich new rows</h4>
                            <div >
                                <Switch
                                    checked={autoEnrichNewRows}
                                    onCheckedChange={handleToggleAutoEnrich}
                                />
                            </div>
                        </div>
                        <p className="text-sm font-light text-foreground">
                            New rows added to the table will be enriched automatically when auto-enrich is enabled.
                        </p>
                    </div>

                </div>
            </div>

            {/* Advanced Configuration section */}
            <div className="bg-card border-2 rounded-lg p-4">
                <h4 className="text-base font-semibold text-foreground mb-1">Advanced Configuration</h4>
                <p className="text-sm font-light text-foreground mb-1">
                    Enrichment will only trigger automatically when ALL these conditions are met:
                </p>

                {/* Conditions List */}
                <div className="my-2 space-y-2">
                    {conditions.map((condition) => (
                        <div
                            key={condition.id}
                            className="flex items-center gap-3 w-full"
                        >
                            {/* Selects Container - 90% width */}
                            <div className="flex items-center gap-3 w-[90%]">
                                {/* "Is" text */}
                                <span className="text-sm text-foreground font-medium">If</span>
                                <div className="flex-1">
                                    <Select
                                        value={condition.columnId}
                                        onValueChange={(value) => handleUpdateCondition(condition.id, 'columnId', value)}
                                        disabled={isLoading}
                                    >
                                        <SelectTrigger className="w-full">
                                            <SelectValue placeholder="Select column" />
                                        </SelectTrigger>
                                        <SelectContent>
                                            {tableColumns.map((column) => (
                                                <SelectItem
                                                    key={column.id}
                                                    value={column.id}
                                                >
                                                    {column.displayName || column.name || column.columnName}
                                                </SelectItem>
                                            ))}
                                        </SelectContent>
                                    </Select>
                                </div>

                                {/* "Is" text */}
                                <span className="text-sm text-foreground font-medium">Is</span>

                                {/* Operator Select */}
                                <div className="flex-1">
                                    <Select
                                        value={condition.operator}
                                        onValueChange={(value) =>
                                            handleUpdateCondition(condition.id, 'operator', value as ConditionOperator)
                                        }
                                    >
                                        <SelectTrigger className="w-full">
                                            <SelectValue />
                                        </SelectTrigger>
                                        <SelectContent>
                                            {OPERATORS.map((op) => (
                                                <SelectItem key={op.value} value={op.value}>
                                                    {op.label}
                                                </SelectItem>
                                            ))}
                                        </SelectContent>
                                    </Select>
                                </div>
                            </div>

                            {/* Delete Button - 10% width */}
                            <div className="flex items-center justify-center w-[10%]">
                                <button
                                    onClick={() => handleDeleteCondition(condition.id)}
                                    disabled={conditions.length === 1}
                                    className={cn(
                                        'p-1.5 text-muted-foreground hover:text-muted-foreground/80 transition-colors',
                                        conditions.length === 1 && 'opacity-50 cursor-not-allowed'
                                    )}
                                    aria-label="Delete condition"
                                >
                                    <Trash2 className="w-4 h-4" />
                                </button>
                            </div>
                        </div>
                    ))}
                </div>

                {/* Add Condition Button */}
                <div className="flex justify-center mb-4">
                    <Button
                        variant="outline"
                        size="sm"
                        onClick={handleAddCondition}
                        className="flex items-center gap-2 w-full"
                    >
                        <Plus className="w-4 h-4" />
                        Add condition
                    </Button>
                </div>

                {/* Info Banner */}
                <div className="flex  items-start gap-2 py-1 px-2 bg-accent rounded-lg border-none">
                    <div className="flex-shrink-0 mt-1">
                        <Info className="w-3 h-3 text-primary" />
                    </div>
                    <p className="text-xs font-light text-primary leading-relaxed">
                        New rows will be queued and enriched automatically when these fields are populated. You can pause or modify conditions anytime.
                    </p>
                </div>
            </div>
        </div >
    );
};
