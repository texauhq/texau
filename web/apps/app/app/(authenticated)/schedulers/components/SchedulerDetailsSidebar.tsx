'use client';

import { Badge } from '@repo/design-system/components/ui/badge';
import { Button } from '@repo/design-system/components/ui/button';
import { Label } from '@repo/design-system/components/ui/label';
import {
    Sheet,
    SheetContent,
    SheetDescription,
    SheetTitle,
} from '@repo/design-system/components/ui/sheet';
import { Tooltip, TooltipContent, TooltipTrigger } from '@repo/design-system/components/ui/tooltip';
import { bgStyles, textStyles } from '@repo/design-system/lib/colors';
import { cn } from '@repo/design-system/lib/utils';
import { AlertCircle, Pencil, X } from 'lucide-react';
import type React from 'react';
import { useEffect } from 'react';

/** Shared caption style for every field label in this panel, matching WebhookDetailsSidebar */
const FIELD_LABEL_CLASSNAME = 'font-semibold text-muted-foreground text-xs uppercase tracking-wide';

interface SchedulerDetails {
    id: string;
    name: string;
    tableInstanceName: string;
    status: 'active' | 'inactive' | 'completed' | 'paused' | 'failed';
    mode: 'interval' | 'once';
    filter?: string;
    startDate?: string;
    endDate?: string;
    startTime?: string;
    timezone?: string;
    nextExecution?: string;
    nextExecutionAt?: string;
    scheduledAt?: string;
    startDateTime?: string;
    endDateTime?: string;
    totalRun: number;
    lastUpdated?: string;
    errorMsg?: string;
}

interface SchedulerDetailsSidebarProps {
    scheduler: SchedulerDetails | null;
    isOpen: boolean;
    onClose: () => void;
    onEdit?: () => void;
    /** Render directly inside a docked side panel instead of a full-screen Sheet overlay. */
    embedded?: boolean;
}

const getStatusBadgeVariant = (status: SchedulerDetails['status']) => {
    switch (status) {
        case 'active':
        case 'completed':
            return 'success-subtle' as const;
        case 'paused':
            return 'warning-subtle' as const;
        case 'failed':
            return 'destructive-subtle' as const;
        default:
            return 'neutral-subtle' as const;
    }
};

const getStatusLabel = (status: SchedulerDetails['status']) => {
    switch (status) {
        case 'active':
            return 'Active';
        case 'completed':
            return 'Completed';
        case 'paused':
            return 'Paused';
        case 'failed':
            return 'Failed';
        default:
            return 'Inactive';
    }
};

const formatScheduledAt = (isoString: string): string => {
    try {
        const date = new Date(isoString);
        return date.toLocaleString('en-US', {
            year: 'numeric',
            month: 'short',
            day: '2-digit',
            hour: '2-digit',
            minute: '2-digit',
            hour12: true,
        });
    } catch {
        return isoString;
    }
};

export const SchedulerDetailsSidebar: React.FC<SchedulerDetailsSidebarProps> = ({
    scheduler,
    isOpen,
    onClose,
    onEdit,
    embedded = false,
}) => {
    // Lock body scroll while the overlay sidebar is open so scrolling inside the
    // panel doesn't chain to (and overscroll) the page behind it
    useEffect(() => {
        if (!isOpen || embedded) {
            return;
        }

        document.body.style.overflow = 'hidden';
        return () => {
            document.body.style.overflow = '';
        };
    }, [isOpen, embedded]);

    if (!scheduler) {
        return null;
    }

    if (embedded && !isOpen) {
        return null;
    }

    const modeLabel = scheduler.mode.charAt(0).toUpperCase() + scheduler.mode.slice(1);

    // Check if next execution is within the valid date range
    let shouldShowNextExecution = Boolean(scheduler.mode === 'interval' && scheduler.nextExecutionAt);
    if (shouldShowNextExecution && scheduler.nextExecutionAt && scheduler.endDateTime) {
        const nextExecDate = new Date(scheduler.nextExecutionAt);
        const endDate = new Date(scheduler.endDateTime);
        endDate.setHours(23, 59, 59, 999);
        if (nextExecDate > endDate) {
            shouldShowNextExecution = false;
        }
    }

    const content = (
        <div className="flex w-full min-w-0 flex-col items-start p-6">
            <div className="flex w-full min-w-0 flex-col items-start gap-4">
                <div className="flex w-full min-w-0 items-center justify-between pb-2">
                    <div className="flex min-w-0 flex-col items-start gap-2">
                        {embedded ? (
                            <>
                                <h2 className={cn('w-full truncate font-semibold text-lg', textStyles.title)}>
                                    {scheduler.name}
                                </h2>
                                <p className={cn('font-light text-xs leading-[120%]', textStyles.subtle)}>
                                    {scheduler.lastUpdated || 'Last updated a minute ago'}
                                </p>
                            </>
                        ) : (
                            <>
                                <SheetTitle className={cn('w-full truncate font-semibold text-lg', textStyles.title)}>
                                    {scheduler.name}
                                </SheetTitle>
                                <SheetDescription className={cn('font-light text-xs leading-[120%]', textStyles.subtle)}>
                                    {scheduler.lastUpdated || 'Last updated a minute ago'}
                                </SheetDescription>
                            </>
                        )}
                    </div>
                    <div className="flex shrink-0 items-center gap-2">
                        {onEdit && (
                            <Button
                                type="button"
                                variant="ghost"
                                size="icon"
                                onClick={onEdit}
                                className="h-8 w-8"
                                aria-label="Edit schedule"
                            >
                                <Pencil className="h-4 w-4" />
                            </Button>
                        )}
                        <Button
                            type="button"
                            variant="ghost"
                            size="icon"
                            onClick={onClose}
                            className="h-8 w-8"
                            aria-label="Close sidebar"
                        >
                            <X className="h-5 w-5" strokeWidth={1.5} />
                        </Button>
                    </div>
                </div>

                        <div className="flex w-full min-w-0 flex-1 flex-col items-start gap-4">
                            <Field label="Name" value={scheduler.name} />
                            <Divider />

                            <Field label="Table name" value={scheduler.tableInstanceName} />
                            <Divider />

                            <Field
                                label="Status"
                                value={
                                    <div className="flex items-center gap-1.5">
                                        <Tooltip>
                                            <TooltipTrigger asChild>
                                                <span>
                                                    <Badge variant={getStatusBadgeVariant(scheduler.status)}>
                                                        {getStatusLabel(scheduler.status)}
                                                    </Badge>
                                                </span>
                                            </TooltipTrigger>
                                            {(scheduler.status === 'paused' || scheduler.status === 'failed') && scheduler.errorMsg && (
                                                <TooltipContent side="right" className="max-w-[300px]">
                                                    <div className="flex items-start gap-2">
                                                        <AlertCircle className="mt-0.5 h-4 w-4 shrink-0 text-destructive" />
                                                        <p className="text-xs leading-relaxed">{scheduler.errorMsg}</p>
                                                    </div>
                                                </TooltipContent>
                                            )}
                                        </Tooltip>
                                    </div>
                                }
                            />
                            <Divider />

                            <Field
                                label="Mode"
                                value={
                                    <Badge variant="outline" className="rounded-full">
                                        {modeLabel}
                                    </Badge>
                                }
                            />
                            <Divider />

                            {scheduler.scheduledAt && scheduler.mode === 'once' && (
                                <>
                                    <Field label="Scheduled At" value={formatScheduledAt(scheduler.scheduledAt)} />
                                    <Divider />
                                </>
                            )}

                            {scheduler.mode === 'interval' && scheduler.startDateTime && (
                                <>
                                    <Field label="Scheduled At" value={formatScheduledAt(scheduler.startDateTime)} />
                                    <Divider />
                                </>
                            )}

                            {scheduler.mode === 'interval' && scheduler.startTime && (
                                <>
                                    <Field label="Scheduled Time" value={scheduler.startTime} />
                                    <Divider />
                                </>
                            )}

                            {scheduler.timezone && (
                                <>
                                    <Field label="Timezone" value={scheduler.timezone} />
                                    <Divider />
                                </>
                            )}

                            {scheduler.filter && (
                                <>
                                    <Field
                                        label="Filter"
                                        value={
                                            <div className={cn('min-w-0 rounded-lg border p-2', bgStyles.subtle)}>
                                                <span className="block truncate font-light text-xs leading-[120%]">
                                                    {scheduler.filter}
                                                </span>
                                            </div>
                                        }
                                    />
                                    <Divider />
                                </>
                            )}

                            {scheduler.mode === 'interval' && scheduler.startDate && (
                                <>
                                    <Field label="Start date" value={scheduler.startDate} />
                                    <Divider />
                                </>
                            )}

                            {scheduler.endDate && scheduler.mode === 'interval' && (
                                <>
                                    <Field label="End Date" value={scheduler.endDate} />
                                    <Divider />
                                </>
                            )}

                            {shouldShowNextExecution && scheduler.nextExecutionAt && (
                                <>
                                    <Field label="Next Execution" value={formatScheduledAt(scheduler.nextExecutionAt)} />
                                    <Divider />
                                </>
                            )}

                            <Field label="Total Run" value={scheduler.totalRun.toString()} />
                        </div>
                    </div>
                </div>
    );

    if (embedded) {
        return (
            <div className="flex h-full min-h-0 flex-col overflow-y-auto overscroll-none border-l bg-background">
                {content}
            </div>
        );
    }

    return (
        <Sheet
            open={isOpen}
            onOpenChange={(next) => {
                if (!next) {
                    onClose();
                }
            }}
        >
            <SheetContent
                side="right"
                className="w-[420px] overflow-y-auto overscroll-none bg-background shadow-2xl sm:max-w-[420px] [&>button]:hidden"
            >
                {content}
            </SheetContent>
        </Sheet>
    );
};

interface FieldProps {
    label: string;
    value: React.ReactNode;
}

/** Stacked label/value row, sized for the 420px panel width shared with the Webhooks/Integrations panels */
const Field: React.FC<FieldProps> = ({ label, value }) => {
    return (
        <div className="flex w-full min-w-0 flex-col gap-1.5">
            <Label className={FIELD_LABEL_CLASSNAME}>{label}</Label>
            {typeof value === 'string' ? (
                <span className={cn('truncate font-light text-xs leading-[120%]', textStyles.title)}>
                    {value}
                </span>
            ) : (
                value
            )}
        </div>
    );
};

const Divider: React.FC = () => <div className={cn('h-px w-full', bgStyles.muted)} />;
