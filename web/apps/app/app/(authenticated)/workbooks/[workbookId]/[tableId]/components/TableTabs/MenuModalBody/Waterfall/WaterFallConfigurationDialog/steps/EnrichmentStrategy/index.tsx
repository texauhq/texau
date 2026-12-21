import { useState, useEffect } from 'react';
import Image from 'next/image';
import { Check, Info, Table2 } from 'lucide-react';
import { Action, WaterfallData, WaterfallActionSequence } from '@/services/types';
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
 * Props for the EnrichmentStrategy component.
 *
 * @typedef {Object} EnrichmentStrategyProps
 * @property {Action[]} selectedProviders - Array of selected provider actions.
 * @property {WaterfallConfig} waterfallConfig - Current waterfall configuration state.
 * @property {(updates: Partial<WaterfallConfig>) => void} updateWaterfallConfig - Function to update the waterfall configuration.
 */
type EnrichmentStrategyProps = {
    selectedProviders: Action[];
    waterfallConfig: WaterfallConfig;
    updateWaterfallConfig: (updates: Partial<WaterfallConfig>) => void;
};

/**
 * Available enrichment strategies for waterfall configuration.
 *
 * @typedef {('combined' | 'separate')} EnrichmentStrategy
 * - 'combined': All results merged into a single column, stops at first success (recommended)
 * - 'separate': Each provider gets its own column, collects all results for comparison
 */
type EnrichmentStrategy = 'combined' | 'separate';

/**
 * EnrichmentStrategy component.
 *
 * Step 2 of the waterfall configuration dialog. Allows users to select how enrichment
 * results should be handled:
 * - Combined: All results merged into one column, stops at first success (recommended)
 * - Separate: Each provider gets its own column, collects all results for comparison
 *
 * The component manages the selected strategy and syncs it to the waterfall configuration,
 * updating both `stopOnFirstSuccess` and `enrichmentStrategy` fields accordingly.
 *
 * @param {EnrichmentStrategyProps} props - The component props.
 * @param {Action[]} props.selectedProviders - Array of selected provider actions.
 * @param {WaterfallConfig} props.waterfallConfig - Current waterfall configuration state.
 * @param {(updates: Partial<WaterfallConfig>) => void} props.updateWaterfallConfig - Function to update the waterfall configuration.
 * @returns {JSX.Element} The rendered enrichment strategy step component.
 *
 * @example
 * ```tsx
 * <EnrichmentStrategy
 *   selectedProviders={providers}
 *   waterfallConfig={config}
 *   updateWaterfallConfig={updateConfig}
 * />
 * ```
 */
export const EnrichmentStrategy = ({ selectedProviders, waterfallConfig, updateWaterfallConfig }: EnrichmentStrategyProps) => {
    /**
     * Determines the initial enrichment strategy based on the waterfall configuration.
     * If `stopOnFirstSuccess` is explicitly false, returns 'separate', otherwise defaults to 'combined'.
     *
     * @returns {EnrichmentStrategy} The initial strategy to use.
     */
    const getInitialStrategy = (): EnrichmentStrategy => {
        if (waterfallConfig.additionalSettings?.enrichmentStrategy === 'separate') {
            return 'separate';
        }
        return 'combined';
    };

    const [strategy, setStrategy] = useState<EnrichmentStrategy>(getInitialStrategy());

    // Update waterfallConfig when strategy changes
    useEffect(() => {
        updateWaterfallConfig({
            additionalSettings: {
                ...(waterfallConfig.additionalSettings || {}),
                enrichmentStrategy: strategy,
            },
        });
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [strategy]);

    /**
     * Handles selection of an enrichment strategy.
     * Updates the local strategy state, which triggers the useEffect to update the waterfall config.
     *
     * @param {EnrichmentStrategy} selectedStrategy - The strategy to select ('combined' or 'separate').
     */
    const handleStrategySelect = (selectedStrategy: EnrichmentStrategy) => {
        setStrategy(selectedStrategy);
    };

    return (
        <div className="space-y-4">
            {/* Header */}
            <div className="text-center">
                <span className="text-md font-semibold text-foreground ">Enrichment Strategy</span>
                <p className="text-sm text-muted-foreground">
                    Decide how the waterfall should handle successful results.
                </p>
            </div>

            {/* Strategy Options */}
            <div className="space-y-4">
                {/* Option 1: Combined in one column */}
                <div
                    onClick={() => handleStrategySelect('combined')}
                    className={cn(
                        'relative bg-card border-2 rounded-lg p-4 cursor-pointer transition-all',
                        strategy === 'combined'
                            ? 'border-primary shadow-md'
                            : 'border-border hover:border-input'
                    )}
                >
                    {/* Checkbox */}
                    <div className="absolute top-5 right-5">
                        <div
                            className={cn(
                                'w-5 h-5 rounded border-2 flex items-center justify-center transition-all',
                                strategy === 'combined'
                                    ? 'bg-primary border-primary'
                                    : 'bg-background border-border'
                            )}
                        >
                            {strategy === 'combined' && (
                                <Check className="w-3 h-3 text-white" />
                            )}
                        </div>
                    </div>

                    {/* Title and Badge */}
                    <div className="flex items-center gap-1 mb-1 pr-8">
                        <h4 className="text-base font-semibold text-foreground">
                            Combined in one column
                        </h4>
                        <span className="px-2 py-0.5 bg-muted text-foreground text-xs font-medium rounded-full">
                            Recommended
                        </span>
                    </div>

                    {/* Description */}
                    <p className="text-sm font-light text-foreground mb-3">
                        All results merged into a single column. Best for "stop at first success" strategy.
                    </p>

                    {/* Preview */}
                    <div className="mb-2">
                        <h5 className="text-xs font-light text-foreground mb-2">Preview</h5>
                        <div className="flex items-center gap-2 p-2 bg-muted rounded  border-none ">
                            <div className="w-4 h-4 bg-warning rounded flex items-center justify-center">
                                <svg
                                    className="w-2.5 h-2.5 text-white"
                                    fill="currentColor"
                                    viewBox="0 0 20 20"
                                >
                                    <path d="M10.894 2.553a1 1 0 00-1.788 0l-7 14a1 1 0 001.169 1.409l5-1.429A1 1 0 009 15.571V11a1 1 0 112 0v4.571a1 1 0 00.725.962l5 1.428a1 1 0 001.17-1.408l-7-14z" />
                                </svg>
                            </div>
                            <span className="text-sm font-light text-foreground">angela@pinnacleview.com</span>
                        </div>
                    </div>

                    {/* Info Box */}
                    <div className="flex items-start gap-2 p-3 bg-accent rounded-lg border-none shadow-none ">
                        <div className="flex-shrink-0 mt-0.5">
                            <div className="w-5 h-5 rounded-full bg-primary flex items-center justify-center">
                                <Info className="w-3 h-3 text-white" />
                            </div>
                        </div>
                        <p className="text-xs text-foreground leading-relaxed">
                            This option will stop at first success. Once a provider finds a result, the remaining providers will be skipped for that row to save credits and time.
                        </p>
                    </div>
                </div>

                {/* Option 2: Separate columns for each providers */}
                <div
                    onClick={() => handleStrategySelect('separate')}
                    className={cn(
                        'relative bg-card border-2 rounded-lg p-4 cursor-pointer transition-all',
                        strategy === 'separate'
                            ? 'border-primary shadow-md'
                            : 'border-border hover:border-input'
                    )}
                >
                    {/* Checkbox */}
                    <div className="absolute top-5 right-5">
                        <div
                            className={cn(
                                'w-5 h-5 rounded border-2 flex items-center justify-center transition-all',
                                strategy === 'separate'
                                    ? 'bg-primary border-primary'
                                    : 'bg-background border-border'
                            )}
                        >
                            {strategy === 'separate' && (
                                <Check className="w-3 h-3 text-white" />
                            )}
                        </div>
                    </div>

                    {/* Title */}
                    <div className="mb-2 pr-8">
                        <h4 className="text-base font-semibold text-foreground">
                            Separate columns for each providers
                        </h4>
                    </div>

                    {/* Description */}
                    <p className="text-sm font-light text-foreground mb-3">
                        Each provider gets its own column. Best for "collect all results" to compare data quality.
                    </p>

                    {/* Preview */}
                    <div className="mb-2">
                        <h5 className="text-sm font-light text-foreground mb-2">Preview</h5>
                        <div className="flex items-center gap-2 flex-wrap p-2 bg-muted rounded border-none">
                            {selectedProviders.slice(0, 5).map((provider, index) => {
                                const providerName = provider?.package?.displayName || provider.displayName || 'Provider';

                                return (
                                    <div
                                        key={provider.id || index}
                                        className="flex  items-center gap-1 px-2 py-1 "
                                    >
                                        < Table2 size={13} className="font-light text-foreground" />
                                        <span className="text-xs font-light text-foreground ">
                                            {providerName}
                                        </span>
                                    </div>
                                );
                            })}
                            {selectedProviders.length > 5 && (
                                <span className="text-xs text-muted-foreground">+{selectedProviders.length - 5} more</span>
                            )}
                        </div>
                    </div>

                    {/* Info Box */}
                    <div className="flex items-start gap-2 p-3 bg-accent rounded-lg border-none">
                        <div className="flex-shrink-0 mt-0.5">
                            <div className="w-5 h-5 rounded-full bg-primary flex items-center justify-center">
                                <Info className="w-3 h-3 text-white" />
                            </div>
                        </div>
                        <p className="text-xs text-foreground leading-relaxed">
                            This option will run all providers for every row and collect all results. Useful for comparing data quality across providers.
                        </p>
                    </div>
                </div>
            </div >
        </div >
    );
};
