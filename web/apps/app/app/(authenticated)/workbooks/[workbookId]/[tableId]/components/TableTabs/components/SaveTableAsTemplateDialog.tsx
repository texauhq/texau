'use client';

import React, { useState } from 'react';
import type { WorkspaceTable } from '@/services/types';
import { Button } from '@repo/design-system/components/ui/button';
import { Input } from '@repo/design-system/components/ui/input';
import { Label } from '@repo/design-system/components/ui/label';
import { Textarea } from '@repo/design-system/components/ui/textarea';
import {
    Dialog,
    DialogContent,
    DialogHeader,
    DialogTitle,
} from '@repo/design-system/components/ui/dialog';
import { Download, XIcon } from 'lucide-react';
import { toast } from '@repo/design-system/lib/utils';

interface SaveTableAsTemplateDialogProps {
    isOpen: boolean;
    onClose: () => void;
    onSuccess?: () => void;
    tableData?: WorkspaceTable | null;
    onSave: (data: {
        templateName: string;
        description?: string;
        category?: string;
        tags?: string[];
        useCase?: string;
        targetPersona?: {
            goals?: string;
            roles?: string[];
            industry?: string;
        };
    }) => Promise<void>;
}

interface TemplateFormData {
    templateName: string;
    description: string;
    category: string;
    tags: string;
    useCase: string;
    targetPersonaGoals: string;
    targetPersonaRoles: string;
    targetPersonaIndustry: string;
}

export const SaveTableAsTemplateDialog: React.FC<SaveTableAsTemplateDialogProps> = ({
    isOpen,
    onClose,
    onSuccess,
    tableData,
    onSave,
}) => {
    const [isLoading, setIsLoading] = useState(false);
    const [formData, setFormData] = useState<TemplateFormData>({
        templateName: '',
        description: '',
        category: '',
        tags: '',
        useCase: '',
        targetPersonaGoals: '',
        targetPersonaRoles: '',
        targetPersonaIndustry: '',
    });

    const handleInputChange = (field: keyof TemplateFormData, value: string | boolean) => {
        setFormData((prev) => ({
            ...prev,
            [field]: value,
        }));
    };

    const handleClose = () => {
        if (!isLoading) {
            setFormData({
                templateName: '',
                description: '',
                category: '',
                tags: '',
                useCase: '',
                targetPersonaGoals: '',
                targetPersonaRoles: '',
                targetPersonaIndustry: '',
            });
            onClose();
        }
    };

    const parseCommaList = (raw: string) =>
        raw
            .split(',')
            .map((item) => item.trim())
            .filter((item) => item.length > 0);

    const buildTargetPersona = () => {
        const rolesArray = parseCommaList(formData.targetPersonaRoles);
        const hasTargetPersonaData =
            formData.targetPersonaGoals.trim() ||
            rolesArray.length > 0 ||
            formData.targetPersonaIndustry.trim();
        if (!hasTargetPersonaData) return undefined;
        return {
            goals: formData.targetPersonaGoals.trim() || undefined,
            roles: rolesArray.length > 0 ? rolesArray : undefined,
            industry: formData.targetPersonaIndustry.trim() || undefined,
        };
    };

    const handleDownloadJson = () => {
        const templateName = formData.templateName.trim() || tableData?.name?.trim() || 'table-template';
        const tagsArray = parseCommaList(formData.tags);
        const payload = {
            version: 1,
            exportedAt: new Date().toISOString(),
            templateName,
            description: formData.description.trim() || tableData?.description || undefined,
            category: formData.category.trim() || undefined,
            tags: tagsArray.length > 0 ? tagsArray : undefined,
            useCase: formData.useCase.trim() || undefined,
            targetPersona: buildTargetPersona(),
            table: {
                name: tableData?.name ?? templateName,
                description: tableData?.description ?? (formData.description.trim() || undefined),
                columns: (tableData?.columns ?? []).map((col) => ({
                    id: col.id,
                    columnName: col.columnName ?? col.name,
                    displayName: col.displayName ?? col.name,
                    columnType: col.columnType ?? col.type,
                    dataType: col.dataType,
                    dataSemanticType: col.dataSemanticType,
                    columnOrder: col.columnOrder,
                    isVisible: col.isVisible,
                    isRequired: col.isRequired,
                    isHiddenByDefault: col.isHiddenByDefault,
                    parentColumnId: col.parentColumnId,
                    waterfallGroupId: col.waterfallGroupId,
                    actionId: col.actionId,
                    validationRules: col.validationRules,
                    processorConfig: col.processorConfig,
                    derivedConfig: col.derivedConfig,
                    datasourceConfig: col.datasourceConfig,
                    outConfig: col.outConfig,
                })),
                views: tableData?.views ?? [],
            },
        };

        const blob = new Blob([JSON.stringify(payload, null, 2)], { type: 'application/json' });
        const url = URL.createObjectURL(blob);
        const slug =
            templateName
                .toLowerCase()
                .replace(/[^a-z0-9-_]+/g, '-')
                .replace(/^-+|-+$/g, '') || 'table-template';
        const anchor = document.createElement('a');
        anchor.href = url;
        anchor.download = `${slug}.template.json`;
        document.body.appendChild(anchor);
        anchor.click();
        anchor.remove();
        URL.revokeObjectURL(url);
        toast.success('Template JSON downloaded');
    };

    const handleFormSubmit = async (e: React.FormEvent) => {
        e.preventDefault();

        const trimmedTemplateName = formData.templateName.trim();
        if (!trimmedTemplateName) {
            toast.error('Template name is required');
            return;
        }

        if (trimmedTemplateName.length > 255) {
            toast.error('Template name must not exceed 255 characters');
            return;
        }

        setIsLoading(true);
        try {
            const tagsArray = parseCommaList(formData.tags);
            const targetPersona = buildTargetPersona();

            await onSave({
                templateName: trimmedTemplateName,
                description: formData.description.trim() || undefined,
                category: formData.category.trim() || undefined,
                tags: tagsArray.length > 0 ? tagsArray : undefined,
                useCase: formData.useCase.trim() || undefined,
                targetPersona,
            });

            // Call onSuccess callback first and handle any errors
            if (onSuccess) {
                try {
                    await Promise.resolve(onSuccess());
                } catch (successError: unknown) {
                    // Frontend callback error - show custom toast with context
                    const errorMessage = successError instanceof Error
                        ? successError.message
                        : typeof successError === 'string'
                            ? successError
                            : 'An error occurred after saving the template';
                    toast.error(errorMessage);
                    return; // Don't close the form if onSuccess fails
                }
            }

            toast.success('Table saved as template successfully');
            handleClose();
        } catch (error: unknown) {
            // API errors are automatically toasted by the API client
            // Only log for debugging purposes
            console.error('Failed to save table as template:', error);
        } finally {
            setIsLoading(false);
        }
    };

    return (
        <Dialog open={isOpen} onOpenChange={handleClose}>
            <DialogContent className="sm:max-w-lg max-h-[min(85dvh,var(--dialog-available-height))] flex flex-col overflow-hidden p-0 [&>button.absolute]:hidden">
                <DialogHeader className="flex flex-row items-center justify-between px-6 pt-6 pb-4 flex-shrink-0">
                    <DialogTitle className="text-lg font-semibold">Save Table as Template</DialogTitle>
                    <Button
                        variant="ghost"
                        size="sm"
                        onClick={handleClose}
                        disabled={isLoading}
                        className="h-6 w-6 p-0"
                        aria-label="Close dialog"
                    >
                        <XIcon className="h-4 w-4" />
                    </Button>
                </DialogHeader>

                <form onSubmit={handleFormSubmit} className="flex flex-col flex-1 min-h-0">
                    <div className="flex-1 overflow-y-auto px-6 space-y-4">
                        <div className="space-y-2">
                            <Label htmlFor="templateName">
                                Template Name <span className="text-destructive">*</span>
                            </Label>
                            <Input
                                id="templateName"
                                placeholder="Enter template name"
                                value={formData.templateName}
                                onChange={(e) => handleInputChange('templateName', e.target.value)}
                                required
                                disabled={isLoading}
                                maxLength={255}
                            />
                        </div>

                        <div className="space-y-2">
                            <Label htmlFor="description">Description</Label>
                            <Textarea
                                id="description"
                                placeholder="Enter template description"
                                value={formData.description}
                                onChange={(e) => handleInputChange('description', e.target.value)}
                                rows={3}
                                disabled={isLoading}
                            />
                        </div>

                        <div className="space-y-2">
                            <Label htmlFor="category">Category</Label>
                            <Input
                                id="category"
                                placeholder="e.g., CRM, Data Processing"
                                value={formData.category}
                                onChange={(e) => handleInputChange('category', e.target.value)}
                                disabled={isLoading}
                            />
                        </div>

                        <div className="space-y-2">
                            <Label htmlFor="tags">Tags (comma-separated)</Label>
                            <Input
                                id="tags"
                                placeholder="e.g., customer, enrichment, qualification"
                                value={formData.tags}
                                onChange={(e) => handleInputChange('tags', e.target.value)}
                                disabled={isLoading}
                            />
                        </div>

                        <div className="space-y-2">
                            <Label htmlFor="useCase">Use Case</Label>
                            <Textarea
                                id="useCase"
                                placeholder="Describe the specific use case"
                                value={formData.useCase}
                                onChange={(e) => handleInputChange('useCase', e.target.value)}
                                rows={2}
                                disabled={isLoading}
                            />
                        </div>

                        <div className="space-y-4 border-t pt-4">
                            <Label className="text-base font-semibold">Target Persona</Label>

                            <div className="space-y-2">
                                <Label htmlFor="targetPersonaGoals">Goals</Label>
                                <Input
                                    id="targetPersonaGoals"
                                    placeholder="Enter target persona goals"
                                    value={formData.targetPersonaGoals}
                                    onChange={(e) => handleInputChange('targetPersonaGoals', e.target.value)}
                                    disabled={isLoading}
                                />
                            </div>

                            <div className="space-y-2">
                                <Label htmlFor="targetPersonaRoles">Roles (comma-separated)</Label>
                                <Input
                                    id="targetPersonaRoles"
                                    placeholder="e.g., Sales Manager, Marketing Director"
                                    value={formData.targetPersonaRoles}
                                    onChange={(e) => handleInputChange('targetPersonaRoles', e.target.value)}
                                    disabled={isLoading}
                                />
                            </div>

                            <div className="space-y-2">
                                <Label htmlFor="targetPersonaIndustry">Industry</Label>
                                <Input
                                    id="targetPersonaIndustry"
                                    placeholder="e.g., Technology, Healthcare, Finance"
                                    value={formData.targetPersonaIndustry}
                                    onChange={(e) => handleInputChange('targetPersonaIndustry', e.target.value)}
                                    disabled={isLoading}
                                />
                            </div>
                        </div>

                    </div>

                    <div className="flex flex-wrap items-center justify-between gap-2 pt-4 pb-6 px-6 border-t flex-shrink-0">
                        <Button
                            type="button"
                            variant="outline"
                            onClick={handleDownloadJson}
                            disabled={isLoading}
                        >
                            <Download className="mr-2 h-4 w-4" />
                            Download JSON
                        </Button>
                        <div className="flex items-center gap-2">
                            <Button
                                type="button"
                                variant="outline"
                                onClick={handleClose}
                                disabled={isLoading}
                            >
                                Cancel
                            </Button>
                            <Button type="submit" disabled={isLoading || !formData.templateName.trim()}>
                                {isLoading ? 'Saving...' : 'Save Template'}
                            </Button>
                        </div>
                    </div>
                </form>
            </DialogContent>
        </Dialog>
    );
};

