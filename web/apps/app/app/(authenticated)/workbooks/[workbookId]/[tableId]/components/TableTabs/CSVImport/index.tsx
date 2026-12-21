"use client";

import React, { useCallback, useEffect, useRef, useState } from "react";
import {
    Dialog,
    DialogContent,
    DialogHeader,
    DialogTitle,
} from "@repo/design-system/components/ui/dialog";
import { ImportUploadResponse, ImportCreateRequest, ColumnMapping, TableColumn } from "@/services/types";
import { UploadStep } from "./UploadStep";
import { MapStep } from "./MapStep";
import { ImportingStep } from "./ImportingStep";
import { validateFile, MAX_CSV_COLUMNS } from "./utils";
import { ImportStep } from "./types";
import { matchColumn } from "@/lib/columnMatch";

/** Response shape when parent returns import/create API result (e.g. for showTimeout flow) */
export type ImportCompleteResult = { tableId?: string; message?: string } | void;

interface CSVImportFlowProps {
    open: boolean;
    onOpenChange: (open: boolean) => void;
    onCloseAutoFocus?: (event: Event) => void;
    onFileUpload: (file: File) => Promise<ImportUploadResponse>;
    onImportComplete: (importRequest: Omit<ImportCreateRequest, 'workspaceId'>) => Promise<ImportCompleteResult>;
    existingColumns?: TableColumn[];
    workspaceId: string;
    tableId?: string;
    /** When true, show countdown in same modal after import success (when response has tableId) */
    showTimeout?: boolean;
    /** Countdown seconds before redirect; default 3 */
    timeoutTime?: number;
    /** Called when countdown finishes so parent can navigate (e.g. router.push) */
    onRedirect?: (tableId: string) => void;
}

/**
 * Multi-step CSV import flow component
 * Step 1: Upload file
 * Step 2: Map CSV columns to table columns
 */
export const CSVImportFlow = ({
    open,
    onOpenChange,
    onCloseAutoFocus,
    onFileUpload,
    onImportComplete,
    existingColumns = [],
    workspaceId,
    tableId,
    showTimeout = false,
    timeoutTime = 3,
    onRedirect,
}: CSVImportFlowProps) => {
    const [currentStep, setCurrentStep] = useState<ImportStep>("upload");
    const [isDragOver, setIsDragOver] = useState(false);
    const [selectedFile, setSelectedFile] = useState<File | null>(null);
    const [isUploading, setIsUploading] = useState(false);
    const [uploadResponse, setUploadResponse] = useState<ImportUploadResponse | null>(null);

    // Mapping state
    const [selectedCsvColumns, setSelectedCsvColumns] = useState<Set<string>>(new Set());
    const [columnMappings, setColumnMappings] = useState<Record<string, string>>({});
    const [newColumns, setNewColumns] = useState<Set<string>>(new Set());
    const [error, setError] = useState<string | null>(null);
    const [isImporting, setIsImporting] = useState(false);

    /** When set, show countdown in same modal then redirect */
    const [redirectCountdown, setRedirectCountdown] = useState<{
        tableId: string;
        secondsLeft: number;
        message: string;
    } | null>(null);

    const fileInputRef = useRef<HTMLInputElement>(null);
    const isClosingRef = useRef<boolean>(false);

    /**
     * Filters existing columns to only include static type columns (input columns)
     * Static columns are the only ones that should be available for mapping
     */
    const getStaticColumns = useCallback((columns: TableColumn[]): TableColumn[] => {
        return columns.filter((col) => col.columnType === "static" && !col.parentColumnId);
    }, []);

    /**
     * Extracts error message from various error formats
     * Handles API error response structure: { message, error, statusCode }
     * Also handles Error instances and other error formats
     *
     * @param error - The error object to extract message from
     * @param defaultMessage - Default message to use if extraction fails
     * @returns Extracted error message or default message
     */
    const extractErrorMessage = useCallback((error: unknown, defaultMessage: string): string => {
        if (error && typeof error === "object") {
            // Handle API error response structure: { message, error, statusCode }
            if ("message" in error && typeof error.message === "string") {
                return error.message;
            }
            // Handle Error instances
            if (error instanceof Error) {
                return error.message;
            }
        } else if (error instanceof Error) {
            return error.message;
        }
        return defaultMessage;
    }, []);

    /**
     * Handles drag over event
     */
    const handleDragOver = useCallback((e: React.DragEvent) => {
        e.preventDefault();
        e.stopPropagation();
        setIsDragOver(true);
    }, []);

    /**
     * Handles drag leave event
     */
    const handleDragLeave = useCallback((e: React.DragEvent) => {
        e.preventDefault();
        e.stopPropagation();
        setIsDragOver(false);
    }, []);

    /**
     * Handles file drop event
     */
    const handleDrop = useCallback((e: React.DragEvent) => {
        e.preventDefault();
        e.stopPropagation();
        setIsDragOver(false);
        setError(null);

        const files = Array.from(e.dataTransfer.files);
        if (files.length > 0) {
            const file = files[0];
            const validation = validateFile(file);
            if (validation.isValid) {
                setSelectedFile(file);
            } else {
                setError(validation.error || "Invalid file type. Please upload a CSV file.");
            }
        }
    }, []);

    /**
     * Handles file selection
     */
    const handleFileSelect = useCallback((file: File) => {
        const validation = validateFile(file);
        if (validation.isValid) {
            setSelectedFile(file);
            setError(null);
        } else {
            setError(validation.error || "Invalid file type. Please upload a CSV file.");
        }
    }, []);

    /**
     * Finds the best matching existing column for a CSV column name
     * Checks against name, columnName, and displayName properties
     * Returns the column ID if a match is found, null otherwise
     */
    const findMatchingColumn = useCallback(
        (csvColumnName: string, existingColumns: TableColumn[]): string | null =>
            matchColumn(csvColumnName, existingColumns)?.id ?? null,
        []
    );

    /**
     * Auto-maps CSV columns to existing table columns based on name matching
     * Ensures each table column is only mapped once - first matching CSV column gets priority
     * Returns an object with mappings and new columns set
     */
    const autoMapColumns = useCallback(
        (
            csvColumns: string[],
            existingColumns: TableColumn[]
        ): {
            mappings: Record<string, string>;
            newColumns: Set<string>;
        } => {
            const mappings: Record<string, string> = {};
            const newColumns = new Set<string>();
            const mappedTableColumnIds = new Set<string>();

            csvColumns.forEach((csvColumn) => {
                const matchingColumnId = findMatchingColumn(csvColumn, existingColumns);
                if (matchingColumnId && !mappedTableColumnIds.has(matchingColumnId)) {
                    // Map to this table column if it hasn't been mapped yet
                    mappings[csvColumn] = matchingColumnId;
                    mappedTableColumnIds.add(matchingColumnId);
                } else if (matchingColumnId && mappedTableColumnIds.has(matchingColumnId)) {
                    // This table column is already mapped, try to find another matching column
                    // Filter out already mapped columns and try again
                    const unmappedColumns = existingColumns.filter(
                        (col) => !mappedTableColumnIds.has(col.id)
                    );
                    const alternativeMatch = findMatchingColumn(csvColumn, unmappedColumns);
                    if (alternativeMatch) {
                        mappings[csvColumn] = alternativeMatch;
                        mappedTableColumnIds.add(alternativeMatch);
                    } else {
                        // No alternative match found, mark as new column
                        newColumns.add(csvColumn);
                    }
                } else {
                    // No match found, mark as new column
                    newColumns.add(csvColumn);
                }
            });

            return { mappings, newColumns };
        },
        [findMatchingColumn]
    );

    const handleUploadContinue = useCallback(async () => {
        if (selectedFile && !isUploading) {
            setIsUploading(true);
            setError(null);
            try {
                const response = await onFileUpload(selectedFile);
                setUploadResponse(response);
                // Select up to MAX_CSV_COLUMNS CSV columns and auto-map to existing
                if (response.columns?.length) {
                    const columns = response.columns.slice(0, MAX_CSV_COLUMNS);
                    setSelectedCsvColumns(new Set(columns));
                    const staticColumns = getStaticColumns(existingColumns);
                    const { mappings, newColumns: autoMappedNewColumns } = autoMapColumns(
                        columns,
                        staticColumns
                    );
                    setColumnMappings(mappings);
                    setNewColumns(autoMappedNewColumns);
                }
                setCurrentStep("map");
            } catch (error) {
                const errorMessage = extractErrorMessage(error, "File upload failed. Please try again.");
                setError(errorMessage);
            } finally {
                setIsUploading(false);
            }
        }
    }, [selectedFile, isUploading, onFileUpload, extractErrorMessage, getStaticColumns, existingColumns, autoMapColumns]);

    /**
     * Handles CSV column selection toggle
     */
    const handleCsvColumnToggle = useCallback((columnName: string) => {
        setSelectedCsvColumns((prev) => {
            const newSet = new Set(prev);
            if (newSet.has(columnName)) {
                newSet.delete(columnName);
                // Remove from mappings and new columns using functional updates
                setColumnMappings((prevMappings) => {
                    const newMappings = { ...prevMappings };
                    delete newMappings[columnName];
                    return newMappings;
                });
                setNewColumns((prevNew) => {
                    const newNewSet = new Set(prevNew);
                    newNewSet.delete(columnName);
                    return newNewSet;
                });
            } else {
                if (newSet.size >= MAX_CSV_COLUMNS) {
                    return prev;
                }
                newSet.add(columnName);
                // Try to auto-map the column to an existing static table column
                setColumnMappings((prevMappings) => {
                    // Get currently mapped table column IDs
                    const mappedTableColumnIds = new Set(Object.values(prevMappings));

                    // Filter to only static columns for matching
                    const staticColumns = getStaticColumns(existingColumns);
                    // Find matching column
                    const matchingColumnId = findMatchingColumn(columnName, staticColumns);

                    if (matchingColumnId && !mappedTableColumnIds.has(matchingColumnId)) {
                        // Found a match and it's not already mapped - add to mappings
                        // Remove from newColumns if it was there
                        setNewColumns((prevNew) => {
                            const newNewSet = new Set(prevNew);
                            newNewSet.delete(columnName);
                            return newNewSet;
                        });
                        return {
                            ...prevMappings,
                            [columnName]: matchingColumnId,
                        };
                    } else if (matchingColumnId && mappedTableColumnIds.has(matchingColumnId)) {
                        // Match found but already mapped - try to find alternative
                        const unmappedColumns = staticColumns.filter(
                            (col) => !mappedTableColumnIds.has(col.id)
                        );
                        const alternativeMatch = findMatchingColumn(columnName, unmappedColumns);
                        if (alternativeMatch) {
                            // Remove from newColumns if it was there
                            setNewColumns((prevNew) => {
                                const newNewSet = new Set(prevNew);
                                newNewSet.delete(columnName);
                                return newNewSet;
                            });
                            return {
                                ...prevMappings,
                                [columnName]: alternativeMatch,
                            };
                        }
                    }
                    // No match found or all matches are taken - add to newColumns
                    setNewColumns((prevNew) => {
                        const newNewSet = new Set(prevNew);
                        newNewSet.add(columnName);
                        return newNewSet;
                    });
                    return prevMappings;
                });
            }
            return newSet;
        });
    }, [existingColumns, findMatchingColumn, getStaticColumns]);

    /**
     * Handles select all toggle
     */
    const handleSelectAll = useCallback((checked: boolean, allColumns: string[]) => {
        if (checked) {
            const limited = allColumns.slice(0, MAX_CSV_COLUMNS);
            setSelectedCsvColumns(new Set(limited));
            // Auto-map all columns to static table columns only
            const staticColumns = getStaticColumns(existingColumns);
            const { mappings, newColumns: autoMappedNewColumns } = autoMapColumns(
                limited,
                staticColumns
            );
            setColumnMappings(mappings);
            setNewColumns(autoMappedNewColumns);
        } else {
            setSelectedCsvColumns(new Set());
            setColumnMappings({});
            setNewColumns(new Set());
        }
    }, [existingColumns, autoMapColumns, getStaticColumns]);

    /**
     * Handles mapping CSV column to existing table column
     */
    const handleMapToExisting = useCallback((csvColumn: string, tableColumnId: string) => {
        setColumnMappings((prev) => ({
            ...prev,
            [csvColumn]: tableColumnId,
        }));
        setNewColumns((prev) => {
            const newSet = new Set(prev);
            newSet.delete(csvColumn);
            return newSet;
        });
    }, []);

    /**
     * Handles creating new column from CSV column
     */
    const handleCreateNewColumn = useCallback((csvColumn: string) => {
        setNewColumns((prev) => {
            const newSet = new Set(prev);
            newSet.add(csvColumn);
            return newSet;
        });
        setColumnMappings((prev) => {
            const newMappings = { ...prev };
            delete newMappings[csvColumn];
            return newMappings;
        });
    }, []);

    /**
     * Resets all component state to initial values
     */
    const resetState = useCallback(() => {
        setCurrentStep("upload");
        setSelectedFile(null);
        setUploadResponse(null);
        setIsUploading(false);
        setIsImporting(false);
        setSelectedCsvColumns(new Set());
        setColumnMappings({});
        setNewColumns(new Set());
        setError(null);
        setIsDragOver(false);
        setRedirectCountdown(null);
        if (fileInputRef.current) {
            fileInputRef.current.value = "";
        }
    }, []);

    /**
     * Handles cancel - resets all state
     */
    const handleCancel = useCallback(() => {
        resetState();
        onOpenChange(false);
    }, [onOpenChange, resetState]);

    /**
     * Handles final import
     */
    const handleImportComplete = useCallback(async () => {
        if (!uploadResponse || selectedCsvColumns.size === 0) {
            setError("Please select at least one column to import.");
            return;
        }
        if (selectedCsvColumns.size > MAX_CSV_COLUMNS) {
            setError(`You can import at most ${MAX_CSV_COLUMNS} columns at a time.`);
            return;
        }

        setCurrentStep("importing");
        setError(null);

        try {
            // Build column mappings array - optimized to avoid intermediate array creation
            const mappings: ColumnMapping[] = [];
            selectedCsvColumns.forEach((csvColumn) => {
                const mappedTo = columnMappings[csvColumn];
                const isNew = !mappedTo;
                if (isNew) {
                    mappings.push({ csvColumn });
                } else {
                    mappings.push({ csvColumn, tableColumnId: mappedTo });
                }
            });

            const importRequest: ImportCreateRequest = {
                fileId: uploadResponse.fileId,
                workspaceId,
                targetTableId: tableId,
                columnMappings: mappings,
            };

            // Call parent first so we can read result when showTimeout is true
            const result = await onImportComplete(importRequest);

            if (showTimeout && result?.tableId) {
                setRedirectCountdown({
                    tableId: result.tableId,
                    secondsLeft: timeoutTime ?? 3,
                    message: result.message ?? "Import job enqueued successfully",
                });
                return;
            }

            // No timeout or no tableId: close modal and reset
            await new Promise((resolve) => setTimeout(resolve, 500));
            isClosingRef.current = true;
            onOpenChange(false);
            resetState();
        } catch (error) {
            const errorMessage = extractErrorMessage(error, "Import failed. Please try again.");
            isClosingRef.current = false;
            onOpenChange(true);
            setCurrentStep("map");
            setError(errorMessage);
        } finally {
            setTimeout(() => {
                isClosingRef.current = false;
            }, 100);
        }
    }, [uploadResponse, workspaceId, tableId, selectedCsvColumns, columnMappings, showTimeout, timeoutTime, onImportComplete, resetState, onOpenChange, extractErrorMessage]);


    const handleBack = useCallback(() => setCurrentStep("upload"), []);

    /**
     * Reset state when dialog closes (but not when we're intentionally closing after import)
     */
    useEffect(() => {
        if (!open && !isClosingRef.current) {
            resetState();
        }
    }, [open, resetState]);

    /**
     * Countdown then redirect when redirectCountdown is set
     */
    useEffect(() => {
        if (!redirectCountdown) return;
        const id = setInterval(() => {
            setRedirectCountdown((prev) => {
                if (!prev || prev.secondsLeft <= 1) {
                    if (prev?.tableId) onRedirect?.(prev.tableId);
                    resetState();
                    onOpenChange(false);
                    return null;
                }
                return { ...prev, secondsLeft: prev.secondsLeft - 1 };
            });
        }, 1000);
        return () => clearInterval(id);
    }, [redirectCountdown, onRedirect, onOpenChange, resetState]);

    return (
        <Dialog open={open} onOpenChange={onOpenChange}>
            <DialogContent
                onCloseAutoFocus={onCloseAutoFocus}
                escapeClose={currentStep === "upload" && !selectedFile && !uploadResponse && !isUploading && !isImporting && !redirectCountdown}
                className="sm:max-w-[800px] max-h-[min(90dvh,var(--dialog-available-height))] overflow-y-auto"
            >
                {redirectCountdown !== null ? (
                    <>
                        <DialogHeader>
                            <DialogTitle>Import started</DialogTitle>
                        </DialogHeader>
                        <div className="flex flex-col gap-2 py-4">
                            <p className="font-light text-foreground text-sm leading-[145%]">
                                {redirectCountdown.message}. Redirecting to your new table in{" "}
                                <span className="font-semibold">{redirectCountdown.secondsLeft}</span>…
                            </p>
                        </div>
                    </>
                ) : currentStep === "upload" ? (
                    <UploadStep
                        selectedFile={selectedFile}
                        isUploading={isUploading}
                        isDragOver={isDragOver}
                        error={error}
                        onFileSelect={handleFileSelect}
                        onFileRemove={() => {
                            setSelectedFile(null);
                            if (fileInputRef.current) {
                                fileInputRef.current.value = "";
                            }
                        }}
                        onDragOver={handleDragOver}
                        onDragLeave={handleDragLeave}
                        onDrop={handleDrop}
                        onContinue={handleUploadContinue}
                        onCancel={handleCancel}
                        onErrorDismiss={() => setError(null)}
                    />
                ) : currentStep === "importing" ? (
                    <ImportingStep />
                ) : (
                    <MapStep
                        selectedFile={selectedFile}
                        uploadResponse={uploadResponse}
                        existingColumns={getStaticColumns(existingColumns)}
                        selectedCsvColumns={selectedCsvColumns}
                        columnMappings={columnMappings}
                        newColumns={newColumns}
                        error={error}
                        isImporting={isImporting}
                        onBack={handleBack}
                        onCsvColumnToggle={handleCsvColumnToggle}
                        onSelectAll={handleSelectAll}
                        onMapToExisting={handleMapToExisting}
                        onCreateNew={handleCreateNewColumn}
                        onImport={handleImportComplete}
                        onCancel={handleCancel}
                        onErrorDismiss={() => setError(null)}
                    />
                )}
            </DialogContent>
        </Dialog>
    );
};

