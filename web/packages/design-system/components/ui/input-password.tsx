import * as React from "react"
import { Eye, EyeOff } from "lucide-react"

import { cn } from "@repo/design-system/lib/utils"
import { Button } from "./button"

export type InputState = "default" | "success" | "warning" | "error"

export interface InputPasswordProps extends Omit<React.ComponentProps<"input">, "type"> {
  showToggle?: boolean
  toggleAriaLabel?: string
  className?: string
  inputClassName?: string
  state?: InputState
  stateMessage?: string
}

const InputPassword = React.forwardRef<HTMLInputElement, InputPasswordProps>(
  ({
    className,
    inputClassName,
    showToggle = true,
    toggleAriaLabel = "Toggle password visibility",
    state = "default",
    stateMessage,
    ...props
  }, ref) => {
    const reactId = React.useId()
    const messageId = `${props.id || `input-${reactId}`}-message`
    const [showPassword, setShowPassword] = React.useState(false)

    const togglePasswordVisibility = React.useCallback(() => {
      setShowPassword(prev => !prev)
    }, [])

    const handleKeyDown = React.useCallback((event: React.KeyboardEvent) => {
      if (event.key === "Enter" || event.key === " ") {
        event.preventDefault()
        togglePasswordVisibility()
      }
    }, [togglePasswordVisibility])

    const stateConfig = {
      default: {
        borderColor: "border-input",
        focusRing: "focus-visible:ring-ring/50",
        icon: null,
        iconColor: "text-muted-foreground"
      },
      success: {
        borderColor: "border-success dark:border-success",
        focusRing: "focus-visible:ring-success/50",
        icon: "CheckCircle",
        iconColor: "text-success dark:text-success"
      },
      warning: {
        borderColor: "border-primary dark:border-primary",
        focusRing: "focus-visible:ring-primary/50",
        icon: "AlertTriangle",
        iconColor: "text-primary dark:text-primary"
      },
      error: {
        borderColor: "border-destructive dark:border-destructive",
        focusRing: "focus-visible:ring-destructive/50",
        icon: "AlertCircle",
        iconColor: "text-destructive dark:text-destructive"
      }
    }

    const currentState = stateConfig[state]

    return (
      <div className={cn("space-y-1", className)}>
        <div className={cn("relative flex items-center", className)}>
          <input
            ref={ref}
            type={showPassword ? "text" : "password"}
            data-slot="input"
            className={cn(
              "file:text-foreground placeholder:text-muted-foreground selection:bg-primary selection:text-primary-foreground dark:bg-input/30 border-input flex h-9 w-full min-w-0 rounded-md border bg-transparent px-3 py-1 text-base shadow-xs transition-[color,box-shadow] outline-none file:inline-flex file:h-7 file:border-0 file:bg-transparent file:text-sm file:font-medium disabled:pointer-events-none disabled:cursor-not-allowed disabled:opacity-50 md:text-sm",
              "focus-visible:border-ring focus-visible:ring-ring/50 focus-visible:ring-[3px]",
              "aria-invalid:ring-destructive/20 dark:aria-invalid:ring-destructive/40 aria-invalid:border-destructive",
              showToggle && "pr-10", // Add right padding when toggle is shown
              inputClassName,
              currentState.borderColor,
              currentState.focusRing,
              state !== "default" && "ring-1",
              state === "success" && "ring-success/20 dark:ring-success/20",
              state === "warning" && "ring-primary/20 dark:ring-primary/20",
              state === "error" && "ring-destructive/20 dark:ring-destructive/20",
            )}
            {...props}
          />

          {showToggle && (
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className={cn(
                "absolute right-1 h-7 w-7 p-0",
                "focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2",
                "transition-colors duration-200"
              )}
              onClick={togglePasswordVisibility}
              onKeyDown={handleKeyDown}
              aria-label={toggleAriaLabel}
              aria-pressed={showPassword}
              tabIndex={0}
            >
              {showPassword ? (
                <EyeOff className="h-4 w-4 text-muted-foreground" aria-hidden="true" />
              ) : (
                <Eye className="h-4 w-4 text-muted-foreground" aria-hidden="true" />
              )}
            </Button>
          )}
        </div>
        {stateMessage && (
          <p id={messageId} className={cn(
            "text-sm transition-colors",
            state === "success" && "text-success dark:text-success",
            state === "warning" && "text-foreground dark:text-primary",
            state === "error" && "text-destructive dark:text-destructive"
          )}>
            {stateMessage}
          </p>
        )}

      </div>
    )
  }
)

InputPassword.displayName = "InputPassword"

export { InputPassword }
