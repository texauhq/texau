import { Check } from 'lucide-react';
import { cn } from '@repo/design-system/lib/utils';

/**
 * Props for the Stepper component.
 *
 * @typedef {Object} StepperProps
 * @property {number} currentStep - The currently active step number (1-indexed).
 * @property {number} totalSteps - The total number of steps in the stepper.
 */

type StepperProps = {
    currentStep: number;
    totalSteps: number;
};

/**
 * Stepper component that displays a visual progress indicator for multi-step processes.
 *
 * The stepper shows:
 * - Completed steps with a checkmark icon and success color
 * - The active step with highlighted styling
 * - Upcoming steps with muted styling
 * - Connecting lines between steps that reflect completion status
 *
 * @param {StepperProps} props - The component props.
 * @param {number} props.currentStep - The currently active step number (1-indexed).
 * @param {number} props.totalSteps - The total number of steps in the stepper.
 * @returns {JSX.Element} The rendered stepper component.
 *
 * @example
 * ```tsx
 * <Stepper currentStep={2} totalSteps={4} />
 * ```
 */
export const Stepper = ({ currentStep, totalSteps }: StepperProps) => {
    return (
        <div className="flex items-center justify-center gap-1 mb-2">
            {Array.from({ length: totalSteps }).map((_, index) => {
                const stepNumber = index + 1;
                const isActive = stepNumber === currentStep;
                const isCompleted = stepNumber < currentStep;

                return (
                    <div key={stepNumber} className="flex items-center">
                        <div
                            className={cn(
                                'flex items-center justify-center w-6 h-6 rounded-full text-xs font-light transition-colors',
                                isCompleted
                                    ? 'bg-success text-white'
                                    : isActive
                                        ? 'bg-border text-foreground font-medium'
                                        : 'bg-border text-muted-foreground'
                            )}
                        >
                            {isCompleted ? (
                                <Check className="h-3.5 w-3.5" />
                            ) : (
                                stepNumber
                            )}
                        </div>
                        {index < totalSteps - 1 && (
                            <div
                                className={cn(
                                    'w-12 h-0.5 ml-1 transition-colors',
                                    isCompleted ? 'bg-success' : 'bg-border'
                                )}
                            />
                        )}
                    </div>
                );
            })}
        </div>
    );
};

