import { AssetIcon } from '@/components/AssetIcon';
import { Pencil, Check, Ban } from 'lucide-react';
import { Action, WaterfallData, WaterfallActionSequence, TableColumn } from '@/services/types';
import { useTableColumns } from '@/hooks/useTableColumns';
import { useParams } from 'next/navigation';
import { useMemo } from 'react';

/**
 * Extended waterfall configuration type that includes action sequences.
 * Combines partial WaterfallData with required action sequences.
 */
type WaterfallConfig = Partial<WaterfallData> & {
    waterFallActionSequences: WaterfallActionSequence[];
};

/**
 * Props for the Summary component.
 * 
 * @property {Action[]} selectedProviders - Array of selected provider actions to display in the waterfall sequence
 * @property {WaterfallConfig} waterfallConfig - Complete waterfall configuration including sequences, settings, and conditions
 * @property {(updates: Partial<WaterfallConfig>) => void} updateWaterfallConfig - Callback function to update waterfall configuration
 * @property {(step: number) => void} [onNavigateToStep] - Optional callback to navigate to a specific configuration step
 */
type SummaryProps = {
    selectedProviders: Action[];
    waterfallConfig: WaterfallConfig;
    updateWaterfallConfig: (updates: Partial<WaterfallConfig>) => void;
    onNavigateToStep?: (step: number) => void;
};

/**
 * Mapping of condition operator keys to human-readable labels.
 * Used for displaying condition operators in a user-friendly format.
 */
const OPERATOR_LABELS: Record<string, string> = {
    is_empty: 'Is empty',
    not_empty: 'Not empty',
    equals: 'Equals',
    contains: 'Contains',
    not_equals: 'Not equals',
    not_contains: 'Not contains',
};

/**
 * Summary component displays a comprehensive review of waterfall configuration.
 * Shows waterfall sequence, enrichment strategy, and additional configurations
 * with the ability to navigate back to edit specific sections.
 * 
 * @param {SummaryProps} props - Component props
 * @returns {JSX.Element} Summary view with editable sections
 */
export const Summary = ({
    selectedProviders,
    waterfallConfig,
    updateWaterfallConfig,
    onNavigateToStep,
}: SummaryProps) => {
    const { tableId } = useParams();
    const { columns: tableColumns } = useTableColumns(typeof tableId === 'string' ? tableId : null);

    // Get provider info for each sequence
    const providerSequences = useMemo(() => {
        return waterfallConfig.waterFallActionSequences
            .sort((a, b) => a.sequenceOrder - b.sequenceOrder)
            .map(sequence => {
                const provider = selectedProviders.find(p => p.id === sequence.actionId);
                return {
                    sequence,
                    provider,
                };
            });
    }, [waterfallConfig.waterFallActionSequences, selectedProviders]);

    // Get enrichment strategy
    const enrichmentStrategy = waterfallConfig.additionalSettings?.enrichmentStrategy || 'combined';
    const strategyLabel = enrichmentStrategy === 'combined' ?
        { label: 'Combined in one column', subLabel: 'All results merged into a single column. Best for "stop at first success" strategy.' }
        :
        { label: 'Separate columns for each providers', subLabel: 'Each provider gets its own column. Best for "continue until all providers are tried" strategy.' };

    // Get auto enrich setting
    const autoEnrichNewRows = waterfallConfig.additionalSettings?.autoEnrichNewRows ?? false;

    // Get conditions
    const conditions = waterfallConfig.conditionConfig?.conditions || [];

    /**
     * Retrieves the display name for a column by its ID.
     * Falls back to column name, columnName, or the original ID if not found.
     * 
     * @param {string} columnId - The column identifier to look up
     * @returns {string} The display name, name, columnName, or original columnId
     */
    const getColumnDisplayName = (columnId: string): string => {
        const column = tableColumns.find(col => col.id === columnId || col.name === columnId);
        return column?.displayName || column?.name || column?.columnName || columnId;
    };

    /**
     * Handles navigation to a specific configuration step for editing.
     * 
     * @param {number} step - The step number to navigate to (1-based)
     */
    const handleEdit = (step: number) => {
        if (onNavigateToStep) {
            onNavigateToStep(step);
        }
    };

    /**
     * Edit button component with pencil icon for navigating to edit sections.
     * 
     * @param {Object} props - Component props
     * @param {() => void} props.onClick - Click handler to navigate to edit mode
     * @returns {JSX.Element} Edit button with pencil icon
     */
    const EditButton = ({ onClick, }: { onClick: () => void }) => {
        return (
            <button
                onClick={onClick}
                className="flex items-center gap-1.5 text-sm text-muted-foreground hover:text-foreground font-medium"
            >
                <Pencil className="w-4 h-4" />
            </button>
        );
    };


    return (
        <div className="space-y-2">
            {/* Header */}
            <div className="text-center">
                <h3 className="text-base font-semibold text-foreground ">Summary</h3>
                <p className="text-sm font-light text-foreground">
                    Review enrichment configurations before running
                </p>
            </div>

            {/* Waterfall Sequence Section */}
            <div className="bg-background mb-4">
                <div className="flex items-center justify-between mb-2">
                    <h4 className="text-base font-semibold text-foreground">Waterfall Sequence</h4>
                    <EditButton onClick={() => handleEdit(1)} />
                </div>
                <div className=" flex gap-2 items-center overflow-x-auto">
                    {providerSequences.length > 0 ? (
                        providerSequences.map(({ sequence, provider }, index) => {
                            const providerName = provider?.package?.displayName || provider?.displayName || 'Unknown Provider';
                            const providerIcon = sequence.action?.iconUrl || provider?.package?.iconUrl || provider?.iconUrl;

                            return (
                                <div
                                    key={sequence.id}
                                    className="flex items-center gap-1 px-4 py-3 rounded-lg border border-border"
                                >
                                    {providerIcon && (
                                        <div className="flex-shrink-0">
                                            <AssetIcon
                                                src={providerIcon}
                                                alt={providerName}
                                                width={20}
                                                height={20}
                                                className="w-5 h-5 rounded-full object-contain"
                                            />
                                        </div>
                                    )}
                                    <div className="flex-1">
                                        <span className="text-sm font-medium text-foreground">{providerName}</span>
                                    </div>

                                </div>
                            );
                        })
                    ) : (
                        <p className="text-sm text-muted-foreground">No providers configured</p>
                    )}
                </div>
            </div>

            {/* Enrichment Strategy Section */}
            <div className="bg-card border border-border rounded-lg p-4">
                <div className="flex items-center justify-between mb-1">
                    <h4 className="text-base font-semibold text-foreground">{strategyLabel.label}</h4>
                    <EditButton onClick={() => handleEdit(2)} />
                </div>
                <div className="flex items-center gap-2">
                    <span className="text-xs font-light text-foreground">{strategyLabel.subLabel}</span>

                </div>
            </div>

            {/* Additional Configurations Section */}
            <div className="bg-card border border-border rounded-lg p-4">
                <div className="flex items-center justify-between mb-3">
                    <h4 className="text-base font-semibold text-foreground">Additional Configurations</h4>
                    <EditButton onClick={() => handleEdit(3)} />
                </div>

                <div className="space-y-4">
                    {/* Auto Enrich New Rows */}
                    <div className="flex items-center justify-between">
                        <div className='w-[90%]'>
                            <p className="text-sm font-medium text-foreground">Auto enrich new rows</p>
                            <p className="text-xs font-light text-foreground mt-0.5">
                                We'll enrich the current 5 rows immediately and setup this waterfall for any new data added to the table.
                            </p>
                        </div>
                        <div className={autoEnrichNewRows ? 'text-success' : 'text-muted-foreground'}>
                            {autoEnrichNewRows ? (
                                <Check className="w-5 h-5" />
                            ) : (
                                <Ban className="w-5 h-5 text-destructive" />
                            )}
                        </div>
                    </div>

                    {/* Advanced Configuration Conditions */}
                    {conditions.length > 0 && conditions[0].columnId && (
                        <div>
                            <p className="text-sm font-medium text-foreground mb-2">
                                Enrichment will only trigger automatically when ALL these conditions are met:
                            </p>
                            <div className="space-y-2 bg-muted rounded-lg p-2">
                                {conditions.map((condition: any, index: number) => (
                                    <div
                                        key={condition.id || index}
                                        className="flex items-center gap-2"
                                    >
                                        {/* If: Column Name Pill */}
                                        <span className="inline-flex items-center px-3 py-1.5 rounded-full text-sm font-medium text-foreground bg-border">
                                            If: {getColumnDisplayName(condition.columnId)}
                                        </span>
                                        {/* Is: Operator Pill */}
                                        <span className="inline-flex items-center px-3 py-1.5 rounded-full text-sm font-medium text-foreground bg-border">
                                            Is: {OPERATOR_LABELS[condition.operator] || condition.operator}
                                        </span>
                                    </div>
                                ))}
                            </div>
                        </div>
                    )}
                </div>
            </div>
        </div>
    );
};
