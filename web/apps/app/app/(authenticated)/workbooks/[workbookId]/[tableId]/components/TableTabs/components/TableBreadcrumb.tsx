'use client';

import { useWorkbooksApi } from '@/services/workbooksApi';
import type { Workbook } from '@/services/types';
import {
    Popover,
    PopoverContent,
    PopoverTrigger,
} from '@repo/design-system/components/ui/popover';
import { Input } from '@repo/design-system/components/ui/input';
import { toast } from '@repo/design-system/components/ui/sonner';
import { cn } from '@repo/design-system/lib/utils';
import { Check, ChevronDown, House, Loader2, Notebook, Pencil, Plus, X } from 'lucide-react';
import { useRouter } from 'next/navigation';
import { type FC, useMemo, useState } from 'react';

/** Max length for a workbook name entered from the breadcrumb quick-create. */
const MAX_NAME_LENGTH = 15;
/** Prefilled first-table name for the breadcrumb quick-create (mirrors the workbooks page). */
const DEFAULT_FIRST_TABLE_NAME = 'New Table 1';

export interface TableBreadcrumbProps {
    workbookId?: string;
    workbookName?: string;
    tableName?: string;
    /** When provided, a pencil next to the workbook name opens the rename dialog. */
    onEditWorkbook?: () => void;
}

const TableBreadcrumbComponent: FC<TableBreadcrumbProps> = ({
    workbookId,
    workbookName,
    tableName,
    onEditWorkbook,
}) => {
    const router = useRouter();
    const { listWorkbooks, createWorkbook, isAuthReady } = useWorkbooksApi();

    const [isOpen, setIsOpen] = useState(false);
    const [workbooks, setWorkbooks] = useState<Workbook[]>([]);
    const [isLoading, setIsLoading] = useState(false);
    const [hasLoaded, setHasLoaded] = useState(false);
    const [search, setSearch] = useState('');

    // Inline quick-create workbook state.
    const [isCreating, setIsCreating] = useState(false);
    const [newName, setNewName] = useState('');
    const [createError, setCreateError] = useState<string | null>(null);
    const [isSubmitting, setIsSubmitting] = useState(false);

    const loadWorkbooks = async () => {
        if (hasLoaded || !isAuthReady) return;
        setIsLoading(true);
        try {
            // A single generous page covers virtually all accounts; the dropdown filters client-side.
            const res = await listWorkbooks({ page: 1, limit: 100 });
            setWorkbooks(res.data ?? []);
            setHasLoaded(true);
        } catch {
            // Errors are surfaced by the shared api client toast; keep the dropdown usable.
        } finally {
            setIsLoading(false);
        }
    };

    const resetCreate = () => {
        setIsCreating(false);
        setNewName('');
        setCreateError(null);
    };

    const handleOpenChange = (open: boolean) => {
        setIsOpen(open);
        if (open) {
            loadWorkbooks();
        } else {
            setSearch('');
            resetCreate();
        }
    };

    const handleSelectWorkbook = (id: string) => {
        setIsOpen(false);
        if (id === workbookId) return;
        // /workbooks/[workbookId] resolves to the workbook's first table.
        router.push(`/workbooks/${id}`);
    };

    const handleCreateWorkbook = async () => {
        const name = newName.trim();
        if (!name || isSubmitting) return;
        setIsSubmitting(true);
        setCreateError(null);
        try {
            // Mirror the workbooks page: skip the default table so Guided Setup creates the first
            // table once the user picks how to fill it. The layout reads guided=1 & newTable.
            const workbook = await createWorkbook({ name }, { createDefaultTable: false });
            const tableName = encodeURIComponent(DEFAULT_FIRST_TABLE_NAME);
            setIsOpen(false);
            resetCreate();
            router.push(`/workbooks/${workbook.id}?guided=1&newTable=${tableName}`);
        } catch (e) {
            const err = e as { code?: string; message?: string };
            if (err?.code === 'DUPLICATE_WORKBOOK') {
                setCreateError(err.message ?? 'A workbook with this name already exists');
            } else if (err?.code === 'WORKBOOK_LIMIT_REACHED') {
                toast.error(err.message || 'Workbook limit reached');
            } else {
                toast.error(err?.message || 'Failed to create workbook');
            }
        } finally {
            setIsSubmitting(false);
        }
    };

    const filteredWorkbooks = useMemo(() => {
        const q = search.trim().toLowerCase();
        if (!q) return workbooks;
        return workbooks.filter((wb) => wb.name?.toLowerCase().includes(q));
    }, [workbooks, search]);

    const separator = <span className="select-none px-0.5 text-muted-foreground">/</span>;

    return (
        <nav className="flex min-w-0 items-center gap-1.5 text-sm" aria-label="Breadcrumb">
            {/* Home → workbook picker */}
            <Popover open={isOpen} onOpenChange={handleOpenChange}>
                <PopoverTrigger asChild>
                    <button
                        type="button"
                        className="flex shrink-0 items-center gap-1.5 rounded-md px-2 py-1 font-medium text-foreground transition-colors hover:bg-muted"
                        aria-label="Switch workbook"
                    >
                        <House className="h-4 w-4 shrink-0 text-muted-foreground" />
                        <span>Home</span>
                        <ChevronDown className="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
                    </button>
                </PopoverTrigger>
                <PopoverContent
                    align="start"
                    sideOffset={6}
                    className="w-[320px] rounded-xl border border-border bg-card p-0 shadow-lg"
                >
                    <div className="border-muted border-b p-2">
                        <Input
                            icon="Search"
                            placeholder="Search"
                            value={search}
                            onChange={(e) => setSearch(e.target.value)}
                            className="h-9 w-full"
                            autoFocus
                        />
                    </div>
                    <div className="max-h-[320px] overflow-y-auto p-1.5">
                        {isLoading ? (
                            <div className="flex items-center justify-center gap-2 py-6 text-muted-foreground text-sm">
                                <Loader2 className="h-4 w-4 animate-spin" />
                                Loading workbooks...
                            </div>
                        ) : filteredWorkbooks.length === 0 ? (
                            <div className="py-6 text-center text-muted-foreground text-sm">
                                No workbooks found
                            </div>
                        ) : (
                            filteredWorkbooks.map((wb) => {
                                const isCurrent = wb.id === workbookId;
                                return (
                                    <button
                                        key={wb.id}
                                        type="button"
                                        onClick={() => handleSelectWorkbook(wb.id)}
                                        className={cn(
                                            'flex w-full items-center gap-2.5 rounded-md px-2.5 py-2 text-left text-sm transition-colors',
                                            isCurrent
                                                ? 'bg-muted text-foreground'
                                                : 'text-foreground hover:bg-muted'
                                        )}
                                    >
                                        <Notebook className="h-4 w-4 shrink-0 text-muted-foreground" />
                                        <span className="min-w-0 flex-1 truncate">{wb.name}</span>
                                        {isCurrent && (
                                            <span className="flex items-center gap-1 rounded-full bg-border/70 px-2 py-0.5 text-xs font-medium text-muted-foreground">
                                                <Check className="h-3 w-3" />
                                                current
                                            </span>
                                        )}
                                    </button>
                                );
                            })
                        )}
                    </div>

                    {/* Footer — quick-create a new workbook */}
                    <div className="border-muted border-t p-1.5">
                        {isCreating ? (
                            <div className="space-y-2 p-1">
                                <div className="flex items-center gap-1.5">
                                    <Input
                                        value={newName}
                                        maxLength={MAX_NAME_LENGTH}
                                        onChange={(e) => {
                                            setNewName(e.target.value.slice(0, MAX_NAME_LENGTH));
                                            setCreateError(null);
                                        }}
                                        onKeyDown={(e) => {
                                            if (e.key === 'Enter') {
                                                e.preventDefault();
                                                handleCreateWorkbook();
                                            } else if (e.key === 'Escape') {
                                                e.preventDefault();
                                                resetCreate();
                                            }
                                        }}
                                        placeholder="Workbook name"
                                        className="h-9 flex-1"
                                        autoFocus
                                    />
                                    <button
                                        type="button"
                                        onClick={resetCreate}
                                        disabled={isSubmitting}
                                        className="shrink-0 rounded-md p-2 text-muted-foreground transition-colors hover:bg-muted hover:text-muted-foreground/80 disabled:opacity-50"
                                        aria-label="Cancel"
                                    >
                                        <X className="h-4 w-4" />
                                    </button>
                                    <button
                                        type="button"
                                        onClick={handleCreateWorkbook}
                                        disabled={isSubmitting || !newName.trim()}
                                        className="inline-flex h-9 shrink-0 items-center gap-1.5 rounded-md bg-primary px-3 text-sm font-semibold text-primary-foreground transition-colors hover:bg-primary/90 disabled:opacity-50"
                                    >
                                        {isSubmitting ? <Loader2 className="h-4 w-4 animate-spin" /> : null}
                                        Create
                                    </button>
                                </div>
                                {createError ? (
                                    <p className="px-1 text-destructive text-xs">{createError}</p>
                                ) : null}
                            </div>
                        ) : (
                            <button
                                type="button"
                                onClick={() => setIsCreating(true)}
                                className="flex w-full items-center gap-2.5 rounded-md px-2.5 py-2 text-left font-medium text-primary text-sm transition-colors hover:bg-accent"
                            >
                                <Plus className="h-4 w-4 shrink-0" />
                                Create new workbook
                            </button>
                        )}
                    </div>
                </PopoverContent>
            </Popover>

            {separator}

            {/* Workbook name */}
            <div className="flex min-w-0 items-center gap-1">
                <button
                    type="button"
                    onClick={() => workbookId && router.push(`/workbooks/${workbookId}`)}
                    className="min-w-0 truncate rounded px-1 py-0.5 font-medium text-foreground transition-colors hover:bg-muted hover:text-foreground/80"
                    title={workbookName}
                >
                    {workbookName || 'Workbook'}
                </button>
                {onEditWorkbook && (
                    <button
                        type="button"
                        onClick={onEditWorkbook}
                        className="shrink-0 rounded p-1 text-muted-foreground hover:bg-muted hover:text-muted-foreground/80"
                        title="Edit workbook"
                    >
                        <Pencil className="h-3.5 w-3.5" />
                    </button>
                )}
            </div>

            {separator}

            {/* Current table */}
            <span className="min-w-0 truncate px-1 font-semibold text-foreground" title={tableName}>
                {tableName || 'Loading...'}
            </span>
        </nav>
    );
};

export const TableBreadcrumb = TableBreadcrumbComponent;
