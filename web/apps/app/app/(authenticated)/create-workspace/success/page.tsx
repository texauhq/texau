'use client';

import * as React from 'react';
import { useRouter, useSearchParams } from 'next/navigation';
import { Check, Download } from 'lucide-react';
import { cn } from '@repo/design-system/lib/utils';
import { setWorkspaceInStorage } from '@/utils/workspace';
import { useDispatch } from 'react-redux';
import { refreshUserData } from '@/store/slices/userSlice';
import { setActiveWorkspace } from '@/store/slices/workspaceSlice';
import type { AppDispatch } from '@/store/types';
import { useAuth } from '@repo/auth/client';
import { useBillingEnabled } from '@/providers/CapabilitiesProvider';
import { Button } from '@repo/design-system/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@repo/design-system/components/ui/card';

const PaymentSuccessPage: React.FC = () => {
    const search = useSearchParams();
    const billing = useBillingEnabled();
    const workspaceId = search.get('workspace');
    const planName = search.get('plan') || '';
    // Optional payment metadata
    const amountParam = search.get('amount');
    const refParam = search.get('ref');
    const dateParam = search.get('date');

    const formatCurrency = (val?: string | null) => {
        if (!val) return null;
        const n = Number(val);
        if (!isNaN(n)) {
            // If the value looks like cents (integer >= 1000) treat as cents, else dollars
            if (!val.includes('.') && n >= 1000) {
                return new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD', minimumFractionDigits: 0 }).format(n / 100);
            }
            return new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD' }).format(n);
        }
        return val;
    };
    const router = useRouter();
    const dispatch = useDispatch<AppDispatch>();
    const { getToken } = useAuth();
    const [count, setCount] = React.useState(5);

    React.useEffect(() => {
        if (!workspaceId) return;

        // Persist workspace for subsequent API calls
        setWorkspaceInStorage(workspaceId);

        // Refresh user data to pick up the new workspace and set active workspace
        const doRefresh = async () => {
            try {
                const token = await getToken();
                if (token) {
                    await dispatch(refreshUserData(token)).unwrap();
                    dispatch(setActiveWorkspace(workspaceId));
                }
            } catch (err) {
                // ignore - still redirect
                console.error('Failed to refresh after payment:', err);
            }
        };

        doRefresh();

        const interval = setInterval(() => setCount(c => c - 1), 1000);
        const timeout = setTimeout(() => {
            // router.push(`/dashboard?workspace=${workspaceId}`);
            router.push(`/workbooks?workspace=${workspaceId}`);
        }, 5000);

        return () => {
            clearInterval(interval);
            clearTimeout(timeout);
        };
    }, [workspaceId, getToken, dispatch, router]);

    const hasAmount = Boolean(amountParam);
    const hasRef = Boolean(refParam);
    const hasDate = Boolean(dateParam);
    const hasAnyMeta = hasAmount || hasRef || hasDate || Boolean(planName);
    const amountDisplay = hasAmount ? formatCurrency(amountParam) : null;

    const handleDownloadReceipt = () => {
        const content = `Receipt\n\nWorkspace: ${workspaceId}\nPlan: ${planName}\nAmount: ${amountDisplay || '—'}\nReference: ${refParam || '—'}\nDate: ${dateParam || new Date().toLocaleDateString()}`;
        const blob = new Blob([content], { type: 'text/plain' });
        const url = URL.createObjectURL(blob);
        const a = document.createElement('a');
        a.href = url;
        a.download = `receipt-${workspaceId || 'receipt'}.txt`;
        document.body.appendChild(a);
        a.click();
        a.remove();
        URL.revokeObjectURL(url);
    };

    return (
        <div className={cn('min-h-screen flex items-center justify-center p-6 bg-muted')}>
            <div className="relative max-w-lg w-full animate-in fade-in slide-in-from-bottom-4 duration-700">
                <Card className="overflow-hidden shadow-lg">
                    <CardContent className="p-8 text-center">
                        <div className="flex justify-center mb-6">
                            <div className="w-16 h-16 rounded-full bg-success/10 flex items-center justify-center shadow-sm">
                                <Check className="h-8 w-8 text-success" />
                            </div>
                        </div>

                        <CardTitle className="text-3xl font-bold mb-2 text-foreground">
                            Payment Successful
                        </CardTitle>
                        <p className="text-muted-foreground mb-8 text-lg">
                            {planName ? <>Thank you for subscribing to <strong className="text-foreground">{planName}</strong>.</> : 'Your plan is now active.'}
                        </p>

                        {hasAmount && (
                            <div className="mb-8 p-6 bg-success/10 rounded-xl border border-success/25">
                                <div className="text-sm text-muted-foreground mb-2">Total Payment</div>
                                <div className="text-5xl font-bold text-success">{amountDisplay}</div>
                            </div>
                        )}

                        {(hasRef || hasDate) && (
                            <div className="grid grid-cols-1 sm:grid-cols-2 gap-4 mb-8">
                                {hasRef && (
                                    <div className="border border-border rounded-lg p-4 text-left bg-card">
                                        <div className="text-xs text-muted-foreground uppercase tracking-wide">Reference Number</div>
                                        <div className="text-sm text-foreground font-medium mt-1">{refParam}</div>
                                    </div>
                                )}
                                {hasDate && (
                                    <div className="border border-border rounded-lg p-4 text-left bg-card">
                                        <div className="text-xs text-muted-foreground uppercase tracking-wide">Payment Date</div>
                                        <div className="text-sm text-foreground font-medium mt-1">{dateParam}</div>
                                    </div>
                                )}
                            </div>
                        )}

                        {hasAnyMeta && (
                            <div className="mb-8">
                                <Button
                                    onClick={handleDownloadReceipt}
                                    variant="outline"
                                    className="inline-flex items-center gap-2 text-sm"
                                >
                                    <Download className="h-4 w-4" />
                                    Download Receipt
                                </Button>
                            </div>
                        )}

                        <div className="flex flex-col sm:flex-row items-center justify-center gap-4">
                            {billing ? (
                            <Button
                                className="px-8 py-3 text-base font-medium"
                                onClick={() => router.push('/settings/billing')}
                            >
                                View Billing Details
                            </Button>
                            ) : null}
                            <Button
                                variant="outline"
                                className="px-8 py-3 text-base font-medium"
                                // onClick={() => router.push(`/dashboard?workspace=${workspaceId}`)}
                                onClick={() => router.push(`/workbooks?workspace=${workspaceId}`)}
                            >
                                Go to Workbooks
                            </Button>
                        </div>
                    </CardContent>
                </Card>

                <div className="text-center text-sm text-muted-foreground mt-6">
                    Redirecting to workbooks in {count} seconds...
                </div>
            </div>
        </div>
    );
};

export default PaymentSuccessPage;
