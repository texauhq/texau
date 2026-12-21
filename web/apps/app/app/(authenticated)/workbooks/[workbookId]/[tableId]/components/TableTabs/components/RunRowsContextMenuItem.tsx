'use client';

import { Coins, Play } from 'lucide-react';
import { memo, useCallback } from 'react';

/**
 * Props passed by AG Grid context menu when using menuItem + menuItemParams.
 * Standard params (name, disabled, action, closeMenu) plus our menuItemParams (totalCredits).
 */
export interface RunRowsContextMenuItemParams {
    name: string;
    disabled?: boolean;
    action?: () => void;
    closeMenu?: () => void;
    /** Total credit estimate; when > 0, shows pill with green coin + "~N" */
    totalCredits?: number;
    /** Called when item becomes active (hover); required for keyboard/hover */
    onActiveChange?: (active: boolean) => void;
    /** Whether the item is currently active (hovered/focused) */
    active?: boolean;
}

/**
 * Custom context menu item: [Play icon] Run N row(s)  [pill: coin ~X]
 * Matches design: play icon left, label center, credits pill right.
 */
export const RunRowsContextMenuItem = memo((props: RunRowsContextMenuItemParams) => {
    const {
        name,
        disabled = false,
        action,
        closeMenu,
        totalCredits = 0,
        onActiveChange,
        active = false,
    } = props;

    const handleClick = useCallback(() => {
        if (!disabled && action) {
            action();
            closeMenu?.();
        }
    }, [disabled, action, closeMenu]);

    const handleMouseEnter = useCallback(() => {
        onActiveChange?.(true);
    }, [onActiveChange]);

    const handleMouseLeave = useCallback(() => {
        onActiveChange?.(false);
    }, [onActiveChange]);

    return (
        <div
            role="menuitem"
            tabIndex={-1}
            className={
                'ag-menu-option flex w-full cursor-pointer items-center gap-1  pr-3  text-sm text-foreground outline-none ' +
                (active ? 'ag-menu-option-active bg-muted' : '') +
                (disabled ? 'pointer-events-none opacity-50' : '')
            }
            onClick={handleClick}
            onMouseEnter={handleMouseEnter}
            onMouseLeave={handleMouseLeave}
            onKeyDown={(e) => {
                if (e.key === 'Enter' || e.key === ' ') {
                    e.preventDefault();
                    handleClick();
                }
            }}
        >
            <span className="ag-menu-option-part ag-menu-option-icon flex shrink-0 items-center justify-center text-muted-foreground">
                <Play className="h-4 w-4" strokeWidth={2} />
            </span>
            <span className="ag-menu-option-part ag-menu-option-text min-w-0 flex-1 truncate">
                {name}
            </span>
            {totalCredits > 0 && (
                <span className=" flex shrink-0 items-center gap-1 rounded-full border border-border bg-muted px-2 py-0.5 text-xs font-medium text-foreground">
                    <Coins className="h-3 w-3 text-success" aria-hidden />
                    ~{totalCredits}
                </span>
            )}
        </div>
    );
});

RunRowsContextMenuItem.displayName = 'RunRowsContextMenuItem';
