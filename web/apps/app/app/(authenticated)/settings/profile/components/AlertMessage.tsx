/**
 * Alert message component for success and error states
 * Uses brand colors for consistent styling
 */

import { Button } from '@repo/design-system/components/ui/button';

type AlertVariant = 'success' | 'error';

interface AlertMessageProps {
    message: string;
    variant: AlertVariant;
    onDismiss?: () => void;
}

const variantStyles = {
    success: {
        container: 'border-success/20 bg-success/5',
        dot: 'bg-success',
        text: 'text-success',
        button: 'text-success hover:text-success/80',
    },
    error: {
        container: 'border-border bg-destructive/10',
        dot: 'bg-destructive',
        text: 'text-destructive',
        button: 'text-destructive hover:text-destructive/80',
    },
};

export function AlertMessage({ message, variant, onDismiss }: AlertMessageProps) {
    const styles = variantStyles[variant];

    return (
        <div className={`rounded-lg border p-3 ${styles.container}`}>
            <div className="flex items-center gap-2">
                <div className={`flex h-4 w-4 items-center justify-center rounded-full ${styles.dot}`}>
                    <div className="h-2 w-2 rounded-full bg-background" />
                </div>
                <span className={`text-sm ${styles.text}`}>{message}</span>
                {onDismiss && (
                    <Button
                        variant="ghost"
                        size="sm"
                        onClick={onDismiss}
                        className={`ml-auto ${styles.button}`}
                    >
                        ×
                    </Button>
                )}
            </div>
        </div>
    );
}
