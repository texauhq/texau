'use client'
import * as React from "react"

import { cn } from "@repo/design-system/lib/utils"

export interface TextareaProps extends React.ComponentProps<"textarea"> {
  maxChar?: number
  showCounter?: boolean
  className?: string
  textareaClassName?: string
}

const Textarea = React.forwardRef<HTMLTextAreaElement, TextareaProps>(
  ({
    className,
    textareaClassName,
    maxChar,
    showCounter = true,
    ...props
  }, ref) => {
    const [charCount, setCharCount] = React.useState(0)

    const handleChange = React.useCallback((e: React.ChangeEvent<HTMLTextAreaElement>) => {
      const value = e.target.value
      setCharCount(value.length)

      // Call the original onChange if provided
      if (props.onChange) {
        props.onChange(e)
      }
    }, [props.onChange])

    // Initialize character count from defaultValue or value
    React.useEffect(() => {
      if (props.defaultValue) {
        setCharCount(String(props.defaultValue).length)
      } else if (props.value) {
        setCharCount(String(props.value).length)
      }
    }, [props.defaultValue, props.value])

    return (
      <div className={cn("space-y-2", className)}>
        <textarea
          ref={ref}
          data-slot="textarea"
          className={cn(
            "border-input placeholder:text-muted-foreground aria-invalid:ring-destructive/20 dark:aria-invalid:ring-destructive/40 aria-invalid:border-destructive dark:bg-input/30 flex field-sizing-content min-h-16 w-full rounded-md border bg-transparent px-3 py-2 text-base shadow-xs transition-[color,box-shadow] outline-none disabled:cursor-not-allowed disabled:opacity-50 md:text-sm",
            textareaClassName
          )}
          onChange={handleChange}
          {...props}
        />

        {maxChar && showCounter && (
          <div className="flex justify-between items-center text-xs text-muted-foreground">
            <span className="flex items-center gap-1">
              <span className={cn(
                "font-medium",
                charCount > maxChar && "text-destructive dark:text-destructive"
              )}>
                {charCount}
              </span>
              <span>characters</span>
            </span>

            <span className={cn(
              "font-medium",
              charCount > maxChar && "text-destructive dark:text-destructive"
            )}>
              {maxChar - charCount} remaining
            </span>
          </div>
        )}
      </div>
    )
  }
)

Textarea.displayName = "Textarea"

export { Textarea }
