import * as React from "react"
import { AlertCircle, AlertTriangle, CheckCircle, Search, Star, type LucideIcon } from "lucide-react"

import { cn } from "@repo/design-system/lib/utils"

export type InputState = "default" | "success" | "warning" | "error"

// Only these names are used by callers (Search in the app, Star in storybook). Add a name here to use another.
const ICONS: Record<string, LucideIcon> = { Search, Star, CheckCircle, AlertTriangle, AlertCircle }

export interface InputProps extends React.ComponentProps<"input"> {
  icon?: keyof typeof ICONS
  iconClassName?: string
  className?: string
  inputClassName?: string
  state?: InputState
  stateMessage?: string
  showBorder?: boolean
}

const Input = React.forwardRef<HTMLInputElement, InputProps>(
  ({
    className,
    inputClassName,
    icon,
    iconClassName,
    state = "default",
    stateMessage,
    showBorder = true,
    ...props
  }, ref) => {

    const messageId = React.useId()
    const IconComponent = icon ? ICONS[icon] : null

    // State-specific styling and icons
    const stateConfig = {
      default: {
        borderColor: "border-input",
        icon: null,
        iconColor: "text-muted-foreground"
      },
      success: {
        borderColor: "border-success dark:border-success",
        icon: "CheckCircle",
        iconColor: "text-success dark:text-success"
      },
      warning: {
        borderColor: "border-warning dark:border-warning",
        icon: "AlertTriangle",
        iconColor: "text-warning dark:text-warning"
      },
      error: {
        borderColor: "border-destructive dark:border-destructive",
        icon: "AlertCircle",
        iconColor: "text-destructive dark:text-destructive"
      }
    }

    const currentState = stateConfig[state]
    const StateIcon = currentState.icon ? ICONS[currentState.icon] : null

    return (
      <div className={cn("space-y-1", className)}>
        <div className="relative flex items-center">
          {IconComponent && (
            <IconComponent
              className={cn(
                "absolute left-3 h-4 w-4 text-muted-foreground pointer-events-none",
                iconClassName
              )}
              aria-hidden="true"
            />
          )}

          <input
            ref={ref}
            type={props.type}
            data-slot="input"
            className={cn(
              "file:text-foreground placeholder:text-muted-foreground selection:bg-primary/24 selection:text-primary dark:selection:bg-primary/40 dark:selection:text-accent-foreground dark:bg-input/30 flex h-9 w-full min-w-0 rounded-md bg-transparent px-3 py-1 text-base transition-[color,box-shadow,border-color] outline-none file:inline-flex file:h-7 file:border-0 file:bg-transparent file:text-sm file:font-medium disabled:pointer-events-none disabled:cursor-not-allowed disabled:opacity-50 md:text-sm",
              // Conditional border and shadow styling
              showBorder && cn("border shadow-xs", currentState.borderColor),
              // Conditional padding based on icons
              icon && "pl-10",
              StateIcon && "pr-10",
              // State-specific styling
              state === "default" && "focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50",
              state !== "default" && "ring-1",
              state === "success" && "ring-success/20 dark:ring-success/20",
              state === "warning" && "ring-warning/20 dark:ring-warning/20",
              state === "error" && "ring-destructive/20 dark:ring-destructive/20",
              inputClassName
            )}
            aria-invalid={state === "error"}
            aria-describedby={stateMessage ? `${props.id ?? messageId}-message` : undefined}
            {...props}
          />

          {StateIcon && (
            <StateIcon
              className={cn(
                "absolute right-3 h-4 w-4 pointer-events-none",
                currentState.iconColor
              )}
              aria-hidden="true"
            />
          )}
        </div>

        {stateMessage && (
          <p
            id={`${props.id ?? messageId}-message`}
            className={cn(
              "text-sm transition-colors",
              state === "success" && "text-success dark:text-success",
              state === "warning" && "text-warning dark:text-warning",
              state === "error" && "text-destructive dark:text-destructive"
            )}
          >
            {stateMessage}
          </p>
        )}
      </div>
    )
  }
)

Input.displayName = "Input"

export { Input }
