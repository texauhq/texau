import { Button } from "@repo/design-system/components/ui/button";
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuTrigger,
} from "@repo/design-system/components/ui/dropdown-menu";
import { Input } from "@repo/design-system/components/ui/input";
import { ChevronDown, Loader2, Plus, Upload, UserSearch } from "lucide-react";
import { useState } from "react";

export const ADD_ROW_COUNTS = [10, 50, 100] as const;
const MAX_ROWS = 1000;

interface AddRowControlsProps {
    isAddRowLoading: boolean;
    onAddRowClick: (count: number) => void;
    onImportCsv?: () => void;
    onLoadMoreLeads?: () => void;
    isLoadingMoreLeads?: boolean;
    isLoadMoreLeadsAtMax?: boolean;
}

/** A 32px strip under the grid: add one row, add a batch, import a CSV, or load more leads. */
export const AddRowControls = ({
    isAddRowLoading,
    onAddRowClick,
    onImportCsv,
    onLoadMoreLeads,
    isLoadingMoreLeads = false,
    isLoadMoreLeadsAtMax = false,
}: AddRowControlsProps) => {
    const [custom, setCustom] = useState("");
    const n = Number(custom);
    const customValid = Number.isInteger(n) && n >= 1 && n <= MAX_ROWS;
    return (
        <div className='flex h-8 shrink-0 items-center gap-1 border-t border-border bg-background px-2'>
            <Button variant='ghost' size='sm' className='h-7 text-sm' onClick={() => onAddRowClick(1)} disabled={isAddRowLoading}>
                {isAddRowLoading ? <Loader2 className='h-4 w-4 animate-spin' /> : <Plus className='h-4 w-4' />}
                Add row
            </Button>
            <DropdownMenu>
                <DropdownMenuTrigger asChild>
                    <Button variant='ghost' size='sm' className='h-7 px-1.5' disabled={isAddRowLoading} aria-label='More ways to add rows'>
                        <ChevronDown className='h-3.5 w-3.5' />
                    </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align='start'>
                    {ADD_ROW_COUNTS.map((c) => (
                        <DropdownMenuItem key={c} className='text-sm' onSelect={() => onAddRowClick(c)}>
                            Add {c} rows
                        </DropdownMenuItem>
                    ))}
                    <div className='flex items-center gap-1 p-1.5' onKeyDown={(e) => e.stopPropagation()}>
                        <Input
                            type='number'
                            min={1}
                            max={MAX_ROWS}
                            value={custom}
                            onChange={(e) => setCustom(e.target.value)}
                            placeholder='Custom'
                            aria-label='Number of rows to add'
                            className='w-24'
                            inputClassName='h-7 px-2 [appearance:textfield] [&::-webkit-inner-spin-button]:appearance-none'
                        />
                        <Button size='sm' className='h-7 text-sm' disabled={!customValid} onClick={() => customValid && onAddRowClick(n)}>
                            Add
                        </Button>
                    </div>
                </DropdownMenuContent>
            </DropdownMenu>
            {onImportCsv && (
                <Button variant='ghost' size='sm' className='h-7 text-sm' onClick={onImportCsv}>
                    <Upload className='h-4 w-4' />
                    Import CSV
                </Button>
            )}
            {onLoadMoreLeads && (
                <Button
                    variant='ghost'
                    size='sm'
                    className='h-7 text-sm'
                    onClick={onLoadMoreLeads}
                    disabled={isLoadingMoreLeads || isLoadMoreLeadsAtMax}
                    title={isLoadMoreLeadsAtMax ? "Maximum of 1,000 leads reached" : "Fetch 25 more leads with the same search filters"}
                >
                    {isLoadingMoreLeads ? (
                        <Loader2 className='h-4 w-4 animate-spin' />
                    ) : (
                        <UserSearch className='h-4 w-4' />
                    )}
                    {isLoadingMoreLeads ? "Loading more leads..." : "Load more leads"}
                </Button>
            )}
        </div>
    );
};
