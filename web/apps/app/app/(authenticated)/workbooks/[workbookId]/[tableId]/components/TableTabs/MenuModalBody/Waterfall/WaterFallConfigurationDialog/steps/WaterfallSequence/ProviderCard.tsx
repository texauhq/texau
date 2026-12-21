import { AssetIcon } from '@/components/AssetIcon';
import { GripVertical, AlertCircle, ChevronRight, Settings2, Check, ChevronDown } from 'lucide-react';
import { cn } from '@repo/design-system/lib/utils';

/**
 * Status of a provider in the waterfall sequence.
 * - 'ready': Provider is configured and ready to use
 * - 'needs-setup': Provider requires configuration before use
 */
type ProviderStatus = 'ready' | 'needs-setup';

/**
 * Provider object with status information for waterfall sequence configuration.
 *
 * @property {string} id - Unique identifier for the provider
 * @property {ProviderStatus} status - Current status of the provider
 * @property {Object} [package] - Optional package information
 * @property {string} [package.displayName] - Display name from package metadata
 * @property {string} [package.iconUrl] - URL to the provider's icon image
 * @property {string} [displayName] - Fallback display name if package.displayName is not available
 */
type ProviderWithStatus = {
    id: string;
    status: ProviderStatus;
    package?: {
        displayName?: string;
        iconUrl?: string;
    };
    displayName?: string;
};

/**
 * Props for the ProviderCard component.
 *
 * @property {ProviderWithStatus} provider - Provider data with status information
 * @property {number} index - Zero-based index of the provider in the sequence
 * @property {boolean} isDragging - Whether this card is currently being dragged
 * @property {boolean} isSetupOpen - Whether the setup configuration panel is open for this provider
 * @property {(index: number) => void} onDragStart - Callback invoked when drag operation starts
 * @property {(e: React.DragEvent, index: number) => void} onDragOver - Callback invoked when dragging over this card
 * @property {() => void} onDragEnd - Callback invoked when drag operation ends
 * @property {(index: number, event?: React.MouseEvent<HTMLButtonElement>) => void} onToggleSetup - Callback to toggle setup panel visibility
 */
type ProviderCardProps = {
    provider: ProviderWithStatus;
    index: number;
    isDragging: boolean;
    isSetupOpen: boolean;
    onDragStart: (index: number) => void;
    onDragOver: (e: React.DragEvent, index: number) => void;
    onDragEnd: () => void;
    onToggleSetup: (index: number, event?: React.MouseEvent<HTMLButtonElement>) => void;
};

/**
 * ProviderCard component displays a provider in the waterfall sequence with drag-and-drop support.
 *
 * Features:
 * - Visual status indicator (ready/needs-setup)
 * - Drag-and-drop reordering via HTML5 drag API
 * - Expandable setup configuration panel
 * - Provider icon and name display
 * - Settings access button
 *
 * The card shows different visual states based on:
 * - Provider status (ready: green, needs-setup: yellow/warning)
 * - Drag state (reduced opacity when dragging)
 * - Setup panel state (border highlight when open)
 *
 * @param {ProviderCardProps} props - Component props
 * @returns {JSX.Element} The rendered provider card component
 *
 * @example
 * ```tsx
 * <ProviderCard
 *   provider={{
 *     id: 'provider-1',
 *     status: 'ready',
 *     package: { displayName: 'OpenAI', iconUrl: '/icons/openai.png' }
 *   }}
 *   index={0}
 *   isDragging={false}
 *   isSetupOpen={false}
 *   onDragStart={(idx) => console.log('Drag start:', idx)}
 *   onDragOver={(e, idx) => e.preventDefault()}
 *   onDragEnd={() => console.log('Drag end')}
 *   onToggleSetup={(idx) => console.log('Toggle setup:', idx)}
 * />
 * ```
 */
export const ProviderCard = ({
    provider,
    index,
    isDragging,
    isSetupOpen,
    onDragStart,
    onDragOver,
    onDragEnd,
    onToggleSetup,
}: ProviderCardProps) => {
    const providerName = provider?.package?.displayName || provider.displayName;
    const providerIcon = provider?.package?.iconUrl;

    return (
        <div className="relative">
            <div
                draggable
                onDragStart={() => onDragStart(index)}
                onDragOver={(e) => onDragOver(e, index)}
                onDragEnd={onDragEnd}
                className={cn(
                    'bg-background overflow-hidden transition-all',
                    isDragging && 'opacity-50',
                    isSetupOpen && 'border-1 rounded-lg border-input'
                )}
            >
                {/* Status Bar */}
                <div
                    className={cn(
                        'px-2 pb-1.5 flex items-center justify-between gap-1.5 rounded-t-lg h-[32px]',
                        provider.status === 'ready'
                            ? 'bg-success/10'
                            : 'bg-warning/10'
                    )}
                >
                    {provider.status === 'ready' ? (
                        <div className="flex items-center gap-1">
                            <Check className="h-3.5 w-3.5 text-success" />
                            <span className="text-xs font-medium text-success">Ready</span>
                        </div>
                    ) : (
                        <div className="flex items-center gap-1">
                            <AlertCircle className="h-3.5 w-3.5 text-warning" />
                            <span className="text-xs font-medium text-warning">Needs setup</span>
                        </div>
                    )}
                    <button
                        onClick={(e) => onToggleSetup(index, e)}
                        className="flex items-center justify-center"
                    >
                        <ChevronDown
                            size={14}
                            className={cn(
                                provider.status === 'ready' ? 'text-success' : 'text-warning',
                                'cursor-pointer transition-transform',
                                isSetupOpen && 'rotate-180'
                            )}
                        />
                    </button>
                </div>

                {/* Main Content Area */}
                <div className="flex items-center gap-3 p-4 rounded-lg border border-border mt-[-6px] bg-card">
                    {/* Drag Handle */}
                    <div className="cursor-move text-muted-foreground hover:text-muted-foreground/80">
                        <GripVertical className="h-5 w-5" />
                    </div>

                    {/* Provider Icon */}
                    <div className="flex-shrink-0">
                        <AssetIcon
                            src={providerIcon}
                            alt={providerName || 'Provider'}
                            width={32}
                            height={32}
                            className="h-8 w-8 rounded-full object-contain"
                            fallback={
                                <div className="h-8 w-8 rounded-full bg-muted flex items-center justify-center">
                                    <ChevronRight className="h-5 w-5 text-muted-foreground" />
                                </div>
                            }
                        />
                    </div>

                    {/* Provider Name */}
                    <div className="flex-1">
                        <span className="font-semibold text-foreground">{providerName}</span>
                    </div>

                    {/* Settings Icon */}
                    <button
                        onClick={(e) => onToggleSetup(index, e)}
                        className="flex-shrink-0 p-1 text-muted-foreground hover:text-muted-foreground/80 transition-colors"
                    >
                        <Settings2 className="h-4 w-4" />
                    </button>
                </div>
            </div>
        </div>
    );
};

