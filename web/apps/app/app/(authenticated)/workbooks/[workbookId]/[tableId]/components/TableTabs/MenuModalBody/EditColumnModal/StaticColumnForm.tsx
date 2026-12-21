'use client';

import React, { useState, useEffect } from 'react';
import { Label } from '@repo/design-system/components/ui/label';
import { Input } from '@repo/design-system/components/ui/input';
import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue,
} from '@repo/design-system/components/ui/select';
import { useWorkspaceTablesApi } from '@/services/workspaceTablesApi';
import type { TableColumn } from '@/services/types';
import { Loader2, Lock, Info } from 'lucide-react';
import {
    Tooltip,
    TooltipContent,
    TooltipProvider,
    TooltipTrigger,
} from '@repo/design-system/components/ui/tooltip';

interface StaticColumnFormProps {
    formData: {
        displayName: string;
        dataType: string;
    };
    onChange: (data: any) => void;
    column: TableColumn;
    tableId: string;
}

export const StaticColumnForm: React.FC<StaticColumnFormProps> = ({
    formData,
    onChange,
    column,
    tableId,
}) => {
    const { getWorkspaceTable, isAuthReady } = useWorkspaceTablesApi();
    const [tableColumns, setTableColumns] = useState<TableColumn[]>([]);
    const [isLoadingColumns, setIsLoadingColumns] = useState(false);

    // Fetch table columns
    useEffect(() => {
        const fetchColumns = async () => {
            if (!isAuthReady || !tableId) return;

            try {
                setIsLoadingColumns(true);
                const response = await getWorkspaceTable(tableId);
                setTableColumns(response.data.columns || []);
            } catch (error) {
                console.error('Error fetching table columns:', error);
            } finally {
                setIsLoadingColumns(false);
            }
        };

        fetchColumns();
    }, [isAuthReady, tableId]);

    const handleChange = (field: string, value: any) => {
        onChange({
            ...formData,
            [field]: value,
        });
    };

    // Helper to get column name by ID
    const getColumnNameById = (columnId: string) => {
        const col = tableColumns.find((c) => c.id === columnId);
        return col?.displayName || col?.name || col?.columnName || columnId;
    };

    // Get trigger columns from processorConfig if it exists
    const triggerColumns = column.processorConfig?.run_settings?.trigger_columns || [];

    return (
        <div className="space-y-6 py-4">
            <div className="space-y-2">
                <div className="flex items-center gap-2">
                    <Label htmlFor="displayName">Display name</Label>
                    <TooltipProvider>
                        <Tooltip>
                            <TooltipTrigger asChild>
                                <Info className="h-4 w-4 text-primary cursor-help" />
                            </TooltipTrigger>
                            <TooltipContent>
                                <p>The name shown in the table header. This is what users see when viewing the table.</p>
                            </TooltipContent>
                        </Tooltip>
                    </TooltipProvider>
                </div>
                <Input
                    id="displayName"
                    value={formData.displayName}
                    onChange={(e) => handleChange('displayName', e.target.value)}
                    placeholder="Enter display name"
                />
            </div>

            <div className="space-y-2">
                <div className="flex items-center gap-2">
                    <Label htmlFor="dataType">Data type</Label>
                    <TooltipProvider>
                        <Tooltip>
                            <TooltipTrigger asChild>
                                <Info className="h-4 w-4 text-primary cursor-help" />
                            </TooltipTrigger>
                            <TooltipContent>
                                <p>The type of data this column stores (text, number, date, or boolean). This affects how data is validated and displayed.</p>
                            </TooltipContent>
                        </Tooltip>
                    </TooltipProvider>
                </div>
                <Select
                    value={formData.dataType}
                    onValueChange={(value) => handleChange('dataType', value)}
                >
                    <SelectTrigger id="dataType">
                        <SelectValue placeholder="Select data type" />
                    </SelectTrigger>
                    <SelectContent>
                        <SelectItem value="text">Text</SelectItem>
                        <SelectItem value="number">Number</SelectItem>
                        <SelectItem value="date">Date</SelectItem>
                        <SelectItem value="boolean">Boolean</SelectItem>
                    </SelectContent>
                </Select>
            </div>

            {/* Trigger Columns Section - View Only */}
            {triggerColumns.length > 0 && (
                <div className="space-y-4">
                    <div className="flex items-center gap-2">
                        <Label className="text-sm font-semibold">Trigger Columns</Label>
                        <TooltipProvider>
                            <Tooltip>
                                <TooltipTrigger asChild>
                                    <Info className="h-4 w-4 text-primary cursor-help" />
                                </TooltipTrigger>
                                <TooltipContent>
                                    <p>Columns that trigger this processor to run when their values change. This column will automatically execute when any of these trigger columns are updated.</p>
                                </TooltipContent>
                            </Tooltip>
                        </TooltipProvider>
                        <Lock className="h-3 w-3 text-primary" />
                        <span className="text-xs text-primary">(View only)</span>
                    </div>
                    {isLoadingColumns ? (
                        <div className="flex items-center gap-2">
                            <Loader2 className="h-4 w-4 animate-spin text-muted-foreground" />
                            <span className="text-sm text-muted-foreground">Loading columns...</span>
                        </div>
                    ) : (
                        <div className="flex flex-wrap gap-2 bg-accent rounded-md p-3">
                            {triggerColumns.map((colId: string) => (
                                <span
                                    key={colId}
                                    className="px-2 py-1 text-xs bg-accent text-primary rounded"
                                >
                                    {getColumnNameById(colId)}
                                </span>
                            ))}
                        </div>
                    )}
                </div>
            )}
        </div>
    );
};

