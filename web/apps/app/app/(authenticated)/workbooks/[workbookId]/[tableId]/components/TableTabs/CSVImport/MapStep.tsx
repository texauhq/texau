"use client";

import React from "react";
import {
    DialogHeader,
    DialogTitle,
    DialogFooter,
} from "@repo/design-system/components/ui/dialog";
import { Button } from "@repo/design-system/components/ui/button";
import { Checkbox } from "@repo/design-system/components/ui/checkbox";
import { Input } from "@repo/design-system/components/ui/input";
import { ArrowLeft, Loader2, ChevronDown } from "lucide-react";
import { cn } from "@repo/design-system/lib/utils";
import { MAX_CSV_COLUMNS } from "./utils";
import { ErrorAlert } from "./ErrorAlert";
import { ColumnMappingRow } from "./ColumnMappingRow";
import { ImportUploadResponse } from "@/services/types";
import { TableColumn } from "@/services/types";

interface MapStepProps {
    selectedFile: File | null;
    uploadResponse: ImportUploadResponse | null;
    existingColumns: TableColumn[];
    selectedCsvColumns: Set<string>;
    columnMappings: Record<string, string>;
    newColumns: Set<string>;
    error: string | null;
    isImporting: boolean;
    onBack: () => void;
    onCsvColumnToggle: (columnName: string) => void;
    onSelectAll: (checked: boolean, allColumns: string[]) => void;
    onMapToExisting: (csvColumn: string, tableColumnId: string) => void;
    onCreateNew: (csvColumn: string) => void;
    onImport: () => void;
    onCancel: () => void;
    onErrorDismiss: () => void;
}

export const MapStep: React.FC<MapStepProps> = ({
    selectedFile,
    uploadResponse,
    existingColumns,
    selectedCsvColumns,
    columnMappings,
    newColumns,
    error,
    isImporting,
    onBack,
    onCsvColumnToggle,
    onSelectAll,
    onMapToExisting,
    onCreateNew,
    onImport,
    onCancel,
    onErrorDismiss,
}) => {
    if (!uploadResponse) return null;

    const csvColumns = uploadResponse.columns || [];
    const selectedCount = selectedCsvColumns.size;
    const totalCount = csvColumns.length;
    const maxSelectable = Math.min(totalCount, MAX_CSV_COLUMNS);
    const isOverLimit = totalCount > MAX_CSV_COLUMNS;
    const isAtMaxLimit = selectedCount >= MAX_CSV_COLUMNS;

    // Filter for static columns without parentColumnId
    const filteredExistingColumns = existingColumns.filter(col =>
        col.columnType === "static" && !col.parentColumnId
    );

    return (
        <>
            <DialogHeader>
                <div className="flex items-center gap-2">
                    <Button
                        variant="ghost"
                        size="sm"
                        onClick={onBack}
                        className="p-1"
                        aria-label="Back to CSV upload"
                    >
                        <ArrowLeft className="w-4 h-4" />
                    </Button>
                    <DialogTitle className="flex-1">Select columns to add</DialogTitle>
                </div>
            </DialogHeader>

            <div className="py-4 space-y-4">
                {/* File Name Display */}
                <Input
                    value={selectedFile?.name || ""}
                    readOnly
                    className="bg-muted"
                />

                {isOverLimit && (
                    <p className="text-xs text-muted-foreground">
                        This CSV has {totalCount} columns. Up to {MAX_CSV_COLUMNS} columns can be imported at once; the first {MAX_CSV_COLUMNS} are selected by default.
                    </p>
                )}

                {/* Column Selection Area */}
                <div className="grid gap-4 sm:grid-cols-2">
                    {/* CSV Column Headers */}
                    <div className="space-y-2">
                        <div className="flex items-center justify-between gap-2">
                            <h3 className="text-sm font-semibold">CSV Column Headers</h3>
                            <div className="flex items-center gap-1">
                                {selectedCount < maxSelectable && (
                                    <Button
                                        type="button"
                                        variant="ghost"
                                        size="sm"
                                        className="h-6 px-2 text-xs"
                                        onClick={() => onSelectAll(true, csvColumns)}
                                    >
                                        Select all
                                    </Button>
                                )}
                                {selectedCount > 0 && (
                                    <Button
                                        type="button"
                                        variant="ghost"
                                        size="sm"
                                        className="h-6 px-2 text-xs"
                                        onClick={() => onSelectAll(false, csvColumns)}
                                    >
                                        Deselect all
                                    </Button>
                                )}
                            </div>
                        </div>
                        <div className="space-y-2 rounded-lg border p-3">
                            <div className="flex items-center space-x-2 pb-2 border-b">
                                <Checkbox
                                    id="select-all"
                                    checked={maxSelectable > 0 && selectedCount >= maxSelectable ? true : selectedCount === 0 ? false : "indeterminate"}
                                    onCheckedChange={(checked) => {
                                        onSelectAll(checked === true, csvColumns);
                                    }}
                                />
                                <label
                                    htmlFor="select-all"
                                    className="text-sm font-medium cursor-pointer"
                                >
                                    {isOverLimit ? `Select first ${MAX_CSV_COLUMNS}` : "Select All"}
                                </label>
                            </div>
                            {csvColumns.map((column) => {
                                const isSelected = selectedCsvColumns.has(column);
                                const isDisabled = !isSelected && isAtMaxLimit;
                                return (
                                    <div key={column} className="flex items-center space-x-2">
                                        <Checkbox
                                            id={`csv-${column}`}
                                            checked={isSelected}
                                            disabled={isDisabled}
                                            onCheckedChange={() => onCsvColumnToggle(column)}
                                        />
                                        <label
                                            htmlFor={`csv-${column}`}
                                            className={cn(
                                                "min-w-0 flex-1 break-words text-sm",
                                                isDisabled ? "text-muted-foreground cursor-not-allowed" : "cursor-pointer"
                                            )}
                                        >
                                            {column}
                                        </label>
                                    </div>
                                );
                            })}
                        </div>
                    </div>

                    {/* Table Columns */}
                    <div className="space-y-2">
                        <div className="flex items-center justify-between">
                            <h3 className="text-sm font-semibold">Table Columns</h3>
                            <span className="text-xs text-muted-foreground">
                                {isOverLimit
                                    ? `Selected ${selectedCount} / ${MAX_CSV_COLUMNS} max columns`
                                    : `${selectedCount}/${totalCount}`}
                            </span>
                        </div>
                        <div className="border rounded-lg p-3 space-y-3">
                            {/* Selected CSV Columns (Mapped) */}
                            <div className="space-y-2">
                                {Array.from(selectedCsvColumns).map((csvColumn) => {
                                    const mappedTo = columnMappings[csvColumn];
                                    // Calculate mapped column IDs excluding the current CSV column's mapping
                                    // This allows the current selection to remain enabled
                                    const mappedColumnIds = new Set(
                                        Object.entries(columnMappings)
                                            .filter(([csvCol]) => csvCol !== csvColumn)
                                            .map(([, tableColId]) => tableColId)
                                    );
                                    return (
                                        <ColumnMappingRow
                                            key={csvColumn}
                                            csvColumn={csvColumn}
                                            mappedTo={mappedTo}
                                            existingColumns={existingColumns}
                                            filteredExistingColumns={filteredExistingColumns}
                                            mappedColumnIds={mappedColumnIds}
                                            columnMappings={columnMappings}
                                            onMapToExisting={onMapToExisting}
                                            onCreateNew={onCreateNew}
                                            onRemove={onCsvColumnToggle}
                                        />
                                    );
                                })}
                            </div>
                        </div>
                    </div>
                </div>
            </div>

            {error && <ErrorAlert error={error} onDismiss={onErrorDismiss} />}
            <DialogFooter className="sticky bottom-0 flex-wrap items-center gap-2 border-t bg-background py-2">
                <span className="mr-auto text-xs text-muted-foreground">
                    {selectedCount} selected · {totalCount - selectedCount} skipped · {MAX_CSV_COLUMNS} max
                </span>
                <Button variant="outline" onClick={onCancel} disabled={isImporting}>
                    Cancel
                </Button>
                <Button
                    onClick={onImport}
                    disabled={selectedCsvColumns.size === 0 || selectedCsvColumns.size > MAX_CSV_COLUMNS || isImporting}

                >
                    {isImporting ? (
                        <span className="flex items-center gap-2">
                            <Loader2 className="w-4 h-4 animate-spin" />
                            Importing...
                        </span>
                    ) : (
                        <>
                            Add to table

                        </>
                    )}
                </Button>
            </DialogFooter>
        </>
    );
};

