"use client"

import * as React from "react"
import { ChevronDown, X } from "lucide-react"

import { Checkbox } from "./checkbox"
import { Command, CommandEmpty, CommandInput, CommandItem, CommandList } from "./command"
import { Input } from "./input"
import { Popover, PopoverContent, PopoverTrigger } from "./popover"
import { cn } from "@repo/design-system/lib/utils"

export type MultiSelectOption = {
  value: string
  label: string
}

export interface MultiSelectProps {
  options: MultiSelectOption[]
  value: string[]
  onChange: (value: string[]) => void
  placeholder?: string
  disabled?: boolean
  className?: string

  withOtherInput?: boolean
  otherValue?: string
  otherLabel?: string
  otherInputValue?: string
  onOtherInputChange?: (value: string) => void
  /** For lists larger than this count, hide unselected options until the user types. Default: 30. */
  requireSearchAbove?: number
  /** Maximum number of matching options rendered at once. Default: 50. */
  maxVisibleOptions?: number
}

export function MultiSelect({
  options,
  value,
  onChange,
  placeholder = "Select options",
  disabled = false,
  className,
  withOtherInput = false,
  otherValue = "other",
  otherLabel = "Other",
  otherInputValue,
  onOtherInputChange,
  requireSearchAbove = 30,
  maxVisibleOptions = 50,
}: MultiSelectProps) {
  const [open, setOpen] = React.useState(false)
  const [search, setSearch] = React.useState("")
  const otherInputId = React.useId()

  const selectedSet = React.useMemo(() => new Set(value), [value])

  const mergedOptions = React.useMemo(() => {
    if (!withOtherInput) return options

    const hasOther = options.some((o) => o.value === otherValue)
    if (hasOther) return options

    return [...options, { value: otherValue, label: otherLabel }]
  }, [options, withOtherInput, otherValue, otherLabel])

  const trimmedSearch = search.trim().toLowerCase()
  const needsSearch = mergedOptions.length > requireSearchAbove && trimmedSearch.length === 0

  const { visibleOptions, hasMoreMatches } = React.useMemo(() => {
    if (needsSearch) {
      return {
        visibleOptions: mergedOptions.filter((o) => selectedSet.has(o.value)),
        hasMoreMatches: false,
      }
    }
    const matches = trimmedSearch
      ? mergedOptions.filter(
          (o) =>
            o.label.toLowerCase().includes(trimmedSearch) ||
            o.value.toLowerCase().includes(trimmedSearch),
        )
      : mergedOptions
    return {
      visibleOptions: matches.slice(0, maxVisibleOptions),
      hasMoreMatches: matches.length > maxVisibleOptions,
    }
  }, [mergedOptions, needsSearch, trimmedSearch, selectedSet, maxVisibleOptions])

  const getOptionLabel = React.useCallback(
    (optionValue: string) => {
      if (withOtherInput && optionValue === otherValue) return otherLabel
      return options.find((o) => o.value === optionValue)?.label ?? optionValue
    },
    [options, withOtherInput, otherValue, otherLabel],
  )

  const toggleValue = React.useCallback(
    (optionValue: string) => {
      if (disabled) return

      const isSelected = selectedSet.has(optionValue)
      const next = isSelected
        ? value.filter((v) => v !== optionValue)
        : [...value, optionValue]

      onChange(next)

      // When deselecting "other", clear the free-text value to match expectations.
      if (withOtherInput && optionValue === otherValue && isSelected) {
        onOtherInputChange?.("")
      }
    },
    [
      disabled,
      selectedSet,
      value,
      onChange,
      withOtherInput,
      otherValue,
      onOtherInputChange,
    ],
  )

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <button
          type="button"
          role="combobox"
          aria-expanded={open}
          aria-label={placeholder}
          disabled={disabled}
          className={cn(
            "flex w-full items-center justify-between gap-3 overflow-hidden rounded-xl border-[1.5px] border-border bg-muted px-5 py-3 text-left shadow-xs disabled:cursor-not-allowed disabled:opacity-50",
            className,
          )}
        >
          <div className="flex min-w-0 flex-1 flex-wrap items-center gap-2">
            {value.length > 0 ? (
              value.map((selectedValue) => (
                <span
                  key={selectedValue}
                  className="inline-flex max-w-full items-center gap-1 rounded-full border-[1.5px] border-primary bg-primary px-2 py-1 text-xs font-medium text-primary-foreground"
                >
                  <span className="max-w-[140px] truncate">{getOptionLabel(selectedValue)}</span>
                  <span
                    role="button"
                    aria-label={`Remove ${getOptionLabel(selectedValue)}`}
                    tabIndex={-1}
                    className="inline-flex cursor-pointer items-center justify-center rounded-full p-0.5 hover:bg-primary"
                    onPointerDown={(e) => {
                      // Prevent trigger click from reopening/closing.
                      e.preventDefault()
                      e.stopPropagation()
                      toggleValue(selectedValue)
                    }}
                  >
                    <X className="size-3.5" strokeWidth={2.5} />
                  </span>
                </span>
              ))
            ) : (
              <span className="text-sm font-normal text-muted-foreground">{placeholder}</span>
            )}
          </div>
          <ChevronDown className="size-4 shrink-0 text-muted-foreground opacity-60" />
        </button>
      </PopoverTrigger>

      <PopoverContent
        align="start"
        className="w-[var(--radix-popper-anchor-width)] min-w-[min(16rem,calc(100dvw-24px))] max-w-[min(90vw,calc(100dvw-24px))] border-0 p-0 shadow-md"
      >
        <Command shouldFilter={false}>
          <CommandInput
            value={search}
            onValueChange={setSearch}
            placeholder={
              mergedOptions.length > requireSearchAbove
                ? `Type to search ${mergedOptions.length} options...`
                : "Search..."
            }
            disabled={disabled}
          />
          <CommandList>
            {needsSearch ? (
              <div className="px-3 py-2 text-xs text-muted-foreground">
                Type to search {mergedOptions.length} options...
              </div>
            ) : visibleOptions.length === 0 ? (
              <CommandEmpty>No matches found.</CommandEmpty>
            ) : null}
            {visibleOptions.map((option) => {
              const isSelected = selectedSet.has(option.value)
              const isOtherRow = withOtherInput && option.value === otherValue

              return (
                <React.Fragment key={option.value}>
                  <CommandItem
                    value={option.label}
                    onSelect={() => toggleValue(option.value)}
                    className="gap-2 rounded-sm px-3"
                  >
                    <Checkbox
                      className="data-[state=checked]:bg-primary data-[state=checked]:border-primary"
                      checked={isSelected}
                      aria-label={option.label}
                      disabled={disabled}
                    />
                    <span className="truncate">{option.label}</span>
                  </CommandItem>

                  {withOtherInput && isOtherRow && isSelected && (
                    <div
                      ref={(node) => {
                        if (node) {
                          node.scrollIntoView({
                            behavior: "smooth",
                            block: "nearest",
                          })
                        }
                      }}
                      className="px-3 pb-2 pt-1"
                    >
                      <label
                        htmlFor={otherInputId}
                        className="mb-2 block text-xs font-medium text-muted-foreground"
                      >
                        Other (please specify)
                      </label>
                      <Input
                        id={otherInputId}
                        value={otherInputValue ?? ""}
                        placeholder="Type other"
                        onChange={(e) => onOtherInputChange?.(e.target.value)}
                        className="bg-muted"
                        disabled={disabled}
                      />
                    </div>
                  )}
                </React.Fragment>
              )
            })}
            {hasMoreMatches && (
              <div className="px-3 py-2 text-xs text-muted-foreground">
                Showing first {maxVisibleOptions} matches. Keep typing to narrow results.
              </div>
            )}
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  )
}

