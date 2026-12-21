/**
 * Cell Status Badge Component
 * 
 * A specialized badge component for displaying cell execution statuses
 * in AG Grid tables. Maps status types to appropriate badge variants.
 * 
 * Status Types:
 * - processing: Indicates cell is being processed
 * - failed: Cell execution failed
 * - pending: Cell is queued for execution
 * - condition_not_met: Conditional logic not satisfied
 * - skipped: Cell execution was skipped
 * - not_found: Required data not found
 * - queued: Waiting to run
 * - running: Run is in progress
 * - no-match: Providers found nothing. Pass label to show the reason.
 */

import * as React from "react";
import { Loader2 } from "lucide-react";
import { Badge } from "./badge";
import { Popover, PopoverContent, PopoverTrigger } from "./popover";
import { cn } from "../../lib/utils";

export type CellStatus =
  | 'processing'
  | 'failed'
  | 'pending'
  | 'condition_not_met'
  | 'skipped'
  | 'not_found'
  | 'validation_failed'
  | 'queued'
  | 'running'
  | 'no-match';

export interface CellStatusBadgeProps extends React.ComponentProps<'span'> {
  status: CellStatus;
  /**
   * Display mode:
   * - 'badge': Shows as a full badge with background color
   * - 'text': Shows as colored text only (for inline display)
   */
  mode?: 'badge' | 'text';
  cellData?: unknown;
  /** Visible label. When set, this replaces the default status text. */
  label?: string;
}

/**
 * Maps cell status to badge variant and display text
 */
const getStatusConfig = (status: CellStatus) => {
  switch (status) {
    case 'processing':
      return {
        variant: 'running' as const,
        text: 'Processing',
        textColor: 'text-running',
        showLoader: true,
        badgeClassName: undefined,
      };
    case 'failed':
      return {
        variant: 'destructive' as const,
        text: 'Failed',
        textColor: 'text-destructive',
        showLoader: false,
        badgeClassName: undefined,
      };
    case 'pending':
      return {
        variant: 'warning' as const,
        text: 'Pending',
        textColor: 'text-foreground',
        showLoader: false,
        badgeClassName: undefined,
      };
    case 'condition_not_met':

      return {
        variant: 'secondary' as const,
        text: 'Condition Not Met',
        textColor: 'text-muted-foreground',
        showLoader: false,
        badgeClassName: undefined,
      };
    case 'validation_failed':
      return {
        variant: 'secondary' as const,
        text: 'Validation Failed',
        textColor: 'text-muted-foreground',
        showLoader: false,
        badgeClassName: undefined,
      };
    case 'skipped':
      return {
        variant: 'secondary' as const,
        text: 'Skipped',
        textColor: 'text-muted-foreground',
        showLoader: false,
        badgeClassName: undefined,
      };
    case 'not_found':
      return {
        variant: 'warning' as const,
        text: 'Not Found',
        textColor: 'text-warning',
        showLoader: false,
        badgeClassName: undefined,
      };
    case 'queued':
      return {
        variant: 'warning' as const,
        text: 'Queued',
        textColor: 'text-foreground',
        showLoader: false,
        badgeClassName: undefined,
      };
    case 'running':
      return {
        variant: 'running' as const,
        text: 'Running',
        textColor: 'text-running',
        showLoader: true,
        badgeClassName: undefined,
      };
    case 'no-match':
      return {
        variant: 'warning' as const,
        text: 'No match',
        textColor: 'text-warning',
        showLoader: false,
        badgeClassName: undefined,
      };
    default:
      return {
        variant: 'default' as const,
        text: status,
        textColor: 'text-primary',
        showLoader: false,
        badgeClassName: undefined,
      };
  }
};

const getCellDetailString = (
  cellData: unknown,
  key: 'userErrorMessage' | 'validationError',
): string => {
  const value = (cellData as Record<string, unknown> | null)?.[key];
  return typeof value === 'string' ? value.trim() : '';
};

/** Combined user/validation messages from a cell data object */
export const getCellDetailMessage = (cellData: unknown): string => {
  const userErrorMessage = getCellDetailString(cellData, 'userErrorMessage');
  const validationError = getCellDetailString(cellData, 'validationError');
  return [userErrorMessage, validationError].filter(Boolean).join('\n\n');
};

export interface CellDetailPopoverProps {
  cellData?: unknown;
  children: React.ReactNode;
  className?: string;
}

/**
 * Wraps cell content with a hover popover when userErrorMessage or validationError is set.
 * Used for idle cells that still display a value (not a status badge).
 */
export const CellDetailPopover = ({
  cellData,
  children,
  className,
}: CellDetailPopoverProps) => {
  const detailMessage = getCellDetailMessage(cellData);
  const [open, setOpen] = React.useState(false);
  const closeTimeoutRef = React.useRef<ReturnType<typeof setTimeout> | null>(null);

  const clearCloseTimeout = React.useCallback(() => {
    if (closeTimeoutRef.current) {
      clearTimeout(closeTimeoutRef.current);
      closeTimeoutRef.current = null;
    }
  }, []);

  const handleTriggerMouseLeave = React.useCallback(() => {
    closeTimeoutRef.current = setTimeout(() => setOpen(false), 150);
  }, []);

  const handleOpen = React.useCallback(() => {
    clearCloseTimeout();
    setOpen(true);
  }, [clearCloseTimeout]);

  const handleContentMouseLeave = React.useCallback(() => setOpen(false), []);

  if (!detailMessage) {
    return <>{children}</>;
  }

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <span
          className={cn('inline-flex min-w-0 max-w-full items-center', className)}
          onMouseEnter={handleOpen}
          onMouseLeave={handleTriggerMouseLeave}
        >
          {children}
        </span>
      </PopoverTrigger>
      <PopoverContent
        side="top"
        sideOffset={6}
        onMouseEnter={handleOpen}
        onMouseLeave={handleContentMouseLeave}
        className="w-auto max-w-[min(20rem,calc(100dvw-24px))] p-3 text-sm whitespace-pre-wrap"
      >
        {detailMessage}
      </PopoverContent>
    </Popover>
  );
};

/**
 * Cell Status Badge
 * 
 * Displays cell execution status with appropriate styling.
 * Can be rendered as a badge or text-only for inline display.
 */
export const CellStatusBadge = React.forwardRef<
  HTMLSpanElement,
  CellStatusBadgeProps
>(({ status, mode = 'text', className, cellData, label, ...props }, ref) => {
  const config = getStatusConfig(status);
  const text = label && label.trim() ? label : config.text;
  const detailMessage = getCellDetailMessage(cellData);
  const hasHoverDetail = Boolean(detailMessage);

  if (mode === 'text') {
    const content = (
      <span
        ref={ref}
        className={cn(
          "inline-flex items-center gap-1 font-sans font-light text-sm leading-[1.2]",
          config.textColor,
          className
        )}
        {...props}
      >
        {config.showLoader && (
          <Loader2
            className="size-3 shrink-0 motion-safe:animate-spin"
            aria-hidden
          />
        )}
        {text}
      </span>
    );

    if (!hasHoverDetail) return content;

    return <CellDetailPopover cellData={cellData}>{content}</CellDetailPopover>;
  }

  const content = (
    <Badge
      ref={ref}
      variant={config.variant}
      className={cn(
        "inline-flex items-center gap-1.5 text-xs",
        config.badgeClassName,
        className
      )}
      {...props}
    >
      {config.showLoader && (
        <Loader2
          className="size-3 shrink-0 motion-safe:animate-spin"
          aria-hidden
        />
      )}
      {text}
    </Badge>
  );

  if (!hasHoverDetail) return content;

  return <CellDetailPopover cellData={cellData}>{content}</CellDetailPopover>;
});

CellStatusBadge.displayName = "CellStatusBadge";
