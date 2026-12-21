'use client';

import { useAuthApi } from '@/services/authApi';
import { Button } from '@repo/design-system/components/ui/button';
import { Input } from '@repo/design-system/components/ui/input';
import { Label } from '@repo/design-system/components/ui/label';
import { type FormEvent, useState } from 'react';
import { AlertMessage } from './AlertMessage';

export const MIN_PASSWORD_LENGTH = 8;

function failureMessage(error: unknown): string {
    const code = (error as { code?: string } | null)?.code;
    if (code === 'INVALID_CREDENTIALS') {
        return 'The current password is not correct.';
    }
    if (code === 'VALIDATION_FAILED') {
        return `The new password must be at least ${MIN_PASSWORD_LENGTH} characters.`;
    }
    return 'Could not change the password. Try again.';
}

/** Change-password form for local sign-in accounts. */
export function ChangePassword() {
    const { changePassword, isAuthReady } = useAuthApi();
    const [currentPassword, setCurrentPassword] = useState('');
    const [newPassword, setNewPassword] = useState('');
    const [confirmPassword, setConfirmPassword] = useState('');
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState<string | null>(null);
    const [done, setDone] = useState(false);

    async function onSubmit(event: FormEvent) {
        event.preventDefault();
        if (busy) {
            return;
        }
        setDone(false);
        if (newPassword.length < MIN_PASSWORD_LENGTH) {
            setError(`The new password must be at least ${MIN_PASSWORD_LENGTH} characters.`);
            return;
        }
        if (newPassword !== confirmPassword) {
            setError('The new passwords do not match.');
            return;
        }
        setBusy(true);
        setError(null);
        try {
            const result = await changePassword({ currentPassword, newPassword });
            setCurrentPassword('');
            setNewPassword('');
            setConfirmPassword('');
            setDone(true);
            if (result.sessionReplaced) {
                // The old token is revoked; a reload makes the page read the new one.
                window.location.reload();
            }
        } catch (err) {
            setError(failureMessage(err));
        } finally {
            setBusy(false);
        }
    }

    return (
        <form className="max-w-md space-y-4" onSubmit={onSubmit}>
            {error && <AlertMessage variant="error" message={error} />}
            {done && <AlertMessage variant="success" message="Password changed." />}
            <div className="space-y-2">
                <Label htmlFor="current-password">Current password</Label>
                <Input
                    id="current-password"
                    type="password"
                    autoComplete="current-password"
                    value={currentPassword}
                    onChange={(e) => setCurrentPassword(e.target.value)}
                />
            </div>
            <div className="space-y-2">
                <Label htmlFor="new-password">New password</Label>
                <Input
                    id="new-password"
                    type="password"
                    autoComplete="new-password"
                    value={newPassword}
                    onChange={(e) => setNewPassword(e.target.value)}
                />
            </div>
            <div className="space-y-2">
                <Label htmlFor="confirm-password">Confirm new password</Label>
                <Input
                    id="confirm-password"
                    type="password"
                    autoComplete="new-password"
                    value={confirmPassword}
                    onChange={(e) => setConfirmPassword(e.target.value)}
                />
            </div>
            <Button type="submit" disabled={busy || !isAuthReady || !currentPassword || !newPassword}>
                {busy ? 'Changing...' : 'Change password'}
            </Button>
        </form>
    );
}
