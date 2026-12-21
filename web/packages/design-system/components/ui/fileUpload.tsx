import React, { useState, useCallback } from 'react';
import { Button } from '@repo/design-system/components/ui/button';
import { Card, CardContent } from '@repo/design-system/components/ui/card';
import { Badge } from '@repo/design-system/components/ui/badge';
import { Progress } from '@repo/design-system/components/ui/progress';
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '@repo/design-system/components/ui/tooltip';
import {
    Upload,
    File,
    Image,
    FileText,
    X,
    Check,
    AlertCircle,
    Download,
    Eye
} from 'lucide-react';

interface UploadedFile {
    id: string;
    name: string;
    size: number;
    type: string;
    url?: string;
    uploadProgress: number;
    status: 'uploading' | 'completed' | 'error';
}

const getFileIcon = (type: string) => {
    if (type.startsWith('image/')) return <Image className="w-4 h-4" />;
    if (type.includes('pdf') || type.includes('document')) return <FileText className="w-4 h-4" />;
    return <File className="w-4 h-4" />;
};

const formatFileSize = (bytes: number) => {
    if (bytes === 0) return '0 Bytes';
    const k = 1024;
    const sizes = ['Bytes', 'KB', 'MB', 'GB'];
    const i = Math.floor(Math.log(bytes) / Math.log(k));
    return parseFloat((bytes / Math.pow(k, i)).toFixed(2)) + ' ' + sizes[i];
};

export function FileUpload() {
    const [files, setFiles] = useState<UploadedFile[]>([]);
    const [isDragOver, setIsDragOver] = useState(false);

    const handleDragOver = useCallback((e: React.DragEvent) => {
        e.preventDefault();
        setIsDragOver(true);
    }, []);

    const handleDragLeave = useCallback((e: React.DragEvent) => {
        e.preventDefault();
        setIsDragOver(false);
    }, []);

    const handleDrop = useCallback((e: React.DragEvent) => {
        e.preventDefault();
        setIsDragOver(false);

        const droppedFiles = Array.from(e.dataTransfer.files);
        handleFiles(droppedFiles);
    }, []);

    const handleFileSelect = useCallback((e: React.ChangeEvent<HTMLInputElement>) => {
        if (e.target.files) {
            const selectedFiles = Array.from(e.target.files);
            handleFiles(selectedFiles);
        }
    }, []);

    const handleFiles = (fileList: File[]) => {
        const newFiles: UploadedFile[] = fileList.map(file => ({
            id: Math.random().toString(36).substring(7),
            name: file.name,
            size: file.size,
            type: file.type,
            url: file.type.startsWith('image/') ? URL.createObjectURL(file) : undefined,
            uploadProgress: 0,
            status: 'uploading' as const,
        }));

        setFiles(prev => [...prev, ...newFiles]);

        // Simulate upload progress
        newFiles.forEach(file => {
            const interval = setInterval(() => {
                setFiles(prev => prev.map(f => {
                    if (f.id === file.id) {
                        if (f.uploadProgress >= 100) {
                            clearInterval(interval);
                            return { ...f, status: 'completed' as const };
                        }
                        return { ...f, uploadProgress: f.uploadProgress + 10 };
                    }
                    return f;
                }));
            }, 200);
        });
    };

    const removeFile = (id: string) => {
        setFiles(prev => prev.filter(f => f.id !== id));
    };

    return (
        <div className="space-y-4">
            {/* Drop Zone */}
            <Card
                className={`transition-colors ${isDragOver ? 'border-primary bg-primary/5' : 'border-dashed'
                    }`}
                onDragOver={handleDragOver}
                onDragLeave={handleDragLeave}
                onDrop={handleDrop}
            >
                <CardContent className="flex flex-col items-center justify-center py-12">
                    <Upload className={`w-12 h-12 mb-4 ${isDragOver ? 'text-primary' : 'text-muted-foreground'}`} />
                    <h3 className="text-lg font-medium mb-2">Drop files here or click to upload</h3>
                    <p className="text-sm text-muted-foreground mb-4">
                        Support for images, documents, and other file types up to 10MB
                    </p>
                    <input
                        type="file"
                        multiple
                        onChange={handleFileSelect}
                        className="hidden"
                        id="file-upload"
                        accept="image/*,.pdf,.doc,.docx,.txt"
                    />
                    <label htmlFor="file-upload">
                        <Button asChild>
                            <span>Choose Files</span>
                        </Button>
                    </label>
                </CardContent>
            </Card>

            {/* File List */}
            {files.length > 0 && (
                <Card>
                    <CardContent className="p-4">
                        <div className="flex items-center justify-between mb-4">
                            <h4 className="font-medium">Uploaded Files ({files.length})</h4>
                            <Button
                                variant="outline"
                                size="sm"
                                onClick={() => setFiles([])}
                            >
                                Clear All
                            </Button>
                        </div>
                        <div className="space-y-3">
                            {files.map((file) => (
                                <div
                                    key={file.id}
                                    className="flex items-center gap-3 p-3 border rounded-lg hover:bg-muted/50"
                                >
                                    {/* File Icon/Preview */}
                                    <div className="flex-shrink-0">
                                        {file.url ? (
                                            <img
                                                src={file.url}
                                                alt={file.name}
                                                className="w-10 h-10 object-cover rounded"
                                            />
                                        ) : (
                                            <div className="w-10 h-10 bg-secondary rounded flex items-center justify-center">
                                                {getFileIcon(file.type)}
                                            </div>
                                        )}
                                    </div>

                                    {/* File Info */}
                                    <div className="flex-1 min-w-0">
                                        <div className="flex items-center gap-2">
                                            <p className="font-medium truncate">{file.name}</p>
                                            <Badge
                                                variant={
                                                    file.status === 'completed' ? 'default' :
                                                        file.status === 'error' ? 'destructive' : 'secondary'
                                                }
                                                className={
                                                    file.status === 'completed' ? 'bg-success hover:bg-success/90' : ''
                                                }
                                            >
                                                {file.status === 'completed' && <Check className="w-3 h-3 mr-1" />}
                                                {file.status === 'error' && <AlertCircle className="w-3 h-3 mr-1" />}
                                                {file.status}
                                            </Badge>
                                        </div>
                                        <p className="text-sm text-muted-foreground">{formatFileSize(file.size)}</p>

                                        {/* Progress Bar */}
                                        {file.status === 'uploading' && (
                                            <Progress value={file.uploadProgress} className="mt-2 h-1" />
                                        )}
                                    </div>

                                    {/* Actions */}
                                    <div className="flex items-center gap-1">
                                        {file.status === 'completed' && (
                                            <>
                                                <TooltipProvider>
                                                    <Tooltip>
                                                        <TooltipTrigger asChild>
                                                            <Button size="icon" variant="ghost" className="w-8 h-8">
                                                                <Eye className="w-4 h-4" />
                                                            </Button>
                                                        </TooltipTrigger>
                                                        <TooltipContent>Preview</TooltipContent>
                                                    </Tooltip>
                                                </TooltipProvider>

                                                <TooltipProvider>
                                                    <Tooltip>
                                                        <TooltipTrigger asChild>
                                                            <Button size="icon" variant="ghost" className="w-8 h-8">
                                                                <Download className="w-4 h-4" />
                                                            </Button>
                                                        </TooltipTrigger>
                                                        <TooltipContent>Download</TooltipContent>
                                                    </Tooltip>
                                                </TooltipProvider>
                                            </>
                                        )}

                                        <TooltipProvider>
                                            <Tooltip>
                                                <TooltipTrigger asChild>
                                                    <Button
                                                        size="icon"
                                                        variant="ghost"
                                                        className="w-8 h-8"
                                                        onClick={() => removeFile(file.id)}
                                                    >
                                                        <X className="w-4 h-4" />
                                                    </Button>
                                                </TooltipTrigger>
                                                <TooltipContent>Remove</TooltipContent>
                                            </Tooltip>
                                        </TooltipProvider>
                                    </div>
                                </div>
                            ))}
                        </div>
                    </CardContent>
                </Card>
            )}
        </div>
    );
}