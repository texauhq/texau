"use client";

import * as React from "react";
import { Loader2 } from "lucide-react";
import { cn } from "@repo/design-system/lib/utils";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "./select";

export interface DynamicSelectOption {
  value: string;
  label: string;
}

export interface DynamicSelectProps {
  /** API function that returns the choices. Response shape: { data: { choices: DynamicSelectOption[] } } */
  fetchOptions: () => Promise<{ data: { choices: DynamicSelectOption[] } }>;

  value?: string;
  onValueChange?: (value: string) => void;
  placeholder?: string;
  disabled?: boolean;
  size?: "sm" | "default";
  className?: string;

  /** Custom message when fetch fails (overrides API error message) */
  errorMessage?: string;
  /** Message when options load but list is empty */
  emptyMessage?: string;
  /** Optional display label for the current value (shows in trigger before/while options load) */
  displayLabel?: string;
  ariaLabel?: string;
}

function DynamicSelect({
  fetchOptions,
  value,
  onValueChange,
  placeholder = "Select an option",
  disabled = false,
  size = "default",
  className,
  errorMessage,
  emptyMessage = "No options available",
  displayLabel,
  ariaLabel,
}: DynamicSelectProps) {
  const [options, setOptions] = React.useState<DynamicSelectOption[] | null>(
    null
  );
  const [isLoading, setIsLoading] = React.useState(false);
  const [error, setError] = React.useState<string | null>(null);

  const fetchOptionsRef = React.useRef(fetchOptions);
  fetchOptionsRef.current = fetchOptions;

  const loadOptions = React.useCallback(async () => {
    if (options !== null) return;
    setIsLoading(true);
    setError(null);
    try {
      const response = await fetchOptionsRef.current();
      const choices = response?.data?.choices ?? [];
      setOptions(Array.isArray(choices) ? choices : []);
    } catch (err) {
      const message =
        errorMessage ??
        (err instanceof Error ? err.message : "Failed to load options");
      setError(message);
      setOptions([]);
    } finally {
      setIsLoading(false);
    }
  }, [options, errorMessage]);

  // Prefetch options when value is set (edit mode)
  React.useEffect(() => {
    if (value && options === null && !isLoading) {
      loadOptions();
    }
  }, [value, options, isLoading, loadOptions]);

  const handleOpenChange = React.useCallback(
    (open: boolean) => {
      if (open) loadOptions();
    },
    [loadOptions]
  );

  const displayError = error ?? undefined;
  const hasOptions = options !== null && options.length > 0;
  const selectedOption = options?.find((opt) => opt.value === value);
  const displayText = selectedOption?.label ?? displayLabel ?? value ?? "";
  const showLoadingInTrigger = value && options === null;
  const shouldShowFallback = value && options !== null && !selectedOption;

  return (
    <Select
      value={value}
      onValueChange={onValueChange}
      onOpenChange={handleOpenChange}
      disabled={disabled}
    >
      <SelectTrigger size={size} className={cn(className)} aria-busy={isLoading} aria-label={ariaLabel}>
        {showLoadingInTrigger ? (
          <span className="flex items-center gap-2 text-sm text-muted-foreground">
            <Loader2 className="h-4 w-4 shrink-0 animate-spin" />
            Loading options...
          </span>
        ) : shouldShowFallback ? (
          <span className="text-sm">{displayText}</span>
        ) : (
          <SelectValue placeholder={placeholder} />
        )}
      </SelectTrigger>
      <SelectContent>
        {isLoading && (
          <div
            className="flex items-center gap-2 px-3 py-2 text-sm text-muted-foreground"
            role="status"
            aria-live="polite"
          >
            <Loader2 className="h-4 w-4 shrink-0 animate-spin" />
            <span>Loading options...</span>
          </div>
        )}
        {!isLoading && displayError && (
          <div
            className="rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-sm text-destructive"
            role="alert"
          >
            {displayError}
          </div>
        )}
        {!isLoading && !displayError && !hasOptions && options !== null && (
          <div className="px-3 py-2 text-sm text-muted-foreground">
            {emptyMessage}
          </div>
        )}
        {!isLoading && !displayError && hasOptions &&
          options!.map((option) => (
            <SelectItem key={option.value} value={option.value}>
              {option.label}
            </SelectItem>
          ))}
      </SelectContent>
    </Select>
  );
}

export { DynamicSelect };
