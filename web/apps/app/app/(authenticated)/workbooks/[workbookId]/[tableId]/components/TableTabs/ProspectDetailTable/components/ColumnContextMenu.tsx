import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuSeparator,
    DropdownMenuTrigger,
} from "@repo/design-system/components/ui/dropdown-menu";
import { EyeOff, Loader2, Play, RotateCcw, Trash2 } from "lucide-react";
import { useRef, useState } from "react";

interface ColumnContextMenuProps {
    x: number;
    y: number;
    selectedCount: number;
    runnableCount?: number;
    onRunClick?: () => void;
    onRerunClick?: () => void;
    onDeleteClick: () => void;
    onHideClick: () => void;
    onClose: () => void;
    getFocusTarget?: () => HTMLElement | null | undefined;
    isHiding: boolean;
}

export const ColumnContextMenu = ({
    x,
    y,
    selectedCount,
    runnableCount = 0,
    onRunClick,
    onRerunClick,
    onDeleteClick,
    onHideClick,
    onClose,
    getFocusTarget,
    isHiding,
}: ColumnContextMenuProps) => {
    const [previousFocus] = useState(() => document.activeElement);
    const closedOutside = useRef(false);
    const showRunActions = runnableCount > 0 && (onRunClick || onRerunClick);
    const runTargetLabel = runnableCount === 1 ? 'column' : `${runnableCount} columns`;
    const selected = `${selectedCount} ${selectedCount === 1 ? 'column' : 'columns'}`;

    return (
        <DropdownMenu open modal={false} onOpenChange={(open) => { if (!open) onClose(); }}>
            <DropdownMenuTrigger asChild>
                <span aria-hidden="true" tabIndex={-1} className="pointer-events-none fixed size-0" style={{ left: x, top: y }} />
            </DropdownMenuTrigger>
            <DropdownMenuContent
                aria-label="Selected column actions"
                aria-labelledby={undefined}
                align="start"
                collisionPadding={12}
                sideOffset={0}
                className="w-[220px] min-w-0 max-w-[calc(100dvw-24px)]"
                onInteractOutside={() => { closedOutside.current = true; }}
                onCloseAutoFocus={(event) => {
                    event.preventDefault();
                    if (closedOutside.current || document.activeElement !== document.body) return;
                    const trigger = getFocusTarget?.() ?? previousFocus;
                    if (!(trigger instanceof HTMLElement)) return;
                    trigger.focus({ preventScroll: true });
                }}
            >
                {showRunActions && (
                    <>
                        {onRunClick && (
                            <DropdownMenuItem onSelect={onRunClick}>
                                <Play className="text-primary" />
                                Run {runTargetLabel}
                            </DropdownMenuItem>
                        )}
                        {onRerunClick && (
                            <DropdownMenuItem onSelect={onRerunClick}>
                                <RotateCcw />
                                Rerun {runTargetLabel}
                            </DropdownMenuItem>
                        )}
                        <DropdownMenuSeparator />
                    </>
                )}
                <DropdownMenuItem variant="destructive" onSelect={onDeleteClick}>
                    <Trash2 />
                    Delete {selected}
                </DropdownMenuItem>
                <DropdownMenuItem
                    disabled={isHiding}
                    onSelect={(event) => {
                        event.preventDefault();
                        onHideClick();
                    }}
                >
                    <EyeOff />
                    Hide {selected}
                    {isHiding && <Loader2 className="ml-auto animate-spin" />}
                </DropdownMenuItem>
            </DropdownMenuContent>
        </DropdownMenu>
    );
};
