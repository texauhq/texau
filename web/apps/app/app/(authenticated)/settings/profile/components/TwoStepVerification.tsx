'use client';

import { useReverification, useSession, useUser } from '@repo/auth/client';
import { Button } from '@repo/design-system/components/ui/button';
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
} from '@repo/design-system/components/ui/dialog';
import {
    InputOTP,
    InputOTPGroup,
    InputOTPSlot,
} from '@repo/design-system/components/ui/input-otp';
import { toast } from '@repo/design-system/components/ui/sonner';
import { cn } from '@repo/design-system/lib/utils';
import { CheckCircle2, Copy, CopyCheck, Plus, ShieldOff } from 'lucide-react';
import { useRef, useState } from 'react';
import { QRCodeSVG } from 'qrcode.react';

// All dialog content lives behind a single Dialog so that reverification (which can be
// triggered mid-flow by any of the actions below) morphs the existing dialog's content
// instead of closing one modal and popping open another.
type DialogView = 'disableConfirm' | 'disableVerify' | 'verify' | 'setup' | 'backupCodes' | 'reconfirm';

type SessionVerificationLevel = Parameters<
    NonNullable<ReturnType<typeof useSession>['session']>['startVerification']
>[0]['level'];

const TOTAL_STEPS = 2;

function StepProgress({ current }: { current: 'verify' | 'setup' }) {
    const activeIndex = current === 'verify' ? 0 : 1;

    return (
        <div className="flex items-center gap-2 pr-6">
            <span className="font-medium text-muted-foreground text-sm">
                Step {activeIndex + 1} of {TOTAL_STEPS}
            </span>
            <div className="flex flex-1 gap-1">
                {Array.from({ length: TOTAL_STEPS }).map((_, index) => (
                    <div
                        // biome-ignore lint: static list of fixed length, index is a stable key
                        key={index}
                        className={cn(
                            'h-1 flex-1 rounded-full',
                            index <= activeIndex ? 'bg-primary' : 'bg-border'
                        )}
                    />
                ))}
            </div>
        </div>
    );
}

async function copyToClipboard(text: string) {
    if (navigator.clipboard) {
        await navigator.clipboard.writeText(text);
    }
}

export function TwoStepVerification() {
    const { user } = useUser();
    const { session } = useSession();

    const [isOpen, setIsOpen] = useState(false);
    const [view, setView] = useState<DialogView>('verify');

    const [verifyCode, setVerifyCode] = useState('');
    const [isPreparing, setIsPreparing] = useState(false);
    const [isVerifyingCode, setIsVerifyingCode] = useState(false);
    const [verificationMethod, setVerificationMethod] = useState<'email_code' | 'totp' | null>(null);

    const [totpUri, setTotpUri] = useState('');
    const [totpSecret, setTotpSecret] = useState('');
    const [mfaCode, setMfaCode] = useState('');
    const [backupCodes, setBackupCodes] = useState<string[]>([]);
    const [copiedSecret, setCopiedSecret] = useState(false);
    const [copiedBackupCodes, setCopiedBackupCodes] = useState(false);

    const [error, setError] = useState<string | null>(null);
    const [isSubmitting, setIsSubmitting] = useState(false);

    const completeRef = useRef<(() => void) | null>(null);
    const cancelRef = useRef<(() => void) | null>(null);
    const levelRef = useRef<SessionVerificationLevel>('second_factor');
    // The TOTP code the user just typed in the "setup" step. If a follow-up action (e.g.
    // createBackupCode) needs reverification moments later, we try that same code first instead
    // of asking the user to type another one right away.
    const lastTotpCodeRef = useRef('');

    const isEnabled = Boolean(user?.twoFactorEnabled);

    const prepareVerification = async () => {
        if (!session || !('startVerification' in session)) {
            return;
        }
        try {
            setIsPreparing(true);
            setError(null);
            const result = await session.startVerification({ level: levelRef.current });

            if (result.status === 'needs_second_factor') {
                // The user already has a second factor (e.g. an authenticator app) set up,
                // so Clerk requires re-proving that factor rather than a fresh email code.
                setVerificationMethod('totp');
                return;
            }

            if (result.status === 'needs_first_factor' && user?.primaryEmailAddress) {
                setVerificationMethod('email_code');
                await session.prepareFirstFactorVerification({
                    strategy: 'email_code',
                    emailAddressId: user.primaryEmailAddress.id,
                });
                return;
            }

            if (result.status === 'complete') {
                completeRef.current?.();
            }
        } catch (err: unknown) {
            const clerkError = err as { errors?: { longMessage?: string }[] };
            setError(clerkError.errors?.[0]?.longMessage || 'Failed to start verification.');
        } finally {
            setIsPreparing(false);
        }
    };

    // isPrimary === the very first "Verify it's you" step of the enrollment wizard (step 1 of 2).
    // Any other action that needs reverification mid-flow (verifyTOTP/createBackupCode/disableTOTP)
    // reuses the *same* open dialog and just swaps its content to a plain confirm screen, rather
    // than closing one modal and opening a different one.
    const makeReverificationHandler = (isPrimary: boolean) => async ({
        cancel,
        complete,
        level,
    }: { cancel: () => void; complete: () => void; level: SessionVerificationLevel | undefined }) => {
        completeRef.current = complete;
        cancelRef.current = cancel;
        levelRef.current = level || 'second_factor';
        setError(null);

        // If we already have a TOTP code the user just entered a moment ago, try it silently
        // before showing another "enter your code" screen for what looks like the same step.
        if (!isPrimary && session && lastTotpCodeRef.current) {
            try {
                const result = await session.startVerification({ level: levelRef.current });
                if (result.status === 'needs_second_factor') {
                    const attempt = await session.attemptSecondFactorVerification({
                        strategy: 'totp',
                        code: lastTotpCodeRef.current,
                    });
                    if (attempt.status === 'complete') {
                        complete();
                        return;
                    }
                } else if (result.status === 'complete') {
                    complete();
                    return;
                }
            } catch {
                // Code likely expired or was already used - fall through to asking the user.
            }
        }

        setVerifyCode('');
        setVerificationMethod(null);
        setIsOpen(true);
        setView(isPrimary ? 'verify' : 'reconfirm');
        prepareVerification();
    };

    const createTOTP = useReverification(
        () => {
            if (!user) throw new Error('User not loaded');
            return user.createTOTP();
        },
        { onNeedsReverification: makeReverificationHandler(true) }
    );

    const verifyTOTP = useReverification(
        (params: { code: string }) => {
            if (!user) throw new Error('User not loaded');
            return user.verifyTOTP(params);
        },
        { onNeedsReverification: makeReverificationHandler(false) }
    );

    const createBackupCode = useReverification(
        () => {
            if (!user) throw new Error('User not loaded');
            return user.createBackupCode();
        },
        { onNeedsReverification: makeReverificationHandler(false) }
    );

    const disableTOTP = useReverification(
        () => {
            if (!user) throw new Error('User not loaded');
            return user.disableTOTP();
        },
        { onNeedsReverification: makeReverificationHandler(false) }
    );

    const resetState = () => {
        setView('verify');
        setVerifyCode('');
        setVerificationMethod(null);
        setIsVerifyingCode(false);
        setTotpUri('');
        setTotpSecret('');
        setMfaCode('');
        setBackupCodes([]);
        setCopiedSecret(false);
        setCopiedBackupCodes(false);
        setError(null);
        cancelRef.current?.();
        completeRef.current = null;
        cancelRef.current = null;
        lastTotpCodeRef.current = '';
    };

    // Dialog's onOpenChange only fires for Radix-initiated close requests (Escape, overlay click).
    // Closing it ourselves in response to an action (disable succeeded, "Done" clicked) must reset
    // state explicitly too, or stale values (a previous TOTP code, secret, etc.) leak into the next
    // time the dialog opens.
    const closeDialog = () => {
        setIsOpen(false);
        resetState();
    };

    const runCreateTOTP = async () => {
        try {
            const totp = await createTOTP();
            setTotpUri(totp.uri || '');
            setTotpSecret(totp.secret || '');
            setView('setup');
        } catch (err: unknown) {
            const clerkError = err as { errors?: { longMessage?: string }[] };
            setError(clerkError.errors?.[0]?.longMessage || 'Failed to start two-step verification setup.');
        }
    };

    // Enrollment always restarts at "Verify it's you" (step 1), even if Clerk's session is still
    // within its reverification grace period from a moment ago (e.g. the user closed the dialog
    // mid-setup and reopened it) - otherwise it would silently skip straight back to the QR step.
    const openEnrollDialog = () => {
        if (!user) return;
        setError(null);
        setVerifyCode('');
        setVerificationMethod(null);
        completeRef.current = runCreateTOTP;
        cancelRef.current = null;
        levelRef.current = 'second_factor';
        setIsOpen(true);
        setView('verify');
        prepareVerification();
    };

    const openDisableDialog = () => {
        setError(null);
        setIsOpen(true);
        setView('disableConfirm');
    };

    const handleVerifyCode = async () => {
        if (!session || verifyCode.length !== 6 || !verificationMethod) return;
        try {
            setIsVerifyingCode(true);
            setError(null);
            const result = verificationMethod === 'totp'
                ? await session.attemptSecondFactorVerification({ strategy: 'totp', code: verifyCode })
                : await session.attemptFirstFactorVerification({ strategy: 'email_code', code: verifyCode });
            if (result.status === 'complete') {
                completeRef.current?.();
            } else {
                setError('Verification incomplete. Please try again.');
            }
        } catch (err: unknown) {
            const clerkError = err as { errors?: { longMessage?: string }[] };
            setError(clerkError.errors?.[0]?.longMessage || 'Invalid code. Please try again.');
        } finally {
            setIsVerifyingCode(false);
        }
    };

    const handleVerifyTOTP = async () => {
        if (!user || mfaCode.length !== 6) return;
        try {
            setIsSubmitting(true);
            setError(null);
            lastTotpCodeRef.current = mfaCode;
            await verifyTOTP({ code: mfaCode });
            const backupCodeResource = await createBackupCode();
            setBackupCodes(backupCodeResource.codes);
            setView('backupCodes');
            toast.success('Two-step verification enabled');
        } catch (err: unknown) {
            const clerkError = err as { errors?: { longMessage?: string }[] };
            setError(clerkError.errors?.[0]?.longMessage || 'Invalid code. Please try again.');
        } finally {
            setIsSubmitting(false);
        }
    };

    const performDisable = async () => {
        if (!user) return;
        try {
            setIsSubmitting(true);
            setError(null);
            await disableTOTP();
            closeDialog();
            toast.success('Two-step verification disabled');
        } catch (err: unknown) {
            const clerkError = err as { errors?: { longMessage?: string }[] };
            setError(clerkError.errors?.[0]?.longMessage || 'Failed to disable two-step verification.');
        } finally {
            setIsSubmitting(false);
        }
    };

    // Disabling two-step verification always requires proving identity with a fresh code first,
    // regardless of whether Clerk's own reverification grace period would otherwise skip asking.
    const prepareDisableVerification = async () => {
        if (!session) return;
        try {
            setIsPreparing(true);
            setError(null);
            const result = await session.startVerification({ level: 'second_factor' });

            if (result.status === 'needs_second_factor') {
                setVerificationMethod('totp');
                return;
            }

            if (result.status === 'needs_first_factor' && user?.primaryEmailAddress) {
                setVerificationMethod('email_code');
                await session.prepareFirstFactorVerification({
                    strategy: 'email_code',
                    emailAddressId: user.primaryEmailAddress.id,
                });
                return;
            }

            if (result.status === 'complete') {
                await performDisable();
            }
        } catch (err: unknown) {
            const clerkError = err as { errors?: { longMessage?: string }[] };
            setError(clerkError.errors?.[0]?.longMessage || 'Failed to start verification.');
        } finally {
            setIsPreparing(false);
        }
    };

    const handleRequestDisable = async () => {
        setError(null);
        setVerifyCode('');
        setVerificationMethod(null);
        setView('disableVerify');
        await prepareDisableVerification();
    };

    const handleDisableVerifyCode = async () => {
        if (!session || verifyCode.length !== 6 || !verificationMethod) return;
        try {
            setIsVerifyingCode(true);
            setError(null);
            const result = verificationMethod === 'totp'
                ? await session.attemptSecondFactorVerification({ strategy: 'totp', code: verifyCode })
                : await session.attemptFirstFactorVerification({ strategy: 'email_code', code: verifyCode });
            if (result.status === 'complete') {
                if (verificationMethod === 'totp') {
                    lastTotpCodeRef.current = verifyCode;
                }
                await performDisable();
            } else {
                setError('Verification incomplete. Please try again.');
            }
        } catch (err: unknown) {
            const clerkError = err as { errors?: { longMessage?: string }[] };
            setError(clerkError.errors?.[0]?.longMessage || 'Invalid code. Please try again.');
        } finally {
            setIsVerifyingCode(false);
        }
    };

    // Lets Enter submit whichever action is primary for the dialog's current view, so users
    // aren't forced to reach for the mouse after typing a code (mirrors native form submission).
    const handleDialogKeyDown = (event: React.KeyboardEvent<HTMLDivElement>) => {
        if (event.key !== 'Enter') return;

        const target = event.target as HTMLElement;
        // Don't hijack Enter on interactive elements that already handle it themselves
        // (e.g. the "Resend code" / "Copy" buttons), only the default OTP/QR content.
        if (target.tagName === 'BUTTON' || target.tagName === 'A') return;

        event.preventDefault();

        switch (view) {
            case 'disableConfirm':
                if (!isPreparing) handleRequestDisable();
                break;
            case 'disableVerify':
                if (verifyCode.length === 6 && !isVerifyingCode && !isSubmitting) handleDisableVerifyCode();
                break;
            case 'verify':
            case 'reconfirm':
                if (verifyCode.length === 6 && !isVerifyingCode) handleVerifyCode();
                break;
            case 'setup':
                if (mfaCode.length === 6 && !isSubmitting) handleVerifyTOTP();
                break;
            case 'backupCodes':
                closeDialog();
                break;
            default:
                break;
        }
    };

    const handleCopySecret = async () => {
        await copyToClipboard(totpSecret);
        setCopiedSecret(true);
        setTimeout(() => setCopiedSecret(false), 2000);
    };

    const handleCopyBackupCodes = async () => {
        await copyToClipboard(backupCodes.join('\n'));
        setCopiedBackupCodes(true);
        setTimeout(() => setCopiedBackupCodes(false), 2000);
    };

    return (
        <>
            <div className="flex items-center justify-between rounded-lg border p-4">
                {isEnabled ? (
                    <span className="flex items-center gap-1.5 text-success text-sm">
                        <CheckCircle2 className="h-4 w-4" />
                        Enabled
                    </span>
                ) : (
                    <span className="text-muted-foreground text-sm">Not enabled</span>
                )}
                {isEnabled ? (
                    <Button
                        variant="destructive-outline"
                        size="sm"
                        className="gap-1.5"
                        onClick={openDisableDialog}
                    >
                        <ShieldOff className="h-3.5 w-3.5" />
                        Disable
                    </Button>
                ) : (
                    <Button
                        variant="ghost"
                        size="sm"
                        className="gap-1.5"
                        onClick={openEnrollDialog}
                    >
                        <Plus className="h-3.5 w-3.5" />
                        Add two-step verification
                    </Button>
                )}
            </div>

            <Dialog
                open={isOpen}
                onOpenChange={(open) => {
                    setIsOpen(open);
                    if (!open) resetState();
                }}
            >
                <DialogContent
                    closeButtonClassName={view === 'verify' || view === 'setup' ? 'top-6' : undefined}
                    onKeyDown={handleDialogKeyDown}
                >
                    {view === 'disableConfirm' && (
                        <>
                            <DialogHeader>
                                <DialogTitle>Disable two-step verification?</DialogTitle>
                                <DialogDescription>
                                    This will remove the extra layer of security from your account. You can re-enable it at any time.
                                </DialogDescription>
                            </DialogHeader>

                            {error && <p className="text-destructive text-sm">{error}</p>}

                            <DialogFooter>
                                <Button variant="outline" onClick={closeDialog}>
                                    Cancel
                                </Button>
                                <Button variant="destructive" onClick={handleRequestDisable} disabled={isPreparing}>
                                    {isPreparing ? 'Preparing...' : 'Disable'}
                                </Button>
                            </DialogFooter>
                        </>
                    )}

                    {view === 'disableVerify' && (
                        <>
                            <DialogHeader>
                                <DialogTitle>Confirm it's you</DialogTitle>
                                <DialogDescription>
                                    {verificationMethod === 'totp' && 'Enter the 6-digit code from your authenticator app to disable two-step verification.'}
                                    {verificationMethod === 'email_code' && `Enter the code sent to ${user?.primaryEmailAddress?.emailAddress || 'your email'} to disable two-step verification.`}
                                    {!verificationMethod && 'Preparing verification...'}
                                </DialogDescription>
                            </DialogHeader>

                            <div className="flex flex-col items-center gap-4 py-2">
                                <InputOTP maxLength={6} value={verifyCode} onChange={setVerifyCode}>
                                    <InputOTPGroup>
                                        <InputOTPSlot index={0} />
                                        <InputOTPSlot index={1} />
                                        <InputOTPSlot index={2} />
                                        <InputOTPSlot index={3} />
                                        <InputOTPSlot index={4} />
                                        <InputOTPSlot index={5} />
                                    </InputOTPGroup>
                                </InputOTP>

                                {verificationMethod === 'email_code' && (
                                    <Button
                                        variant="link"
                                        size="sm"
                                        onClick={prepareDisableVerification}
                                        disabled={isPreparing}
                                    >
                                        {isPreparing ? 'Sending...' : 'Resend code'}
                                    </Button>
                                )}

                                {error && <p className="text-destructive text-sm">{error}</p>}
                            </div>

                            <DialogFooter>
                                <Button
                                    variant="destructive"
                                    onClick={handleDisableVerifyCode}
                                    disabled={verifyCode.length !== 6 || isVerifyingCode || isSubmitting}
                                >
                                    {isVerifyingCode || isSubmitting ? 'Disabling...' : 'Disable'}
                                </Button>
                            </DialogFooter>
                        </>
                    )}

                    {view === 'reconfirm' && (
                        <>
                            <DialogHeader>
                                <DialogTitle>Confirm to continue</DialogTitle>
                                <DialogDescription>
                                    {verificationMethod === 'totp' && 'Enter the 6-digit code from your authenticator app once more to finish.'}
                                    {verificationMethod === 'email_code' && `Enter the code sent to ${user?.primaryEmailAddress?.emailAddress || 'your email'} once more to finish.`}
                                    {!verificationMethod && 'Confirming your identity...'}
                                </DialogDescription>
                            </DialogHeader>

                            <div className="flex flex-col items-center gap-4 py-2">
                                <InputOTP maxLength={6} value={verifyCode} onChange={setVerifyCode}>
                                    <InputOTPGroup>
                                        <InputOTPSlot index={0} />
                                        <InputOTPSlot index={1} />
                                        <InputOTPSlot index={2} />
                                        <InputOTPSlot index={3} />
                                        <InputOTPSlot index={4} />
                                        <InputOTPSlot index={5} />
                                    </InputOTPGroup>
                                </InputOTP>

                                {verificationMethod === 'email_code' && (
                                    <Button
                                        variant="link"
                                        size="sm"
                                        onClick={prepareVerification}
                                        disabled={isPreparing}
                                    >
                                        {isPreparing ? 'Sending...' : 'Resend code'}
                                    </Button>
                                )}

                                {error && <p className="text-destructive text-sm">{error}</p>}
                            </div>

                            <DialogFooter>
                                <Button
                                    onClick={handleVerifyCode}
                                    disabled={verifyCode.length !== 6 || isVerifyingCode}
                                >
                                    {isVerifyingCode ? 'Verifying...' : 'Continue'}
                                </Button>
                            </DialogFooter>
                        </>
                    )}

                    {view === 'verify' && (
                        <>
                            <DialogHeader>
                                <StepProgress current="verify" />
                                <DialogTitle>Verify it's you</DialogTitle>
                                <DialogDescription>
                                    {verificationMethod === 'totp' && 'Enter the 6-digit code from your authenticator app to continue.'}
                                    {verificationMethod === 'email_code' && `Enter the code sent to ${user?.primaryEmailAddress?.emailAddress || 'your email'} to continue.`}
                                    {!verificationMethod && 'Preparing verification...'}
                                </DialogDescription>
                            </DialogHeader>

                            <div className="flex flex-col items-center gap-4 py-2">
                                <InputOTP maxLength={6} value={verifyCode} onChange={setVerifyCode}>
                                    <InputOTPGroup>
                                        <InputOTPSlot index={0} />
                                        <InputOTPSlot index={1} />
                                        <InputOTPSlot index={2} />
                                        <InputOTPSlot index={3} />
                                        <InputOTPSlot index={4} />
                                        <InputOTPSlot index={5} />
                                    </InputOTPGroup>
                                </InputOTP>

                                {verificationMethod === 'email_code' && (
                                    <Button
                                        variant="link"
                                        size="sm"
                                        onClick={prepareVerification}
                                        disabled={isPreparing}
                                    >
                                        {isPreparing ? 'Sending...' : 'Resend code'}
                                    </Button>
                                )}

                                {error && <p className="text-destructive text-sm">{error}</p>}
                            </div>

                            <DialogFooter>
                                <Button
                                    onClick={handleVerifyCode}
                                    disabled={verifyCode.length !== 6 || isVerifyingCode}
                                >
                                    {isVerifyingCode ? 'Verifying...' : 'Continue'}
                                </Button>
                            </DialogFooter>
                        </>
                    )}

                    {view === 'setup' && (
                        <>
                            <DialogHeader>
                                <StepProgress current="setup" />
                                <DialogTitle>Set up authenticator</DialogTitle>
                                <DialogDescription>
                                    Scan the QR code with your authenticator app, then enter the 6-digit code it generates.
                                </DialogDescription>
                            </DialogHeader>

                            <div className="flex flex-col items-center gap-4 py-2">
                                {totpUri ? (
                                    <div className="rounded-lg border p-3">
                                        <QRCodeSVG value={totpUri} size={176} />
                                    </div>
                                ) : (
                                    <div className="flex h-[200px] w-[200px] items-center justify-center rounded-lg border text-muted-foreground text-sm">
                                        Loading...
                                    </div>
                                )}

                                {totpSecret && (
                                    <div className="flex w-full flex-col items-center gap-1.5">
                                        <span className="text-muted-foreground text-xs">
                                            Can't scan? Enter this key manually:
                                        </span>
                                        <button
                                            type="button"
                                            onClick={handleCopySecret}
                                            className="flex items-center gap-1.5 rounded-md border bg-muted px-3 py-1.5 font-mono text-xs hover:bg-muted/80"
                                            title="Copy secret key"
                                        >
                                            <span className="break-all">{totpSecret}</span>
                                            {copiedSecret ? (
                                                <CopyCheck className="h-3.5 w-3.5 shrink-0 text-success" />
                                            ) : (
                                                <Copy className="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
                                            )}
                                        </button>
                                        {copiedSecret && (
                                            <span className="text-success text-xs">Copied to clipboard</span>
                                        )}
                                    </div>
                                )}

                                <InputOTP maxLength={6} value={mfaCode} onChange={setMfaCode}>
                                    <InputOTPGroup>
                                        <InputOTPSlot index={0} />
                                        <InputOTPSlot index={1} />
                                        <InputOTPSlot index={2} />
                                        <InputOTPSlot index={3} />
                                        <InputOTPSlot index={4} />
                                        <InputOTPSlot index={5} />
                                    </InputOTPGroup>
                                </InputOTP>

                                {error && <p className="text-destructive text-sm">{error}</p>}
                            </div>

                            <DialogFooter>
                                <Button
                                    onClick={handleVerifyTOTP}
                                    disabled={mfaCode.length !== 6 || isSubmitting}
                                >
                                    {isSubmitting ? 'Verifying...' : 'Verify'}
                                </Button>
                            </DialogFooter>
                        </>
                    )}

                    {view === 'backupCodes' && (
                        <>
                            <DialogHeader>
                                <DialogTitle>Save your backup codes</DialogTitle>
                                <DialogDescription>
                                    Store these codes somewhere safe. Each can be used once to sign in if you lose access to your authenticator app.
                                </DialogDescription>
                            </DialogHeader>

                            <div className="grid grid-cols-2 gap-2 rounded-lg border bg-muted p-4 font-mono text-sm">
                                {backupCodes.map((backupCode) => (
                                    <span key={backupCode}>{backupCode}</span>
                                ))}
                            </div>

                            <DialogFooter className="sm:justify-between">
                                <Button
                                    variant="outline"
                                    className="gap-1.5"
                                    onClick={handleCopyBackupCodes}
                                >
                                    {copiedBackupCodes ? (
                                        <>
                                            <CopyCheck className="h-3.5 w-3.5" />
                                            Copied
                                        </>
                                    ) : (
                                        <>
                                            <Copy className="h-3.5 w-3.5" />
                                            Copy all
                                        </>
                                    )}
                                </Button>
                                <Button onClick={closeDialog}>
                                    Done
                                </Button>
                            </DialogFooter>
                        </>
                    )}
                </DialogContent>
            </Dialog>
        </>
    );
}
