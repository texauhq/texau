import { ArrowLeft, ArrowRight, Zap } from 'lucide-react';
import { Button } from '@repo/design-system/components/ui/button';

type FooterProps = {
    currentStep: number;
    totalSteps: number;
    onBack: () => void;
    onNext: () => void;
    creditUsage?: number;
    isNextDisabled?: boolean;
    isSubmitting?: boolean;
};

export const Footer = ({
    currentStep,
    totalSteps,
    onBack,
    onNext,
    creditUsage = 0,
    isNextDisabled = false,
    isSubmitting = false,
}: FooterProps) => {
    const isFirstStep = currentStep === 1;
    const isLastStep = currentStep === totalSteps;

    return (
        <div className="flex items-center justify-between pt-4 border-t border-border">
            <Button
                variant="outline"
                onClick={onBack}
                disabled={isFirstStep || isSubmitting}
                size="sm"
                className="flex items-center gap-2"
            >
                <ArrowLeft className="h-4 w-4" />
                Back
            </Button>

            {creditUsage > 0 ? (
                <div className="flex items-center gap-2 text-xs font-light text-foreground">
                    <Zap className="h-4 w-4 text-muted-foreground" />
                    <span>{creditUsage.toLocaleString()} credit usage</span>
                </div>
            ) : (
                <div />
            )}

            <Button
                onClick={onNext}
                disabled={isNextDisabled || isSubmitting}
                size="sm"
                className="flex items-center gap-2"
            >
                {isLastStep ? (isSubmitting ? 'Saving...' : 'Complete') : 'Next'}
                {!isLastStep && <ArrowRight className="h-4 w-4" />}
            </Button>
        </div>
    );
};
