import type { ComponentPropsWithRef, ReactNode } from "react";
import { cn } from "@repo/design-system/lib/utils";
import { Tooltip, TooltipContent, TooltipTrigger } from "@repo/design-system/components/ui/tooltip";

// A disabled button gets no pointer events, so the tooltip sits on a focusable wrapper.
// Rest props and ref are forwarded so it can be a PopoverTrigger asChild child.
export function BlockedTip({
    reason,
    children,
    className,
    ...props
}: { reason: string; children: ReactNode } & ComponentPropsWithRef<"span">) {
    return (
        <Tooltip>
            <TooltipTrigger asChild>
                <span
                    {...props}
                    tabIndex={0}
                    className={cn("inline-flex rounded-md focus-visible:outline-none", className)}
                >
                    {children}
                </span>
            </TooltipTrigger>
            <TooltipContent side="bottom">{reason}</TooltipContent>
        </Tooltip>
    );
}
