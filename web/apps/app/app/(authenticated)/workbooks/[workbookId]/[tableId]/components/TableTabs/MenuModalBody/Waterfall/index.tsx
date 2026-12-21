import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useParams } from 'next/navigation';
import {
    Dialog,
    DialogContent,
} from '@repo/design-system/components/ui/dialog';
import { toast } from '@repo/design-system/components/ui/sonner';

import { useWorkspaceTablesApi } from '@/services/workspaceTablesApi';
import { Action } from '@/services/types';
import { SelectProvider } from './SelectProvider';
import { IntentSelector } from './IntentSelector';
import { WaterFallConfigurationDialog } from './WaterFallConfigurationDialog';

type WaterfallProps = {
    isOpen: boolean;
    onClose: () => void;
    dataSemanticType?: string;
    onSuccess?: () => void;
};

const Waterfall = ({ isOpen, onClose, dataSemanticType: initialDataSemanticType, onSuccess }: WaterfallProps) => {
    const params = useParams();
    const tableId = typeof params?.tableId === 'string' ? params.tableId : null;
    const { getActionProviders, createWaterfallGroup, isAuthReady } = useWorkspaceTablesApi();
    const actionProvidersRef = useRef(getActionProviders);

    const [dataSemanticType, setDataSemanticType] = useState<string | undefined>(initialDataSemanticType);
    const [allProviders, setAllProviders] = useState<Action[]>([]);
    const [suggestedProviders, setSuggestedProviders] = useState<Action[]>([]);
    const [isLoadingProviders, setIsLoadingProviders] = useState(false);
    const [providersError, setProvidersError] = useState<string | null>(null);
    const [searchTerm, setSearchTerm] = useState('');
    const [selectedProviders, setSelectedProviders] = useState<Action[]>([]);
    const [isSelectedProvidersDialogOpen, setIsSelectedProvidersDialogOpen] = useState(false);
    const isTransitioningToProvidersDialog = useRef(false);

    const MAX_PROVIDER_SELECTION = 5;
    const AVAILABLE_CREDITS = 10000;

    useEffect(() => {
        actionProvidersRef.current = getActionProviders;
    }, [getActionProviders]);

    useEffect(() => {
        // Sync with prop changes
        setDataSemanticType(initialDataSemanticType);
    }, [initialDataSemanticType]);

    useEffect(() => {
        if (!isOpen || !isAuthReady) {
            return;
        }

        let isCancelled = false;

        const fetchProviders = async () => {
            setIsLoadingProviders(true);
            setProvidersError(null);

            try {
                const response = await actionProvidersRef.current({
                    dataSemanticType,
                });

                if (isCancelled) {
                    return;
                }

                setAllProviders(response.data.all);
                setSuggestedProviders(response.data.suggested);
            } catch (error) {
                if (isCancelled) {
                    return;
                }

                const message = error instanceof Error ? error.message : 'Failed to fetch providers.';
                setProvidersError(message);
                setAllProviders([]);
                setSuggestedProviders([]);
            } finally {
                if (!isCancelled) {
                    setIsLoadingProviders(false);
                }
            }
        };

        fetchProviders();

        return () => {
            isCancelled = true;
        };
    }, [isOpen, dataSemanticType, isAuthReady]);

    const filteredSuggestedProviders = useMemo(() => {
        if (!searchTerm.trim()) {
            return suggestedProviders;
        }
        return suggestedProviders.filter((provider) =>
            [provider.displayName, provider.description]
                .filter(Boolean)
                .some((value) => value?.toLowerCase().includes(searchTerm.toLowerCase()))
        );
    }, [searchTerm, suggestedProviders]);

    const filteredAllProviders = useMemo(() => {
        if (!searchTerm.trim()) {
            return allProviders;
        }
        return allProviders.filter((provider) =>
            [provider.displayName, provider.description, provider.actionKey]
                .filter(Boolean)
                .some((value) => value?.toLowerCase().includes(searchTerm.toLowerCase()))
        );
    }, [searchTerm, allProviders]);

    const handleProviderToggle = useCallback(
        (provider: Action) => {
            setSelectedProviders((prev) => {
                const exists = prev.some((p) => p.id === provider.id);
                if (exists) {
                    return prev.filter((p) => p.id !== provider.id);
                }
                if (prev.length >= MAX_PROVIDER_SELECTION) {
                    return prev;
                }
                return [...prev, provider];
            });
        },
        [MAX_PROVIDER_SELECTION]
    );

    const resetSelections = () => {
        setSelectedProviders([]);
    };

    const estimatedCredits = useMemo(() => {
        return selectedProviders.reduce((total, provider) => {
            return total + (provider.pricingConfig?.credits?.basic ?? 0);
        }, 0);
    }, [selectedProviders]);

    const handleIntentSelect = (intent: string) => {
        setDataSemanticType(intent);
    };

    const handleContinue = useCallback(() => {
        // Mark that we're transitioning to the providers dialog
        isTransitioningToProvidersDialog.current = true;
        // Close the main dialog first
        onClose();
        // Reset state when closing (but keep selectedProviders for the new dialog)
        setDataSemanticType(initialDataSemanticType);
        setSearchTerm('');
        // Open the selected providers dialog after a brief delay to allow close animation
        setTimeout(() => {
            setIsSelectedProvidersDialogOpen(true);
            // Reset the flag after opening
            isTransitioningToProvidersDialog.current = false;
        }, 150);
    }, [onClose, initialDataSemanticType]);

    const handleCancel = () => {
        onClose();
        setDataSemanticType(initialDataSemanticType);
        setSearchTerm('');
        setSelectedProviders([]);
    };

    return (
        <>
            <Dialog
                open={isOpen}
                onOpenChange={(open) => {
                    if (!open) {
                        onClose();
                        // Reset state when closing
                        setDataSemanticType(initialDataSemanticType);
                        setSearchTerm('');
                        // Only reset selectedProviders if we're not transitioning to the providers dialog
                        if (!isTransitioningToProvidersDialog.current) {
                            setSelectedProviders([]);
                        }
                    }
                }}
            >
                <DialogContent className="sm:max-w-[1100px] p-4 h-[85vh] max-h-[min(95dvh,var(--dialog-available-height))] overflow-hidden">
                    {
                        dataSemanticType ?
                            <SelectProvider
                                selectedProviders={selectedProviders}
                                maxProviderSelection={MAX_PROVIDER_SELECTION}
                                estimatedCredits={estimatedCredits}
                                availableCredits={AVAILABLE_CREDITS}
                                searchTerm={searchTerm}
                                onSearchChange={setSearchTerm}
                                isLoadingProviders={isLoadingProviders}
                                providersError={providersError}
                                filteredSuggestedProviders={filteredSuggestedProviders}
                                filteredAllProviders={filteredAllProviders}
                                onProviderToggle={handleProviderToggle}
                                onResetSelections={resetSelections}
                                onContinue={handleContinue}
                                onCancel={handleCancel}
                            /> :
                            <IntentSelector onIntentSelect={handleIntentSelect} />
                    }
                </DialogContent>
            </Dialog>
            <WaterFallConfigurationDialog
                isOpen={isSelectedProvidersDialogOpen}
                onClose={() => setIsSelectedProvidersDialogOpen(false)}
                selectedProviders={selectedProviders}
                estimatedCredits={estimatedCredits}
                setSelectedProviders={setSelectedProviders}
                onSave={async (config) => {
                    if (!tableId) return;
                    const sequences = config.waterFallActionSequences.map((seq) => {
                        const withOutKey = seq as typeof seq & { actionOutKey?: string };
                        return {
                            actionId: seq.actionId,
                            actionOutKey: withOutKey.actionOutKey || seq.attributePath || seq.actionKey || 'result',
                            attributeType: seq.attributeType || 'text',
                            sequenceOrder: seq.sequenceOrder,
                        };
                    });
                    await createWaterfallGroup(tableId, {
                        name: dataSemanticType ? `${dataSemanticType} Waterfall` : 'Custom Waterfall',
                        runSettings: {
                            ...(config.runSettings as Record<string, unknown> | undefined),
                            auto_trigger: Boolean(config.additionalSettings?.autoEnrichNewRows),
                        },
                        aggregatedInputMapping: config.aggregatedInputMapping as Record<string, unknown> | undefined,
                        waterFallActionSequences: sequences,
                    });
                    onSuccess?.();
                    toast.success('Waterfall group created');
                }}
            />
        </>
    );
};

export default Waterfall;
