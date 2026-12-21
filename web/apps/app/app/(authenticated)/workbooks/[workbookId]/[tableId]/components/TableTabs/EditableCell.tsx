import { Input } from '@repo/design-system/components/ui/input';
import { handleError } from '@repo/design-system/lib/utils';
import type { CellContext } from '@tanstack/react-table';
import Image from 'next/image';
import type React from 'react';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';

/**
 * Cell status values that should be displayed instead of the cell value
 */
const CELL_STATUSES = {
    PROCESSING: 'processing',
    FAILED: 'failed',
    PENDING: 'pending',
    CONDITION_NOT_MET: 'condition_not_met',
    SKIPPED: 'skipped',
    NOT_FOUND: 'not_found',
} as const;

/**
 * Array of statuses that should be displayed
 */
const STATUSES_TO_SHOW = [
    CELL_STATUSES.PROCESSING,
    CELL_STATUSES.FAILED,
    CELL_STATUSES.PENDING,
    CELL_STATUSES.CONDITION_NOT_MET,
    CELL_STATUSES.SKIPPED,
    CELL_STATUSES.NOT_FOUND,
] as const;

/**
 * Type for cell status values
 */
type CellStatus = typeof STATUSES_TO_SHOW[number];

/**
 * Type for cell value structure - can be an object with a value property or a direct value
 */
type CellValue =
    | { value?: string | null }
    | string
    | number
    | Date
    | null
    | undefined;

/**
 * Type for row data that includes status information
 */
interface RowDataWithStatus {
    [key: string]: {
        status?: CellStatus;
        value?: string | null;
    } | string | number | Date | null | undefined;
}

/**
 * Props for the EditableCell component
 * @template T - The row data type, must have an id property
 */
interface EditableCellProps<T> {
    /** The cell context from TanStack Table */
    cell: CellContext<T, unknown>;
    /** The column identifier */
    columnId: string;
    /** The type of column (date, number, text, processor, url) */
    columnType: string;
    /** Callback function to handle cell value updates */
    onUpdate: (rowId: string, columnId: string, value: string) => Promise<void>;
    /** Optional callback to run cell execution (for processor columns) */
    onRunCell?: (rowId: string, columnId: string) => void;
}

/** Regex to extract domain from URL - defined at module level for performance */
const DOMAIN_REGEX = /^(?:https?:\/\/)?(?:www\.)?([a-zA-Z0-9][-a-zA-Z0-9]*\.[a-zA-Z]{2,})/;

/**
 * Extracts domain from a URL string
 * @param url - The URL string to extract domain from
 * @returns The domain or null if invalid
 */
const extractDomain = (url: string): string | null => {
    if (!url) {
        return null;
    }
    try {
        // If it doesn't have a protocol, add one for parsing
        const urlWithProtocol = url.startsWith('http') ? url : `https://${url}`;
        const urlObj = new URL(urlWithProtocol);
        return urlObj.hostname.replace('www.', '');
    } catch {
        // Try to extract domain from simple string (e.g., "example.com")
        const domainMatch = url.match(DOMAIN_REGEX);
        return domainMatch ? domainMatch[1] : null;
    }
};

/**
 * DomainLogo component that displays a company logo from the API
 */
const DomainLogo = ({ domain, size = 16 }: { domain: string; size?: number }) => {
    const [hasError, setHasError] = useState(false);

    if (hasError) {
        return null;
    }

    return (
        <Image
            src={`https://logos-api.apistemic.com/domain:${domain}`}
            alt=""
            width={size}
            height={size}
            className="shrink-0 rounded-sm object-contain"
            onError={() => setHasError(true)}
            unoptimized
        />
    );
};

/**
 * Extracts the string value from a cell value, handling both object and direct value structures
 * @param cellValue - The cell value which can be an object with a value property or a direct value
 * @returns The extracted string value, or empty string if null/undefined
 */
const extractCellValue = (cellValue: unknown): string => {
    if (cellValue && typeof cellValue === 'object' && 'value' in cellValue) {
        const valueObj = cellValue as { value?: string | null };
        return valueObj.value ?? '';
    }
    if (cellValue !== null && cellValue !== undefined) {
        return String(cellValue);
    }
    return '';
};

/**
 * Formats a display value based on the column type
 * @param val - The value to format
 * @param columnType - The type of column (date, number, text)
 * @returns The formatted string value
 */
const formatDisplayValue = (val: unknown, columnType: string): string => {
    if (val === null || val === undefined) {
        return '';
    }

    switch (columnType) {
        case 'date':
            if (val instanceof Date) {
                // Use consistent date formatting with locale and options
                return val.toLocaleDateString('en-US', {
                    year: 'numeric',
                    month: '2-digit',
                    day: '2-digit',
                });
            }
            if (typeof val === 'string') {
                try {
                    const date = new Date(val);
                    if (!isNaN(date.getTime())) {
                        return date.toLocaleDateString('en-US', {
                            year: 'numeric',
                            month: '2-digit',
                            day: '2-digit',
                        });
                    }
                    return val;
                } catch {
                    return val;
                }
            }
            return String(val);
        case 'number':
            return String(val);
        default:
            return String(val);
    }
};

/**
 * EditableCell component that allows inline editing of table cell values
 * Supports different column types (text, number, date) and displays status badges for certain states
 * 
 * @template T - The row data type, must have an id property
 * @param props - The component props
 * @returns The rendered editable cell component
 */
export function EditableCell<T extends { id: string }>({
    cell,
    columnId,
    columnType,
    onUpdate,
    onRunCell,
}: EditableCellProps<T>) {
    // Initialize value from cell, extracting the actual value
    const initialValue = useMemo(() => {
        return extractCellValue(cell.getValue());
    }, [cell]);

    const [value, setValue] = useState<string>(initialValue);
    const [isEditing, setIsEditing] = useState(false);
    const [isSaving, setIsSaving] = useState(false);
    const [error, setError] = useState<string | null>(null);
    const inputRef = useRef<HTMLInputElement>(null);
    const isMountedRef = useRef(true);
    const updateAbortControllerRef = useRef<AbortController | null>(null);

    // Get row data with proper typing
    const rowData = useMemo(() => {
        return cell.row?.original as unknown as RowDataWithStatus;
    }, [cell]);

    // Memoize status calculation
    const status = useMemo(() => {
        const columnData = rowData?.[columnId];
        if (columnData && typeof columnData === 'object' && 'status' in columnData) {
            return columnData.status;
        }
        return undefined;
    }, [rowData, columnId]);

    // Memoize status display check
    const isShowingStatus = useMemo(() => {
        return status !== undefined && STATUSES_TO_SHOW.includes(status as CellStatus);
    }, [status]);

    // Update local value when cell value changes (only when not editing to prevent race conditions)
    useEffect(() => {
        if (!isEditing) {
            const currentValue = extractCellValue(cell.getValue());
            setValue(currentValue);
            setError(null);
        }
    }, [cell, isEditing]);

    // Cleanup on unmount
    useEffect(() => {
        isMountedRef.current = true;
        return () => {
            isMountedRef.current = false;
            // Abort any pending update requests
            if (updateAbortControllerRef.current) {
                updateAbortControllerRef.current.abort();
            }
        };
    }, []);

    // Focus input when editing starts
    useEffect(() => {
        if (isEditing && inputRef.current) {
            // Use requestAnimationFrame to ensure DOM is ready
            requestAnimationFrame(() => {
                if (inputRef.current && isMountedRef.current) {
                    inputRef.current.focus();
                    inputRef.current.select();
                }
            });
        }
    }, [isEditing]);

    /**
     * Handles double-click to start editing
     */
    const handleDoubleClick = useCallback(() => {
        // Ensure value is initialized (empty string for empty cells)
        if (value === null || value === undefined) {
            setValue('');
        }
        setError(null);
        setIsEditing(true);
    }, [value]);

    /**
     * Handles blur event to save the cell value
     */
    const handleBlur = useCallback(async () => {
        if (!isEditing || !isMountedRef.current) return;

        setIsEditing(false);
        const newValue = value ?? '';
        const cellValue = cell.getValue();
        const originalValue = extractCellValue(cellValue);

        // Only update if value changed
        if (newValue !== originalValue) {
            setIsSaving(true);
            setError(null);

            // Abort any previous update
            if (updateAbortControllerRef.current) {
                updateAbortControllerRef.current.abort();
            }

            // Create new abort controller for this update
            const abortController = new AbortController();
            updateAbortControllerRef.current = abortController;

            try {
                await onUpdate(cell.row.original.id, columnId, newValue);

                // Check if component is still mounted and request wasn't aborted
                if (!isMountedRef.current || abortController.signal.aborted) {
                    return;
                }
            } catch (error) {
                // Check if component is still mounted and request wasn't aborted
                if (!isMountedRef.current || abortController.signal.aborted) {
                    return;
                }

                const errorMessage = error instanceof Error ? error.message : 'Failed to update cell value';
                console.error('Failed to update cell:', error);

                // Show user-visible error feedback
                handleError(error);

                setError(errorMessage);
                // Revert to original value on error
                setValue(originalValue);
            } finally {
                if (isMountedRef.current && !abortController.signal.aborted) {
                    setIsSaving(false);
                    updateAbortControllerRef.current = null;
                }
            }
        }
    }, [isEditing, value, cell, columnId, onUpdate]);

    /**
     * Handles keyboard events (Enter to save, Escape to cancel)
     */
    const handleKeyDown = useCallback(async (e: React.KeyboardEvent<HTMLInputElement>) => {
        if (e.key === 'Enter') {
            e.preventDefault();
            await handleBlur();
        } else if (e.key === 'Escape') {
            e.preventDefault();
            const cellValue = cell.getValue();
            const originalValue = extractCellValue(cellValue);
            setValue(originalValue);
            setError(null);
            setIsEditing(false);
        }
    }, [cell, handleBlur]);

    /**
     * Handles input change events
     */
    const handleChange = useCallback((e: React.ChangeEvent<HTMLInputElement>) => {
        setValue(e.target.value);
        setError(null);
    }, []);

    // Memoize formatted display value
    const displayValue = useMemo(() => {
        return isShowingStatus ? status : formatDisplayValue(value, columnType);
    }, [isShowingStatus, status, value, columnType]);

    const isEmpty = !displayValue && !isShowingStatus;

    // Processor column logic - must be defined before any returns
    const isProcessorColumn = columnType === "processor";
    const rowId = cell.row.original.id;

    // Handle play button click for processor columns
    const handlePlayClick = useCallback((e: React.MouseEvent) => {
        e.stopPropagation();
        if (onRunCell && rowId && columnId) {
            onRunCell(rowId, columnId);
        }
    }, [onRunCell, rowId, columnId]);

    // Render editing state
    if (isEditing) {
        const textColor = isShowingStatus ? 'text-primary' : 'text-foreground';
        const inputType = columnType === 'number' ? 'number' : columnType === 'date' ? 'date' : 'text';

        return (
            <Input
                ref={inputRef}
                value={value ?? ''}
                onChange={handleChange}
                onBlur={handleBlur}
                onKeyDown={handleKeyDown}
                className="h-full w-full"
                showBorder={false}
                inputClassName={`h-full w-full rounded-none border-0 bg-transparent px-4 py-0 font-sans text-sm font-light leading-[1.2] shadow-none outline-none ring-0 focus:border-0 focus:shadow-none focus:ring-0 ${textColor}`}
                type={inputType}
                disabled={isSaving}
                aria-label={`Edit ${columnId} cell`}
                aria-busy={isSaving}
                aria-describedby={error ? `${columnId}-error` : undefined}
            />
        );
    }

    // Render display state
    return (
        <div
            className="group/cell flex h-full min-h-[36px] max-w-[200px] cursor-text items-center overflow-hidden px-4 transition-colors hover:bg-muted/30"
            onDoubleClick={handleDoubleClick}
            onClick={(e) => {
                // Allow single click to start editing for empty cells
                if (isEmpty && !isEditing) {
                    handleDoubleClick();
                }
            }}
            title={isEmpty ? "Click to add value" : "Double-click to edit"}
            role="gridcell"
            aria-label={`${columnId} cell${isEmpty ? ', empty' : `, value: ${displayValue}`}`}
            aria-readonly={false}
            tabIndex={0}
            onKeyDown={(e) => {
                // Allow Enter or Space to start editing
                if ((e.key === 'Enter' || e.key === ' ') && !isEditing) {
                    e.preventDefault();
                    handleDoubleClick();
                }
            }}
        >
            <div className="flex min-w-0 flex-1 items-center gap-2 overflow-hidden">
                {isSaving ? (
                    <span
                        className='text-muted-foreground text-xs'
                        aria-live="polite"
                        aria-atomic="true"
                    >
                        Saving...
                    </span>
                ) : error ? (
                    <span
                        id={`${columnId}-error`}
                        className='text-destructive text-xs'
                        aria-live="assertive"
                        aria-atomic="true"
                    >
                        Error: {error}
                    </span>
                ) : (
                    !isEmpty && (
                        <>
                            {/* Show domain logo for URL type cells */}
                            {(columnType === 'url' || columnType === 'domain') && extractDomain(String(value)) && (
                                <DomainLogo domain={extractDomain(String(value)) as string} size={16} />
                            )}
                            <span
                                className={`block min-w-0 flex-1 truncate font-sans font-light text-sm leading-[1.2] ${isShowingStatus ? 'text-primary' : 'text-foreground'}`}
                                aria-label={displayValue}
                            >
                                {displayValue}
                            </span>
                        </>
                    )
                )}
            </div>
            {/* TODO: WILL ADD LATER */}
            {/* {isProcessorColumn && onRunCell && (
                <button
                    onClick={handlePlayClick}
                    className="opacity-0 group-hover/cell:opacity-100 transition-opacity flex items-center justify-center w-5 h-5 rounded hover:bg-muted/50 cursor-pointer ml-1 flex-shrink-0"
                    aria-label="Run cell execution"
                    title="Run cell execution"
                >
                    <Play className="w-3 h-3 text-foreground" />
                </button>
            )} */}
        </div>
    );
}

