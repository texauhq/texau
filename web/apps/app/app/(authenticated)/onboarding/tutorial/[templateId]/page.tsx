'use client';

import { useEffect, useState, useCallback } from 'react';
import { isHosted } from '@/lib/edition';
import { notFound, useParams, useRouter } from 'next/navigation';
import { useTemplateApi } from '@/services/useTemplateApi';
import { useActiveWorkspace } from '@/hooks/useActiveWorkspace';
import { Button } from '@repo/design-system/components/ui/button';
import { Loader2, Upload, Play, SkipForward, Check, ArrowRight, Lightbulb } from 'lucide-react';
import type { TableColumn, TableRowData, TemplatePreviewResponse } from '@/services/types';
import { TutorialTable } from './components/TutorialTable';
import { SuccessState } from './components/SuccessState';
import { useTableSimulation } from './hooks/useTableSimulation';
import { TexAuLogo } from '@repo/design-system/components/ui/TexAuLogo';
import { UserProfileMenu } from '../../../components/UserProfileMenu';
import { useOnboardingApi } from '@/services/onboardingApi';
import { updateUserOptimistically } from '@/store/slices/userSlice';
import { useDispatch } from 'react-redux';
import type { AppDispatch } from '@/store';
import { getOnboardingAnswersFromStorage } from './onboardingAnswersStorage';

export default function TutorialTablePage() {
    if (!isHosted()) {
        notFound();
    }
    return <TutorialTableContent />;
}

function TutorialTableContent() {
    const params = useParams();
    const router = useRouter();
    const templateId = params.templateId as string;
    const { getTemplatePreview, cloneTemplate, isAuthReady: templateAuthReady } = useTemplateApi();
    const activeWorkspace = useActiveWorkspace();
    const dispatch = useDispatch<AppDispatch>();
    const { completeOnboarding, isAuthReady: onboardingAuthReady } = useOnboardingApi();

    const [loading, setLoading] = useState(true);
    const [error, setError] = useState<string | null>(null);
    const [tableId, setTableId] = useState<string | null>(null);
    const [columns, setColumns] = useState<TableColumn[]>([]);
    const [data, setData] = useState<TableRowData[]>([]);
    const [previewData, setPreviewData] = useState<TableRowData[]>([]); // Store full preview data
    const [templateName, setTemplateName] = useState<string>('');
    const [showSuccess, setShowSuccess] = useState(false);
    const [isImportModalOpen, setIsImportModalOpen] = useState(false);
    const [isCompleting, setIsCompleting] = useState(false);
    const [isCloningRecurringWorkflow, setIsCloningRecurringWorkflow] = useState(false);
    const [scrollToColumnId, setScrollToColumnId] = useState<string | null>(null);

    const isAuthReady = templateAuthReady;
    const workspaceId = activeWorkspace?.id || '';

    // Transform preview data to TableRowData format (full data with all columns)
    const transformPreviewData = useCallback((previewData: TemplatePreviewResponse['tableData']['data'], columns: TableColumn[]): TableRowData[] => {
        return previewData.map((row: any) => {
            const transformedRow: TableRowData = {
                id: row.id,
                tableId: row.tableId,
                createdAt: row.createdAt,
                updatedAt: row.updatedAt,
            };

            // Transform cell data from preview format to TableRowData format
            Object.keys(row).forEach((key) => {
                if (['id', 'tableId', 'createdAt', 'updatedAt'].includes(key)) {
                    return;
                }

                const cellData = row[key];
                if (cellData && typeof cellData === 'object' && 'value' in cellData) {
                    transformedRow[key] = {
                        value: cellData.value,
                        status: cellData.status || 'idle',
                        userErrorMessage: cellData.userErrorMessage || null,
                    };
                } else {
                    transformedRow[key] = cellData;
                }
            });

            return transformedRow;
        });
    }, []);

    // Transform data: pre-fill only input_* columns, simulate the rest
    const transformInitialData = useCallback((fullData: TableRowData[], columns: TableColumn[]): TableRowData[] => {
        const inputColumnIds = new Set(
            columns
                .filter((col) => (col.columnName ?? col.name ?? '').startsWith('input_'))
                .map((col) => col.id)
        );

        return fullData.map((row) => {
            const initialRow: TableRowData = {
                id: row.id,
                tableId: row.tableId,
                createdAt: row.createdAt,
                updatedAt: row.updatedAt,
            };

            // Copy all cell data
            Object.keys(row).forEach((key) => {
                if (['id', 'tableId', 'createdAt', 'updatedAt'].includes(key)) {
                    return;
                }

                const isInputColumn = inputColumnIds.has(key);
                const cellData = row[key];

                if (isInputColumn) {
                    // input_* columns: show value with "completed" status
                    if (cellData && typeof cellData === 'object' && 'value' in cellData) {
                        initialRow[key] = {
                            value: cellData.value,
                            status: 'completed',
                            userErrorMessage: null,
                        };
                    } else {
                        initialRow[key] = cellData;
                    }
                } else {
                    // All other columns: show empty with "idle" status (to be simulated)
                    initialRow[key] = {
                        value: null,
                        status: 'idle',
                        userErrorMessage: null,
                    };
                }
            });

            return initialRow;
        });
    }, []);

    // Fetch template preview (no cloning needed for simulation)
    useEffect(() => {
        if (!isAuthReady || !templateId) return;

        const initializeTable = async () => {
            setLoading(true);
            setError(null);

            try {
                // Add delay to show loading screen for better UX
                await new Promise(resolve => setTimeout(resolve, 2000));

                // Fetch template preview
                const preview = await getTemplatePreview(templateId);

                if (!preview.columns || preview.columns.length === 0) {
                    throw new Error('Template preview has no columns');
                }

                if (!preview.tableData || !preview.tableData.data || preview.tableData.data.length === 0) {
                    throw new Error('Template preview has no data');
                }

                setColumns(preview.columns);
                // Use first column's display name or a default
                const firstColumn = preview.columns[0];
                setTemplateName(firstColumn?.displayName || 'Enriched LinkedIn Profiles');

                // Transform full preview data (all columns filled)
                const fullPreviewData = transformPreviewData(preview.tableData.data, preview.columns);
                setPreviewData(fullPreviewData);

                // Transform to initial data (only static columns filled, processor columns empty)
                const initialData = transformInitialData(fullPreviewData, preview.columns);
                setData(initialData);

                // Generate placeholder tableId for simulation (components may need it but won't make real API calls)
                setTableId(`tutorial-simulation-${templateId}`);
            } catch (err) {
                console.error('Failed to initialize table:', err);
                setError(err instanceof Error ? err.message : 'Failed to load template');
            } finally {
                setLoading(false);
            }
        };

        initializeTable();
    }, [isAuthReady, templateId, transformPreviewData, transformInitialData]);


    // Handle cell update (simulated - no API call)
    const handleCellUpdate = useCallback(async (rowId: string, columnId: string, value: any) => {
        setData(prevData => {
            const index = prevData.findIndex(row => row.id === rowId);
            if (index !== -1) {
                const newData = [...prevData];
                const updatedRow = { ...newData[index] };

                // Update the cell value
                const currentCell = updatedRow[columnId];
                if (currentCell && typeof currentCell === 'object' && 'status' in currentCell) {
                    updatedRow[columnId] = {
                        ...currentCell,
                        value: value,
                    };
                } else {
                    updatedRow[columnId] = value;
                }

                newData[index] = updatedRow;
                return newData;
            }
            return prevData;
        });
    }, []);

    // Handle row update
    const handleRowUpdate = useCallback((updatedRow: TableRowData) => {
        setData(prevData => {
            const index = prevData.findIndex(row => row.id === updatedRow.id);
            if (index !== -1) {
                const newData = [...prevData];
                newData[index] = updatedRow;
                return newData;
            }
            return prevData;
        });
    }, []);

    // Handle import complete (simulated - just close modal)
    const handleImportComplete = useCallback(async (_importRequest?: any) => {
        setIsImportModalOpen(false);
        // In simulation, we just close the modal
        // Could optionally add mock rows here if needed
    }, []);

    // Simulation hook
    const { isSimulating, startSimulation, stopSimulation } = useTableSimulation({
        columns,
        currentData: data,
        previewData,
        onDataUpdate: (updatedData) => {
            setData(updatedData);
        },
        onComplete: () => {
            setShowSuccess(true);
        },
        onColumnActivated: (columnId) => {
            setScrollToColumnId(columnId);
        },
    });

    // Check if there are non-input columns to simulate (static + processor)
    const hasSimulableColumns = columns.some(
        (col) => !(col.columnName ?? col.name ?? '').startsWith('input_')
    );

    // Handle run table (start simulation)
    const handleRunTable = useCallback(() => {
        if (data.length === 0 || isSimulating || !hasSimulableColumns) return;
        setError(null);
        startSimulation();
    }, [data.length, isSimulating, hasSimulableColumns, startSimulation]);

    // Handle skip - complete onboarding and navigate to workbooks
    const handleSkip = useCallback(async () => {
        if (!onboardingAuthReady) {
            setError('Please wait for authentication to be ready.');
            return;
        }

        setIsCompleting(true);
        setError(null);

        try {
            const onboardingAnswers = getOnboardingAnswersFromStorage();

            // Complete onboarding via API
            await completeOnboarding(onboardingAnswers);

            // Update Redux state
            dispatch(updateUserOptimistically({ isOnboarded: true }));

            // Wait briefly for state to update
            await new Promise((resolve) => setTimeout(resolve, 100));

            // Navigate to workbooks through the authenticated root redirect.
            router.push('/');
        } catch (err) {
            console.error('Failed to complete onboarding:', err);
            setError(err instanceof Error ? err.message : 'Failed to skip. Please try again.');
            setIsCompleting(false);
        }
    }, [onboardingAuthReady, completeOnboarding, dispatch, router]);

    const handleTurnIntoRecurringWorkflow = useCallback(async () => {
        if (!templateId) return;

        if (!workspaceId) {
            setError('Please select a workspace to continue.');
            return;
        }

        if (!onboardingAuthReady) {
            setError('Please wait for authentication to be ready.');
            return;
        }

        if (!templateAuthReady) {
            setError('Please wait for authentication to be ready.');
            return;
        }

        setIsCloningRecurringWorkflow(true);
        setError(null);

        try {
            const onboardingAnswers = getOnboardingAnswersFromStorage();

            // Mark onboarding complete and persist questionnaire answers
            await completeOnboarding(onboardingAnswers);

            // Keep AuthGuard in sync immediately after backend completion.
            dispatch(updateUserOptimistically({ isOnboarded: true }));

            // Briefly wait so Redux state propagates before navigation.
            await new Promise((resolve) => setTimeout(resolve, 100));

            const cloneData = { workspaceId };
            const response = await cloneTemplate(templateId, cloneData);
            router.push(`/workbooks/open/${response.table_instance_id}`);
        } catch (err) {
            console.error('Failed to clone template:', err);
            const errorMessage =
                err instanceof Error ? err.message : 'Failed to clone template';
            setError(errorMessage);
        } finally {
            setIsCloningRecurringWorkflow(false);
        }
    }, [
        templateId,
        workspaceId,
        onboardingAuthReady,
        templateAuthReady,
        completeOnboarding,
        cloneTemplate,
        dispatch,
        router,
    ]);

    if (loading) {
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
                <div className="fixed inset-0 flex flex-col w-full h-screen bg-background overflow-hidden">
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

                    {/* Header with Logo */}
                    <header className="relative z-20 flex items-center justify-between px-8 py-4 bg-background/95 backdrop-blur-sm border-b border-muted w-full">
                        <div className="flex items-center">
                            <TexAuLogo size="sm" />
                        </div>
                    </header>

                    <div className="relative flex-1 flex items-center justify-center w-full">
                        <div className="flex flex-col items-center gap-6">
                            <div className="relative">
                                <div className="absolute inset-0 bg-accent rounded-full blur-xl opacity-50 animate-pulse" />
                                <Loader2 className="relative w-8 h-8 animate-spin text-primary" />
                            </div>
                            <div className="text-center space-y-2">
                                <p className="text-lg font-semibold text-foreground">
                                    Loading template...
                                </p>
                                <p className="text-sm text-muted-foreground">
                                    Preparing your automation
                                </p>
                            </div>
                        </div>


                    </div>
                </div>
            </>
        );
    }

    if (error) {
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
                <div className="relative flex flex-col min-h-screen w-full bg-background overflow-hidden">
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

                    {/* Header with Logo */}
                    <header className="relative z-20 flex items-center justify-between px-6 py-4 bg-background/95 backdrop-blur-sm border-b border-muted">
                        <div className="flex items-center">
                            <TexAuLogo />
                        </div>
                        <div className="flex items-center">
                            <UserProfileMenu sidebarOpen={false} />
                        </div>
                    </header>

                    <div className="relative flex-1 flex items-center justify-center">
                        <div className="w-full">
                            <div className="bg-card rounded-xl border-2 border-destructive/24 shadow-lg p-8 text-center max-w-md mx-auto">
                                <div className="inline-flex items-center justify-center w-16 h-16 rounded-full bg-destructive/10 mb-4">
                                    <svg className="w-8 h-8 text-destructive" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                                        <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M12 8v4m0 4h.01M21 12a9 9 0 11-18 0 9 9 0 0118 0z" />
                                    </svg>
                                </div>
                            </div>
                        </div>
                    </div>
                </div>
            </>
        );
    }

    // Don't render table if columns or data are not ready
    if (columns.length === 0 || data.length === 0) {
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
                <div className="relative flex flex-col min-h-screen w-full bg-background overflow-hidden">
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

                    {/* Header with Logo, Skip Button, and User Button */}
                    <header className="relative z-20 flex items-center justify-between px-4 py-3 bg-background/95 backdrop-blur-sm border-b border-muted">
                        <div className="flex items-center">
                            <TexAuLogo />
                        </div>
                        <div className="flex items-center gap-3">
                            <Button
                                variant="outline"
                                size="sm"
                                onClick={() => router.push('/')}
                                className="border-border transition-all duration-200"
                            >
                                <SkipForward className="w-4 h-4 mr-2" />
                                Skip
                            </Button>
                            <UserProfileMenu sidebarOpen={false} />
                        </div>
                    </header>
                    <div className="relative flex-1 flex items-center justify-center">
                        <div className="flex flex-col items-center gap-6">
                            <div className="relative">
                                <div className="absolute inset-0 bg-accent rounded-full blur-xl opacity-50 animate-pulse" />
                                <Loader2 className="relative w-8 h-8 animate-spin text-primary" />
                            </div>
                        </div>
                        <div className="relative flex-1 flex items-center justify-center">
                            <div className="flex flex-col items-center gap-6">
                                <div className="relative">
                                    <div className="absolute inset-0 bg-accent rounded-full blur-xl opacity-50 animate-pulse" />
                                    <Loader2 className="relative w-8 h-8 animate-spin text-primary" />
                                </div>
                                <div className="text-center space-y-2">
                                    <p className="text-lg font-semibold text-foreground">
                                        {columns.length === 0 ? 'Loading columns...' : 'Loading data...'}
                                    </p>
                                    <p className="text-sm text-muted-foreground">
                                        Columns: {columns.length}, Data rows: {data.length}
                                    </p>
                                </div>
                            </div>
                        </div>
                    </div>
                </div>
            </>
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
            <div className="relative flex flex-col min-h-screen w-full bg-muted overflow-hidden">
                {/* Header with Logo, Skip Button, Run Button, and User Button */}
                <header className="relative z-20 flex items-center justify-between px-0 py-3 bg-background border-b border-border shrink-0 shadow-sm w-full">
                    <div className="flex items-center gap-4 px-4">
                        <TexAuLogo size="sm" />
                    </div>
                    <div className="absolute left-1/2 transform -translate-x-1/2">
                        <h1 className="text-2xl font-bold text-foreground">Let's set up your first workflow</h1>
                        {isSimulating && (
                            <p className="text-xs text-primary mt-0.5 font-medium text-center">Running simulation...</p>
                        )}
                    </div>
                    <div className="flex items-center gap-3 px-4">
                        <Button
                            variant="outline"
                            size="sm"
                            onClick={handleSkip}
                            disabled={isSimulating || isCompleting}
                            className="border-border transition-all duration-200 disabled:opacity-50 disabled:cursor-not-allowed"
                        >
                            {isCompleting ? (
                                <>
                                    <Loader2 className="w-4 h-4 mr-2 animate-spin" />
                                    Completing...
                                </>
                            ) : (
                                <>
                                    {showSuccess ? <Check className="w-4 h-4 mr-2" /> : <SkipForward className="w-4 h-4 mr-2" />}
                                    {showSuccess ? 'Finish onboarding' : 'Skip'}
                                </>
                            )}
                        </Button>
                        {!showSuccess ? (
                            <Button
                                onClick={handleRunTable}
                                disabled={!tableId || isSimulating || data.length === 0 || showSuccess || !hasSimulableColumns}
                                size="sm"
                                className="shadow-sm hover:shadow-md transition-all duration-200 disabled:opacity-50 disabled:cursor-not-allowed hover:scale-105 active:scale-95"
                            >
                                {isSimulating ? (
                                    <>
                                        <Loader2 className="w-4 h-4 mr-2 animate-spin" />
                                        Running...
                                    </>
                                ) : (
                                    <>
                                        <Play className="w-4 h-4 mr-2" />
                                        Run
                                    </>
                                )}
                            </Button>
                        ) : (
                            <Button
                                onClick={handleTurnIntoRecurringWorkflow}
                                disabled={isCloningRecurringWorkflow || isSimulating || isCompleting}
                                size="sm"
                                className="shadow-sm hover:shadow-md transition-all duration-200 disabled:opacity-50 disabled:cursor-not-allowed hover:scale-105 active:scale-95"
                            >
                                {isCloningRecurringWorkflow ? (
                                    <>
                                        <Loader2 className="w-4 h-4 mr-2 animate-spin" />
                                        Cloning...
                                    </>
                                ) : (
                                    <>
                                        <ArrowRight className="w-4 h-4 mr-2" />
                                        Continue with this table
                                    </>
                                )}
                            </Button>
                        )}
                        {/* NOTE: removed an extra closing Button tag */}
                        <UserProfileMenu sidebarOpen={false} />
                    </div>
                </header>

                {error && (
                    <div className="relative mx-8 mt-6 p-4 bg-destructive/10 border-2 border-destructive/24 rounded-xl text-sm text-destructive shrink-0 shadow-sm">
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

                <div className="relative flex-1 min-h-0 overflow-y-auto w-full bg-muted">
                    <div className="w-full max-w-[1800px] mx-auto px-6 md:px-12 lg:px-36 py-6 space-y-6">
                        {showSuccess && (
                            <div className="flex gap-6 animate-in slide-in-from-top-4 fade-in duration-500">
                                {/* Success State - Left Side */}
                                <div className="flex-1">
                                    <SuccessState rowCount={data.length} tableName={templateName} />
                                </div>

                                {/* Next Steps Section - Right Side */}
                                <div className="w-80 shrink-0">
                                    <div className="bg-gradient-to-br from-accent to-accent border border-primary/24 rounded-2xl p-6 shadow-sm animate-in slide-in-from-right-4 fade-in duration-500 delay-150 h-full">
                                        <h3 className="text-base font-semibold text-foreground mb-4">Next steps:</h3>
                                        <div className="space-y-3">
                                            <div className="flex items-start gap-3 group">
                                                <div className="mt-0.5">
                                                    <Check className="w-4 h-4 text-success" />
                                                </div>
                                                <span className="text-sm text-foreground leading-relaxed">Create your first table</span>
                                            </div>
                                            <div className="flex items-start gap-3 group">
                                                <div className="mt-0.5">
                                                    <Check className="w-4 h-4 text-success" />
                                                </div>
                                                <span className="text-sm text-foreground leading-relaxed">Enrich your List</span>
                                            </div>
                                            <div className="flex items-start gap-3 group">
                                                <div className="mt-0.5">
                                                    <ArrowRight className="w-4 h-4 text-primary transition-transform group-hover:translate-x-1" />
                                                </div>
                                                <button
                                                    onClick={handleTurnIntoRecurringWorkflow}
                                                    disabled={isCloningRecurringWorkflow}
                                                    className="text-sm text-primary hover:text-primary/80 text-left leading-relaxed transition-colors font-medium"
                                                >
                                                    {isCloningRecurringWorkflow ? (
                                                        <span className="inline-flex items-center gap-2">
                                                            <Loader2 className="w-4 h-4 animate-spin" />
                                                            Cloning...
                                                        </span>
                                                    ) : (
                                                        'Turn this into a recurring workflow'
                                                    )}
                                                </button>
                                            </div>
                                        </div>
                                    </div>
                                </div>
                            </div>
                        )}

                        {/* Table Container */}
                        <div className="bg-background rounded-2xl shadow-sm overflow-hidden" style={{ height: 'calc(100vh - 140px)', minHeight: '600px' }}>
                            {tableId && (
                                <TutorialTable
                                    columns={columns}
                                    tableId={tableId}
                                    data={data}
                                    onCellUpdate={handleCellUpdate}
                                    onRowUpdate={handleRowUpdate}
                                    onImportComplete={handleImportComplete}
                                    workspaceId={workspaceId}
                                    isImportModalOpen={isImportModalOpen}
                                    onImportModalOpenChange={setIsImportModalOpen}
                                    isSimulating={isSimulating}
                                    scrollToColumnId={scrollToColumnId}
                                />
                            )}
                        </div>

                        {/* Lightbulb Tip Section - Bottom */}
                        {showSuccess && (
                            <div className="flex items-start gap-3 pt-4 border-t border-dashed border-border animate-in slide-in-from-bottom-4 fade-in duration-500 delay-300">
                                <Lightbulb className="w-5 h-5 text-warning shrink-0 mt-0.5" />
                                <p className="text-sm text-muted-foreground leading-relaxed">
                                    TexAu manages all data providers, limits & waterfall logic for you
                                </p>
                            </div>
                        )}
                    </div>
                </div>
            </div>
        </>
    );
}
