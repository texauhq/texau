import type { ReactNode } from "react";
import { cn } from "@repo/design-system/lib/utils";

/** Shared shell for the Filter, Columns and Views pop-ups; radius, border and shadow come from the DS content primitives. */
export const TOOLBAR_POPOVER_SHELL =
    "bg-popover p-0";

/** Shared placement: open under the trigger, aligned to its start edge, same gap, kept inside the viewport. */
export const TOOLBAR_POPOVER_POSITION = {
    side: "bottom",
    align: "start",
    sideOffset: 8,
    collisionPadding: 16,
} as const;

/** Id of the header title, so a pop-up can name itself with aria-labelledby. */
const toolbarPopoverTitleId = (title: string) => `toolbar-popover-${title.toLowerCase().replace(/\s+/g, "-")}`;

export function ToolbarPopoverHeader({ title, right }: { title: string; right?: ReactNode }) {
    return (
        <div className="flex items-center justify-between border-b border-border px-3 py-2.5">
            <span id={toolbarPopoverTitleId(title)} className="text-sm font-semibold text-foreground">{title}</span>
            {right ? <span className="text-xs text-muted-foreground">{right}</span> : null}
        </div>
    );
}

export function ToolbarPopoverFooter({ children, className }: { children: ReactNode; className?: string }) {
    return (
        <div className={cn("flex items-center justify-end gap-2 border-t border-border px-3 py-2", className)}>
            {children}
        </div>
    );
}
