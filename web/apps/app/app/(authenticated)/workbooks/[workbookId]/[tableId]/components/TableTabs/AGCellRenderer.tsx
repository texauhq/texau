/**
 * AG Grid Cell Renderer Component
 *
 * Display-only renderer for AG Grid cells. Handles:
 * - Status badge display (processing, failed, pending, etc.)
 * - Domain logo display for URL columns
 * - Date/number formatting
 * - Run cell button for processor columns
 *
 * Editing is handled natively by AG Grid.
 */

import Link from 'next/link';
import { useParams } from 'next/navigation';
import { AssetIcon } from '@/components/AssetIcon';
import { useConnectRichApi } from '@/components/v3/ConnectRichApiContext';
import { useRole } from '@/hooks/useRole';
import { WorkbookTableIdsContext } from '@/hooks/useWorkbookTableCreation';
import { booleanOf, cellForHosted, cellView, isEmailType, lowerEmail, primaryValue, type CellView, type TexauService } from '@/lib/cells';
import { cellForRun, type ActiveJobsState } from '@/lib/runSummary';
import { TOP_UP_HREF, USAGE_HREF } from '@/billing/money';
import { useBillingEnabled, useCapabilities } from '@/providers/CapabilitiesProvider';
import { useV3 } from '@/providers/V3Provider';
import type { CellData, TableRowData } from '@/services/types';
import {
    CellDetailPopover,
    CellStatusBadge,
    getCellDetailMessage,
    type CellStatus as DesignSystemCellStatus,
} from '@repo/design-system/components/ui/cell-status-badge';
import { DomainLogo } from '@repo/design-system/components/ui/domain-logo';
import { HoverCard, HoverCardContent, HoverCardTrigger } from '@repo/design-system/components/ui/hover-card';
import { Popover, PopoverContent, PopoverTrigger } from '@repo/design-system/components/ui/popover';
import type { ICellRendererParams } from 'ag-grid-community';
import { Info, Lock, Play, SquareArrowOutUpRight, TriangleAlert } from 'lucide-react';
import type React from 'react';
import { memo, useCallback, useContext, useEffect, useMemo, useRef, useState } from 'react';
import { RunProgressContext } from './ProspectDetailTable/components/v3/RunBar';
import { highlightMatches, useSearchHighlight } from './searchHighlight';
import { openExternalUrl } from '@/lib/safeExternalUrl';

/**
 * Cell status values that should be displayed instead of the cell value
 */
const CELL_FADE_NAME = 'tx-cell-value-fade';

function ensureCellFadeKeyframes() {
    if (typeof document === 'undefined' || document.getElementById(CELL_FADE_NAME)) return;
    const style = document.createElement('style');
    style.id = CELL_FADE_NAME;
    style.textContent = `@keyframes ${CELL_FADE_NAME}{from{opacity:0}to{opacity:1}}`;
    document.head.appendChild(style);
}

function prefersReducedMotion() {
    return typeof window.matchMedia === 'function'
        && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
}

const CELL_STATUSES = {
    PROCESSING: 'processing',
    FAILED: 'failed',
    PENDING: 'pending',
    CONDITION_NOT_MET: 'condition_not_met',
    SKIPPED: 'skipped',
    NOT_FOUND: 'not_found',
    VALIDATION_FAILED: 'validation_failed',
} as const;

/**
 * Array of statuses that should be displayed as badges
 */
const STATUSES_TO_SHOW = [
    CELL_STATUSES.PROCESSING,
    CELL_STATUSES.FAILED,
    CELL_STATUSES.PENDING,
    CELL_STATUSES.CONDITION_NOT_MET,
    CELL_STATUSES.SKIPPED,
    CELL_STATUSES.NOT_FOUND,
    CELL_STATUSES.VALIDATION_FAILED,
] as const;

type CellStatus = typeof STATUSES_TO_SHOW[number];

// Set for O(1) status lookups — must be declared before isValidCellStatus
const VALID_STATUSES = new Set<string>(STATUSES_TO_SHOW);

/**
 * Type guard to check if a status is a valid CellStatus for the badge component
 */
const isValidCellStatus = (status: string | undefined): status is DesignSystemCellStatus => {
    return status !== undefined && VALID_STATUSES.has(status);
};

const LOADING_JOBS: ActiveJobsState = { status: 'loading', columnIds: [] };

const isCellRecord = (value: unknown): value is CellData => {
    return Boolean(
        value &&
        typeof value === 'object' &&
        'status' in value &&
        typeof (value as { status?: unknown }).status === 'string'
    );
};

const V3_BADGE_STATES = new Set<DesignSystemCellStatus>([
    'queued',
    'running',
    'no-match',
    'skipped',
    'failed',
]);

const fixAction = (fix: CellView['fix']) => {
    if (fix === 'key') {
        return { href: '/settings/integrations', label: 'Fix key' };
    }
    if (fix === 'richapi') {
        return { label: 'Connect RichAPI' } as const;
    }
    if (fix === 'topup') {
        return { href: TOP_UP_HREF, label: 'Top up' };
    }
    if (fix === 'usage') {
        return { href: USAGE_HREF, label: 'See usage' };
    }
    return null;
};

/** Regex to extract domain from URL — hoisted to module level to avoid recreation */
const DOMAIN_REGEX = /^(?:https?:\/\/)?(?:www\.)?([a-zA-Z0-9][-a-zA-Z0-9]*\.[a-zA-Z]{2,})/;

/** Reusable class for the run-cell play button */
const PLAY_BUTTON_CLASS = 'ml-1 flex size-6 shrink-0 cursor-pointer items-center justify-center rounded-full opacity-0 transition-all hover:scale-110 hover:bg-accent group-hover/cell:opacity-100';

const CHIP_CLASS = {
    running: 'bg-running-soft text-running',
    not_found: 'bg-warning-soft text-warning',
    failed: 'bg-destructive-soft text-destructive',
    pending: 'bg-muted text-muted-foreground',
} as const;

const CHIP_WORD = {
    running: 'Running',
    not_found: 'Not found',
    failed: 'Failed',
    pending: 'Pending',
} as const;

function StatusChip({ kind }: { kind: 'running' | 'not_found' | 'failed' | 'pending' }) {
    return (
        <span
            role={kind === 'running' ? 'progressbar' : undefined}
            aria-label={kind === 'running' ? 'Running' : undefined}
            className={`inline-flex h-5 shrink-0 items-center gap-1.5 rounded-full px-2 text-xs font-medium ${CHIP_CLASS[kind]}`}
        >
            <span
                aria-hidden="true"
                className={`size-1.5 shrink-0 rounded-full bg-current${kind === 'running' ? ' motion-safe:animate-pulse [.many-running_&]:animate-none' : ''}`}
            />
            {CHIP_WORD[kind]}
        </span>
    );
}

/**
 * Extracts domain from a URL string
 */
const extractDomain = (url: string): string | null => {
    if (!url) return null;
    try {
        const urlWithProtocol = url.startsWith('http') ? url : `https://${url}`;
        return new URL(urlWithProtocol).hostname.replace('www.', '');
    } catch {
        const match = url.match(DOMAIN_REGEX);
        return match ? match[1] : null;
    }
};

/** Returns true if the URL is a LinkedIn media URL */
const isMediaUrl = (url: string): boolean => url?.startsWith('https://media.licdn.com') ?? false;

/**
 * Formats a display value based on the column type
 */
const formatDisplayValue = (val: unknown, columnType: string): string => {
    if (val === null || val === undefined) return '';

    if (columnType === 'date') {
        const date = val instanceof Date ? val : typeof val === 'string' ? new Date(val) : null;
        if (date && !Number.isNaN(date.getTime())) {
            return date.toLocaleDateString('en-US', { year: 'numeric', month: '2-digit', day: '2-digit' });
        }
        return typeof val === 'string' ? val : String(val);
    }

    return String(val);
};

interface MediaImageProps {
    url: string;
    domain: string | null;
}

/**
 * Renders a media URL as an image. On load error, falls back to domain logo.
 * Hover shows image in HoverCard; click opens URL in new tab.
 */
const MediaImage = memo<MediaImageProps>(({ url, domain }) => {
    const [hasError, setHasError] = useState(false);

    const handleClick = useCallback((e: React.MouseEvent) => {
        e.stopPropagation();
        openExternalUrl(url);
    }, [url]);

    if (hasError && domain) {
        return <DomainLogo domain={domain} size={16} />;
    }

    return (
        <HoverCard openDelay={200} closeDelay={100}>
            <HoverCardTrigger asChild>
                <button
                    type="button"
                    className="inline-flex shrink-0 cursor-pointer rounded outline-none"
                    onClick={handleClick}
                    aria-label="Open image in new tab"
                >
                    <img
                        src={url}
                        alt=""
                        role="presentation"
                        className="h-5 w-auto rounded object-cover transition-transform hover:scale-105"
                        onError={() => setHasError(true)}
                    />
                </button>
            </HoverCardTrigger>
            <HoverCardContent
                className="w-auto max-w-[min(120px,80vw)] overflow-hidden rounded-md border p-0"
                sideOffset={8}
            >
                <img src={url} alt="Preview" className="block max-h-64 w-auto max-w-full object-contain" />
            </HoverCardContent>
        </HoverCard>
    );
});
MediaImage.displayName = 'MediaImage';

function OutputTableLink({ id }: { id: string }) {
    const { workbookId, tableId } = useParams<{ workbookId: string; tableId: string }>();
    const tableIds = useContext(WorkbookTableIdsContext);
    if (!workbookId || id === tableId || (tableIds && !tableIds.has(id))) {
        return <span className="shrink-0 text-xs text-muted-foreground">Target table unavailable</span>;
    }
    return (
        <Link
            href={`/workbooks/${encodeURIComponent(workbookId)}/${encodeURIComponent(id)}`}
            prefetch={false}
            onClick={(event) => event.stopPropagation()}
            onKeyDown={(event) => event.stopPropagation()}
            className="shrink-0 text-xs text-primary hover:underline"
        >
            Go to table
        </Link>
    );
}

export interface AGCellRendererProps extends Partial<ICellRendererParams<TableRowData>> {
    columnId: string;
    columnType: string;
    outputTableId?: string;
    /** Column data type (text, boolean, ...). columnType is static/processor/derived. */
    dataType?: string;
    dataSemanticType?: string;
    /** When true, run-cell (play) button is hidden (waterfall child columns). */
    isWaterfallChild?: boolean;
    /** When true, run-cell (play) button is disabled (broken input mapping). */
    hasBrokenMapping?: boolean;
    onRunCell?: (rowId: string, columnId: string) => Promise<boolean> | void;
    /** Callback to open cell details sidebar for non-static columns */
    onCellClick?: (rowId: string, columnId: string, columnType: string, cellData: unknown) => void;
    /** Callback to open JSON response modal for cells with JSON objects */
    onOpenJsonModal?: (jsonData: object, rowId: string, columnId: string) => void;
    /** Display name passed into cellView. Defaults to "The provider". */
    providerLabel?: string;
    /** Key phrase passed into cellView, such as "your Hunter key". */
    keyLabel?: string;
    /** Hosted: the TexAu service that fills this column. */
    service?: TexauService;
    /** Model name for a token-limit message. */
    model?: string;
}

/**
 * AG Grid Cell Renderer - Display only
 * Uses AG Grid's native editing, this component only handles display rendering.
 * Wrapped in memo to prevent re-renders when parent re-renders with same props.
 */
export const AGCellRenderer = memo<AGCellRendererProps>((props) => {
    const v3 = useV3();
    const billing = useBillingEnabled();
    const { richApiRequired } = useCapabilities();
    const { can } = useRole();
    const { openConnectRichApi } = useConnectRichApi();
    const progress = useContext(RunProgressContext);
    const jobs = progress?.jobs ?? LOADING_JOBS;
    const { data, columnId, columnType, dataType, dataSemanticType, isWaterfallChild, hasBrokenMapping, onRunCell, onCellClick, onOpenJsonModal, providerLabel, keyLabel, service, model } = props;

    const searchTerm = useSearchHighlight();

    const [isLocalLoading, setIsLocalLoading] = useState(false);
    const previousShown = useRef<string | undefined>(undefined);
    const [committedShown, setCommittedShown] = useState<string | undefined>(undefined);
    const [fading, setFading] = useState(false);

    // A stuck processing cell becomes the existing failed + interrupted view, which already shows Retry.
    const rawCell = data?.[columnId];
    const providerName = providerLabel?.trim() || 'The provider';
    const keyName = keyLabel?.trim() || `your ${providerName} key`;
    const cellData = useMemo(() => {
        if (!isCellRecord(rawCell)) return rawCell;
        const cell = cellForHosted(rawCell, keyName, richApiRequired, service);
        return v3 ? cellForRun(cell, columnId, jobs) : cell;
    }, [v3, rawCell, columnId, jobs, keyName, richApiRequired, service]);
    const names = progress?.names;
    const view = useMemo(() => cellView(isCellRecord(cellData) ? cellData : undefined, {
        provider: providerName,
        key: keyName,
        model,
        columnName: (id) => names?.[id],
        billing,
        richApiRequired,
        service,
    }), [cellData, providerName, keyName, model, names, billing, richApiRequired, service]);
    const viewBadge = V3_BADGE_STATES.has(view.state as DesignSystemCellStatus)
        ? view.state as DesignSystemCellStatus
        : null;
    const showV3Status = v3 && viewBadge !== null;
    const fix = showV3Status ? fixAction(view.fix) : null;

    // Check if cellData contains a JSON response object (value is an object or array of objects, not a primitive)
    const isJsonResponse = useMemo(() => {
        if (!cellData || typeof cellData !== 'object') return false;
        if (!('value' in cellData && 'status' in cellData)) return false;
        const val = (cellData as { value?: unknown }).value;
        if (typeof val !== 'object' || val === null) return false;
        if (Array.isArray(val)) {
            return val.length > 0 && val.every(item => typeof item === 'object' && item !== null);
        }
        return true;
    }, [cellData]);

    const { value, status, iconUrl } = useMemo(() => {
        if (cellData !== null && typeof cellData === 'object' && 'value' in cellData) {
            const obj = cellData as { value?: unknown; status?: unknown; iconURL?: unknown };
            const extractedValue = obj.value ?? '';
            const extractedStatus = (typeof obj.status === 'string' && VALID_STATUSES.has(obj.status))
                ? obj.status as CellStatus
                : undefined;
            return {
                // An object (e.g. an idle JSON cell in a template preview) shows its primary value, never "[object Object]".
                value: typeof extractedValue === 'string'
                    ? extractedValue
                    : isJsonResponse
                        ? (primaryValue(extractedValue) ?? 'See result')
                        : String(extractedValue ?? ''),
                status: extractedStatus,
                iconUrl: (typeof obj.iconURL === 'string' ? obj.iconURL : null),
            };
        }
        return {
            value: cellData !== null && cellData !== undefined ? String(cellData) : '',
            status: undefined,
            iconUrl: null,
        };
    }, [cellData, isJsonResponse]);

    // Reset local loading when the authoritative status updates or the cell changes
    useEffect(() => {
        setIsLocalLoading(false);
    }, [status, data?.id, columnId]);

    const isShowingStatus = status !== undefined && VALID_STATUSES.has(status);
    const rawValue = cellData !== null && typeof cellData === 'object' && 'value' in cellData
        ? (cellData as { value?: unknown }).value
        : cellData;
    // Only a real boolean or a boolean column renders as Yes/No; a text column holding "true" stays text.
    const boolValue = typeof rawValue === 'boolean' || dataType === 'boolean' ? booleanOf(rawValue) : undefined;
    const populated = rawValue !== null && rawValue !== undefined && rawValue !== ''
        && (!Array.isArray(rawValue) || rawValue.length > 0);
    const processorResult = columnType === 'processor' && view.state === 'found' && populated;
    const showResult = processorResult || (v3 && isJsonResponse && view.state === 'found');
    const resultText = showResult && !processorResult ? primaryValue(rawValue) : undefined;
    const partialWarning = processorResult && isCellRecord(cellData)
        && /^Partial (?:import saved \d+ rows?\.|Salesforce import\.)/.test(cellData.userErrorMessage ?? '')
        ? 'Some rows were saved. The import did not finish.'
        : null;
    const formatted = formatDisplayValue(value, columnType);
    const displayValue = isShowingStatus
        ? status
        : isEmailType(dataSemanticType) ? lowerEmail(formatted) : formatted;
    const shown = boolValue !== undefined && !showResult
        ? (boolValue ? 'Yes' : 'No')
        : showResult
            ? (resultText ? lowerEmail(resultText) : 'See result')
            : String(displayValue);
    // Remember the previous text on the ref. Mount leaves it undefined, so the first paint does not fade.
    // A same-value refresh (grid recycle) keeps committedShown, so this does not run.
    if (committedShown !== shown) {
        previousShown.current = committedShown;
        setCommittedShown(shown);
        if (fading) setFading(false);
    }
    useEffect(() => {
        const previous = previousShown.current;
        if (previous === undefined || previous === shown || prefersReducedMotion()) return;
        ensureCellFadeKeyframes();
        setFading(true);
        const timer = window.setTimeout(() => setFading(false), 200);
        return () => window.clearTimeout(timer);
    }, [shown]);
    const isEmpty = !displayValue && !isShowingStatus;
    const initial =
        (dataSemanticType === 'company' || dataSemanticType === 'domain') && displayValue.trim()
            ? displayValue.trim().charAt(0).toUpperCase()
            : '';
    const cellDetailMessage = useMemo(() => getCellDetailMessage(cellData), [cellData]);
    const hasCellDetailMessage = Boolean(cellDetailMessage);

    // Handle play button click for processor columns
    const handlePlayClick = useCallback(async (e: React.MouseEvent) => {
        e.stopPropagation();
        if (hasBrokenMapping) return;
        if (!onRunCell || !data?.id || !columnId) return;
        setIsLocalLoading(true);
        try {
            const started = await onRunCell(data.id, columnId);
            if (started === false) {
                setIsLocalLoading(false);
            } else {
                // Safety fallback: if no status update arrives within 10s, clear loading
                setTimeout(() => setIsLocalLoading(false), 10_000);
            }
        } catch (error) {
            console.error('Failed to initiate cell run:', error);
            setIsLocalLoading(false);
        }
    }, [hasBrokenMapping, onRunCell, data?.id, columnId]);

    // Handle JSON badge click
    const handleJsonBadgeClick = useCallback((e: React.MouseEvent) => {
        e.stopPropagation();
        if (!onOpenJsonModal || !data?.id || !cellData || typeof cellData !== 'object' || !('value' in cellData)) return;
        const val = (cellData as { value?: unknown }).value;
        const isValidObject = val !== null && val !== undefined && typeof val === 'object' && !Array.isArray(val);
        const isValidArray = Array.isArray(val) && val.length > 0;
        if (isValidObject || isValidArray) {
            onOpenJsonModal(val as object, data.id, columnId);
        } else if (processorResult) {
            onOpenJsonModal({ value: val }, data.id, columnId);
        }
    }, [onOpenJsonModal, data?.id, columnId, cellData, processorResult]);

    // Handle cell click for non-static columns - opens sidebar
    const handleCellClick = useCallback(() => {
        if (onCellClick && data?.id && columnId && columnType !== 'static') {
            onCellClick(data.id, columnId, columnType, cellData);
        }
    }, [onCellClick, data?.id, columnId, columnType, cellData]);

    // Runnable column checks; hide run cell for waterfall child columns
    // `out` is used for Outgoing Webhook columns and should be manually runnable per-cell.
    const isProcessorColumn = columnType === 'processor';
    const isDerivedColumn = columnType === 'derived';
    const isOutgoingWebhookColumn = columnType === 'out';
    const showPlayButton = (isProcessorColumn || isDerivedColumn || isOutgoingWebhookColumn)
        && onRunCell
        && !isWaterfallChild
        && !hasBrokenMapping
        && status !== CELL_STATUSES.PROCESSING
        && view.state !== 'running'
        && !isLocalLoading
        && !v3;
    const isClickable = columnType !== 'static' && onCellClick;
    const playLabel = v3 && view.fix === 'retry' ? 'Retry' : 'Run cell execution';
    // Flag-on cells show Run, Retry and the running bar in place (workbook.js:164-176).
    const columnName = props.colDef?.headerName || 'this column';
    const v3Runnable = v3 && (isProcessorColumn || isDerivedColumn || isOutgoingWebhookColumn)
        && Boolean(onRunCell) && !isWaterfallChild && !hasBrokenMapping && can('member');
    const v3Running = v3 && (view.state === 'running' || isLocalLoading);
    const v3Unrun = v3Runnable && !v3Running && view.state === 'empty' && isEmpty;
    const v3Retry = v3Runnable && !v3Running && view.state === 'failed';
    const hoverTitle = processorResult
        ? (partialWarning ?? 'See result')
        : showV3Status
        ? (cellDetailMessage || view.message || '')
        : isEmpty
            ? 'Double-click to edit'
            : (cellDetailMessage || (showResult ? (resultText ?? 'See result') : String(displayValue)));

    // Get domain for URL columns (logo or media image fallback)
    const domain = useMemo(() => {
        if (dataSemanticType === 'domain' && value) return extractDomain(String(value));
        if (dataSemanticType === 'url' && value && isMediaUrl(String(value))) return extractDomain(String(value));
        return null;
    }, [dataSemanticType, value]);

    // Simple boolean derivations — no memo needed for these cheap expressions
    const isMediaImage = dataSemanticType === 'url' && !!value && isMediaUrl(String(value));
    const isUrlLink = (dataSemanticType === 'url' || dataSemanticType === 'linkedinProfileUrl') && !!value && !isMediaUrl(String(value));

    const handleUrlLinkClick = useCallback((e: React.MouseEvent) => {
        e.stopPropagation();
        openExternalUrl(value);
    }, [value]);

    return (
        <div
            className={`group/cell flex h-full min-h-9 w-full items-center overflow-hidden ${isClickable ? 'cursor-pointer hover:bg-muted/30' : ''}`}
            style={fading ? { animation: `${CELL_FADE_NAME} 200ms var(--ease-soft)` } : undefined}
            title={v3 && typeof props.value === 'string' && !showV3Status ? undefined : hoverTitle}
            onClick={isClickable ? handleCellClick : undefined}
            onKeyDown={isClickable ? (e) => { if (e.key === 'Enter' && e.currentTarget === e.target) handleCellClick(); } : undefined}
            role={isClickable && !showResult ? 'button' : undefined}
            tabIndex={isClickable && !showResult ? 0 : undefined}
            aria-label={isEmpty && !showV3Status ? 'Empty cell, double-click to edit' : undefined}
        >
            {isJsonResponse && !showV3Status && !v3 && !processorResult ? (
                <div className="flex w-full items-center justify-between">
                    <button
                        type="button"
                        onClick={handleJsonBadgeClick}
                        className={`px-2 py-1 ${v3 ? 'text-sm' : 'text-xs'} bg-accent text-primary rounded hover:bg-primary/24 transition-colors font-medium`}
                        aria-label="View response data"
                        title="Click to view response data"
                    >
                        View Response
                    </button>
                    {cellData?.isManualOverride ? (
                        <span
                            data-testid="cell-manual-override-lock"
                            aria-label="Manually overridden (locked)"
                            title="Manually overridden (locked)"
                            className="mr-1 inline-flex shrink-0 items-center text-muted-foreground"
                        >
                            <Lock className="size-3" />
                        </span>
                    ) : null}
                    {showPlayButton ? (
                        <button
                            type="button"
                            onClick={handlePlayClick}
                            className={PLAY_BUTTON_CLASS}
                            aria-label={playLabel}
                            title={playLabel}
                        >
                            <Play className="size-3.5 fill-primary text-primary" />
                        </button>
                    ) : null}
                </div>
            ) : (
                <>
                    <div className="flex min-w-0 flex-1 items-center gap-2 overflow-hidden">
                        {v3Running ? <StatusChip kind="running" /> : null}
                        {v3Unrun ? (
                            <button
                                type="button"
                                onClick={handlePlayClick}
                                className={`flex shrink-0 items-center gap-1 rounded px-1.5 py-0.5 ${v3 ? 'text-sm' : 'text-xs'} text-muted-foreground hover:bg-muted hover:text-foreground`}
                                aria-label={`Run ${columnName} on this row`}
                            >
                                <Play aria-hidden="true" className="size-3" />
                                Run
                            </button>
                        ) : null}
                        {isEmpty && !showV3Status && !v3Unrun && !v3Running ? (
                            /* Empty placeholder - no text content to avoid clipboard issues */
                            <span className="text-muted-foreground/50 text-xs italic" aria-hidden="true" />
                        ) : null}
                        {!v3 && !isEmpty && isShowingStatus && isValidCellStatus(status) ? (
                            /* Status badge display using design system component */
                            <CellStatusBadge status={status} cellData={cellData} mode="badge" />
                        ) : null}
                        {showV3Status && viewBadge && !v3Running ? (
                            <span className="flex min-w-0 flex-1 items-center gap-2 overflow-hidden">
                                {view.state === 'failed' ? <StatusChip kind="failed" /> : null}
                                {view.state === 'no-match' ? <StatusChip kind="not_found" /> : null}
                                {view.state === 'failed' && hoverTitle ? (
                                    <Popover>
                                        <PopoverTrigger asChild>
                                            <button
                                                type="button"
                                                className="flex h-7 min-w-7 flex-1 items-center gap-1 overflow-hidden rounded text-left hover:bg-muted"
                                                aria-label={`Explain why ${columnName} failed`}
                                                onClick={(event) => event.stopPropagation()}
                                            >
                                                <Info aria-hidden="true" className="size-4 shrink-0" />
                                                <span className="min-w-0 truncate text-sm">{view.message || hoverTitle}</span>
                                            </button>
                                        </PopoverTrigger>
                                        <PopoverContent className="w-auto max-w-[min(20rem,calc(100dvw-24px))] whitespace-pre-wrap break-words p-3 text-sm">
                                            {hoverTitle}
                                        </PopoverContent>
                                    </Popover>
                                ) : null}
                                {view.state === 'no-match' && view.message && view.message !== 'No match' ? (
                                    <span className="min-w-0 truncate text-sm">{view.message}</span>
                                ) : null}
                                {view.state === 'failed' || view.state === 'no-match' ? null : (
                                    <CellStatusBadge
                                        status={viewBadge}
                                        cellData={cellData}
                                        mode="text"
                                        label={view.message}
                                        className="min-w-0 truncate"
                                    />
                                )}
                                {fix ? (
                                    'href' in fix ? (
                                        <a
                                            href={fix.href}
                                            className="shrink-0 text-primary underline"
                                            onClick={(event) => event.stopPropagation()}
                                        >
                                            {fix.label}
                                        </a>
                                    ) : (
                                        <button
                                            type="button"
                                            className="shrink-0 cursor-pointer text-primary underline"
                                            onClick={(event) => {
                                                event.stopPropagation();
                                                openConnectRichApi(() => {
                                                    if (data?.id && columnId) {
                                                        void onRunCell?.(data.id, columnId);
                                                    }
                                                });
                                            }}
                                        >
                                            {fix.label}
                                        </button>
                                    )
                                ) : null}
                                {v3Retry ? (
                                    <button
                                        type="button"
                                        onClick={handlePlayClick}
                                        className={`shrink-0 rounded px-1.5 py-0.5 ${v3 ? 'text-sm' : 'text-xs'} hover:bg-muted`}
                                        aria-label={view.fix === 'rerun' ? `Run again: ${columnName} on this row` : `Retry ${columnName} on this row`}
                                    >
                                        {view.fix === 'rerun' ? 'Run again' : 'Retry'}
                                    </button>
                                ) : null}
                            </span>
                        ) : null}
                        {showResult ? (
                            <CellDetailPopover cellData={processorResult ? undefined : cellData} className="flex min-w-0 flex-1 items-center gap-2 overflow-hidden">
                                <button
                                    type="button"
                                    onClick={handleJsonBadgeClick}
                                    aria-label={`Open result: ${resultText ? lowerEmail(resultText) : 'See result'}`}
                                    className={`min-w-0 truncate text-left text-sm leading-5 underline-offset-2 hover:underline ${resultText ? 'text-foreground' : 'text-muted-foreground'}`}
                                >
                                    {resultText
                                        ? (() => {
                                            const shown = lowerEmail(resultText);
                                            return searchTerm ? highlightMatches(shown, searchTerm) : shown;
                                        })()
                                        : 'See result'}
                                </button>
                            </CellDetailPopover>
                        ) : null}
                        {partialWarning && (
                            <span role="img" aria-label="Partial results" title={partialWarning} className="shrink-0 text-warning">
                                <TriangleAlert className="size-3.5" aria-hidden="true" />
                            </span>
                        )}
                        {showResult && props.outputTableId && <OutputTableLink id={props.outputTableId} />}
                        {!isEmpty && !isShowingStatus && !showV3Status && !showResult ? (
                            <CellDetailPopover cellData={cellData} className="flex min-w-0 flex-1 items-center gap-2 overflow-hidden">
                                {isUrlLink ? (
                                    <button
                                        type="button"
                                        onClick={handleUrlLinkClick}
                                        className="shrink-0 rounded outline-none"
                                        aria-label="Open link in new tab"
                                        title="Open link in new tab"
                                    >
                                        <SquareArrowOutUpRight className="size-4 text-muted-foreground" aria-hidden />
                                    </button>
                                ) : null}
                                {!isUrlLink && isMediaImage && value ? (
                                    <MediaImage url={value} domain={domain} />
                                ) : !isUrlLink && domain && dataSemanticType !== 'domain' ? (
                                    <DomainLogo domain={domain} size={16} />
                                ) : iconUrl ? (
                                    <AssetIcon src={iconUrl} alt="" className="size-4" />
                                ) : null}
                                {initial ? (
                                    <span
                                        aria-hidden
                                        className="flex size-4 shrink-0 items-center justify-center rounded-sm bg-soft-grape/40 text-xs font-normal leading-none"
                                    >
                                        {initial}
                                    </span>
                                ) : null}
                                <span
                                    className={`block min-w-0 flex-1 truncate font-sans font-normal text-sm leading-[1.2] ${hasCellDetailMessage ? 'text-destructive' : 'text-foreground'}`}
                                >
                                    {boolValue !== undefined ? (
                                        <span className="inline-flex items-center gap-1.5">
                                            <span aria-hidden className={`size-2 rounded-full ${boolValue ? 'bg-success' : 'bg-muted-foreground/40'}`} />
                                            {boolValue ? 'Yes' : 'No'}
                                        </span>
                                    ) : searchTerm ? highlightMatches(String(displayValue), searchTerm) : displayValue}
                                </span>
                            </CellDetailPopover>
                        ) : null}
                    </div>
                    {cellData?.isManualOverride ? (
                        <span
                            data-testid="cell-manual-override-lock"
                            aria-label="Manually overridden (locked)"
                            title="Manually overridden (locked)"
                            className="mr-1 inline-flex shrink-0 items-center text-muted-foreground"
                        >
                            <Lock className="size-3" />
                        </span>
                    ) : null}
                    {showPlayButton ? (
                        <button
                            type="button"
                            onClick={handlePlayClick}
                            className={PLAY_BUTTON_CLASS}
                            aria-label={playLabel}
                            title={playLabel}
                        >
                            <Play className="size-3.5 fill-primary text-primary" />
                        </button>
                    ) : null}
                </>
            )}
        </div>
    );
});
AGCellRenderer.displayName = 'AGCellRenderer';

/**
 * Value getter for AG Grid - extracts value from {value, status} objects
 */
export const createValueGetter = (columnId: string, emptyValue: "" | null = "") => {
    return (params: { data: TableRowData | undefined }) => {
        const cellData = params.data?.[columnId];
        if (cellData && typeof cellData === 'object' && 'value' in cellData) {
            return (cellData as { value?: unknown }).value ?? emptyValue;
        }
        return cellData ?? emptyValue;
    };
};

/**
 * Value setter for AG Grid - updates value in {value, status} objects
 */
export const createValueSetter = (columnId: string, opts?: { email?: boolean; number?: boolean }) => {
    return (params: { data: TableRowData; newValue: unknown }) => {
        if (opts?.number) {
            const previous = createValueGetter(columnId)(params);
            if (
                params.newValue === undefined ||
                (typeof params.newValue === "number" && (!Number.isFinite(params.newValue) || Math.abs(params.newValue) > Number.MAX_SAFE_INTEGER)) ||
                (params.newValue === null && previous === "")
            ) {
                return false;
            }
        }
        const newValue = opts?.email && typeof params.newValue === 'string' ? lowerEmail(params.newValue) : params.newValue;
        const cellData = params.data[columnId];
        if (cellData && typeof cellData === 'object' && 'value' in cellData) {
            // A new object, not an in-place edit: the renderer memoizes on the cell object, so a mutated one never repaints (QA-007).
            params.data[columnId] = { ...cellData, value: newValue };
        } else {
            params.data[columnId] = newValue;
        }
        return true;
    };
};
