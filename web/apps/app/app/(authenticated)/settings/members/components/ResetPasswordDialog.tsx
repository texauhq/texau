'use client';

import { useCapabilities } from '@/providers/CapabilitiesProvider';
import type { Member } from '@/services/membersApi';
import { useAuthApi } from '@/services/authApi';
import { Button } from '@repo/design-system/components/ui/button';
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogHeader,
    DialogTitle,
} from '@repo/design-system/components/ui/dialog';
import { Input } from '@repo/design-system/components/ui/input';
import { Label } from '@repo/design-system/components/ui/label';
import { CheckIcon, CopyIcon } from 'lucide-react';
import { type FormEvent, useEffect, useState } from 'react';

const MIN_PASSWORD_LENGTH = 8;

interface ResetPasswordDialogProps {
    member: Member | null;
    onClose: () => void;
}

type Outcome = { kind: 'set'; password: string } | { kind: 'emailed' };

/**
 * Admin password reset. With email on, a blank password sends the member a
 * reset link. Otherwise the admin sets a temporary password and passes it on.
 */
export function ResetPasswordDialog({ member, onClose }: ResetPasswordDialogProps) {
    const { emailEnabled } = useCapabilities();
    const { adminResetPassword, isAuthReady } = useAuthApi();
    const [password, setPassword] = useState('');
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState<string | null>(null);
    const [outcome, setOutcome] = useState<Outcome | null>(null);
    const [copied, setCopied] = useState(false);

    useEffect(() => {
        setPassword('');
        setError(null);
        setOutcome(null);
        setCopied(false);
    }, [member?.id]);

    async function onSubmit(event: FormEvent) {
        event.preventDefault();
        if (!member || busy) {
            return;
        }
        const chosen = password.trim() ? password : undefined;
        if (!chosen && !emailEnabled) {
            setError('Enter a temporary password to give to this member.');
            return;
        }
        if (chosen && chosen.length < MIN_PASSWORD_LENGTH) {
            setError(`The password must be at least ${MIN_PASSWORD_LENGTH} characters.`);
            return;
        }
        setBusy(true);
        setError(null);
        try {
            await adminResetPassword(member.userId, chosen);
            setOutcome(chosen ? { kind: 'set', password: chosen } : { kind: 'emailed' });
        } catch (err) {
            const message = (err as { message?: string } | null)?.message;
            setError(message || 'Could not reset the password. Try again.');
        } finally {
            setBusy(false);
        }
    }

    async function copyPassword(value: string) {
        try {
            await navigator.clipboard.writeText(value);
            setCopied(true);
        } catch {
            setError('Could not copy the password. Select it and copy it by hand.');
        }
    }

    const email = member?.user.email ?? '';

    return (
        <Dialog open={member !== null} onOpenChange={(open) => !open && onClose()}>
            <DialogContent className="sm:max-w-md">
                <DialogHeader>
                    <DialogTitle className="font-semibold text-lg">Reset password</DialogTitle>
                    <DialogDescription>{email}</DialogDescription>
                </DialogHeader>
                {outcome?.kind === 'set' ? (
                    <div className="space-y-4">
                        <p className="text-sm">
                            The password is set. Send it to {email} and ask them to change it from their profile.
                        </p>
                        <div className="flex items-center gap-2">
                            <Input
                                readOnly
                                aria-label="Temporary password"
                                value={outcome.password}
                                onFocus={(e) => e.currentTarget.select()}
                            />
                            <Button
                                type="button"
                                variant="outline"
                                onClick={() => copyPassword(outcome.password)}
                            >
                                {copied ? <CheckIcon className="h-4 w-4" /> : <CopyIcon className="h-4 w-4" />}
                                {copied ? 'Copied' : 'Copy'}
                            </Button>
                        </div>
                        {error && <p className="text-destructive text-sm">{error}</p>}
                        <Button type="button" className="w-full" onClick={onClose}>
                            Done
                        </Button>
                    </div>
                ) : outcome?.kind === 'emailed' ? (
                    <div className="space-y-4">
                        <p className="text-sm">A reset link was emailed to {email}.</p>
                        <Button type="button" className="w-full" onClick={onClose}>
                            Done
                        </Button>
                    </div>
                ) : (
                    <form className="space-y-4" onSubmit={onSubmit}>
                        {error && <p className="text-destructive text-sm">{error}</p>}
                        <div className="space-y-2">
                            <Label htmlFor="reset-password">
                                {emailEnabled ? 'Temporary password (optional)' : 'Temporary password'}
                            </Label>
                            <Input
                                id="reset-password"
                                type="text"
                                autoComplete="off"
                                value={password}
                                onChange={(e) => setPassword(e.target.value)}
                            />
                            <p className="text-muted-foreground text-xs">
                                {emailEnabled
                                    ? 'Leave blank to email the member a reset link.'
                                    : 'This server does not send email, so you pass the password on yourself.'}
                            </p>
                        </div>
                        <Button type="submit" className="w-full" disabled={busy || !isAuthReady}>
                            {busy ? 'Resetting...' : 'Reset password'}
                        </Button>
                    </form>
                )}
            </DialogContent>
        </Dialog>
    );
}
