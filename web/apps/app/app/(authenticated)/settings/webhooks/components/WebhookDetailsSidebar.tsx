'use client';

import { useWorkspace } from '@/hooks/useWorkspace';
import { webhookBaseUrl } from '@/lib/publicUrls';
import type { WebhookConfig, WebhookEvent } from '@/services/types';
import { useWebhooksApi } from '@/services/webhooksApi';
import { useUser } from '@/store/hooks/useUser';
import { Badge } from '@repo/design-system/components/ui/badge';
import { Button } from '@repo/design-system/components/ui/button';
import { Label } from '@repo/design-system/components/ui/label';
import {
    Sheet,
    SheetContent,
    SheetDescription,
    SheetTitle,
} from '@repo/design-system/components/ui/sheet';
import { bgStyles, borderStyles, statusStyles, textStyles } from '@repo/design-system/lib/colors';
import { cn, toast } from '@repo/design-system/lib/utils';
import { ChevronDown, ChevronUp, Copy, Loader2, RotateCcw, X } from 'lucide-react';
import type React from 'react';
import { useCallback, useEffect, useRef, useState } from 'react';

/** Shared caption style for every field label in this panel, so labels read at one consistent size/weight instead of competing with the value below them */
const FIELD_LABEL_CLASSNAME = 'font-semibold text-muted-foreground text-xs uppercase tracking-wide';

/** Shared style for inline copy-to-clipboard icon buttons, so Webhook URL and Slug use the same control */
const COPY_BUTTON_CLASSNAME = 'h-8 w-8 shrink-0 text-muted-foreground hover:text-foreground';

interface WebhookDetailsSidebarProps {
    webhookId: string | null;
    isOpen: boolean;
    onClose: () => void;
}

/**
 * Generate webhook URL from the configured public webhook base.
 * @param slug - The webhook slug
 * @returns The complete webhook URL
 */
const generateWebhookUrl = (slug: string): string => {
    const baseUrl = webhookBaseUrl();
    const normalizedBaseUrl = baseUrl.replace(/\/$/, ''); // Remove trailing slash if present
    return `${normalizedBaseUrl}/${slug}`;
};

export const WebhookDetailsSidebar: React.FC<WebhookDetailsSidebarProps> = ({
    webhookId,
    isOpen,
    onClose,
}) => {
    const { getWebhookConfig, getWebhookEvents, replayWebhookEvent, isAuthReady } = useWebhooksApi();
    const { user } = useUser();

    const [webhookConfig, setWebhookConfig] = useState<WebhookConfig | null>(null);
    const [webhookEvents, setWebhookEvents] = useState<WebhookEvent[]>([]);
    const [loading, setLoading] = useState(false);
    const [eventsLoading, setEventsLoading] = useState(false);
    const [eventsError, setEventsError] = useState<string | null>(null);
    const [eventsPage, setEventsPage] = useState(1);
    const [eventsTotalPages, setEventsTotalPages] = useState(1);
    const [replayingEventId, setReplayingEventId] = useState<string | null>(null);
    const [error, setError] = useState<string | null>(null);

    // Refs to prevent duplicate API calls
    const configLoadedRef = useRef<string | null>(null);
    const eventsLoadedRef = useRef<string | null>(null);

    const { currentWorkspace } = useWorkspace();
    const workspaceId = currentWorkspace?.id;

    // Reset refs when sidebar closes
    useEffect(() => {
        if (!isOpen) {
            configLoadedRef.current = null;
            eventsLoadedRef.current = null;
        }
    }, [isOpen]);

    // Lock body scroll while the sidebar is open so scrolling inside the
    // panel doesn't chain to (and overscroll) the page behind it
    useEffect(() => {
        if (!isOpen) {
            return;
        }

        document.body.style.overflow = 'hidden';
        return () => {
            document.body.style.overflow = '';
        };
    }, [isOpen]);

    useEffect(() => {
        const fetchWebhookConfig = async () => {
            if (!isOpen || !webhookId || !isAuthReady || !workspaceId) {
                return;
            }

            // Prevent duplicate calls for the same webhook
            if (configLoadedRef.current === webhookId) {
                return;
            }

            setLoading(true);
            setError(null);

            try {
                configLoadedRef.current = webhookId;
                const response = await getWebhookConfig(webhookId);
                setWebhookConfig(response.data);
            } catch (err) {
                configLoadedRef.current = null;
                const errorMessage =
                    err instanceof Error ? err.message : 'Failed to load webhook config';
                setError(errorMessage);
            } finally {
                setLoading(false);
            }
        };

        fetchWebhookConfig();
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [isOpen, webhookId, isAuthReady, workspaceId]);

    // Loads one page of events; page 1 replaces the list, later pages append to it
    const loadEvents = async (page: number) => {
        if (!webhookId) {
            return;
        }
        setEventsLoading(true);
        setEventsError(null);
        try {
            const response = await getWebhookEvents(webhookId, page);
            // New events shift pages, so a later page can repeat events already shown
            setWebhookEvents((prev) => {
                if (page === 1) return response.data;
                const seen = new Set(prev.map((e) => e.id));
                return [...prev, ...response.data.filter((e) => !seen.has(e.id))];
            });
            setEventsPage(page);
            setEventsTotalPages(response.pagination?.totalPages ?? 1);
        } catch (err) {
            eventsLoadedRef.current = null;
            setEventsError(err instanceof Error ? err.message : 'Failed to load events');
            if (page === 1) {
                setWebhookEvents([]);
            }
        } finally {
            setEventsLoading(false);
        }
    };

    // Fetch webhook events
    useEffect(() => {
        const fetchWebhookEvents = async () => {
            if (!isOpen || !webhookId || !isAuthReady || !workspaceId) {
                return;
            }

            // Prevent duplicate calls for the same webhook
            if (eventsLoadedRef.current === webhookId) {
                return;
            }

            eventsLoadedRef.current = webhookId;
            await loadEvents(1);
        };

        fetchWebhookEvents();
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [isOpen, webhookId, isAuthReady, workspaceId]);

    const handleReplayEvent = useCallback(
        async (eventId: string) => {
            if (!workspaceId || !webhookId) {
                return;
            }
            setReplayingEventId(eventId);
            try {
                await replayWebhookEvent(workspaceId, webhookId, eventId);
                toast.success('Webhook event queued for replay');
                await loadEvents(1);
            } catch (err) {
                const message = err instanceof Error ? err.message : 'Failed to replay webhook event';
                toast.error(message);
            } finally {
                setReplayingEventId(null);
            }
        },
        // eslint-disable-next-line react-hooks/exhaustive-deps
        [workspaceId, webhookId, replayWebhookEvent]
    );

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
                <div className="flex w-full min-w-0 flex-col items-start p-6">
                    <div className="flex w-full min-w-0 flex-col items-start gap-4">
                        <div className="flex w-full min-w-0 items-center justify-between pb-2">
                            <div className="flex min-w-0 flex-col items-start gap-2">
                                <SheetTitle className={cn("w-full truncate font-semibold text-lg", textStyles.title)}>
                                    {loading
                                        ? 'Loading...'
                                        : webhookConfig?.columnName ||
                                        webhookConfig?.tableName ||
                                        'Webhook Details'}
                                </SheetTitle>
                                {webhookConfig ? (
                                    <SheetDescription className={cn("font-light text-xs leading-[120%]", textStyles.subtle)}>
                                        Last updated{' '}
                                        {new Date(webhookConfig.updatedAt).toLocaleDateString()}
                                    </SheetDescription>
                                ) : (
                                    <SheetDescription className="sr-only">Webhook details</SheetDescription>
                                )}
                            </div>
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

                        {loading && (
                            <div className="flex h-64 w-full items-center justify-center">
                                <Loader2 className={cn("h-6 w-6 animate-spin", textStyles.muted)} />
                            </div>
                        )}

                        {!loading && error && (
                            <div className="flex h-64 w-full flex-col items-center justify-center gap-2">
                                <p className={cn("font-light text-sm", textStyles.error)}>
                                    {error}
                                </p>
                                <Button variant="outline" size="sm" onClick={onClose}>
                                    Close
                                </Button>
                            </div>
                        )}

                        {!loading && !error && webhookConfig && (
                            <WebhookDetailsContent
                                webhookConfig={webhookConfig}
                                webhookEvents={webhookEvents}
                                eventsLoading={eventsLoading}
                                eventsError={eventsError}
                                hasMoreEvents={eventsPage < eventsTotalPages}
                                replayingEventId={replayingEventId}
                                onRefreshEvents={() => loadEvents(1)}
                                onLoadMoreEvents={() => loadEvents(eventsPage + 1)}
                                onReplayEvent={handleReplayEvent}
                            />
                        )}
                    </div>
                </div>
            </SheetContent>
        </Sheet>
    );
};

interface WebhookDetailsContentProps {
    webhookConfig: WebhookConfig;
    webhookEvents: WebhookEvent[];
    eventsLoading: boolean;
    eventsError: string | null;
    hasMoreEvents: boolean;
    replayingEventId: string | null;
    onRefreshEvents: () => void;
    onLoadMoreEvents: () => void;
    onReplayEvent: (eventId: string) => void;
}

const WebhookDetailsContent: React.FC<WebhookDetailsContentProps> = ({
    webhookConfig,
    webhookEvents,
    eventsLoading,
    eventsError,
    hasMoreEvents,
    replayingEventId,
    onRefreshEvents,
    onLoadMoreEvents,
    onReplayEvent,
}) => {
    const [copyError, setCopyError] = useState<string | null>(null);
    const copyRequest = useRef(0);
    const webhookUrl = generateWebhookUrl(webhookConfig.slug);

    async function copy(value: string, label: string) {
        const request = ++copyRequest.current;
        setCopyError(null);
        try {
            await navigator.clipboard.writeText(value);
            if (request === copyRequest.current) toast.success(`${label} copied to clipboard`);
        } catch {
            if (request === copyRequest.current) {
                setCopyError(`Could not copy the ${label}. Try again or select and copy it manually.`);
            }
        }
    }

    return (
        <div className="flex w-full min-w-0 flex-1 flex-col items-start gap-4">
            <div className="flex w-full min-w-0 flex-col items-start gap-4">
                <Field label="Table" value={webhookConfig.tableName} />
                <Divider />

                {webhookConfig.columnName && (
                    <>
                        <Field label="Column" value={webhookConfig.columnName} />
                        <Divider />
                    </>
                )}

                <Field
                    label="Type"
                    value={
                        <Badge variant="outline" className="rounded-full text-xs">
                            {webhookConfig.type === 'INCOMING' ? 'Incoming' : 'Outgoing'}
                        </Badge>
                    }
                />
                <Divider />

                <Field
                    label="Status"
                    value={
                        webhookConfig.isActive ? (
                            <Badge variant="success-subtle">Active</Badge>
                        ) : (
                            <Badge variant="neutral-subtle">Paused</Badge>
                        )
                    }
                />
                <Divider />

                <Field
                    label="Webhook URL"
                    value={
                        <div className="flex min-w-0 items-center gap-2">
                            <span className={cn("min-w-0 flex-1 truncate font-light font-mono text-xs leading-[120%]", textStyles.title)}>
                                {webhookUrl}
                            </span>
                            <Button
                                variant="ghost"
                                size="icon"
                                aria-label="Copy webhook URL"
                                onClick={() => void copy(webhookUrl, "Webhook URL")}
                                className={COPY_BUTTON_CLASSNAME}
                            >
                                <Copy className="h-4 w-4" />
                            </Button>
                        </div>
                    }
                />
                <Divider />

                <Field
                    label="Slug"
                    value={
                        <div className="flex min-w-0 items-center gap-2">
                            <span className={cn("min-w-0 flex-1 truncate font-light font-mono text-xs leading-[120%]", textStyles.title)}>
                                {webhookConfig.slug}
                            </span>
                            <Button
                                variant="ghost"
                                size="icon"
                                aria-label="Copy webhook slug"
                                onClick={() => void copy(webhookConfig.slug, "Slug")}
                                className={COPY_BUTTON_CLASSNAME}
                            >
                                <Copy className="h-4 w-4" />
                            </Button>
                        </div>
                    }
                />
                {copyError && <p role="alert" className="text-sm text-destructive">{copyError}</p>}
                <Divider />

                {webhookConfig.auth && (
                    <>
                        <Field
                            label="Authentication"
                            value={
                                <div className="flex flex-wrap items-center gap-1.5">
                                    <Badge variant="outline" className="rounded-full text-xs">
                                        {webhookConfig.auth.type?.toUpperCase() || 'None'}
                                    </Badge>
                                    {webhookConfig.auth.header && (
                                        <span className={cn('font-mono text-xs', textStyles.muted)}>
                                            {webhookConfig.auth.header}
                                        </span>
                                    )}
                                </div>
                            }
                        />
                        <Divider />
                    </>
                )}

                {webhookConfig.event && (
                    <>
                        <Field
                            label="Event"
                            value={
                                <Badge variant="outline" className="rounded-full text-xs">
                                    {webhookConfig.event.event_type || 'N/A'}
                                </Badge>
                            }
                        />
                        <Divider />
                    </>
                )}

                <Field
                    label="Created"
                    value={new Date(webhookConfig.createdAt).toLocaleString()}
                />
                <Divider />

                {webhookConfig.bodyMapping &&
                    Object.keys(webhookConfig.bodyMapping).length > 0 && (
                        <>
                            <div className="flex w-full min-w-0 flex-col gap-2">
                                <Label className={FIELD_LABEL_CLASSNAME}>
                                    Body Mapping
                                </Label>
                                <div className={cn("min-w-0 rounded-lg border p-3", borderStyles.default, bgStyles.subtle)}>
                                    <pre className={cn("overflow-x-auto font-mono text-xs", textStyles.body)}>
                                        {JSON.stringify(webhookConfig.bodyMapping, null, 2)}
                                    </pre>
                                </div>
                            </div>
                            <Divider />
                        </>
                    )}

                {webhookConfig.examplePayload &&
                    Object.keys(webhookConfig.examplePayload).length > 0 && (
                        <>
                            <div className="flex w-full min-w-0 flex-col gap-2">
                                <Label className={FIELD_LABEL_CLASSNAME}>
                                    Example Payload
                                </Label>
                                <div className={cn("max-h-48 min-w-0 overflow-y-auto overscroll-none rounded-lg border p-3", borderStyles.default, bgStyles.subtle)}>
                                    <pre className={cn("overflow-x-auto font-mono text-xs", textStyles.body)}>
                                        {JSON.stringify(webhookConfig.examplePayload, null, 2)}
                                    </pre>
                                </div>
                            </div>
                            <Divider />
                        </>
                    )}

                {/* Webhook Events History */}
                <div className="flex w-full min-w-0 flex-col gap-3">
                    <div className="flex items-center justify-between">
                        <Label className={FIELD_LABEL_CLASSNAME}>
                            Events History
                        </Label>
                        <Button variant="outline" size="sm" onClick={onRefreshEvents} disabled={eventsLoading}>
                            Refresh
                        </Button>
                    </div>
                    {eventsError && (
                        <p className={cn("font-light text-xs", textStyles.error)}>
                            Could not load events: {eventsError}
                        </p>
                    )}
                    <WebhookEventsSection
                        events={webhookEvents}
                        loading={eventsLoading && webhookEvents.length === 0}
                        replayingEventId={replayingEventId}
                        onReplayEvent={onReplayEvent}
                    />
                    {hasMoreEvents && (
                        <Button variant="outline" size="sm" onClick={onLoadMoreEvents} disabled={eventsLoading}>
                            Load more
                        </Button>
                    )}
                </div>
            </div>
        </div>
    );
};

interface WebhookEventsSectionProps {
    events: WebhookEvent[];
    loading: boolean;
    replayingEventId: string | null;
    onReplayEvent: (eventId: string) => void;
}

const WebhookEventsSection: React.FC<WebhookEventsSectionProps> = ({
    events,
    loading,
    replayingEventId,
    onReplayEvent,
}) => {
    if (loading) {
        return (
            <div className="flex items-center justify-center py-4">
                <Loader2 className={cn("h-5 w-5 animate-spin", textStyles.muted)} />
            </div>
        );
    }

    if (events.length === 0) {
        return (
            <div className={cn("rounded-lg border p-4 text-center", borderStyles.default, bgStyles.subtle)}>
                <p className={cn("font-light text-xs", textStyles.muted)}>
                    No events recorded yet
                </p>
            </div>
        );
    }

    return (
        <div className="flex w-full min-w-0 flex-col gap-2">
            {events.map((event) => (
                <WebhookEventItem
                    key={event.id}
                    event={event}
                    isReplaying={replayingEventId === event.id}
                    onReplay={() => onReplayEvent(event.id)}
                />
            ))}
        </div>
    );
};

interface WebhookEventItemProps {
    event: WebhookEvent;
    isReplaying: boolean;
    onReplay: () => void;
}

const WebhookEventItem: React.FC<WebhookEventItemProps> = ({ event, isReplaying, onReplay }) => {
    const [isExpanded, setIsExpanded] = useState(false);

    // Decode base64 payload
    const decodedPayload = (() => {
        try {
            const decoded = atob(event.payload);
            return JSON.parse(decoded);
        } catch (error) {
            console.error('Failed to decode webhook payload', error);
            return event.payload;
        }
    })();

    const getStatusBadge = (status: string) => {
        switch (status) {
            case 'SUCCESS':
                return (
                    <Badge className={cn(statusStyles.success.combined, "hover:bg-success/10")}>
                        Success
                    </Badge>
                );
            case 'FAILED':
                return (
                    <Badge className={cn(statusStyles.error.combined, "hover:bg-destructive/10")}>
                        Failed
                    </Badge>
                );
            case 'PENDING':
            case 'PROCESSING':
            case 'RETRYING':
                return (
                    <Badge className={cn(statusStyles.warning.combined, "hover:bg-warning/10")}>
                        Pending
                    </Badge>
                );
            default:
                return (
                    <Badge variant="outline">{status}</Badge>
                );
        }
    };

    const formatDate = (dateString: string) => {
        const date = new Date(dateString);
        return date.toLocaleString('en-US', {
            month: 'short',
            day: 'numeric',
            year: 'numeric',
            hour: '2-digit',
            minute: '2-digit',
        });
    };

    return (
        <div className={cn('overflow-hidden rounded-lg border bg-card', borderStyles.default)}>
            <div className="flex w-full items-center justify-between gap-2 p-3 transition-colors hover:bg-muted">
                <button
                    type="button"
                    onClick={() => setIsExpanded(!isExpanded)}
                    className="flex min-w-0 flex-1 items-center gap-3 text-left"
                >
                    {getStatusBadge(event.status)}
                    {event.status === 'SUCCESS' && event.errorMessage && (
                        <Badge className={cn(statusStyles.warning.combined, "hover:bg-warning/10")}>
                            Run failed
                        </Badge>
                    )}
                    <span className={cn("truncate font-light text-xs", textStyles.muted)}>
                        {formatDate(event.createdAt)}
                    </span>
                </button>
                <div className="flex shrink-0 items-center gap-1">
                    {event.status === 'FAILED' && (
                        <Button
                            type="button"
                            variant="outline"
                            size="sm"
                            className="h-7 gap-1 px-2 text-xs"
                            disabled={isReplaying}
                            onClick={onReplay}
                        >
                            {isReplaying ? (
                                <Loader2 className="h-3 w-3 animate-spin" />
                            ) : (
                                <RotateCcw className="h-3 w-3" />
                            )}
                            Replay
                        </Button>
                    )}
                    <button
                        type="button"
                        onClick={() => setIsExpanded(!isExpanded)}
                        aria-label={isExpanded ? 'Collapse event' : 'Expand event'}
                        className="p-1"
                    >
                        {isExpanded ? (
                            <ChevronUp className={cn("h-4 w-4", textStyles.muted)} />
                        ) : (
                            <ChevronDown className={cn("h-4 w-4", textStyles.muted)} />
                        )}
                    </button>
                </div>
            </div>
            {isExpanded && (
                <div className={cn('border-t p-3', borderStyles.default, bgStyles.subtle)}>
                    {event.errorMessage && (
                        <p className={cn("mb-2 break-words font-light text-xs", textStyles.error)}>
                            {event.errorMessage}
                        </p>
                    )}
                    <Label className={cn("mb-2 block", FIELD_LABEL_CLASSNAME)}>
                        Payload
                    </Label>
                    <pre className={cn('overflow-x-auto whitespace-pre-wrap break-all font-mono text-xs', textStyles.body)}>
                        {typeof decodedPayload === 'string'
                            ? decodedPayload
                            : JSON.stringify(decodedPayload, null, 2)}
                    </pre>
                </div>
            )}
        </div>
    );
};

interface FieldProps {
    label: string;
    value: React.ReactNode;
}

/** Stacked label/value row, sized for the 420px panel width shared with the workbooks and Integrations panels */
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

const Divider: React.FC = () => {
    return <div className={cn("h-px w-full", bgStyles.muted)} />;
};
