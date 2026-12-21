'use client';

import { Button } from '@repo/design-system/components/ui/button';
import {
    DropdownMenu,
    DropdownMenuCheckboxItem,
    DropdownMenuContent,
    DropdownMenuTrigger,
} from '@repo/design-system/components/ui/dropdown-menu';
import { cn } from '@repo/design-system/lib/utils';
import { ChevronDown, FilterIcon, X } from 'lucide-react';

/** Compact multi-select filter dropdown (checkbox list), shared across Settings pages */
export function FilterDropdown<T extends string>({
    label,
    options,
    selected,
    onChange,
    className,
}: {
    /** Singular display label shown when nothing is selected, e.g. "Role" or "Category" */
    label: string;
    options: { value: T; label: string }[];
    selected: T[];
    onChange: (values: T[]) => void;
    className?: string;
}) {
    const toggle = (value: T) => {
        onChange(selected.includes(value) ? selected.filter((v) => v !== value) : [...selected, value]);
    };

    const triggerLabel =
        selected.length === 0
            ? label
            : selected.length === 1
                ? (options.find((o) => o.value === selected[0])?.label ?? label)
                : `${selected.length} selected`;

    return (
        <div className={cn("border-input dark:bg-input/30 dark:hover:bg-input/50 flex h-9 w-fit max-w-[220px] items-center whitespace-nowrap rounded-md border bg-transparent pl-3 pr-1.5 shadow-xs", className)}>
            <DropdownMenu>
                <DropdownMenuTrigger asChild>
                    <Button
                        type="button"
                        variant="ghost"
                        className="h-auto min-w-0 flex-1 justify-start gap-2 p-0 font-medium text-sm shadow-none hover:bg-transparent"
                    >
                        <FilterIcon className="h-4 w-4 shrink-0 text-muted-foreground" />
                        <span className="min-w-0 truncate" title={triggerLabel}>{triggerLabel}</span>
                        <ChevronDown className="h-3.5 w-3.5 shrink-0 ml-auto text-muted-foreground" />
                    </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="start" className="max-w-[260px]">
                    {options.map((option) => (
                        <DropdownMenuCheckboxItem
                            key={option.value}
                            checked={selected.includes(option.value)}
                            onSelect={(e) => e.preventDefault()}
                            onCheckedChange={() => toggle(option.value)}
                            className="gap-2"
                        >
                            <span className="min-w-0 truncate" title={option.label}>{option.label}</span>
                        </DropdownMenuCheckboxItem>
                    ))}
                </DropdownMenuContent>
            </DropdownMenu>
            {selected.length > 0 && (
                <>
                    <span aria-hidden="true" className="mx-2 h-4 w-px shrink-0 bg-border" />
                    <Button
                        type="button"
                        variant="ghost"
                        size="icon"
                        aria-label={`Clear ${label.toLowerCase()} filter`}
                        className="h-7 w-7 shrink-0"
                        onClick={() => onChange([])}
                    >
                        <X className="h-3.5 w-3.5" />
                    </Button>
                </>
            )}
        </div>
    );
}
