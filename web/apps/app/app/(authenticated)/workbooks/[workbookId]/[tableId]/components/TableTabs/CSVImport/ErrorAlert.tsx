import React from "react";
import { Button } from "@repo/design-system/components/ui/button";
import { AlertCircle, X } from "lucide-react";

interface ErrorAlertProps {
    error: string;
    onDismiss: () => void;
}

export const ErrorAlert: React.FC<ErrorAlertProps> = ({ error, onDismiss }) => {
    return (
        <div className="bg-destructive/10 border border-destructive/24 rounded-lg p-3 flex items-center gap-2">
            <AlertCircle className="h-4 w-4 text-destructive flex-shrink-0" />
            <span className="text-sm text-destructive flex-1">{error}</span>
            <Button
                variant="destructive-outline"
                size="sm"
                onClick={onDismiss}
                className="h-6 w-6 p-0"
                aria-label="Dismiss error"
            >
                <X className="h-3 w-3" />
            </Button>
        </div>
    );
};

