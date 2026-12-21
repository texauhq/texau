'use client';

import { Button } from '@repo/design-system/components/ui/button';
import { Input } from '@repo/design-system/components/ui/input';
import { CheckIcon, CopyIcon } from 'lucide-react';
import { useState } from 'react';

interface InviteLinkPanelProps {
    link: string;
    onDone: () => void;
    /** Replaces the default sentence above the link. */
    intro?: string;
    /** One extra line under the link. */
    note?: string;
}

/**
 * Shown when the server cannot send email: the admin copies the invite link
 * and passes it on.
 */
export const InviteLinkPanel = ({ link, onDone, intro, note }: InviteLinkPanelProps) => {
    const [copied, setCopied] = useState(false);
    const [copyFailed, setCopyFailed] = useState(false);

    const handleCopy = async () => {
        try {
            await navigator.clipboard.writeText(link);
            setCopied(true);
            setCopyFailed(false);
        } catch {
            setCopyFailed(true);
        }
    };

    return (
        <div className="space-y-4">
            <p className="text-sm">
                {intro ?? 'This server does not send email. Copy this link and send it to the person you invited.'}
            </p>
            <div className="flex items-center gap-2">
                <Input
                    readOnly
                    aria-label="Invite link"
                    value={link}
                    onFocus={(e) => e.currentTarget.select()}
                />
                <Button type="button" variant="outline" onClick={handleCopy}>
                    {copied ? <CheckIcon className="h-4 w-4" /> : <CopyIcon className="h-4 w-4" />}
                    {copied ? 'Copied' : 'Copy link'}
                </Button>
            </div>
            {note && <p className="text-muted-foreground text-sm">{note}</p>}
            {copyFailed && (
                <p className="text-destructive text-sm">Could not copy the link. Select it and copy it by hand.</p>
            )}
            <Button type="button" className="w-full" onClick={onDone}>
                Done
            </Button>
        </div>
    );
};
