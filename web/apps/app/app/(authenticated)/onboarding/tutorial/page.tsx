'use client'
import { isHosted } from '@/lib/edition';
import { useState, useEffect, useCallback, useMemo, useRef } from 'react';
import { useTemplateApi } from '@/services/useTemplateApi';
import { Template } from '@/services/types';
import { Loader2, FileText, SkipForward, Sparkles, Eye, Zap, Clock } from 'lucide-react';
import { notFound, useRouter } from 'next/navigation';
import { Card, CardContent } from '@repo/design-system/components/ui/card';
import { Badge } from '@repo/design-system/components/ui/badge';
import { Button } from '@repo/design-system/components/ui/button';
import { useOnboardingApi } from '@/services/onboardingApi';
import { updateUserOptimistically } from '@/store/slices/userSlice';
import { useDispatch, useSelector } from 'react-redux';
import type { AppDispatch } from '@/store';
import { getPersonalizedIntroduction, getRoleLabel, getGoalLabel } from '@/constants/tutorialIntroductions';
import Image from 'next/image';
import { UserProfileMenu } from '../../components/UserProfileMenu';
import { selectUserLoading, selectUserWorkspaces } from '@/store/selectors';

function getOnboardingAnswersFromStorage(): Record<string, unknown> | undefined {
    try {
        const onboardingData = localStorage.getItem('userOnboardingData');
        if (onboardingData) {
            return JSON.parse(onboardingData) as Record<string, unknown>;
        }
    } catch (err) {
        console.warn('Failed to read onboarding data from localStorage:', err);
    }
    return undefined;
}

// Helper function to format numbers
function formatNumber(num: number): string {
    if (num >= 1000) {
        return `${(num / 1000).toFixed(1)}k`;
    }
    return num.toString();
}

// Helper function to get badge styles based on tag
function getBadgeStyles(tag: string): { className: string } | null {
    const tagLower = tag.toLowerCase();
    if (tagLower.includes('enrich')) {
        return { className: "bg-success/10 text-success border-0 rounded-md px-3 py-1.5 text-sm font-medium" };
    }
    if (tagLower.includes('mobile')) {
        return { className: "bg-warning/10 text-warning border-0 rounded-md px-3 py-1.5 text-sm font-medium" };
    }
    return { className: "bg-success/10 text-success border-0 rounded-md px-3 py-1.5 text-sm font-medium" };
}

// Helper function to convert to title case
function toTitleCase(str: string): string {
    return str.replace(/\w\S*/g, (txt) => txt.charAt(0).toUpperCase() + txt.substr(1).toLowerCase());
}


export default function TutorialTemplateSelectionPage() {
    if (!isHosted()) {
        notFound();
    }
    return <TutorialTemplateSelection />;
}

function TutorialTemplateSelection() {
    const [searchQuery, setSearchQuery] = useState('');
    const [templates, setTemplates] = useState<Template[]>([]);
    const [loading, setLoading] = useState(false);
    const [error, setError] = useState<string | null>(null);
    const [isCompleting, setIsCompleting] = useState(false);
    const { getTemplates, isAuthReady } = useTemplateApi();
    const { completeOnboarding, isAuthReady: onboardingAuthReady } = useOnboardingApi();
    const dispatch = useDispatch<AppDispatch>();
    const workspaces = useSelector(selectUserWorkspaces);
    const isUserLoading = useSelector(selectUserLoading);
    const router = useRouter();
    const viewerCheckDoneRef = useRef(false);

    // Memoize onboarding data to avoid repeated localStorage reads
    const onboardingData = useMemo(() => getOnboardingAnswersFromStorage(), []);
    const onboardingRole = typeof onboardingData?.role === 'string' ? onboardingData.role : undefined;
    const onboardingPrimaryGoal = typeof onboardingData?.primaryGoal === 'string'
        ? onboardingData.primaryGoal
        : undefined;

    // Derive introduction and labels from onboarding data
    const introduction = useMemo(
        () => getPersonalizedIntroduction(onboardingRole, onboardingPrimaryGoal),
        [onboardingRole, onboardingPrimaryGoal]
    );
    const roleLabel = useMemo(
        () => getRoleLabel(onboardingRole),
        [onboardingRole]
    );
    const goalLabel = useMemo(
        () => getGoalLabel(onboardingPrimaryGoal),
        [onboardingPrimaryGoal]
    );

    // Fetch templates from API
    const fetchTemplates = useCallback(async (search?: string) => {
        if (!isAuthReady) return;

        setLoading(true);
        setError(null);
        try {
            const response = await getTemplates({
                search: search || undefined,
                isPublic: true,
                getDefault: true,
                isFeatured: true,
            });
            setTemplates(response.data);
        } catch (err) {
            console.error('Failed to fetch templates:', err);
            setError(err instanceof Error ? err.message : 'Failed to load templates');
        } finally {
            setLoading(false);
        }
    }, [isAuthReady, getTemplates]);

    // Fetch templates when auth is ready
    useEffect(() => {
        if (isAuthReady) {
            fetchTemplates();
        }
    }, [isAuthReady]);

    // Debounce search - fetch templates after user stops typing
    useEffect(() => {
        if (!isAuthReady || !searchQuery) return;

        const timeoutId = setTimeout(() => {
            fetchTemplates(searchQuery);
        }, 500);

        return () => clearTimeout(timeoutId);
    }, [searchQuery, isAuthReady, fetchTemplates]);

    // Auto-complete onboarding for viewers and skip tutorial
    useEffect(() => {
        if (!onboardingAuthReady || isUserLoading) return;
        if (viewerCheckDoneRef.current) return;
        if (workspaces.length === 0) return;

        if (workspaces[0]?.role === 'VIEWER') {
            viewerCheckDoneRef.current = true;
            setIsCompleting(true);
            setError(null);

            const onboardingAnswers = getOnboardingAnswersFromStorage();
            completeOnboarding(onboardingAnswers)
                .then(() => {
                    dispatch(updateUserOptimistically({ isOnboarded: true }));
                    router.push('/');
                })
                .catch((err) => {
                    console.error('Failed to auto-complete onboarding for viewer:', err);
                    setError(err instanceof Error ? err.message : 'Failed to complete onboarding. Please try again.');
                    setIsCompleting(false);
                    viewerCheckDoneRef.current = false;
                });
        }
    }, [onboardingAuthReady, isUserLoading, workspaces, completeOnboarding, dispatch, router]);

    // Handle skip to desktop
    // Finishes onboarding, then goes to `to` (Skip goes home; the empty state opens a new workbook).
    const handleSkipToDesktop = async (to = '/') => {
        if (!onboardingAuthReady) {
            setError('Authentication is still initializing. Please wait a moment and try again.');
            return;
        }

        setIsCompleting(true);
        setError(null);

        try {
            const onboardingAnswers = getOnboardingAnswersFromStorage();
            await completeOnboarding(onboardingAnswers);
            dispatch(updateUserOptimistically({ isOnboarded: true }));
            await new Promise((resolve) => setTimeout(resolve, 100));
            router.push(to);
        } catch (err) {
            console.error('Failed to complete onboarding:', err);
            setError(err instanceof Error ? err.message : 'Failed to skip to desktop. Please try again.');
            setIsCompleting(false);
        }
    };

    const NoTemplates = ({ message = "No templates found" }: { message?: string }) => (
        <div className="text-center py-16">
            <div className="inline-flex items-center justify-center w-20 h-20 rounded-full bg-muted mb-6">
                <FileText className="w-10 h-10 text-muted-foreground" />
            </div>
            <h3 className="text-lg font-semibold text-foreground mb-2">{message}</h3>
            {searchQuery ? (
                <p className="text-sm text-muted-foreground">Try adjusting your search terms or browse all templates</p>
            ) : (
                <>
                    <p className="mx-auto mb-6 max-w-md text-sm text-muted-foreground">
                        No guided templates are published yet. Start your own workbook instead: add leads, then add enrichment columns to fill in emails, phones and company data.
                    </p>
                    <div className="flex flex-wrap justify-center gap-3">
                        <Button type="button" onClick={() => handleSkipToDesktop('/workbooks?new=1')}>
                            Start a blank workbook
                        </Button>
                        <Button type="button" variant="outline" onClick={() => handleSkipToDesktop('/workbooks?new=1&import=1')}>
                            Import a CSV
                        </Button>
                    </div>
                </>
            )}
        </div>
    );

    if (isCompleting) {
        return (
            <div className="fixed inset-0 z-50 flex items-center justify-center bg-background">
                <div className="flex items-center justify-center gap-2 text-sm text-muted-foreground">
                    <Loader2 className="h-4 w-4 animate-spin" />
                    <span>Finishing onboarding...</span>
                </div>
            </div>
        );
    }

    return (
        <>
        <style>{`
            #main-content {
                width: 100% !important;
                max-width: none !important;
                margin: 0 !important;
                padding: 0 !important;
            }
        `}</style>
        <div className="relative flex flex-col min-h-screen w-full bg-background overflow-hidden font-sans">
            {/* Dot Grid Pattern Background */}
            <div
                className="fixed inset-0 pointer-events-none opacity-30"
                style={{
                    backgroundImage: 'radial-gradient(circle, var(--border) 1px, transparent 1px)',
                    backgroundSize: '24px 24px',
                }}
            />

            {/* Gradient Backgrounds */}
            <div className="absolute top-0 left-0 h-[500px] w-[500px] bg-gradient-to-br from-accent/50 via-accent/30 to-transparent pointer-events-none" />
            <div className="absolute bottom-0 right-0 h-[400px] w-[400px] bg-gradient-to-tl from-accent/30 via-transparent to-transparent pointer-events-none" />

            {/* Header */}
            <header className="relative z-20 flex items-center justify-between px-6 py-4 bg-background/95 backdrop-blur-sm border-b border-muted">
                <div className="flex items-center">
                    <Image src="/texau_v3_logo.png" alt="TexAu" width={100} height={32} priority className="h-8 w-auto" />
                </div>
                <div className="flex items-center gap-3">
                    <Button
                        variant="outline"
                        size="sm"
                        onClick={() => handleSkipToDesktop()}
                        disabled={isCompleting}
                        className="border-border transition-all duration-200 disabled:opacity-50 disabled:cursor-not-allowed"
                    >
                        {isCompleting ? (
                            <>
                                <Loader2 className="w-4 h-4 mr-2 animate-spin" />
                                Skipping...
                            </>
                        ) : (
                            <>
                                <SkipForward className="w-4 h-4 mr-2" />
                                Continue to Workbooks
                            </>
                        )}
                    </Button>
                    <UserProfileMenu sidebarOpen={false} />
                </div>
            </header>

            <div className="relative flex-1 overflow-y-auto w-full">
                <div className="w-full max-w-[1400px] mx-auto px-6 md:px-12 py-12">
                    {/* Hero Section */}
                    <div className="mb-12">
                        <h1 className="text-4xl md:text-5xl font-bold text-foreground text-center mb-4 leading-tight">
                            Choose Your First Template
                        </h1>

                        {introduction && (
                            <div className="max-w-3xl mx-auto mb-8">
                                <p className="text-lg text-muted-foreground leading-relaxed text-center">
                                    {introduction}
                                </p>
                            </div>
                        )}

                        {(roleLabel || goalLabel) && (
                            <div className="flex items-center justify-center gap-3 flex-wrap">
                                {roleLabel && (
                                    <Badge
                                        variant="outline"
                                        className="bg-accent border-primary/24 text-primary px-4 py-1.5 text-sm font-medium shadow-sm"
                                    >
                                        <Sparkles className="w-3.5 h-3.5 mr-1.5" />
                                        {roleLabel}
                                    </Badge>
                                )}
                                {goalLabel && (
                                    <Badge
                                        variant="outline"
                                        className="bg-accent border-primary/24 text-primary px-4 py-1.5 text-sm font-medium shadow-sm"
                                    >
                                        {goalLabel}
                                    </Badge>
                                )}
                            </div>
                        )}
                    </div>

                    {/* Error Message */}
                    {error && (
                        <div className="mb-8 p-4 bg-destructive/10 border-2 border-destructive/24 rounded-xl text-sm text-destructive shadow-sm max-w-3xl mx-auto">
                            <div className="flex items-start gap-3">
                                <svg className="w-5 h-5 text-destructive shrink-0 mt-0.5" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                                    <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M12 8v4m0 4h.01M21 12a9 9 0 11-18 0 9 9 0 0118 0z" />
                                </svg>
                                <div className="flex-1">
                                    <p className="font-semibold mb-1">Error</p>
                                    <p>{error}</p>
                                </div>
                            </div>
                        </div>
                    )}

                    {/* Templates Grid */}
                    {loading ? (
                        <div className="flex items-center justify-center py-20">
                            <div className="flex flex-col items-center gap-4">
                                <Loader2 className="w-10 h-10 animate-spin text-primary" />
                                <p className="text-sm text-muted-foreground">Loading templates...</p>
                            </div>
                        </div>
                    ) : templates.length === 0 ? (
                        <NoTemplates message={searchQuery ? "No templates found matching your search" : "No templates available"} />
                    ) : (
                        <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
                            {templates.map((template) => (
                                <Card key={template.id} className='overflow-hidden transition-shadow hover:shadow-lg rounded-2xl'>
                                    <CardContent className="p-0">
                                        {/* Header: Badges only (no favorite icon) */}
                                        <div className='flex items-start justify-between gap-2 px-5 pt-5'>
                                            <div className='flex flex-wrap items-center gap-2'>
                                                {template.isSystemTemplate && (
                                                    <Badge variant="default" className="bg-primary/10 text-primary border-0 rounded-md px-3 py-1.5 text-sm font-medium">
                                                        Official
                                                    </Badge>
                                                )}
                                                {template.tags && template.tags.length > 0 && (
                                                    <>
                                                        {template.tags.slice(0, 2).map((tag, idx) => (
                                                            <Badge
                                                                key={idx}
                                                                variant="default"
                                                                className={getBadgeStyles(tag)?.className || "bg-success/10 text-success border-0 rounded-md px-3 py-1.5 text-sm font-medium"}
                                                            >
                                                                {toTitleCase(tag)}
                                                            </Badge>
                                                        ))}
                                                    </>
                                                )}
                                            </div>
                                        </div>

                                        {/* Content */}
                                        <div className="px-6 pt-5 pb-6">
                                            {/* Title */}
                                            <h3 className="mb-3 text-xl font-semibold text-foreground leading-[1.4] font-sans">
                                                {template.templateName}
                                            </h3>

                                            {/* Description */}
                                            <p className="mb-5 text-sm text-foreground leading-[1.6] line-clamp-3 font-sans">
                                                {template.description}
                                            </p>

                                            {/* Footer: Statistics and Button */}
                                            <div className="flex items-center justify-between gap-5">
                                                <div className="flex items-center gap-5 font-sans">
                                                    <div className="flex items-center gap-1.5 text-sm text-muted-foreground">
                                                        <Eye className='h-4 w-4 text-primary' />
                                                        <span>{formatNumber(template.usageCount)} uses</span>
                                                    </div>
                                                    <div className="flex items-center gap-1.5 text-sm text-muted-foreground">
                                                        <Zap className='h-4 w-4 text-primary' />
                                                        <span>{template.creditCostEstimate} credits</span>
                                                    </div>
                                                    {(template.metadata?.estimatedExecutionTime || template.creditCostEstimate) && (
                                                        <div className="flex items-center gap-1.5 text-sm text-muted-foreground">
                                                            <Clock className='h-4 w-4 text-primary' />
                                                            <span>{template.metadata?.estimatedExecutionTime || '2-4 mins'}</span>
                                                        </div>
                                                    )}
                                                </div>
                                                <Button
                                                    onClick={() => router.push(`/onboarding/tutorial/${template.id}`)}
                                                    size="sm"
                                                    className='h-auto px-5 py-2 text-sm font-semibold rounded-lg shadow-sm hover:shadow-[0_4px_12px_rgba(18,104,197,0.3)] hover:-translate-y-0.5 active:translate-y-0 transition-all font-sans'
                                                >
                                                    Preview
                                                </Button>
                                            </div>
                                        </div>
                                    </CardContent>
                                </Card>
                            ))}
                        </div>
                    )}
                </div>
            </div>
        </div>
        </>
    );
}
