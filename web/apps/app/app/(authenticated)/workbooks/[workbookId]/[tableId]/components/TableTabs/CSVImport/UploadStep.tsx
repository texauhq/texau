"use client";

import React, { useCallback, useRef } from "react";
import {
    DialogHeader,
    DialogTitle,
    DialogFooter,
} from "@repo/design-system/components/ui/dialog";
import { Button } from "@repo/design-system/components/ui/button";
import { ArrowUp, Upload, Loader2, X } from "lucide-react";
import { cn } from "@repo/design-system/lib/utils";
import { ErrorAlert } from "./ErrorAlert";

interface UploadStepProps {
    selectedFile: File | null;
    isUploading: boolean;
    isDragOver: boolean;
    error: string | null;
    onFileSelect: (file: File) => void;
    onFileRemove: () => void;
    onDragOver: (e: React.DragEvent) => void;
    onDragLeave: (e: React.DragEvent) => void;
    onDrop: (e: React.DragEvent) => void;
    onContinue: () => void;
    onCancel: () => void;
    onErrorDismiss: () => void;
}

export const UploadStep: React.FC<UploadStepProps> = ({
    selectedFile,
    isUploading,
    isDragOver,
    error,
    onFileSelect,
    onFileRemove,
    onDragOver,
    onDragLeave,
    onDrop,
    onContinue,
    onCancel,
    onErrorDismiss,
}) => {
    const fileInputRef = useRef<HTMLInputElement>(null);

    const handleDropZoneClick = useCallback(() => {
        fileInputRef.current?.click();
    }, []);

    const handleFileChange = useCallback((e: React.ChangeEvent<HTMLInputElement>) => {
        const files = e.target.files;
        if (files && files.length > 0) {
            onFileSelect(files[0]);
        }
    }, [onFileSelect]);

    const handleRemoveFile = useCallback(() => {
        onFileRemove();
        if (fileInputRef.current) {
            fileInputRef.current.value = "";
        }
    }, [onFileRemove]);

    return (
        <>
            <DialogHeader>
                <DialogTitle className="flex items-center gap-2">
                    <ArrowUp className="w-5 h-5" />
                    Import Data
                </DialogTitle>
            </DialogHeader>

            <div className="py-4">
                {error && <div className="mb-4">
                    <ErrorAlert error={error} onDismiss={onErrorDismiss} />
                </div>}
                <div
                    onClick={!isUploading ? handleDropZoneClick : undefined}
                    onKeyDown={(e) => {
                        if ((e.key === "Enter" || e.key === " ") && !isUploading) {
                            e.preventDefault();
                            handleDropZoneClick();
                        }
                    }}
                    onDragOver={!isUploading ? onDragOver : undefined}
                    onDragLeave={!isUploading ? onDragLeave : undefined}
                    onDrop={!isUploading ? onDrop : undefined}
                    role="button"
                    tabIndex={!isUploading ? 0 : -1}
                    aria-label="File upload drop zone"
                    aria-disabled={isUploading}
                    className={cn(
                        "relative flex flex-col items-center justify-center rounded-lg border-2 border-dashed p-12 transition-colors",
                        !isUploading && "cursor-pointer focus:outline-none",
                        isUploading && "opacity-50 cursor-not-allowed",
                        isDragOver
                            ? "border-primary bg-primary/5"
                            : "border-border hover:border-input hover:bg-muted/50",
                        selectedFile && "border-primary bg-primary/5"
                    )}
                >
                    <Upload
                        className={cn(
                            "w-12 h-12 mb-4 transition-colors",
                            isDragOver || selectedFile
                                ? "text-primary"
                                : "text-muted-foreground"
                        )}
                    />
                    <p className="text-base font-semibold mb-2 text-center">
                        Click to upload or drag and drop
                    </p>
                    <p className="text-sm text-muted-foreground text-center">
                        Drop your CSV file here, or click to browse
                    </p>
                    {selectedFile && (
                        <div className="mt-4 px-4 py-2 bg-primary/10 rounded-md flex items-center justify-between gap-3 max-w-md">
                            <p className="text-sm font-medium text-primary truncate">
                                {selectedFile.name}
                            </p>
                            <Button
                                variant="ghost"
                                size="sm"
                                onClick={(e) => {
                                    e.stopPropagation();
                                    handleRemoveFile();
                                }}
                                className="h-6 w-6 p-0 flex-shrink-0"
                                disabled={isUploading}
                                aria-label="Remove file"
                            >
                                <X className="w-4 h-4" />
                            </Button>
                        </div>
                    )}
                </div>
                <input
                    ref={fileInputRef}
                    type="file"
                    accept=".csv,text/csv"
                    onClick={(e) => e.stopPropagation()}
                    onChange={handleFileChange}
                    disabled={isUploading}
                    className="hidden"
                />
            </div>

            <DialogFooter className="gap-2">
                <Button variant="outline" onClick={onCancel} disabled={isUploading}>
                    Cancel
                </Button>
                <Button
                    onClick={onContinue}
                    disabled={!selectedFile || isUploading}

                >
                    {isUploading ? (
                        <span className="flex items-center gap-2">
                            <Loader2 className="w-4 h-4 animate-spin" />
                            Uploading...
                        </span>
                    ) : (
                        "Continue"
                    )}
                </Button>
            </DialogFooter>
        </>
    );
};

