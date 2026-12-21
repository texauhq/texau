'use client';

import { useWorkbooksApi } from '@/services/workbooksApi';
import type { Workbook } from '@/services/types';
import { Badge } from '@repo/design-system/components/ui/badge';
import { Card } from '@repo/design-system/components/ui/card';
import { Skeleton } from '@repo/design-system/components/ui/skeleton';
import { cn } from '@repo/design-system/lib/utils';
import {
    AllCommunityModule,
    type ColDef,
    ModuleRegistry,
} from 'ag-grid-community';
import { AgGridReact } from 'ag-grid-react';
import '@repo/design-system/components/ui/AGDataGrid/ag-grid-theme.css';
import { texauGridTheme } from '@repo/design-system/components/ui/AGDataGrid/texauTheme';
import { ArrowRight, BookOpen, ExternalLink } from 'lucide-react';
import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { useCallback, useEffect, useMemo, useState } from 'react';

// Register AG Grid modules
ModuleRegistry.registerModules([AllCommunityModule]);

/**
 * Custom cell renderer for workbook name with link
 */
const WorkbookNameRenderer = (props: { data: Workbook }) => {
    const { data } = props;
    return (
        <Link
            href={`/workbooks/${data.id}`}
            className="group flex items-center gap-2 text-foreground transition-colors hover:text-primary"
        >
            <BookOpen className="h-4 w-4 text-muted-foreground group-hover:text-primary" strokeWidth={1.5} />
            <span className='truncate font-medium text-sm'>{data.name}</span>
        </Link>
    );
};

/**
 * Custom cell renderer for tables count badge
 */
const TablesCountRenderer = (props: { data: Workbook }) => {
    const { data } = props;
    return (
        <Badge variant="outline" className='px-2 py-0.5 text-xs border-border bg-muted text-foreground'>
            {data.tableCount || 0} tables
        </Badge>
    );
};

/**
 * Custom cell renderer for date
 */
const DateRenderer = (props: { value: string }) => {
    const { value } = props;
    if (!value) {
        return <span className='text-muted-foreground text-xs'>-</span>;
    }

    const date = new Date(value);
    const formattedDate = date.toLocaleDateString('en-US', {
        month: 'short',
        day: 'numeric',
        year: 'numeric',
    });

    return <span className='text-muted-foreground text-xs'>{formattedDate}</span>;
};

/**
 * Custom cell renderer for action buttons
 */
const ActionsRenderer = (props: { data: Workbook }) => {
    const { data } = props;
    return (
        <Link
            href={`/workbooks/${data.id}`}
            className='flex items-center justify-center gap-1 font-medium text-primary text-xs transition-colors hover:text-primary/80'
        >
            Open
            <ExternalLink className="h-3 w-3" strokeWidth={2} />
        </Link>
    );
};

/**
 * Skeleton loader for the Recent Workbooks section
 */
const RecentWorkbooksSkeleton = () => (
    <div className="flex flex-col gap-3">
        <div className="flex items-center justify-between">
            <Skeleton className="h-5 w-32" />
            <Skeleton className="h-4 w-16" />
        </div>
        <Card className="flex flex-col rounded-xl border border-border bg-card">
            <div className="space-y-3 p-4">
                {[...new Array(5)].map((_, i) => (
                    <div key={`skeleton-row-${i}`} className="flex items-center gap-4">
                        <Skeleton className="h-4 w-4" />
                        <Skeleton className="h-4 flex-1" />
                        <Skeleton className="h-4 w-20" />
                        <Skeleton className="h-4 w-16" />
                    </div>
                ))}
            </div>
        </Card>
    </div>
);

/**
 * Empty state for when no workbooks exist
 */
const EmptyState = () => (
    <div className="flex flex-col items-center justify-center gap-3 py-12">
        <div className="flex h-12 w-12 items-center justify-center rounded-full bg-muted">
            <BookOpen className="h-6 w-6 text-muted-foreground" strokeWidth={1.5} />
        </div>
        <div className="flex flex-col items-center gap-1">
            <h3 className='font-semibold text-foreground text-sm'>No workbooks yet</h3>
            <p className='text-center text-muted-foreground text-xs'>
                Create your first workbook to get started
            </p>
        </div>
    </div>
);

interface DashboardRecentTablesProps {
    maxWorkbooks?: number;
}

/**
 * Recent Workbooks Component with AG Grid
 * Displays the most recently created/updated workbooks in a compact grid format
 */
export const DashboardRecentTables = ({ maxWorkbooks = 5 }: DashboardRecentTablesProps) => {
    const router = useRouter();
    const { listWorkbooks, isAuthReady } = useWorkbooksApi();
    const [workbooks, setWorkbooks] = useState<Workbook[]>([]);
    const [isLoading, setIsLoading] = useState(true);
    const [error, setError] = useState<string | null>(null);

    // Fetch workbooks on mount
    useEffect(() => {
        const fetchWorkbooks = async () => {
            if (!isAuthReady) {
                return;
            }

            try {
                setIsLoading(true);
                setError(null);
                const response = await listWorkbooks({
                    page: 1,
                    limit: maxWorkbooks,
                });
                // Sort by updatedAt descending (most recently updated first)
                const sortedWorkbooks = [...response.data].sort(
                    (a, b) => new Date(b.updatedAt).getTime() - new Date(a.updatedAt).getTime()
                );
                setWorkbooks(sortedWorkbooks.slice(0, maxWorkbooks));
            } catch (_err) {
                setError('Failed to load workbooks');
            } finally {
                setIsLoading(false);
            }
        };

        fetchWorkbooks();
    }, [isAuthReady, listWorkbooks, maxWorkbooks]);

    const customTheme = useMemo(
        () => texauGridTheme.withParams({ headerBackgroundColor: 'var(--muted)' }),
        []
    );

    // Column definitions for the grid
    const columnDefs = useMemo<ColDef<Workbook>[]>(
        () => [
            {
                headerName: 'Workbook Name',
                field: 'name',
                flex: 2,
                minWidth: 200,
                cellRenderer: WorkbookNameRenderer,
                sortable: true,
                headerClass: 'ag-header-cell-center',
            },
            {
                headerName: 'Tables',
                field: 'tableCount',
                width: 110,
                cellRenderer: TablesCountRenderer,
                sortable: true,
                headerClass: 'ag-header-cell-center',
            },
            {
                headerName: 'Updated',
                field: 'updatedAt',
                width: 120,
                cellRenderer: DateRenderer,
                sortable: true,
                sort: 'desc',
                headerClass: 'ag-header-cell-center',
            },
            {
                headerName: '',
                field: 'id',
                width: 80,
                cellRenderer: ActionsRenderer,
                sortable: false,
                resizable: false,
            },
        ],
        []
    );

    // Default column definition
    const defaultColDef = useMemo<ColDef>(
        () => ({
            sortable: true,
            resizable: true,
        }),
        []
    );

    // Handle row click
    const handleRowClick = useCallback(
        (params: { data: Workbook }) => {
            if (params.data?.id) {
                router.push(`/workbooks/${params.data.id}`);
            }
        },
        [router]
    );

    // View all workbooks
    const handleViewAll = useCallback(() => {
        router.push('/workbooks');
    }, [router]);

    if (isLoading) {
        return <RecentWorkbooksSkeleton />;
    }

    const renderContent = () => {
        if (error) {
            return (
                <div className="flex items-center justify-center py-12">
                    <p className='text-destructive text-sm'>{error}</p>
                </div>
            );
        }

        if (workbooks.length === 0) {
            return <EmptyState />;
        }

        return (
            <div className="ag-texau-theme h-[250px] min-w-0">
                <AgGridReact
                    theme={customTheme}
                    columnDefs={columnDefs}
                    rowData={workbooks}
                    defaultColDef={defaultColDef}
                    headerHeight={36}
                    rowHeight={44}
                    domLayout="normal"
                    suppressHorizontalScroll={false}
                    suppressMovableColumns={true}
                    suppressCellFocus={true}
                    onRowClicked={handleRowClick}
                    rowClass="cursor-pointer hover:bg-muted"
                />
            </div>
        );
    };

    return (
        <div className="flex flex-col gap-3">
            {/* Section Header */}
            <div className="flex items-center justify-between">
                <h2 className='font-semibold text-foreground text-sm leading-[100%]'>
                    Recent Workbooks
                </h2>
                <button
                    type="button"
                    onClick={handleViewAll}
                    className='flex items-center gap-1 font-medium text-primary text-xs transition-colors hover:text-primary/80'
                >
                    View all
                    <ArrowRight className="h-3 w-3" strokeWidth={2} />
                </button>
            </div>

            {/* Workbooks Card - horizontal scroll on small viewports */}
            <Card className="flex min-w-0 flex-col overflow-hidden rounded-xl border border-border bg-card">
                {renderContent()}
            </Card>
        </div>
    );
};

export default DashboardRecentTables;
