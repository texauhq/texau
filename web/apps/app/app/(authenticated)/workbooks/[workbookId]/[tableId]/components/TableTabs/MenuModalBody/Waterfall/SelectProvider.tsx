import { useMemo } from 'react';
import { useV3 } from '@/providers/V3Provider';
import { actionRunsOnTexauCredits } from '@/lib/texauServices';
import { useBillingEnabled, useCapabilities } from '@/providers/CapabilitiesProvider';
import { useMoney } from '@/hooks/useMoney';
import { consumptionLabel } from '../../ProspectDetailTable/components/v3/EnrichmentPanel';
import { Loader2, RotateCcw, Zap } from 'lucide-react';
import {
    DialogHeader,
    DialogTitle,
} from '@repo/design-system/components/ui/dialog';
import { Input } from '@repo/design-system/components/ui/input';
import { Action } from '@/services/types';
import { ProviderCard } from './ProviderCard';
import { Button } from '@repo/design-system/components/ui/button';

/**
 * Visual divider component used in the provider selection header.
 * Displays a vertical bar separator between header sections.
 */
const DIVIDER = <div className="text-primary">|</div>;

/**
 * Props for the SelectProvider component.
 * 
 * @typedef {Object} WaterfallContentProps
 * @property {Action[]} selectedProviders - Array of currently selected provider actions.
 * @property {number} maxProviderSelection - Maximum number of providers that can be selected.
 * @property {number} estimatedCredits - Estimated credit consumption per successful enrichment.
 * @property {number} availableCredits - Total available credits remaining for the user.
 * @property {string} searchTerm - Current search query for filtering providers.
 * @property {(value: string) => void} onSearchChange - Callback invoked when search input changes.
 * @property {boolean} isLoadingProviders - Indicates whether providers are currently being fetched.
 * @property {string | null} providersError - Error message if provider fetching fails, null otherwise.
 * @property {Action[]} filteredSuggestedProviders - Array of suggested providers filtered by search term.
 * @property {Action[]} filteredAllProviders - Array of all available providers filtered by search term.
 * @property {(provider: Action) => void} onProviderToggle - Callback invoked when a provider is selected/deselected.
 * @property {() => void} onResetSelections - Callback invoked to reset all provider selections.
 * @property {() => void} onCancel - Callback invoked when the cancel button is clicked.
 * @property {() => void} onContinue - Callback invoked when the continue button is clicked.
 */
type WaterfallContentProps = {
    selectedProviders: Action[];
    maxProviderSelection: number;
    estimatedCredits: number;
    availableCredits: number;
    searchTerm: string;
    onSearchChange: (value: string) => void;
    isLoadingProviders: boolean;
    providersError: string | null;
    filteredSuggestedProviders: Action[];
    filteredAllProviders: Action[];
    onProviderToggle: (provider: Action) => void;
    onResetSelections: () => void;
    onCancel: () => void;
    onContinue: () => void;
};

/**
 * SelectProvider Component
 * 
 * A dialog component for selecting data enrichment providers in a waterfall configuration.
 * Displays suggested and all available providers with search functionality, credit estimation,
 * and selection management. Supports multi-select with a maximum selection limit.
 * 
 * Features:
 * - Search and filter providers by name
 * - Display suggested and all available providers in separate sections
 * - Show credit consumption estimates and available credits
 * - Manage provider selection with visual indicators
 * - Reset selections functionality
 * - Loading and error states
 * 
 * @param {WaterfallContentProps} props - Component props
 * @returns {JSX.Element} The rendered provider selection dialog
 * 
 * @example
 * ```tsx
 * <SelectProvider
 *   selectedProviders={selectedProviders}
 *   maxProviderSelection={3}
 *   estimatedCredits={150}
 *   availableCredits={5000}
 *   searchTerm={searchTerm}
 *   onSearchChange={setSearchTerm}
 *   isLoadingProviders={false}
 *   providersError={null}
 *   filteredSuggestedProviders={suggested}
 *   filteredAllProviders={allProviders}
 *   onProviderToggle={handleToggle}
 *   onResetSelections={handleReset}
 *   onCancel={handleCancel}
 *   onContinue={handleContinue}
 * />
 * ```
 */
export const SelectProvider = ({
    selectedProviders,
    maxProviderSelection,
    estimatedCredits,
    availableCredits,
    searchTerm,
    onSearchChange,
    isLoadingProviders,
    providersError,
    filteredSuggestedProviders,
    filteredAllProviders,
    onProviderToggle,
    onResetSelections,
    onCancel,
    onContinue,
}: WaterfallContentProps) => {
    const v3 = useV3();
    const billing = useBillingEnabled();
    const { moneyLine } = useMoney();
    const { richApiRequired } = useCapabilities();
    // The hosted line says that no key is needed, so a provider on its own key hides it. Its card says what it bills.
    const listed = selectedProviders.length > 0 ? selectedProviders : [...filteredSuggestedProviders, ...filteredAllProviders];
    const showCost = !v3 || !billing || listed.every((provider) => actionRunsOnTexauCredits(provider, richApiRequired));
    /**
     * Memoized array of selected provider IDs for efficient lookup.
     * Used to determine if a provider is selected without iterating through the full array.
     * 
     * @type {string[]}
     */
    const selectedProviderIds = useMemo(() => selectedProviders.map((p) => p.id), [selectedProviders]);

    /**
     * Renders a section of providers with a title.
     * Displays providers in a responsive grid layout (1 column on mobile, 3 columns on desktop).
     * Shows an empty state message if no providers are available.
     * 
     * @param {string} title - Section title (e.g., "Suggested providers", "All providers")
     * @param {Action[]} providers - Array of provider actions to render
     * @returns {JSX.Element} The rendered provider list section
     */
    const renderProvidersList = (title: string, providers: Action[]) => (
        <section>
            <div className="flex items-center gap-2 text-base font-semibold text-foreground">
                {title}
            </div>
            {providers.length === 0 ? (
                <p className="mt-2 text-sm text-muted-foreground">No providers found for this data type yet.</p>
            ) : (
                <div className="mt-3 grid grid-cols-1 gap-4 md:grid-cols-3">
                    {providers.map((provider) => (
                        <ProviderCard
                            key={provider.id}
                            provider={provider}
                            isSelected={selectedProviderIds.includes(provider.id)}
                            disabled={
                                !selectedProviderIds.includes(provider.id) &&
                                selectedProviders.length >= maxProviderSelection
                            }
                            onToggle={onProviderToggle}
                            selectionIndex={(() => {
                                const index = selectedProviders.findIndex((p) => p.id === provider.id);
                                return index >= 0 ? index + 1 : 0;
                            })()}
                        />
                    ))}
                </div>
            )}
        </section>
    );

    return (
        <div className="flex h-full flex-col overflow-hidden">
            <DialogHeader className="mb-1 space-y-1 text-left">
                <DialogTitle className='text-lg font-semibold text-foreground'>Select Provider</DialogTitle>
            </DialogHeader>

            <div className="mb-4 flex flex-wrap items-center gap-1.5 rounded-md bg-primary/10 px-3 py-1 text-xs leading-tight text-primary">
                <div className="flex items-center gap-1">
                    <span className="font-semibold">
                        {selectedProviders.length}
                    </span>
                    of {maxProviderSelection} providers selected
                </div>
                {showCost ? (
                    <div className="flex items-center gap-1.5">
                        {DIVIDER}
                        <span>
                            {v3 ? (
                                consumptionLabel(true, estimatedCredits, billing ? moneyLine : null)
                            ) : (
                                <>
                                    Estimated consumption:{' '}
                                    <span className="font-semibold">
                                        {consumptionLabel(false, estimatedCredits)}
                                    </span>
                                </>
                            )}
                        </span>
                    </div>
                ) : null}
                {DIVIDER}
                <div className=" flex items-center gap-1 cursor-pointer h-6 p-0 text-xs text-primary" onClick={onResetSelections}>
                    <RotateCcw size={12} />
                    Reset
                </div>
                {v3 ? null : (
                    <div className="ml-auto flex items-center gap-1.5">
                        <div className=" flex items-center gap-1"><Zap size={12} />{availableCredits.toLocaleString()} credits left</div>
                        {DIVIDER}
                        <div className=" flex items-center gap-1 cursor-pointer h-6 p-0 text-xs text-primary" onClick={onResetSelections}>
                            Upgrade
                        </div>
                    </div>
                )}
            </div>

            <div className="mb-4 flex flex-col gap-3 md:flex-row md:items-center">
                <div className="relative flex-1">
                    <Input
                        value={searchTerm}
                        onChange={(event) => onSearchChange(event.target.value)}
                        placeholder="Search provider"
                        icon='Search'
                    />
                </div>
            </div>
            <div className="flex-1 overflow-y-auto pr-1 mb-4">
                {isLoadingProviders ? (
                    <div className="flex items-center gap-2 text-sm text-muted-foreground">
                        <Loader2 className="h-4 w-4 animate-spin" />
                        Fetching providers...
                    </div>
                ) : providersError ? (
                    <div className="rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-sm text-destructive">
                        {providersError}
                    </div>
                ) : (
                    <div className="space-y-8">
                        {filteredSuggestedProviders?.length > 0 &&
                            renderProvidersList('Suggested providers', filteredSuggestedProviders)}
                        {renderProvidersList('All providers', filteredAllProviders)}
                    </div>
                )}
            </div>
            <div className="flex justify-between w-full border-t border-border pt-4">
                <Button variant="outline" onClick={onCancel}> Cancel </Button>
                <Button disabled={selectedProviders.length === 0} onClick={onContinue}>
                    Continue
                </Button>
            </div>
        </div>
    );
};

