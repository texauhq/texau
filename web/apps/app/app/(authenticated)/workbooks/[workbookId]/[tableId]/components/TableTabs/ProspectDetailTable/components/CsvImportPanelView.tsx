"use client";

import React, { useCallback, useRef, useState } from "react";
import { Button } from "@repo/design-system/components/ui/button";
import { Checkbox } from "@repo/design-system/components/ui/checkbox";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@repo/design-system/components/ui/select";
import { ChevronRight, Loader2, Upload, X } from "lucide-react";
import type { ColumnMapping, ImportCreateRequest, ImportUploadResponse, TableColumn } from "@/services/types";
import { MAX_CSV_COLUMNS, validateFile } from "../../CSVImport/utils";

type PanelImportStep = "upload" | "map" | "importing";

// The API layer throws a plain ApiError object ({ message, status, code, data }), not an Error
// instance, so we can't rely on `instanceof Error`. Pull the server-provided message out of
// whichever shape we get, falling back to a caller-supplied default.
const getApiErrorMessage = (err: unknown, fallback: string): string => {
    if (err instanceof Error && err.message) return err.message;
    if (typeof err === "object" && err !== null) {
        const e = err as { message?: unknown; data?: { message?: unknown; detail?: unknown } };
        if (typeof e.message === "string" && e.message) return e.message;
        if (typeof e.data?.message === "string" && e.data.message) return e.data.message;
        if (typeof e.data?.detail === "string" && e.data.detail) return e.data.detail;
    }
    return fallback;
};

interface CsvImportPanelViewProps {
    onFileUpload: (file: File) => Promise<ImportUploadResponse>;
    onImportComplete: (req: Omit<ImportCreateRequest, "workspaceId">) => Promise<void>;
    existingColumns: TableColumn[];
    tableId: string;
    onBack: () => void;
}

export const CsvImportPanelView: React.FC<CsvImportPanelViewProps> = ({
    onFileUpload,
    onImportComplete,
    existingColumns,
    tableId,
    onBack,
}) => {
    const [step, setStep] = useState<PanelImportStep>("upload");
    const [file, setFile] = useState<File | null>(null);
    const [isDragOver, setIsDragOver] = useState(false);
    const [isUploading, setIsUploading] = useState(false);
    const [uploadResponse, setUploadResponse] = useState<ImportUploadResponse | null>(null);
    const [columnMappings, setColumnMappings] = useState<Record<string, string>>({});
    // CSV headers the user has chosen to import. Unchecked headers are skipped entirely — no
    // column is created and no data is written for them. Defaults to every header after upload.
    const [selectedColumns, setSelectedColumns] = useState<Set<string>>(new Set());
    // Names for the columns that will be created (keyed by CSV header). Defaults to the header
    // itself so "url" becomes a column named "url"; the user can rename before importing.
    const [newColumnNames, setNewColumnNames] = useState<Record<string, string>>({});
    const [error, setError] = useState<string | null>(null);
    const fileInputRef = useRef<HTMLInputElement>(null);

    // Only top-level static columns are valid map targets. Static *child* columns (a
    // processor's / waterfall's output columns carry a parentColumnId) are excluded — the
    // processor owns them and would overwrite anything a CSV import wrote there.
    const staticColumns = existingColumns.filter(c => c.columnType === "static" && !c.parentColumnId);
    // When the target table has no columns yet (e.g. the Guided Setup new-table flow), there's
    // nothing to map to — every CSV column becomes its own new column. Show that plainly instead
    // of a dropdown that can only ever read "New column".
    const hasExistingColumns = staticColumns.length > 0;

    const handleFileChange = useCallback((picked: File) => {
        const result = validateFile(picked);
        if (result.isValid) {
            setFile(picked);
            setError(null);
        } else {
            setError(result.error ?? "Invalid file.");
        }
    }, []);

    const handleDrop = useCallback((e: React.DragEvent) => {
        e.preventDefault();
        setIsDragOver(false);
        const f = e.dataTransfer.files[0];
        if (f) handleFileChange(f);
    }, [handleFileChange]);

    const handleUpload = useCallback(async () => {
        if (!file || isUploading) return;
        setIsUploading(true);
        setError(null);
        try {
            const res = await onFileUpload(file);
            setUploadResponse(res);
            // Default-select up to MAX_CSV_COLUMNS headers; the user can toggle any header in/out.
            const initialSelected = res.columns.slice(0, MAX_CSV_COLUMNS);
            // Auto-map by name similarity. Each table column may back only one CSV header,
            // so skip columns already claimed by an earlier header.
            const initial: Record<string, string> = {};
            const usedColumnIds = new Set<string>();
            initialSelected.forEach(csvCol => {
                const match = staticColumns.find(tc => {
                    if (usedColumnIds.has(tc.id)) return false;
                    const name = (tc.displayName ?? tc.name ?? "").toLowerCase();
                    const csv = csvCol.toLowerCase();
                    return name === csv || name.includes(csv) || csv.includes(name);
                });
                if (match) {
                    initial[csvCol] = match.id;
                    usedColumnIds.add(match.id);
                }
            });
            setColumnMappings(initial);
            setSelectedColumns(new Set(initialSelected));
            // Pre-fill each new column's name with its CSV header.
            const names: Record<string, string> = {};
            res.columns.forEach(csvCol => { names[csvCol] = csvCol; });
            setNewColumnNames(names);
            setStep("map");
        } catch (err) {
            setError(getApiErrorMessage(err, "Upload failed. Please try again."));
        } finally {
            setIsUploading(false);
        }
    }, [file, isUploading, onFileUpload, staticColumns]);

    const handleImport = useCallback(async () => {
        if (!uploadResponse) return;
        // Only import the headers the user left checked; unchecked ones are skipped entirely.
        const columnsToImport = uploadResponse.columns.filter(csvCol => selectedColumns.has(csvCol));
        if (columnsToImport.length === 0) {
            setError("Select at least one column to import.");
            return;
        }
        if (columnsToImport.length > MAX_CSV_COLUMNS) {
            setError(`You can import at most ${MAX_CSV_COLUMNS} columns at a time.`);
            return;
        }
        // Guard against the same table column backing two CSV headers (only among selected columns).
        const mappedIds = columnsToImport
            .map(csvCol => columnMappings[csvCol])
            .filter((id): id is string => Boolean(id));
        if (new Set(mappedIds).size !== mappedIds.length) {
            setError("Each existing column can be mapped to only one CSV header. Please fix the duplicate mappings.");
            return;
        }
        setStep("importing");
        setError(null);
        try {
            const mappings: ColumnMapping[] = columnsToImport.map(csvCol => {
                const tableColumnId = columnMappings[csvCol];
                // Mapped to an existing column → reference it by id. Otherwise create a new column
                // named after the CSV header so the backend doesn't fall back to a generic name.
                return tableColumnId
                    ? { csvColumn: csvCol, tableColumnId }
                    : { csvColumn: csvCol, displayName: newColumnNames[csvCol]?.trim() || csvCol };
            });
            await onImportComplete({ fileId: uploadResponse.fileId, targetTableId: tableId, columnMappings: mappings });
            onBack();
        } catch (err) {
            setError(getApiErrorMessage(err, "Import failed. Please try again."));
            setStep("map");
        }
    }, [uploadResponse, columnMappings, newColumnNames, selectedColumns, tableId, onImportComplete, onBack]);

    // Toggle a single header in/out of the import (capped at MAX_CSV_COLUMNS).
    const toggleColumn = useCallback((csvCol: string) => {
        setSelectedColumns(prev => {
            const next = new Set(prev);
            if (next.has(csvCol)) {
                next.delete(csvCol);
            } else {
                if (next.size >= MAX_CSV_COLUMNS) return prev;
                next.add(csvCol);
            }
            return next;
        });
    }, []);

    // Select-all header control: check to select up to MAX_CSV_COLUMNS, uncheck to clear.
    const toggleSelectAll = useCallback((checked: boolean) => {
        setSelectedColumns(checked && uploadResponse ? new Set(uploadResponse.columns.slice(0, MAX_CSV_COLUMNS)) : new Set());
    }, [uploadResponse]);

    if (step === "importing") {
        return (
            <div className="flex flex-1 flex-col items-center justify-center gap-3 p-6">
                <Loader2 className="h-8 w-8 animate-spin text-muted-foreground" />
                <p className="text-sm text-muted-foreground">Importing…</p>
            </div>
        );
    }

    if (step === "map" && uploadResponse) {
        const totalColumns = uploadResponse.columns.length;
        const maxSelectable = Math.min(totalColumns, MAX_CSV_COLUMNS);
        const isOverLimit = totalColumns > MAX_CSV_COLUMNS;
        const isAtMaxLimit = selectedColumns.size >= MAX_CSV_COLUMNS;

        return (
            <div className="flex min-h-0 flex-1 flex-col animate-in fade-in-0 slide-in-from-right-4 duration-200">
                <style>{`
                    .csv-map-scroll { scrollbar-width: thin; scrollbar-color: var(--muted-foreground) transparent; }
                    .csv-map-scroll::-webkit-scrollbar { width: 8px; }
                    .csv-map-scroll::-webkit-scrollbar-track { background: transparent; }
                    .csv-map-scroll::-webkit-scrollbar-thumb { background: var(--muted-foreground); border-radius: 4px; }
                    .csv-map-scroll::-webkit-scrollbar-thumb:hover { background: var(--muted-foreground); }
                `}</style>
                <div className="csv-map-scroll flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto p-4">
                    <p className="text-xs text-muted-foreground">
                        {totalColumns} columns in{" "}
                        <span className="font-medium text-foreground">{file?.name}</span>.
                        {isOverLimit
                            ? ` Up to ${MAX_CSV_COLUMNS} columns can be imported at once; the first ${MAX_CSV_COLUMNS} are selected by default.`
                            : " Uncheck headers to skip them. Up to 100 columns per import."}
                        {hasExistingColumns
                            ? " Map each to an existing column or leave as “Create new column” to add it."
                            : " Each selected one will be added as a new column in your table."}
                    </p>

                    <div className="flex items-center justify-between gap-2 text-xs">
                        <span className="font-medium text-foreground">
                            {isOverLimit
                                ? `Selected ${selectedColumns.size} / ${MAX_CSV_COLUMNS} max columns`
                                : `${selectedColumns.size} / ${totalColumns}`}
                        </span>
                        <div className="flex items-center gap-1">
                            {selectedColumns.size < maxSelectable && (
                                <Button type="button" variant="ghost" size="sm" className="h-6 px-2 text-xs" onClick={() => toggleSelectAll(true)}>
                                    Select all
                                </Button>
                            )}
                            {selectedColumns.size > 0 && (
                                <Button type="button" variant="ghost" size="sm" className="h-6 px-2 text-xs" onClick={() => toggleSelectAll(false)}>
                                    Deselect all
                                </Button>
                            )}
                        </div>
                    </div>

                    {error && (
                        <div role="alert" className="flex items-start justify-between rounded-md bg-destructive/10 px-3 py-2 text-xs text-destructive">
                            <span>{error}</span>
                            <Button type="button" variant="link" onClick={() => setError(null)} className="ml-2 h-auto shrink-0 p-0">Dismiss</Button>
                        </div>
                    )}

                    <div className="shrink-0 rounded-lg border">
                        <div className="grid grid-cols-[auto_minmax(0,1fr)_minmax(0,1.2fr)] items-center gap-2 border-b bg-muted/40 px-3 py-2 text-xs font-semibold uppercase tracking-wide text-muted-foreground">
                            <Checkbox
                                id="csv-select-all"
                                aria-label="Select all columns"
                                checked={maxSelectable > 0 && selectedColumns.size >= maxSelectable ? true : selectedColumns.size === 0 ? false : "indeterminate"}
                                onCheckedChange={checked => toggleSelectAll(checked === true)}
                            />
                            <span>CSV column</span>
                            <span className="flex items-center justify-between">
                                <span>{hasExistingColumns ? "Map to" : "New column name"}</span>
                            </span>
                        </div>
                        <div className="divide-y">
                            {uploadResponse.columns.map(csvCol => {
                                const isSelected = selectedColumns.has(csvCol);
                                const isDisabled = !isSelected && isAtMaxLimit;
                                return (
                                <div
                                    key={csvCol}
                                    className={`grid grid-cols-[auto_minmax(0,1fr)_minmax(0,1.2fr)] items-center gap-2 px-3 py-2 ${isSelected ? "" : "opacity-50"}`}
                                >
                                    <Checkbox
                                        id={`csv-col-${csvCol}`}
                                        aria-label={`Import column ${csvCol}`}
                                        checked={isSelected}
                                        disabled={isDisabled}
                                        onCheckedChange={() => toggleColumn(csvCol)}
                                    />
                                    <label
                                        htmlFor={`csv-col-${csvCol}`}
                                        className={`truncate text-xs font-medium text-foreground ${isDisabled ? "cursor-not-allowed" : "cursor-pointer"}`}
                                        title={csvCol}
                                    >
                                        {csvCol}
                                    </label>
                                    {hasExistingColumns ? (
                                        <Select
                                            value={columnMappings[csvCol] ?? "__new__"}
                                            disabled={!isSelected}
                                            onValueChange={val => setColumnMappings(prev => {
                                                const next = { ...prev };
                                                if (val && val !== "__new__") {
                                                    next[csvCol] = val;
                                                } else {
                                                    delete next[csvCol];
                                                }
                                                return next;
                                            })}
                                        >
                                            <SelectTrigger aria-label={`Map ${csvCol}`} className="h-7 w-full min-w-0 text-xs">
                                                <SelectValue />
                                            </SelectTrigger>
                                            <SelectContent>
                                                <SelectItem value="__new__">+ {csvCol}</SelectItem>
                                                {staticColumns.map(tc => {
                                                    // A table column can back only one CSV header — disable it
                                                    // here if a different header is already mapped to it.
                                                    const mappedByOther = Object.entries(columnMappings).some(
                                                        ([header, colId]) => header !== csvCol && selectedColumns.has(header) && colId === tc.id
                                                    );
                                                    return (
                                                        <SelectItem
                                                            key={tc.id}
                                                            value={tc.id}
                                                            disabled={mappedByOther}
                                                            className={mappedByOther ? "opacity-50 cursor-not-allowed" : ""}
                                                        >
                                                            {tc.displayName ?? tc.name}
                                                            {mappedByOther && <span className="ml-1 text-muted-foreground">(already mapped)</span>}
                                                        </SelectItem>
                                                    );
                                                })}
                                            </SelectContent>
                                        </Select>
                                    ) : (
                                        <input
                                            type="text"
                                            value={newColumnNames[csvCol] ?? csvCol}
                                            disabled={!isSelected}
                                            onChange={e => setNewColumnNames(prev => ({ ...prev, [csvCol]: e.target.value }))}
                                            aria-label={`New column name for ${csvCol}`}
                                            placeholder={csvCol}
                                            className="h-7 w-full rounded-md border border-input bg-background px-2 text-xs focus:outline-none disabled:cursor-not-allowed disabled:opacity-60"
                                        />
                                    )}
                                </div>
                                );
                            })}
                        </div>
                    </div>
                </div>

                <div className="flex shrink-0 flex-wrap items-center justify-between gap-2 border-t bg-background px-4 py-3">
                    <span className="text-xs text-muted-foreground">{totalColumns - selectedColumns.size} headers skipped</span>
                    <Button size="sm" onClick={handleImport} disabled={selectedColumns.size === 0 || selectedColumns.size > MAX_CSV_COLUMNS} className="h-8 gap-1 px-4 text-sm">
                        Import{selectedColumns.size > 0 ? ` ${selectedColumns.size} column${selectedColumns.size === 1 ? "" : "s"}` : ""}
                        <ChevronRight className="h-3.5 w-3.5" />
                    </Button>
                </div>
            </div>
        );
    }

    // Upload step
    return (
        <div className="flex min-h-0 flex-1 flex-col animate-in fade-in-0 slide-in-from-right-4 duration-200">
            <div className="flex flex-col gap-3 overflow-y-auto p-4">
                <div
                    onClick={!isUploading ? () => fileInputRef.current?.click() : undefined}
                    onDragOver={e => { e.preventDefault(); setIsDragOver(true); }}
                    onDragLeave={e => { e.preventDefault(); setIsDragOver(false); }}
                    onDrop={!isUploading ? handleDrop : undefined}
                    role="button"
                    tabIndex={isUploading ? -1 : 0}
                    onKeyDown={e => {
                        if ((e.key === "Enter" || e.key === " ") && !isUploading) {
                            e.preventDefault();
                            fileInputRef.current?.click();
                        }
                    }}
                    aria-label="File upload drop zone"
                    className={`flex flex-col items-center justify-center gap-3 rounded-lg border-2 border-dashed p-8 transition-colors ${isUploading
                            ? "cursor-not-allowed opacity-50"
                            : "cursor-pointer hover:border-border hover:bg-muted/30 focus:outline-none"
                        } ${isDragOver || file ? "border-primary bg-primary/5" : "border-muted-foreground/30"}`}
                >
                    <Upload className={`h-8 w-8 ${isDragOver || file ? "text-primary" : "text-muted-foreground"}`} />
                    <div className="text-center">
                        <p className="text-sm font-medium">Click to upload or drag and drop</p>
                        <p className="mt-0.5 text-xs text-muted-foreground">CSV files up to 10 MB</p>
                    </div>
                    {file && (
                        <div className="flex w-full items-center justify-between rounded-md bg-primary/10 px-3 py-1.5">
                            <span className="truncate text-xs font-medium text-primary">{file.name}</span>
                            <Button type="button" variant="ghost" size="icon-sm" className="ml-2 shrink-0"
                                onClick={e => {
                                    e.stopPropagation();
                                    setFile(null);
                                    if (fileInputRef.current) fileInputRef.current.value = "";
                                }}>
                                <X className="h-3.5 w-3.5" />
                            </Button>
                        </div>
                    )}
                </div>
                <input
                    ref={fileInputRef}
                    type="file"
                    accept=".csv,text/csv"
                    onClick={e => e.stopPropagation()}
                    onChange={e => { const f = e.target.files?.[0]; if (f) handleFileChange(f); }}
                    disabled={isUploading}
                    className="hidden"
                />
            </div>

            <div className="flex shrink-0 justify-end border-t bg-background px-4 py-3">
                <Button
                    size="sm"
                    onClick={handleUpload}
                    disabled={!file || isUploading}
                    className="h-8 gap-1 px-4 text-sm"
                >
                    {isUploading ? (
                        <><Loader2 className="h-3.5 w-3.5 animate-spin" />Uploading…</>
                    ) : (
                        <>Continue <ChevronRight className="h-3.5 w-3.5" /></>
                    )}
                </Button>
            </div>
            {error && (
                <div role="alert" className="flex items-start justify-between rounded-md bg-destructive/10 px-3 py-2 text-xs text-destructive">
                    <span>{error}</span>
                    <Button type="button" variant="link" onClick={() => setError(null)} className="ml-2 h-auto shrink-0 p-0">Dismiss</Button>
                </div>
            )}
        </div>
    );
};
