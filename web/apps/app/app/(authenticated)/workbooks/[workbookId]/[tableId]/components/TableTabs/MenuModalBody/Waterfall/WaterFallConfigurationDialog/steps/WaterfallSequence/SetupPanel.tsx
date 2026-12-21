import { AssetIcon } from '@/components/AssetIcon';
import { useMemo } from 'react';
import { useParams } from 'next/navigation';
import { X } from 'lucide-react';
import { Button } from '@repo/design-system/components/ui/button';
import { AutoComplete, type ColumnOption } from '@repo/design-system/components/ui/AutoComplete';
import { useTableColumns } from '@/hooks/useTableColumns';
import { Action, TableColumn } from '@/services/types';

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
 * Props for the SetupPanel component.
 *
 * @property {ProviderWithStatus} selectedProvider - The provider being configured
 * @property {string} selectedProviderName - Display name of the selected provider
 * @property {string} [selectedProviderIcon] - Optional URL to the provider's icon image
 * @property {{ top: number; right: number; openAbove: boolean }} chevronPosition - Positioning information for the panel relative to the chevron trigger
 * @property {number} openSetupIndex - Zero-based index of the provider in the sequence that has the setup panel open
 * @property {(index: number, field: string, value: string) => void} onUpdateConfig - Callback invoked when a configuration field value changes
 * @property {(index: number) => void} onSave - Callback invoked when the save button is clicked
 * @property {() => void} onClose - Callback invoked when the panel should be closed
 */
type SetupPanelProps = {
    selectedProvider: ProviderWithStatus;
    selectedProviderName: string;
    selectedProviderIcon?: string;
    chevronPosition: { top: number; right: number; openAbove: boolean };
    openSetupIndex: number;
    onUpdateConfig: (index: number, field: string, value: string) => void;
    onSave: (index: number) => void;
    onClose: () => void;
};

/**
 * SetupPanel component displays a configuration form for a provider in the waterfall sequence.
 *
 * Features:
 * - Dynamically renders input fields based on provider's inputParameterSchema
 * - AutoComplete integration with table columns for field selection
 * - Form validation ensuring all required fields are filled
 * - Positioned absolutely relative to the chevron trigger
 * - Save button disabled until all required fields are valid
 *
 * The panel:
 * - Fetches available table columns for AutoComplete suggestions
 * - Maps table columns to ColumnOption format for the AutoComplete component
 * - Validates form by checking all required (non-optional) parameters have values
 * - Supports both column selection and manual value entry via AutoComplete
 *
 * @param {SetupPanelProps} props - Component props
 * @returns {JSX.Element} The rendered setup panel component
 *
 * @example
 * ```tsx
 * <SetupPanel
 *   selectedProvider={{
 *     id: 'provider-1',
 *     status: 'needs-setup',
 *     inputParameterSchema: [
 *       { name: 'apiKey', displayName: 'API Key', optional: false }
 *     ],
 *     setupConfig: {}
 *   }}
 *   selectedProviderName="OpenAI"
 *   selectedProviderIcon="/icons/openai.png"
 *   chevronPosition={{ top: 100, right: 20, openAbove: false }}
 *   openSetupIndex={0}
 *   onUpdateConfig={(idx, field, value) => updateConfig(idx, field, value)}
 *   onSave={(idx) => saveConfig(idx)}
 *   onClose={() => closePanel()}
 * />
 * ```
 */
export const SetupPanel = ({
    selectedProvider,
    selectedProviderName,
    selectedProviderIcon,
    chevronPosition,
    openSetupIndex,
    onUpdateConfig,
    onSave,
    onClose,
}: SetupPanelProps) => {
    const { tableId } = useParams();
    const { columns: tableColumns, isLoading } = useTableColumns(
        typeof tableId === 'string' ? tableId : null
    );

    /**
     * Converts table columns to ColumnOption format for AutoComplete component.
     * Maps column properties with fallback values to ensure consistent data structure.
     *
     * @type {ColumnOption[]}
     */
    const columnOptions: ColumnOption[] = useMemo(() => {
        return tableColumns.map(col => ({
            id: col.name || col.displayName || col.columnName || col.id || '',
            name: col.name || col.displayName || col.columnName || '',
            type: col.type || '',
        }));
    }, [tableColumns]);

    /**
     * Validates that all required (non-optional) input parameters have been filled.
     * Returns true if:
     * - No inputParameterSchema exists (no validation needed)
     * - All required parameters have non-empty string values in setupConfig
     *
     * @type {boolean}
     */
    const isFormValid = useMemo(() => {
        if (!selectedProvider.inputParameterSchema) return true;

        const requiredParams = selectedProvider.inputParameterSchema.filter(p => !p.optional);
        return requiredParams.every(param => {
            const value = selectedProvider.setupConfig?.[param.name];
            return value && value.trim() !== '';
        });
    }, [selectedProvider]);

    return (
        <div
            className="absolute w-[320px] z-50 p-4 rounded-lg border border-border bg-card shadow-xl max-h-[80vh] overflow-y-auto"
            style={{
                top: `${chevronPosition.top}px`,
                right: `${chevronPosition.right}px`,
            }}
        >
            <div className="flex items-center justify-between mb-4">
                <div className="flex items-center gap-2">
                    <AssetIcon
                        src={selectedProviderIcon}
                        alt={selectedProviderName}
                        width={20}
                        height={20}
                        className="h-5 w-5 rounded-full object-contain"
                    />
                    <h4 className="font-semibold text-foreground">Setup</h4>
                </div>
                <button
                    onClick={onClose}
                    className="p-1 hover:bg-muted rounded-full transition-colors"
                    aria-label="Close setup panel"
                >
                    <X className="w-4 h-4 text-muted-foreground hover:text-foreground" />
                </button>
            </div>
            <div className="space-y-3">
                {selectedProvider.inputParameterSchema && selectedProvider.inputParameterSchema.length > 0 ? (
                    selectedProvider.inputParameterSchema.map((param) => {
                        const value = selectedProvider.setupConfig?.[param.name] || '';

                        return (
                            <div key={param.name}>
                                <label className="block text-sm font-medium text-foreground mb-1">
                                    {param.displayName || param.name}
                                    {!param.optional && <span className="text-destructive ml-1">*</span>}
                                </label>
                                {param.description && (
                                    <p className="text-xs text-muted-foreground mb-1">{param.description}</p>
                                )}
                                <AutoComplete
                                    placeholder={`Select column or enter value for ${param.displayName || param.name}`}
                                    value={value}
                                    onChange={(val) => onUpdateConfig(openSetupIndex, param.name, val)}
                                    options={columnOptions}
                                    disabled={isLoading}
                                />
                            </div>
                        );
                    })
                ) : (
                    <p className="text-sm text-muted-foreground">No input parameters required for this provider.</p>
                )}
                <Button
                    onClick={() => onSave(openSetupIndex)}
                    size="sm"
                    disabled={!isFormValid}
                >
                    Save
                </Button>
            </div>
        </div>
    );
};

