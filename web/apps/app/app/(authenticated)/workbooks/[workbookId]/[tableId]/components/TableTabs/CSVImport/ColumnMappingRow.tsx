"use client";

import React from "react";
import { Button } from "@repo/design-system/components/ui/button";
import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue,
} from "@repo/design-system/components/ui/select";
import { Plus, X, CirclePlus } from "lucide-react";
import { TableColumn } from "@/services/types";
import { getFieldTypeIcon } from "./utils";

interface ColumnMappingRowProps {
    csvColumn: string;
    mappedTo: string | undefined;
    existingColumns: TableColumn[];
    filteredExistingColumns: TableColumn[];
    mappedColumnIds: Set<string>;
    columnMappings: Record<string, string>;
    onMapToExisting: (csvColumn: string, tableColumnId: string) => void;
    onCreateNew: (csvColumn: string) => void;
    onRemove: (csvColumn: string) => void;
}

export const ColumnMappingRow: React.FC<ColumnMappingRowProps> = ({
    csvColumn,
    mappedTo,
    existingColumns,
    filteredExistingColumns,
    mappedColumnIds,
    columnMappings,
    onMapToExisting,
    onCreateNew,
    onRemove,
}) => {
    const selectValue = mappedTo || "new";
    const existingColumn = mappedTo
        ? existingColumns.find((col) => col.id === mappedTo)
        : null;

    // Determine which icon to show in the SelectValue
    const DisplayIcon = existingColumn
        ? getFieldTypeIcon(existingColumn.dataType || existingColumn.columnType || existingColumn.type || "text")
        : CirclePlus;

    const displayName = existingColumn
        ? existingColumn.displayName ?? "Unnamed Column"
        : csvColumn;

    return (
        <div className="flex items-center justify-between gap-2 p-2 bg-muted rounded-lg border border-border">
            <div className="flex items-center gap-2 flex-1 min-w-0">

                <span className="text-sm pl-3.5 font-medium text-foreground truncate">
                    {csvColumn}
                </span>
            </div>
            <div className="flex items-center gap-2 flex-shrink-0">
                <Select
                    value={selectValue}
                    onValueChange={(value) => {
                        if (value === "new") {
                            onCreateNew(csvColumn);
                        } else {
                            onMapToExisting(csvColumn, value);
                        }
                    }}
                >
                    <SelectTrigger className="h-7 w-36 text-xs border-border bg-background">
                        <SelectValue>
                            <div className="flex items-center gap-2">
                                <DisplayIcon className="w-3.5 h-3.5 flex-shrink-0" />
                                <span className="truncate">{displayName}</span>
                            </div>
                        </SelectValue>
                    </SelectTrigger>
                    <SelectContent>
                        <SelectItem value="new">
                            <div className="flex items-center gap-2">
                                <CirclePlus className="w-3.5 h-3.5 flex-shrink-0" />
                                {csvColumn}
                            </div>
                        </SelectItem>
                        {filteredExistingColumns.map((col) => {
                            const ColumnFieldIcon = getFieldTypeIcon(col.dataType || col.columnType || col.type || "text");
                            const columnName = col.displayName ?? "Unnamed Column";
                            const isMapped = mappedColumnIds.has(col.id);
                            // Find which CSV column is mapped to this table column (for helper text)
                            const mappedCsvColumn = isMapped
                                ? Object.entries(columnMappings).find(([, tableColId]) => tableColId === col.id)?.[0]
                                : null;

                            return (
                                <SelectItem
                                    key={col.id}
                                    value={col.id}
                                    disabled={isMapped}
                                    className={isMapped ? "opacity-50 cursor-not-allowed" : ""}
                                >
                                    <div className="flex items-center gap-2 w-full">
                                        <ColumnFieldIcon className={`w-3.5 h-3.5 flex-shrink-0 ${isMapped ? "opacity-60" : ""}`} />
                                        <span className={`flex-1 truncate ${isMapped ? "text-muted-foreground" : ""}`}>
                                            {columnName}
                                        </span>
                                        {isMapped && mappedCsvColumn && (
                                            <span className="text-xs text-muted-foreground italic flex-shrink-0">
                                                → {mappedCsvColumn}
                                            </span>
                                        )}
                                    </div>
                                </SelectItem>
                            );
                        })}
                    </SelectContent>
                </Select>
                <Button
                    variant="ghost"
                    size="sm"
                    onClick={() => onRemove(csvColumn)}
                    className="h-6 w-6 p-0"
                    aria-label={`Remove ${csvColumn} column`}
                >
                    <X className="w-3.5 h-3.5" />
                </Button>
            </div>
        </div>
    );
};

