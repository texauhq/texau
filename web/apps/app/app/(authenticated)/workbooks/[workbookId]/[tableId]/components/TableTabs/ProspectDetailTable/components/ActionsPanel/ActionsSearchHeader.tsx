import { Button } from "@repo/design-system/components/ui/button";
import { Input } from "@repo/design-system/components/ui/input";
import { X } from "lucide-react";
import type { Ref } from "react";

interface ActionsSearchHeaderProps {
    search: string;
    searchInputRef?: Ref<HTMLInputElement>;
    onSearchChange: (search: string) => void;
    onClose: () => void;
}

export function ActionsSearchHeader({
    search,
    searchInputRef,
    onSearchChange,
    onClose,
}: ActionsSearchHeaderProps) {
    return (
        <div className="flex min-w-0 items-center gap-2 px-4 py-2">
            <h2 className="shrink-0 text-sm font-semibold">Actions</h2>
            <div className="relative min-w-0 flex-1">
                <Input
                    ref={searchInputRef}
                    icon="Search"
                    placeholder="Search by name, category, or keyword…"
                    value={search}
                    onChange={(event) => onSearchChange(event.target.value)}
                    inputClassName={`text-xs placeholder:text-xs ${search ? 'pr-8' : ''}`}
                    aria-label="Search actions"
                    data-tour="actions-search-input"
                />
                {search && (
                    <Button
                        type="button"
                        variant="ghost"
                        size="icon-sm"
                        onClick={() => onSearchChange('')}
                        aria-label="Clear search"
                        className="absolute right-0.5 top-1/2 -translate-y-1/2"
                    >
                        <X className="h-3.5 w-3.5" />
                    </Button>
                )}
            </div>
            <Button
                type="button"
                size="icon-sm"
                variant="ghost"
                onClick={onClose}
                aria-label="Close"
                className="size-6 shrink-0"
                data-tour="actions-panel-close-btn"
            >
                <X className="h-4 w-4" />
            </Button>
        </div>
    );
}
