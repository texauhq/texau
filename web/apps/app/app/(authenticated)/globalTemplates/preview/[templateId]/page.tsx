'use client';

import { useBillingEnabled } from "@/providers/CapabilitiesProvider";
import { useHeader } from "@/app/(authenticated)/components/HeaderContext";
import type { TableColumn, TableRowData, Template, TemplatePreviewResponse } from '@/services/types';
import { useTemplateApi } from '@/services/useTemplateApi';
import { selectActiveWorkspace } from '@/store/selectors';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@repo/design-system/components/ui/tabs';
import dynamic from 'next/dynamic';
import type { AGDataTable } from '@/app/(authenticated)/workbooks/[workbookId]/[tableId]/components/TableTabs/AGDataTable';
import { Button } from '@repo/design-system/components/ui/button';
import { ArrowLeft, ArrowRight, Coins, Eye } from 'lucide-react';
import { Loader2 } from 'lucide-react';
import { useParams, useRouter } from 'next/navigation';
import { type ComponentRef, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useSelector } from 'react-redux';
import { PreviewTable } from './components/PreviewTable';

const WorkflowMap = dynamic(
    () => import('@/components/workflow-map/WorkflowMap').then(mod => mod.WorkflowMap),
    { ssr: false },
);

const transformPreviewData = (
    previewData: TemplatePreviewResponse['tableData']['data'],
    _columns: TableColumn[],
): TableRowData[] => {
    return previewData.map((row: any) => {
        const transformedRow: TableRowData = {
            id: row.id,
            tableId: row.tableId,
            createdAt: row.createdAt,
            updatedAt: row.updatedAt,
        };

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
};

function TemplatePreviewPage() {
    const params = useParams();
    const router = useRouter();
    const billing = useBillingEnabled();
    const templateId = params.templateId as string;
    const { getTemplatePreview, getTemplate, cloneTemplate, isAuthReady } = useTemplateApi();
    const activeWorkspace = useSelector(selectActiveWorkspace);

    const [template, setTemplate] = useState<Template | null>(null);
    const [templatePreview, setTemplatePreview] = useState<TemplatePreviewResponse | null>(null);
    const [loading, setLoading] = useState(true);
    const [cloning, setCloning] = useState(false);
    const [error, setError] = useState<string | null>(null);
    const { setCustomHeader } = useHeader();
    const [view, setView] = useState('table');
    const gridRef = useRef<ComponentRef<typeof AGDataTable>>(null);
    const tableTab = useRef<HTMLButtonElement>(null);

    function showTable(columnId?: string) {
        setView('table');
        requestAnimationFrame(() => {
            const api = gridRef.current?.api;
            if (columnId && api && !api.isDestroyed() && api.getColumn(columnId)) {
                api.ensureColumnVisible(columnId, 'middle');
                api.setFocusedHeader(columnId);
            } else {
                tableTab.current?.focus();
            }
        });
    }

    useEffect(() => {
        if (!isAuthReady || !templateId) return;

        const fetchTemplate = async () => {
            setLoading(true);
            setError(null);
            try {
                const [templateResponse, templatePreview] = await Promise.all([getTemplate(templateId), getTemplatePreview(templateId)]);
                setTemplate(templateResponse);
                setTemplatePreview(templatePreview);
            } catch (err) {
                console.error('Failed to fetch template:', err);
                setError(err instanceof Error ? err.message : 'Failed to load template');
            } finally {
                setLoading(false);
            }
        };

        fetchTemplate();
    }, [isAuthReady, templateId]);

    // Update header when template data changes
    useEffect(() => {
        const customHeader = (
            <header className='sticky top-0 z-30 flex h-16 w-full items-center justify-between border-b border-l bg-background px-4'>
                <div className="flex items-center gap-4">
                    <Button
                        variant="ghost"
                        aria-label="Back to templates"
                        size="icon"
                        onClick={() => router.push('/globalTemplates')}
                        className="h-8 w-8"
                    >
                        <ArrowLeft className="h-4 w-4" />
                    </Button>
                    <div>
                        <h1
                            className='font-semibold text-foreground text-xl font-sans'
                        >
                            {template?.templateName || 'Template Preview'}
                        </h1>
                        <div className='mt-1 flex items-center gap-4 text-muted-foreground text-sm'>
                            {/* <div className="flex items-center gap-1">
                                <Star className='h-4 w-4 fill-warning text-warning' />
                                <span className="font-sans">5.0</span>
                            </div> */}
                            <div className="flex items-center gap-1">
                                <Eye className='h-4 w-4' />
                                <span className="font-sans">{formatNumber(template?.usageCount)} uses</span>
                            </div>
                            {billing && (
                                <div className="flex items-center gap-1">
                                    <Coins className='h-4 w-4 text-success text-semibold' />
                                    <span className="font-sans">{template?.creditCostEstimate ? `${template.creditCostEstimate} credits` : 'N/A'}</span>
                                </div>
                            )}
                            {/* <div className="flex items-center gap-1">
                                <Clock className='h-4 w-4' />
                                <span className="font-sans">2-4 mins</span>
                            </div> */}
                        </div>
                    </div>
                </div>
            </header>
        );
        setCustomHeader(customHeader);

        return () => {
            setCustomHeader(null);
        };
    }, [template, setCustomHeader]);

    const formatNumber = (num: number | null | undefined) => {
        if (num === null || num === undefined) return '0';
        if (num >= 1000) {
            return `${(num / 1000).toFixed(1)}k`;
        }
        return num.toString();
    };

    const handleUseTemplate = useCallback(async () => {
        if (!template || !activeWorkspace?.id) {
            setError('Template not found. Cannot clone template.');
            return;
        }

        setCloning(true);
        setError(null);
        try {
            const cloneData = {
                workspaceId: activeWorkspace.id,
                // name: template.templateName,
                // description: template.description
            };
            const response = await cloneTemplate(templateId, cloneData);
            router.push(`/workbooks/open/${response.table_instance_id}`);
        } catch (err: unknown) {
            const apiError = err as { code?: string; status?: number; message?: string };
            const errorMessage = apiError?.message || (err instanceof Error ? err.message : 'Failed to clone template');
            console.error('Failed to clone template:', errorMessage);
            setError(errorMessage);
            setCloning(false);
        }
    }, [template, activeWorkspace, templateId, cloneTemplate, router]);

    const previewRows: TableRowData[] = useMemo(() => {
        if (!templatePreview?.tableData?.data?.length) {
            return [];
        }
        return transformPreviewData(templatePreview.tableData.data, templatePreview.columns);
    }, [templatePreview]);

    const previewTableId = templatePreview?.columns[0]?.tableInstanceId || previewRows[0]?.tableId || templateId;

    const totalPreviewRows = templatePreview?.tableData?.pagination?.total ?? previewRows.length;

    if (loading) {
        return (
            <div className='flex h-full items-center justify-center'>
                <Loader2 className='h-8 w-8 animate-spin text-muted-foreground' />
            </div>
        );
    }


    return (
        <div className='flex h-full flex-col bg-background'>
            {/* Error Message */}
            {error && (
                <div className='mx-4 mt-4 rounded-md border border-destructive/20 bg-destructive/10 p-3 text-destructive text-sm'>
                    {error}
                </div>
            )}

            {/* Template Not Found Warning */}
            {!template && !loading && (
                <div className='mx-4 mt-4 rounded-md border border-primary/24 bg-muted p-3 text-sm text-foreground'>
                    <p className="font-medium">Template not found</p>
                    <p className='mt-1 text-xs'>Return to Templates to choose another template.</p>
                </div>
            )}

            <div className="min-h-0 flex-1 overflow-y-auto p-3 sm:p-6">
                <div className='flex h-full min-h-[420px] flex-col gap-4'>
                    {/* Preview banner */}
                    <div className='flex flex-wrap items-start justify-between gap-3 rounded-lg border border-border bg-muted px-4 py-3'>
                        <div className="flex items-start gap-2">
                            <div className="mt-[2px] flex h-5 w-5 items-center justify-center rounded-full bg-primary/10">
                                <Eye className='h-3 w-3 text-primary' />
                            </div>
                            <div>
                                <p
                                    className='text-sm font-medium text-foreground font-sans'
                                >
                                    Preview mode
                                </p>
                                <p
                                    className='mt-1 text-xs text-muted-foreground font-sans'
                                >
                                    Explore the table and workflow before you use this template.
                                </p>
                            </div>
                        </div>
                        <div className="flex flex-wrap items-center gap-3">
                            <span className="text-xs text-muted-foreground">
                                {totalPreviewRows > 0 ? `${totalPreviewRows} sample row${totalPreviewRows === 1 ? '' : 's'}` : 'No sample rows yet'}
                            </span>
                            <Button onClick={handleUseTemplate} disabled={cloning || !template || !activeWorkspace?.id}>
                                {cloning ? <><Loader2 className="size-4 animate-spin" />Creating table...</> :
                                    <>Use template<ArrowRight className="size-4" /></>}
                            </Button>
                        </div>
                    </div>

                    {templatePreview && (
                        <Tabs value={view} onValueChange={setView} className="min-h-0 flex-1 gap-0 overflow-hidden rounded-lg border">
                            <TabsList aria-label="Template view" variant="underline" className="shrink-0 gap-4 px-4">
                                <TabsTrigger value="workflow" disabled={!templatePreview.columns.length}>Workflow</TabsTrigger>
                                <TabsTrigger value="table" ref={tableTab}>Table</TabsTrigger>
                            </TabsList>
                            <TabsContent value="table" forceMount hidden={view !== 'table'} className="min-h-0">
                                <PreviewTable gridRef={gridRef} columns={templatePreview.columns} data={previewRows} />
                            </TabsContent>
                            <TabsContent value="workflow" className="min-h-0">
                                <WorkflowMap
                                    open={view === 'workflow'}
                                    tableId={previewTableId}
                                    columns={templatePreview.columns}
                                    isColumnVisible={() => true}
                                    onShowColumn={showTable}
                                    onClose={() => showTable()}
                                />
                            </TabsContent>
                        </Tabs>
                    )}
                </div>
            </div>
        </div>
    );
}

export default function TemplatePreviewRoute() {
    const { templateId } = useParams();
    return <TemplatePreviewPage key={String(templateId)} />;
}

