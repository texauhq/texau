'use client';

import { Button } from '@repo/design-system/components/ui/button';
import {
    DialogDescription,
    DialogHeader,
    DialogTitle,
} from '@repo/design-system/components/ui/dialog';
import { cn } from '@repo/design-system/lib/utils';
import { Building, Link as LinkIcon, Mail, Phone, User } from 'lucide-react';
import { useState } from 'react';

/**
 * Represents the available intent types for data enrichment in the Waterfall workflow.
 * Each type corresponds to a specific category of data that can be enriched.
 *
 * @typedef {('workEmail' | 'phone' | 'linkedinProfileUrl' | 'companyDomain' | 'personalEmail')} IntentType
 */
type IntentType = 'workEmail' | 'phone' | 'linkedinProfileUrl' | 'companyDomain' | 'personalEmail';

/**
 * Configuration interface for an intent option displayed in the selector.
 *
 * @interface IntentOption
 * @property {IntentType} id - Unique identifier for the intent type
 * @property {string} label - Display label for the intent option
 * @property {typeof Mail} icon - Lucide React icon component to display
 */
interface IntentOption {
    id: IntentType;
    label: string;
    icon: typeof Mail;
}

/**
 * Predefined list of intent options available for selection in the Waterfall workflow.
 * Each option represents a common data enrichment use case with its associated icon.
 *
 * @constant {IntentOption[]} INTENT_OPTIONS
 */
const INTENT_OPTIONS: IntentOption[] = [
    { id: 'workEmail', label: 'Work Emails', icon: Mail },
    { id: 'phone', label: 'Phone Numbers', icon: Phone },
    { id: 'linkedinProfileUrl', label: 'LinkedIn URLs', icon: LinkIcon },
    { id: 'companyDomain', label: 'Company Data', icon: Building },
    { id: 'personalEmail', label: 'Personal Emails', icon: User },
];


/**
 * Props for the IntentSelector component.
 *
 * @interface IntentSelectorProps
 * @property {(intent: string) => void} onIntentSelect - Callback invoked when an intent is selected and the Continue button is clicked
 */
type IntentSelectorProps = {
    onIntentSelect: (intent: string) => void;
};

/**
 * IntentSelector Component
 *
 * A component that allows users to select their data enrichment intent within the Waterfall workflow.
 * Displays a grid of predefined intent options (work emails, phone numbers, LinkedIn URLs, etc.)
 * with a Continue button to proceed with the selected intent.
 *
 * Features:
 * - Visual selection of predefined intent types with icons
 * - Continue button that is disabled until an intent is selected
 * - Keyboard navigation support (Enter/Space to select)
 * - Accessible button controls with proper focus states
 * - Responsive grid layout (3 columns)
 *
 * @component
 * @param {IntentSelectorProps} props - Component props
 * @param {(intent: string) => void} props.onIntentSelect - Callback invoked when Continue is clicked with a selected intent
 *
 * @returns {JSX.Element} The rendered IntentSelector component
 *
 * @example
 * ```tsx
 * <IntentSelector
 *   onIntentSelect={(intent) => {
 *     console.log('Selected intent:', intent);
 *     // Proceed to next step in workflow
 *   }}
 * />
 * ```
 */
export const IntentSelector = ({ onIntentSelect }: IntentSelectorProps) => {
    const [selectedIntent, setSelectedIntent] = useState<IntentType | null>(null);

    /**
     * Handles the selection of a predefined intent option.
     * Updates the selected intent state to highlight the chosen option.
     *
     * @param {IntentType} intentId - The ID of the selected intent type
     */
    const handleIntentClick = (intentId: IntentType) => {
        setSelectedIntent(intentId);
    };

    /**
     * Handles the Continue button click.
     * Invokes the onIntentSelect callback with the currently selected intent if one is selected.
     */
    const handleContinue = () => {
        if (selectedIntent) {
            onIntentSelect(selectedIntent);
        }
    };

    return (
        <div className="flex h-full flex-col overflow-hidden">
            <DialogHeader className="space-y-3 text-left">
                <DialogTitle className='font-semibold text-2xl text-foreground'>
                    Select Intent
                </DialogTitle>
                <DialogDescription className="text-base text-muted-foreground">
                    Choose the type of data you want to enrich. We'll recommend the best providers.
                </DialogDescription>
            </DialogHeader>

            <div className='mt-6 flex h-full flex-col justify-between'>
                <div className="grid h-full grid-cols-3 gap-4 px-2">
                    {INTENT_OPTIONS.map((option) => {
                        const Icon = option.icon;
                        const isSelected = selectedIntent === option.id;

                        return (
                            <button
                                key={option.id}
                                type="button"
                                onClick={() => handleIntentClick(option.id)}
                                onKeyDown={(e) => {
                                    if (e.key === 'Enter' || e.key === ' ') {
                                        e.preventDefault();
                                        handleIntentClick(option.id);
                                    }
                                }}
                                className={cn(
                                    'flex flex-col items-center justify-center gap-3 rounded-lg border-2 p-6 transition-all duration-200',
                                    'hover:border-primary hover:bg-primary/5 focus:outline-none',
                                    isSelected
                                        ? 'border-primary bg-primary/10 shadow-sm'
                                        : 'border-border bg-background hover:shadow-sm'
                                )}
                            >
                                <Icon
                                    className={cn(
                                        'h-8 w-8 transition-colors',
                                        isSelected ? 'text-primary' : 'text-muted-foreground'
                                    )}
                                />
                                <span
                                    className={cn(
                                        'font-medium text-sm transition-colors',
                                        isSelected ? 'text-primary' : 'text-foreground'
                                    )}
                                >
                                    {option.label}
                                </span>
                            </button>
                        );
                    })}
                </div>
                <div className="flex justify-end">
                    <Button
                        onClick={handleContinue}
                        disabled={!selectedIntent}
                    >
                        Continue
                    </Button>
                </div>

            </div>
        </div>
    );
};

