import { useState, useEffect } from 'react';
import { Action, WaterfallActionSequence } from '@/services/types';
import { ProviderCard } from './ProviderCard';
import { SetupPanel } from './SetupPanel';

/**
 * Configuration object for waterfall enrichment strategy.
 *
 * @property {WaterfallActionSequence[]} waterFallActionSequences - Array of action sequences in the waterfall
 * @property {any} [key: string] - Additional configuration properties
 */
type WaterfallConfig = {
    waterFallActionSequences: WaterfallActionSequence[];
    [key: string]: any;
};

/**
 * Props for the Sequence component (Step 1 of waterfall configuration).
 *
 * @property {Action[]} selectedProviders - Array of selected providers/actions for the waterfall
 * @property {(providers: Action[]) => void} setSelectedProviders - Callback to update the selected providers list
 * @property {(allReady: boolean) => void} [onProvidersReadyChange] - Optional callback invoked when all providers ready status changes
 * @property {WaterfallConfig} waterfallConfig - Current waterfall configuration object
 * @property {(updates: Partial<WaterfallConfig>) => void} updateWaterfallConfig - Callback to update waterfall configuration
 */
type Step1Props = {
    selectedProviders: Action[];
    setSelectedProviders: (providers: Action[]) => void;
    onProvidersReadyChange?: (allReady: boolean) => void;
    waterfallConfig: WaterfallConfig;
    updateWaterfallConfig: (updates: Partial<WaterfallConfig>) => void;
};

/**
 * Status of a provider in the waterfall sequence.
 * - 'ready': Provider is configured and ready to use
 * - 'needs-setup': Provider requires configuration before use
 */
type ProviderStatus = 'ready' | 'needs-setup';

/**
 * Provider with status and setup configuration.
 * Extends the base Action type with status tracking and optional setup configuration.
 *
 * @property {ProviderStatus} status - Current status of the provider
 * @property {Record<string, string>} [setupConfig] - Optional configuration object mapping parameter names to their values
 */
type ProviderWithStatus = Action & {
    status: ProviderStatus;
    setupConfig?: {
        [key: string]: string;
    };
};

/**
 * Determines if a provider is ready based on its required input parameters.
 *
 * A provider is considered ready if:
 * - It has no inputParameterSchema, OR
 * - It has no required (non-optional) parameters, OR
 * - All required parameters have non-empty string values in setupConfig
 *
 * @param {Action & { setupConfig?: { [key: string]: string } }} provider - Provider to check
 * @returns {boolean} True if provider is ready, false if it needs setup
 */
const isProviderReady = (provider: Action & { setupConfig?: { [key: string]: string } }): boolean => {
    // If no inputParameterSchema, provider is ready by default
    if (!provider.inputParameterSchema || provider.inputParameterSchema.length === 0) {
        return true;
    }

    // Get all non-optional parameters
    const requiredParams = provider.inputParameterSchema.filter(p => !p.optional);

    // If no required parameters, provider is ready
    if (requiredParams.length === 0) {
        return true;
    }

    // Check if all required parameters have values in setupConfig
    return requiredParams.every(param => {
        const value = provider.setupConfig?.[param.name];
        return value && value.trim() !== '';
    });
};

/**
 * Sequence component manages the waterfall provider sequence configuration.
 *
 * This component handles:
 * - Drag-and-drop reordering of providers in the waterfall sequence
 * - Provider setup configuration via expandable panels
 * - Automatic status determination based on required input parameters
 * - Synchronization of provider state with parent component
 * - Building WaterfallActionSequence objects for ready providers
 *
 * Features:
 * - Visual drag-and-drop interface for reordering
 * - Smart positioning of setup panels (above/below based on available space)
 * - Real-time validation of required provider inputs
 * - Automatic waterfall configuration updates when providers are ready
 * - Parent notification when all providers are ready
 *
 * @param {Step1Props} props - Component props
 * @returns {JSX.Element} The rendered sequence configuration component
 *
 * @example
 * ```tsx
 * <Sequence
 *   selectedProviders={providers}
 *   setSelectedProviders={setProviders}
 *   onProvidersReadyChange={(ready) => console.log('All ready:', ready)}
 *   waterfallConfig={config}
 *   updateWaterfallConfig={updateConfig}
 * />
 * ```
 */
export const Sequence = ({
    selectedProviders,
    setSelectedProviders,
    onProvidersReadyChange,
    waterfallConfig,
    updateWaterfallConfig,
}: Step1Props) => {
    /** Index of the provider currently being dragged, or null if none */
    const [draggedIndex, setDraggedIndex] = useState<number | null>(null);
    /** Index of the provider with open setup panel, or null if none */
    const [openSetupIndex, setOpenSetupIndex] = useState<number | null>(null);
    /** Position information for the setup panel relative to its trigger chevron */
    const [chevronPosition, setChevronPosition] = useState<{ top: number; right: number; openAbove: boolean } | null>(null);
    /** Providers with status and setup configuration, initialized from selectedProviders */
    const [providersWithStatus, setProvidersWithStatus] = useState<ProviderWithStatus[]>(() => {
        return selectedProviders.map((provider) => {
            const providerWithConfig = {
                ...provider,
                setupConfig: {},
            };
            // Check if provider is ready based on required inputs
            const status = isProviderReady(providerWithConfig) ? 'ready' : 'needs-setup';
            return {
                ...provider,
                setupConfig: {},
                status,
            } as ProviderWithStatus;
        });
    });

    /**
     * Handles the start of a drag operation for a provider card.
     *
     * @param {number} index - Zero-based index of the provider being dragged
     */
    const handleDragStart = (index: number) => {
        setDraggedIndex(index);
    };

    /**
     * Handles drag over event to reorder providers in real-time.
     * Updates the providersWithStatus array by moving the dragged item to the new position.
     *
     * @param {React.DragEvent} e - Drag event object
     * @param {number} index - Zero-based index of the drop target
     */
    const handleDragOver = (e: React.DragEvent, index: number) => {
        e.preventDefault();
        if (draggedIndex === null || draggedIndex === index) return;

        const newProviders = [...providersWithStatus];
        const draggedItem = newProviders[draggedIndex];
        newProviders.splice(draggedIndex, 1);
        newProviders.splice(index, 0, draggedItem);
        setProvidersWithStatus(newProviders);
        setDraggedIndex(index);
    };

    /**
     * Handles the end of a drag operation.
     * Updates the parent component with the new provider order (without status metadata).
     */
    const handleDragEnd = () => {
        setDraggedIndex(null);
        // Update parent component with new order (without status info)
        setSelectedProviders(providersWithStatus.map(({ status, setupConfig, ...provider }) => provider));
    };

    /**
     * Syncs providersWithStatus when selectedProviders change from parent.
     * Preserves existing setupConfig when providers are reordered or updated.
     * Automatically determines status based on required input parameters.
     */
    useEffect(() => {
        const providerIds = selectedProviders.map(p => p.id).join(',');
        setProvidersWithStatus(prev => {
            const currentIds = prev.map(p => p.id).join(',');
            if (providerIds !== currentIds) {
                return selectedProviders.map((provider) => {
                    // Try to preserve existing config if provider already exists
                    const existing = prev.find(p => p.id === provider.id);
                    const providerWithConfig = {
                        ...provider,
                        setupConfig: existing?.setupConfig || {},
                    };
                    // Automatically determine status based on required inputs
                    const status = isProviderReady(providerWithConfig) ? 'ready' : 'needs-setup';
                    return {
                        ...provider,
                        setupConfig: existing?.setupConfig || {},
                        status,
                    } as ProviderWithStatus;
                });
            }
            return prev;
        });
    }, [selectedProviders]);

    /**
     * Toggles the setup panel for a provider at the given index.
     * Calculates optimal panel position (above/below) based on available viewport space.
     *
     * @param {number} index - Zero-based index of the provider
     * @param {React.MouseEvent<HTMLButtonElement>} [event] - Optional click event used to calculate panel position
     */
    const toggleSetup = (index: number, event?: React.MouseEvent<HTMLButtonElement>) => {
        if (openSetupIndex === index) {
            setOpenSetupIndex(null);
            setChevronPosition(null);
        } else {
            if (event) {
                const button = event.currentTarget;
                const rect = button.getBoundingClientRect();
                // Find the relative container that wraps the provider list
                const container = document.getElementById('step1-container') as HTMLElement;
                if (container) {
                    const containerRect = container.getBoundingClientRect();
                    const popupHeight = 300; // Approximate height of the setup popup
                    const spaceBelow = containerRect.bottom - rect.bottom;
                    const spaceAbove = rect.top - containerRect.top;
                    const openAbove = spaceBelow < popupHeight && spaceAbove > spaceBelow;

                    setChevronPosition({
                        top: openAbove
                            ? rect.top - containerRect.top - popupHeight + 30 // 30px above chevron
                            : rect.bottom - containerRect.top - 50, // 30px below chevron
                        right: containerRect.right - rect.right,
                        openAbove,
                    });
                }
            }
            setOpenSetupIndex(index);
        }
    };

    /**
     * Updates a specific configuration field for a provider.
     * Only updates the setupConfig, does not change the provider status.
     *
     * @param {number} index - Zero-based index of the provider
     * @param {string} field - Name of the configuration field to update
     * @param {string} value - New value for the configuration field
     */
    const updateSetupConfig = (index: number, field: string, value: string) => {
        setProvidersWithStatus(prev => {
            const updated = [...prev];
            // Only update the config, don't change status
            updated[index] = {
                ...updated[index],
                setupConfig: {
                    ...updated[index].setupConfig,
                    [field]: value,
                },
            };
            return updated;
        });
    };

    /**
     * Saves the setup configuration for a provider and updates its status.
     * Re-evaluates provider readiness based on required input parameters.
     * Closes the setup panel after saving.
     *
     * @param {number} index - Zero-based index of the provider
     */
    const saveSetup = (index: number) => {
        setProvidersWithStatus(prev => {
            const updated = [...prev];
            const providerWithConfig = updated[index];
            // Check if all required inputs are configured before setting status to 'ready'
            const status = isProviderReady(providerWithConfig) ? 'ready' : 'needs-setup';
            updated[index] = {
                ...providerWithConfig,
                status,
            };
            return updated;
        });
        setOpenSetupIndex(null);
    };

    /**
     * Updates waterFallActionSequences in waterfallConfig whenever providers or their configs change.
     * Only includes providers with 'ready' status in the action sequences.
     * Builds inputMapping and requiredInputColumnIds from setupConfig.
     * Updates maxProvidersToTry based on the number of ready providers.
     */
    useEffect(() => {
        const actionSequences: WaterfallActionSequence[] = providersWithStatus
            .filter(provider => provider.status === 'ready')
            .map((provider, index) => {
                // Build input mapping from setupConfig
                const inputMapping: Record<string, any> = {};
                if (provider.setupConfig) {
                    Object.entries(provider.setupConfig).forEach(([key, value]) => {
                        inputMapping[key] = value;
                    });
                }

                // Extract required input column IDs from inputParameterSchema
                const requiredInputColumnIds: string[] = [];
                if (provider.inputParameterSchema) {
                    provider.inputParameterSchema
                        .filter(param => !param.optional)
                        .forEach(param => {
                            const value = provider.setupConfig?.[param.name];
                            if (value) {
                                requiredInputColumnIds.push(value);
                            }
                        });
                }

                const firstOutput = Array.isArray(provider.outputParameterSchema)
                    ? provider.outputParameterSchema[0]
                    : undefined;
                const actionOutKey = firstOutput?.name || provider.actionKey || 'result';
                const attributeType = firstOutput?.type || 'text';

                return {
                    id: `temp-${provider.id}-${index}`, // Temporary ID, will be replaced by backend
                    waterfallGroupId: '', // Will be set by backend
                    actionKey: provider.actionKey || '',
                    actionId: provider.id,
                    actionOutKey,
                    sequenceOrder: index + 1,
                    accountSelection: {},
                    providerConfig: provider.setupConfig || {},
                    inputMapping,
                    requiredInputColumnIds,
                    outputMapping: {},
                    runConditions: null,
                    creditsPerExecution: provider.pricingConfig?.credits?.basic || null,
                    apiKeyId: null,
                    isActive: true,
                    createdAt: new Date().toISOString(),
                    updatedAt: new Date().toISOString(),
                    action: {
                        id: provider.id,
                        iconUrl: provider.package?.iconUrl || '',
                    },
                    attributePath: actionOutKey,
                    attributeType,
                } as WaterfallActionSequence & { actionOutKey: string };
            });

        const mergedInputMapping = actionSequences.reduce<Record<string, unknown>>(
            (acc, seq) => ({ ...acc, ...(seq.inputMapping || {}) }),
            {}
        );

        updateWaterfallConfig({
            waterFallActionSequences: actionSequences,
            aggregatedInputMapping: mergedInputMapping,
        });
    }, [providersWithStatus, updateWaterfallConfig]);

    /**
     * Checks if all providers are ready and notifies parent component.
     * All providers are considered ready when:
     * - At least one provider exists, AND
     * - Every provider has status 'ready'
     */
    useEffect(() => {
        if (onProvidersReadyChange) {
            const allReady = providersWithStatus.length > 0 &&
                providersWithStatus.every(provider => provider.status === 'ready');
            onProvidersReadyChange(allReady);
        }
    }, [providersWithStatus, onProvidersReadyChange]);

    const selectedProvider = openSetupIndex !== null ? providersWithStatus[openSetupIndex] : null;
    const selectedProviderName = selectedProvider?.package?.displayName || selectedProvider?.displayName || '';
    const selectedProviderIcon = selectedProvider?.package?.iconUrl;

    return (
        <div className="space-y-4 relative" id="step1-container">
            <div className="text-center">
                <h3 className="text-md font-semibold text-foreground ">Waterfall Sequence</h3>
                <p className="text-sm font-light text-foreground">
                    Chronological order of providers processing the enrichment. Drag to rearrange.
                </p>
            </div>

            <div className="relative">
                {/* Provider List */}
                <div className="space-y-3">
                    {providersWithStatus.map((provider, index) => {
                        const isDragging = draggedIndex === index;
                        const isSetupOpen = openSetupIndex === index;

                        return (
                            <ProviderCard
                                key={provider.id}
                                provider={provider}
                                index={index}
                                isDragging={isDragging}
                                isSetupOpen={isSetupOpen}
                                onDragStart={handleDragStart}
                                onDragOver={handleDragOver}
                                onDragEnd={handleDragEnd}
                                onToggleSetup={toggleSetup}
                            />
                        );
                    })}
                </div>

                {/* Setup Panel */}
                {openSetupIndex !== null && selectedProvider && chevronPosition && (
                    <SetupPanel
                        selectedProvider={selectedProvider}
                        selectedProviderName={selectedProviderName}
                        selectedProviderIcon={selectedProviderIcon}
                        chevronPosition={chevronPosition}
                        openSetupIndex={openSetupIndex}
                        onUpdateConfig={updateSetupConfig}
                        onSave={saveSetup}
                        onClose={() => {
                            setOpenSetupIndex(null);
                            setChevronPosition(null);
                        }}
                    />
                )}
            </div>
        </div>
    );
};

