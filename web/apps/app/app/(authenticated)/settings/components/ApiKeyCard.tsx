import React from 'react';
import { Button } from '@repo/design-system/components/ui/button';
import { CodeIcon, CopyIcon, EyeIcon, EyeOffIcon } from 'lucide-react';
import { ApiKey } from '../data/mockData';
import { ARIA_LABELS } from '../constants';

interface ApiKeyCardProps {
    apiKey: ApiKey;
    isVisible: boolean;
    onToggleVisibility: (keyId: string) => void;
    onCopy: (key: string) => void;
    onRevoke: (keyId: string) => void;
}

export const ApiKeyCard = React.memo<ApiKeyCardProps>(({
    apiKey,
    isVisible,
    onToggleVisibility,
    onCopy,
    onRevoke,
}) => {
    const handleToggleVisibility = () => {
        onToggleVisibility(apiKey.id);
    };

    const handleCopy = () => {
        onCopy(apiKey.key);
    };

    const handleRevoke = () => {
        onRevoke(apiKey.id);
    };

    return (
        <div className="flex items-center justify-between w-3/4 p-4 border rounded-lg bg-card">
            <div className="flex items-center gap-4">
                <div className={`h-10 w-10 rounded-full ${apiKey.iconColor} flex items-center justify-center`}>
                    <CodeIcon className="h-5 w-5 text-white" />
                </div>
                <div className="space-y-1">
                    <p className="font-medium text-sm">{apiKey.name}</p>
                    <div className="flex items-center gap-2">
                        <code className="text-sm text-muted-foreground font-mono">
                            {isVisible ? apiKey.key : '••••••••••••••••••••••••'}
                        </code>
                        <Button
                            variant="ghost"
                            size="sm"
                            className="h-6 w-6 p-0"
                            onClick={handleToggleVisibility}
                            aria-label={ARIA_LABELS.TOGGLE_KEY_VISIBILITY}
                        >
                            {isVisible ? (
                                <EyeOffIcon className="h-4 w-4" />
                            ) : (
                                <EyeIcon className="h-4 w-4" />
                            )}
                        </Button>
                        <Button
                            variant="ghost"
                            size="sm"
                            className="h-6 w-6 p-0"
                            onClick={handleCopy}
                            aria-label={ARIA_LABELS.COPY_API_KEY}
                        >
                            <CopyIcon className="h-4 w-4" />
                        </Button>
                    </div>
                </div>
            </div>

            <Button
                variant="destructive-outline"
                size="sm"
                onClick={handleRevoke}
                aria-label={ARIA_LABELS.REVOKE_API_KEY}
            >
                Revoke
            </Button>
        </div>
    );
});

ApiKeyCard.displayName = 'ApiKeyCard';
