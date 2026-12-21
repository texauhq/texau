import * as React from "react";
import { cn } from "../../lib/utils";
import { LucideIcon } from "lucide-react";
import { Button } from "./button";

export interface EmptyStateProps {
  icon?: LucideIcon;
  title: string;
  description?: React.ReactNode;
  action?: {
    label: string;
    onClick: () => void;
    icon?: LucideIcon;
  };
  secondaryAction?: {
    label: string;
    onClick: () => void;
  };
  /**
   * default: centred, no frame (legacy screens).
   * panel: centred in a dashed frame. First use, when there is nothing yet.
   * inline: compact and left-aligned. A filter or search that matched nothing.
   */
  variant?: "default" | "panel" | "inline";
  className?: string;
}

export const EmptyState = React.forwardRef<HTMLDivElement, EmptyStateProps>(
  (
    { icon: Icon, title, description, action, secondaryAction, variant = "default", className },
    ref
  ) => {
    const inline = variant === "inline";
    return (
      <div
        ref={ref}
        className={cn(
          "flex flex-col",
          inline ? "items-start gap-2 py-2 text-left" : "items-center justify-center px-4 text-center",
          variant === "default" && "py-12",
          variant === "panel" && "rounded-md border border-dashed border-border px-6 py-16",
          className
        )}
        role="status"
        aria-live="polite"
      >
        {Icon && !inline && (
          <div className={cn("mb-4 rounded-full bg-muted", variant === "panel" ? "p-3" : "p-4")}>
            <Icon
              className={cn("text-muted-foreground", variant === "panel" ? "size-6" : "h-8 w-8")}
              aria-hidden="true"
            />
          </div>
        )}
        <h3 className={cn("font-semibold text-foreground", inline ? "text-base" : "mb-2 text-lg")}>
          {title}
        </h3>
        {description && (
          <p className={cn("text-sm text-muted-foreground", inline ? "max-w-xl" : "mb-6 max-w-md")}>
            {description}
          </p>
        )}
        {action && (
          <div className={cn("flex items-center gap-3", inline && "mt-1")}>
            <Button variant={inline ? "outline" : "default"} onClick={action.onClick}>
              {action.icon && <action.icon className="mr-2 h-4 w-4" />}
              {action.label}
            </Button>
            {secondaryAction && (
              <Button variant="outline" onClick={secondaryAction.onClick}>
                {secondaryAction.label}
              </Button>
            )}
          </div>
        )}
      </div>
    );
  }
);

EmptyState.displayName = "EmptyState";
