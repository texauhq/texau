'use client';

import { Button } from '@repo/design-system/components/ui/button';
import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue,
} from '@repo/design-system/components/ui/select';
import { cn } from '@repo/design-system/lib/utils';
import { ChevronLeft, ChevronRight, type LucideIcon } from 'lucide-react';
import type React from 'react';

/** Shared card wrapper for the flat settings-page tables (Webhooks, Integrations, Members) */
export function SettingsTableContainer({
    className,
    children,
}: {
    className?: string;
    children: React.ReactNode;
}) {
    return (
        <div className={cn('w-full overflow-hidden rounded-lg border border-border bg-card', className)}>
            {children}
        </div>
    );
}

/** Empty-state block shown when a table has no rows (or none matching the current filter) */
export function SettingsTableEmptyState({
    icon: Icon,
    title,
    description,
}: {
    icon: LucideIcon;
    title: string;
    description: string;
}) {
    return (
        <div className="flex flex-col items-center justify-center px-4 py-12 text-center">
            <div className="mb-4 rounded-full bg-muted p-4">
                <Icon className="h-8 w-8 text-muted-foreground" />
            </div>
            <h3 className="mb-2 font-semibold text-lg text-foreground">{title}</h3>
            <p className="max-w-md text-muted-foreground text-sm">{description}</p>
        </div>
    );
}

/** Row-number cell shared by every settings table's leading "#" column */
export function SettingsTableRowNumberCell({ value }: { value: number }) {
    return (
        <div className="font-light text-muted-foreground leading-[120%]">
            {value}
        </div>
    );
}

const DEFAULT_PAGE_SIZE_OPTIONS = [10, 20, 50] as const;

export interface SettingsTablePaginationProps {
    page: number;
    limit: number;
    totalPages: number;
    onPageChange: (page: number) => void;
    onPageSizeChange: (limit: string) => void;
    pageSizeOptions?: readonly number[];
    /** Total number of items across all pages, used for the "Showing X of Y" label */
    totalItems?: number;
    /** Number of items rendered on the current page, used for the "Showing X of Y" label */
    displayedItems?: number;
    /** Singular noun for the items being paginated, e.g. "member" (pluralized by appending "s") */
    itemLabel?: string;
}

/** Rows-per-page selector + Previous/Next/page-number controls, only rendered once there's more than one page */
export function SettingsTablePagination({
    page,
    limit,
    totalPages,
    onPageChange,
    onPageSizeChange,
    pageSizeOptions = DEFAULT_PAGE_SIZE_OPTIONS,
    totalItems,
    displayedItems,
    itemLabel,
}: SettingsTablePaginationProps) {
    if (totalPages <= 1) {
        return null;
    }

    const pages: (number | 'ellipsis')[] = [];
    if (totalPages <= 7) {
        for (let i = 1; i <= totalPages; i++) {
            pages.push(i);
        }
    } else {
        pages.push(1);
        if (page > 3) {
            pages.push('ellipsis');
        }
        for (let i = Math.max(2, page - 1); i <= Math.min(totalPages - 1, page + 1); i++) {
            pages.push(i);
        }
        if (page < totalPages - 2) {
            pages.push('ellipsis');
        }
        pages.push(totalPages);
    }

    return (
        <div className="mt-4 grid grid-cols-1 items-center gap-3 sm:grid-cols-3">
            {/* Left — showing X of Y */}
            <div className="text-sm text-muted-foreground justify-self-center sm:justify-self-start">
                {totalItems !== undefined && displayedItems !== undefined && itemLabel ? (
                    <span>
                        Showing <span className="font-semibold text-foreground">{displayedItems}</span> of{' '}
                        <span className="font-semibold text-foreground">{totalItems}</span>{' '}
                        {totalItems === 1 ? itemLabel : `${itemLabel}s`}
                    </span>
                ) : null}
            </div>

            {/* Middle — page controls */}
            <div className="flex items-center justify-center gap-1">
                <Button
                    variant="ghost"
                    size="sm"
                    onClick={() => onPageChange(page - 1)}
                    disabled={page <= 1}
                    className="h-8 gap-1 px-3"
                >
                    <ChevronLeft className="h-4 w-4" />
                    <span className="hidden sm:inline">Previous</span>
                </Button>

                {pages.map((p, idx) =>
                    p === 'ellipsis' ? (
                        <span key={`ellipsis-${idx}`} className="flex h-8 w-9 items-center justify-center text-muted-foreground">
                            ...
                        </span>
                    ) : (
                        <Button
                            key={p}
                            variant={page === p ? 'outline' : 'ghost'}
                            size="sm"
                            onClick={() => onPageChange(p)}
                            className={cn(
                                'h-8 w-9',
                                page === p ? 'shadow-sm' : ''
                            )}
                        >
                            {p}
                        </Button>
                    )
                )}

                <Button
                    variant="ghost"
                    size="sm"
                    onClick={() => onPageChange(page + 1)}
                    disabled={page >= totalPages}
                    className="h-8 gap-1 px-3"
                >
                    <span className="hidden sm:inline">Next</span>
                    <ChevronRight className="h-4 w-4" />
                </Button>
            </div>

            {/* Right — rows per page */}
            <div className="flex items-center gap-2 text-sm text-muted-foreground justify-self-center sm:justify-self-end">
                <span>Rows per page:</span>
                <Select value={limit.toString()} onValueChange={onPageSizeChange}>
                    <SelectTrigger className="h-8 w-[70px]">
                        <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                        {pageSizeOptions.map((size) => (
                            <SelectItem key={size} value={size.toString()}>
                                {size}
                            </SelectItem>
                        ))}
                    </SelectContent>
                </Select>
            </div>
        </div>
    );
}
