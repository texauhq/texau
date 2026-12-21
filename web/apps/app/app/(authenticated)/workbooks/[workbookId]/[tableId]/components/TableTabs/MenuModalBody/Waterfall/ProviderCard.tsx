import { AssetIcon } from '@/components/AssetIcon';
import { memo } from 'react';
import { ChevronRight, Circle, Zap } from 'lucide-react';
import { Checkbox } from '@repo/design-system/components/ui/checkbox';
import { useV3 } from '@/providers/V3Provider';
import { actionRunsOnTexauCredits, catalogDescription } from '@/lib/texauServices';
import { useCapabilities } from '@/providers/CapabilitiesProvider';
import { providerBillLine, providerLine } from '../../ProspectDetailTable/components/v3/EnrichmentPanel';

import { Action } from '@/services/types';
import { cn } from '@repo/design-system/lib/utils';
import { Badge } from '@repo/design-system/components/ui/badge';

/**
 * Props for the ProviderCard component.
 *
 * @interface ProviderCardProps
 * @property {Action} provider - The provider/action object containing provider details, package info, and pricing configuration
 * @property {boolean} isSelected - Whether this provider card is currently selected
 * @property {boolean} [disabled] - Whether the card is disabled and cannot be toggled
 * @property {(provider: Action) => void} onToggle - Callback invoked when the provider selection is toggled
 * @property {number} selectionIndex - The selection order index (0-based). If > 0, displays a badge with the index
 */
type ProviderCardProps = {
    provider: Action;
    isSelected: boolean;
    disabled?: boolean;
    onToggle: (provider: Action) => void;
    selectionIndex: number;
};

/**
 * Fallback description text used when a provider doesn't have a description.
 *
 * @constant {string} FALLBACK_DESCRIPTION
 */
const FALLBACK_DESCRIPTION =
    'High-converting enrichment provider trusted by RevOps teams worldwide.';

/**
 * ProviderCard Component
 *
 * A card component that displays provider information and allows selection in the Waterfall workflow.
 * Shows provider details including icon, name, description, rating, success rate, and cost per row.
 * Supports keyboard navigation and visual selection state.
 *
 * Features:
 * - Provider icon or fallback icon display
 * - Selection checkbox with visual feedback
 * - Selection order badge (when selectionIndex > 0)
 * - Provider statistics (rating, success rate, cost per row)
 * - Keyboard accessible (Enter/Space to toggle)
 * - Disabled state support
 * - Memoized for performance optimization
 *
 * @component
 * @param {ProviderCardProps} props - Component props
 * @param {Action} props.provider - Provider action object with package and pricing info
 * @param {boolean} props.isSelected - Current selection state
 * @param {boolean} [props.disabled] - Whether the card is disabled
 * @param {(provider: Action) => void} props.onToggle - Toggle selection callback
 * @param {number} props.selectionIndex - Selection order index for badge display
 *
 * @returns {JSX.Element} The rendered ProviderCard component
 *
 * @example
 * ```tsx
 * <ProviderCard
 *   provider={providerAction}
 *   isSelected={true}
 *   disabled={false}
 *   onToggle={(provider) => handleProviderToggle(provider)}
 *   selectionIndex={1}
 * />
 * ```
 */
const ProviderCardComponent = ({ provider, isSelected, disabled, onToggle, selectionIndex }: ProviderCardProps) => {
    /**
     * Handles the toggle action for provider selection.
     * Only toggles if the card is not disabled.
     */
    const handleToggle = () => {
        if (!disabled) {
            onToggle(provider);
        }
    };

    const v3 = useV3();
    const { richApiRequired } = useCapabilities();
    const onTexauCredits = actionRunsOnTexauCredits(provider, richApiRequired);
    const providerName = provider.package?.displayName || provider.displayName || 'Provider';
    const basicCredits = provider.pricingConfig?.credits?.basic;
    /** Success rate percentage (calculated from rate limit or defaults to 99%) */
    const successRate = provider.pricingConfig?.rate_limit_per_minute
        ? `${Math.min(99, Math.max(80, provider.pricingConfig.rate_limit_per_minute / 2)).toFixed(0)}%`
        : '99%';
    const costPerRow =
        !v3 && typeof basicCredits === 'number' && basicCredits > 0
            ? `${basicCredits.toFixed(1)} / row`
            : null;

    return (
        <div
            role="button"
            tabIndex={0}
            onClick={handleToggle}
            onKeyDown={(event) => {
                if (event.key === 'Enter' || event.key === ' ') {
                    event.preventDefault();
                    handleToggle();
                }
            }}
            className={cn(
                'relative flex h-full cursor-pointer flex-col rounded-lg border border-border bg-card p-4 transition-all duration-200',
                // isSelected ? 'border-primary/70 ring-2 ring-primary/20' : 'border-border hover:border-input',
                disabled && 'cursor-not-allowed opacity-70'
            )}
        >
            {/* Top Section: Icon and Checkbox */}
            <div className="flex items-start justify-between mb-3">

                <AssetIcon
                    src={provider?.package?.iconUrl}
                    alt={provider?.package?.displayName ?? ''}
                    width={20}
                    height={20}
                    className="h-5 w-5 rounded-full object-contain"
                    fallback={<ChevronRight className="h-5 w-5 text-primary" />}
                />
                <div className="flex items-center justify-center gap-1">
                    {selectionIndex > 0 && <Badge key={selectionIndex} className='text-xs bg-primary/10 text-primary ' variant="secondary">{selectionIndex}</Badge>}
                    <Checkbox
                        checked={isSelected}
                        onCheckedChange={(checked) => {
                            if (!disabled && checked !== undefined) {
                                handleToggle();
                            }
                        }}
                        onClick={(e) => {
                            e.stopPropagation();
                        }}
                        disabled={disabled}
                        className="h-4 w-4 border-border data-[state=checked]:bg-primary data-[state=checked]:border-primary"
                    />
                </div>
            </div>

            {/* Title */}
            <h3 className="text-base font-semibold text-foreground mb-2">
                {provider?.package?.displayName}
            </h3>

            {/* Description */}
            <p className="text-sm text-muted-foreground line-clamp-2 mb-4">
                {catalogDescription(provider?.package?.description, richApiRequired) || FALLBACK_DESCRIPTION}
            </p>

            {/* Bottom Stats */}
            <div className="mt-auto flex items-center gap-4 text-xs font-medium text-foreground">
                <div className="flex items-center gap-1">
                    <Circle className="h-2 w-2 fill-success text-success" />
                    <span>{successRate} success rate</span>
                </div>
                {v3 ? (
                    <span>{onTexauCredits ? providerLine('TexAu credits', true) : providerBillLine(providerName)}</span>
                ) : costPerRow ? (
                    <div className="flex items-center gap-1">
                        <Zap className="h-3.5 w-3.5 text-muted-foreground" />
                        <span>{costPerRow}</span>
                    </div>
                ) : null}
            </div>
        </div>
    );
};

/**
 * Memoized ProviderCard component.
 * Prevents unnecessary re-renders when parent component updates but provider props remain unchanged.
 *
 * @type {React.MemoExoticComponent<typeof ProviderCardComponent>}
 */
export const ProviderCard = memo(ProviderCardComponent);

