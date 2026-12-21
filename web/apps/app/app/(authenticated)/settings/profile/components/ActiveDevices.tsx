'use client';

import {
  isReverificationCancelledError,
  useAuth,
  useReverification,
  useSession,
  useUser,
} from '@repo/auth/client';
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
import { LaptopIcon, SmartphoneIcon } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';

type SessionWithActivitiesResource = Awaited<ReturnType<NonNullable<ReturnType<typeof useUser>['user']>['getSessions']>>[number];

type SessionVerificationLevel = Parameters<
    NonNullable<ReturnType<typeof useSession>['session']>['startVerification']
>[0]['level'];

function formatLastActive(date: Date) {
    const now = new Date();
    const isToday = date.toDateString() === now.toDateString();
    const time = date.toLocaleTimeString(undefined, { hour: 'numeric', minute: '2-digit' });
    return isToday ? `Today at ${time}` : `${date.toLocaleDateString()} at ${time}`;
}

export function ActiveDevices() {
    const { user } = useUser();
    const { sessionId } = useAuth();
    const { session } = useSession();
    const [sessions, setSessions] = useState<SessionWithActivitiesResource[]>([]);
    const [isLoading, setIsLoading] = useState(true);

    const [isVerifyOpen, setIsVerifyOpen] = useState(false);
    const [verifyCode, setVerifyCode] = useState('');
    const [isPreparing, setIsPreparing] = useState(false);
    const [isVerifyingCode, setIsVerifyingCode] = useState(false);
    const [verificationMethod, setVerificationMethod] = useState<'email_code' | 'totp' | null>(null);
    const [verifyError, setVerifyError] = useState<string | null>(null);

    const completeRef = useRef<(() => void) | null>(null);
    const cancelRef = useRef<(() => void) | null>(null);
    const levelRef = useRef<SessionVerificationLevel>('second_factor');

    useEffect(() => {
        if (!user || !sessionId) return;
        user.getSessions()
            .then((fetchedSessions) => {
                const current = fetchedSessions.filter((s) => s.id === sessionId);
                const others = fetchedSessions.filter((s) => s.id !== sessionId);
                setSessions([...current, ...others]);
            })
            .finally(() => setIsLoading(false));
    }, [user, sessionId]);

    const prepareVerification = async () => {
        if (!session || !('startVerification' in session)) return;
        try {
            setIsPreparing(true);
            setVerifyError(null);
            const result = await session.startVerification({ level: levelRef.current });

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
                completeRef.current?.();
            }
        } catch (err: unknown) {
            const clerkError = err as { errors?: { longMessage?: string }[] };
            setVerifyError(clerkError.errors?.[0]?.longMessage || 'Failed to start verification.');
        } finally {
            setIsPreparing(false);
        }
    };

    const closeVerifyDialog = (cancelReverification = true) => {
        setIsVerifyOpen(false);
        setVerifyCode('');
        setVerificationMethod(null);
        setVerifyError(null);
        setIsVerifyingCode(false);
        if (cancelReverification) cancelRef.current?.();
        completeRef.current = null;
        cancelRef.current = null;
    };

    const handleVerifyCode = async () => {
        if (!session || verifyCode.length !== 6 || !verificationMethod) return;
        try {
            setIsVerifyingCode(true);
            setVerifyError(null);
            const result = verificationMethod === 'totp'
                ? await session.attemptSecondFactorVerification({ strategy: 'totp', code: verifyCode })
                : await session.attemptFirstFactorVerification({ strategy: 'email_code', code: verifyCode });
            if (result.status === 'complete') {
                completeRef.current?.();
                closeVerifyDialog(false);
            } else {
                setVerifyError('Verification incomplete. Please try again.');
            }
        } catch (err: unknown) {
            const clerkError = err as { errors?: { longMessage?: string }[] };
            setVerifyError(clerkError.errors?.[0]?.longMessage || 'Invalid code. Please try again.');
        } finally {
            setIsVerifyingCode(false);
        }
    };

    const revokeSession = useReverification(
        (targetSession: SessionWithActivitiesResource) => targetSession.revoke(),
        {
            onNeedsReverification: ({ cancel, complete, level }) => {
                completeRef.current = complete;
                cancelRef.current = cancel;
                levelRef.current = level || 'second_factor';
                setVerifyCode('');
                setVerificationMethod(null);
                setVerifyError(null);
                setIsVerifyOpen(true);
                prepareVerification();
            },
        }
    );

    const handleRevoke = async (session: SessionWithActivitiesResource) => {
        try {
            await revokeSession(session);
            setSessions((prev) => prev.filter((s) => s.id !== session.id));
        } catch (err) {
            if (!isReverificationCancelledError(err)) {
                toast.error('Failed to revoke session. Please try again.');
            }
        }
    };

    if (isLoading) {
        return <p className="text-muted-foreground text-sm">Loading devices...</p>;
    }

    return (
        <>
            <div className="flex flex-col gap-2.5">
                {sessions.map((session) => {
                    const activity = session.latestActivity;
                    const isCurrentDevice = session.id === sessionId;
                    const location = [activity.city, activity.country].filter(Boolean).join(', ');

                    return (
                        <div
                            key={session.id}
                            className="flex items-center gap-3.5 rounded-lg border p-3.5"
                        >
                            <div className="flex h-[38px] w-[38px] shrink-0 items-center justify-center rounded-lg bg-foreground">
                                {activity.isMobile ? (
                                    <SmartphoneIcon className="h-[18px] w-[18px] text-background" strokeWidth={1.5} />
                                ) : (
                                    <LaptopIcon className="h-[18px] w-[18px] text-background" strokeWidth={1.5} />
                                )}
                            </div>
                            <div className="flex flex-1 flex-col gap-0.5">
                                <div className="flex items-center gap-2">
                                    <span className="font-semibold text-sm text-foreground">
                                        {activity.deviceType || 'Unknown device'}
                                    </span>
                                    {isCurrentDevice && (
                                        <span className="whitespace-nowrap rounded-full bg-success/10 px-2 py-0.5 font-medium text-success text-xs">
                                            This device
                                        </span>
                                    )}
                                </div>
                                <span className="text-muted-foreground text-sm">
                                    {[
                                        formatLastActive(new Date(session.lastActiveAt)),
                                        activity.browserName && `${activity.browserName} ${activity.browserVersion}`,
                                    ].filter(Boolean).join(' · ')}
                                </span>
                                {(activity.ipAddress || location) && (
                                    <span className="font-mono text-muted-foreground text-xs">
                                        {[activity.ipAddress, location].filter(Boolean).join(' · ')}
                                    </span>
                                )}
                            </div>
                            {!isCurrentDevice && (
                                <Button
                                    variant="outline"
                                    size="sm"
                                    onClick={() => handleRevoke(session)}
                                >
                                    Revoke
                                </Button>
                            )}
                        </div>
                    );
                })}
            </div>

            <Dialog
                open={isVerifyOpen}
                onOpenChange={(open) => {
                    if (!open) closeVerifyDialog();
                }}
            >
                <DialogContent>
                    <DialogHeader>
                        <DialogTitle>Confirm it's you</DialogTitle>
                        <DialogDescription>
                            {verificationMethod === 'totp' && 'Enter the 6-digit code from your authenticator app to revoke this session.'}
                            {verificationMethod === 'email_code' && `Enter the code sent to ${user?.primaryEmailAddress?.emailAddress || 'your email'} to revoke this session.`}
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

                        {verifyError && <p className="text-destructive text-sm">{verifyError}</p>}
                    </div>

                    <DialogFooter>
                        <Button
                            onClick={handleVerifyCode}
                            disabled={verifyCode.length !== 6 || isVerifyingCode}
                        >
                            {isVerifyingCode ? 'Verifying...' : 'Continue'}
                        </Button>
                    </DialogFooter>
                </DialogContent>
            </Dialog>
        </>
    );
}
