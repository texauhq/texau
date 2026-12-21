import { useState, useCallback, useEffect } from 'react';
import {
    Dialog,
    DialogContent,
    DialogHeader,
    DialogTitle,
} from '@repo/design-system/components/ui/dialog';
import { Action, WaterfallData, WaterfallActionSequence } from '@/services/types';
import { Stepper } from './Stepper';
import { Footer } from './Footer';
import { Sequence } from './steps/WaterfallSequence';
import { EnrichmentStrategy } from './steps/EnrichmentStrategy';
import { AdditionalConfiguration } from './steps/AdditionalConfiguration';
import { Summary } from './steps/Summary';

/**
 * Partial type for waterfall configuration.
 * Represents fields that can be updated during the configuration process.
 *
 * @typedef {Object} WaterfallConfig
 * @property {WaterfallActionSequence[]} waterFallActionSequences - Array of action sequences for the waterfall.
 * @property {Partial<WaterfallData>} [stopOnFirstSuccess] - Whether to stop on first successful provider.
 * @property {Partial<WaterfallData>} [maxProvidersToTry] - Maximum number of providers to try.
 * @property {Partial<WaterfallData>} [aggregatedRequiredInputColumnIds] - Required input column IDs.
 * @property {Partial<WaterfallData>} [aggregatedRequiredInputColumnNames] - Required input column names.
 * @property {Partial<WaterfallData>} [aggregatedInputMapping] - Input mapping configuration.
 * @property {Partial<WaterfallData>} [validationConfig] - Validation configuration.
 * @property {Partial<WaterfallData>} [additionalSettings] - Additional settings including enrichment strategy.
 * @property {Partial<WaterfallData>} [runSettings] - Runtime settings.
 * @property {Partial<WaterfallData>} [conditionConfig] - Condition configuration.
 */
type WaterfallConfig = Partial<WaterfallData> & {
    waterFallActionSequences: WaterfallActionSequence[];
};

/**
 * Props for the WaterFallConfigurationDialog component.
 *
 * @typedef {Object} WaterFallConfigurationDialogProps
 * @property {boolean} isOpen - Whether the dialog is currently open.
 * @property {() => void} onClose - Callback function to close the dialog.
 * @property {Action[]} selectedProviders - Array of selected provider actions.
 * @property {number} estimatedCredits - Estimated credit usage for the waterfall configuration.
 * @property {(providers: Action[]) => void} setSelectedProviders - Function to update the selected providers.
 */
type WaterFallConfigurationDialogProps = {
    isOpen: boolean;
    onClose: () => void;
    selectedProviders: Action[];
    estimatedCredits: number;
    setSelectedProviders: (providers: Action[]) => void;
    onSave?: (config: WaterfallConfig) => Promise<void> | void;
};

/** Total number of steps in the waterfall configuration dialog. */
const TOTAL_STEPS = 4;

/**
 * WaterFallConfigurationDialog component.
 *
 * A multi-step dialog for configuring waterfall enrichment workflows. The dialog guides users
 * through four steps:
 * 1. Sequence: Configure provider sequences and order
 * 2. Enrichment Strategy: Select enrichment strategy (combined, sequential, etc.)
 * 3. Additional Configuration: Configure additional settings and options
 * 4. Summary: Review and confirm the configuration
 *
 * The component manages waterfall configuration state throughout the process and provides
 * navigation controls with validation to ensure proper configuration before proceeding.
 *
 * @param {WaterFallConfigurationDialogProps} props - The component props.
 * @param {boolean} props.isOpen - Whether the dialog is currently open.
 * @param {() => void} props.onClose - Callback function to close the dialog.
 * @param {Action[]} props.selectedProviders - Array of selected provider actions.
 * @param {number} props.estimatedCredits - Estimated credit usage for the waterfall configuration.
 * @param {(providers: Action[]) => void} props.setSelectedProviders - Function to update the selected providers.
 * @returns {JSX.Element} The rendered waterfall configuration dialog.
 *
 * @example
 * ```tsx
 * <WaterFallConfigurationDialog
 *   isOpen={isDialogOpen}
 *   onClose={() => setIsDialogOpen(false)}
 *   selectedProviders={providers}
 *   estimatedCredits={100}
 *   setSelectedProviders={setProviders}
 * />
 * ```
 */
export const WaterFallConfigurationDialog = ({
    isOpen,
    onClose,
    selectedProviders,
    estimatedCredits,
    setSelectedProviders,
    onSave,
}: WaterFallConfigurationDialogProps) => {
    const [currentStep, setCurrentStep] = useState(1);
    const [allProvidersReady, setAllProvidersReady] = useState(false);
    const [isSubmitting, setIsSubmitting] = useState(false);

    // Initialize waterfall config state
    const [waterfallConfig, setWaterfallConfig] = useState<WaterfallConfig>({
        waterFallActionSequences: [],
        aggregatedRequiredInputColumnIds: [],
        aggregatedRequiredInputColumnNames: [],
        aggregatedInputMapping: {},
        validationConfig: {},
        additionalSettings: {
            enrichmentStrategy: 'combined', // Default to combined strategy
        },
        runSettings: {},
        conditionConfig: null,
    });

    const updateWaterfallConfig = useCallback((updates: Partial<WaterfallConfig>) => {
        setWaterfallConfig(prev => ({
            ...prev,
            ...updates,
        }));
    }, []);

    /**
     * Handles navigation to the next step in the configuration dialog.
     * If on the last step, logs the configuration and closes the dialog.
     */
    const handleNext = async () => {
        if (currentStep < TOTAL_STEPS) {
            setCurrentStep(currentStep + 1);
            return;
        }
        setIsSubmitting(true);
        try {
            await onSave?.(waterfallConfig);
            onClose();
        } finally {
            setIsSubmitting(false);
        }
    };

    /**
     * Handles navigation to the previous step in the configuration dialog.
     * Only navigates back if not on the first step.
     */
    const handleBack = () => {
        if (currentStep > 1) {
            setCurrentStep(currentStep - 1);
        }
    };

    /**
     * Handles closing the dialog and resetting all state to initial values.
     * Resets the current step, provider readiness, and waterfall configuration.
     */
    const handleClose = () => {
        setCurrentStep(1);
        setAllProvidersReady(false);
        // Reset waterfall config
        setWaterfallConfig({
            waterFallActionSequences: [],
            aggregatedRequiredInputColumnIds: [],
            aggregatedRequiredInputColumnNames: [],
            aggregatedInputMapping: {},
            validationConfig: {},
            additionalSettings: {
                enrichmentStrategy: 'combined', // Default to combined strategy
            },
            runSettings: {},
            conditionConfig: null,
        });
        onClose();
    };

    /**
     * Renders the appropriate step component based on the current step number.
     *
     * @returns {JSX.Element | null} The step component to render, or null if step is invalid.
     */
    const renderStepBody = () => {
        switch (currentStep) {
            case 1:
                return (
                    <Sequence
                        selectedProviders={selectedProviders}
                        setSelectedProviders={setSelectedProviders}
                        onProvidersReadyChange={setAllProvidersReady}
                        waterfallConfig={waterfallConfig}
                        updateWaterfallConfig={updateWaterfallConfig}
                    />
                );
            case 2:
                return (
                    <EnrichmentStrategy
                        selectedProviders={selectedProviders}
                        waterfallConfig={waterfallConfig}
                        updateWaterfallConfig={updateWaterfallConfig}
                    />
                );
            case 3:
                return (
                    <AdditionalConfiguration
                        selectedProviders={selectedProviders}
                        waterfallConfig={waterfallConfig}
                        updateWaterfallConfig={updateWaterfallConfig}
                    />
                );
            case 4:
                return (
                    <Summary
                        selectedProviders={selectedProviders}
                        waterfallConfig={waterfallConfig}
                        updateWaterfallConfig={updateWaterfallConfig}
                        onNavigateToStep={setCurrentStep}
                    />
                );
            default:
                return null;
        }
    };

    const creditUsage = estimatedCredits;

    // Check if next button should be disabled
    // For step 1: disable if no providers or not all providers are ready
    // For other steps: use default behavior
    const isNextDisabled = currentStep === 1 && (selectedProviders.length === 0 || !allProvidersReady);

    return (
        <Dialog open={isOpen} onOpenChange={handleClose}>
            <DialogContent className="sm:max-w-[658px] min-h-[min(75dvh,var(--dialog-available-height))] max-h-[min(85dvh,var(--dialog-available-height))] overflow-hidden flex flex-col p-6">
                <DialogHeader className="mb-4">
                    <DialogTitle className="text-lg font-semibold text-foreground">
                        Configuration
                    </DialogTitle>
                </DialogHeader>

                {/* Stepper */}
                <Stepper currentStep={currentStep} totalSteps={TOTAL_STEPS} />

                {/* Step Body - Scrollable */}
                <div className="flex-1 overflow-y-auto pr-1 mb-4">
                    {renderStepBody()}
                </div>

                {/* Footer */}
                <Footer
                    currentStep={currentStep}
                    totalSteps={TOTAL_STEPS}
                    onBack={handleBack}
                    onNext={handleNext}
                    creditUsage={creditUsage}
                    isNextDisabled={isNextDisabled}
                    isSubmitting={isSubmitting}
                />
            </DialogContent>
        </Dialog>
    );
};
