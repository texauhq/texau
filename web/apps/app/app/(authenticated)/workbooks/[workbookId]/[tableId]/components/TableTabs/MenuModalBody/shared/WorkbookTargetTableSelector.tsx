import React from 'react';
import { Loader2, Plus, Table2 } from 'lucide-react';
import type { WorkspaceTableItem } from '@/services/types';

type Props = {
    tables: WorkspaceTableItem[];
    isLoading: boolean;
    selectedId: string | null;
    onSelect: (tableId: string) => void;
    onCreateNewTable?: () => void;
    isCreateDisabled?: boolean;
    tableLimit?: number;
    /**
     * Highlight the "Create New Table" button as the current selection. Used when the new table
     * hasn't been created yet (it's created on Save), so there's no real id to match against.
     */
    isCreateSelected?: boolean;
    /** Name the new table will be created with — shown on the button once it's selected. */
    newTableName?: string;
};

export const WorkbookTargetTableSelector: React.FC<Props> = ({
    tables,
    isLoading,
    selectedId,
    onSelect,
    onCreateNewTable,
    isCreateDisabled = false,
    tableLimit,
    isCreateSelected = false,
    newTableName,
}) => {
    // The target list excludes the source table.
    const atLimit = tableLimit !== undefined && tables.length + 1 >= tableLimit;
    return (
        <div className="border border-primary/24 rounded-lg p-4 bg-accent">
            <div className="flex items-center gap-2 mb-3">
                <Table2 className="h-4 w-4 text-primary shrink-0" />
                <p className="text-sm text-primary font-medium">
                    This action returns multiple rows per input, so
                    results will be saved to a separate table within
                    this workbook.
                </p>
            </div>

            {isLoading ? (
                <div className="flex items-center justify-center py-3">
                    <Loader2 className="h-4 w-4 animate-spin text-muted-foreground" />
                </div>
            ) : (
                <div className="space-y-2">
                    <p className="text-xs text-muted-foreground mb-2">Select a target table:</p>
                    <div className="flex flex-wrap gap-2">
                        {tables.map((t) => (
                            <button
                                key={t.id}
                                type="button"
                                onClick={() => onSelect(t.id)}
                                className={`px-3 py-1.5 rounded-md text-sm border transition-colors ${selectedId === t.id
                                        ? 'bg-primary text-primary-foreground border-primary'
                                        : 'bg-card text-foreground border-border hover:bg-muted'
                                    }`}
                            >
                                {t.name}
                            </button>
                        ))}

                        {onCreateNewTable && (
                            <button
                                type="button"
                                onClick={onCreateNewTable}
                                disabled={isCreateDisabled || atLimit}
                                className={`flex items-center gap-1.5 px-3 py-1.5 rounded-md text-sm border border-dashed transition-colors disabled:opacity-50 ${isCreateSelected
                                        ? 'bg-primary text-primary-foreground border-primary'
                                        : 'border-input text-muted-foreground hover:bg-muted'
                                    }`}
                            >
                                <Plus className="h-3.5 w-3.5" />
                                {isCreateSelected && newTableName && !atLimit ? `Create ${newTableName}` : 'Create New Table'}
                            </button>
                        )}
                    </div>

                    {atLimit && onCreateNewTable ? (
                        <p className="text-sm text-muted-foreground" role="status">
                            This workbook is at its limit of {tableLimit} tables. Select an existing table.
                        </p>
                    ) : isCreateSelected && newTableName ? (
                        <p className="text-sm text-muted-foreground" role="status">{newTableName} will be created on save.</p>
                    ) : !selectedId && !isCreateSelected && (
                        <p className="text-xs text-destructive mt-1">Please select or create a target table.</p>
                    )}
                </div>
            )}
        </div>
    );
};

