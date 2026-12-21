import { createContext, useContext } from "react";
import type { FilterCondition } from "@/components/FilterBuilder";
import type { TableColumn, TableView } from "@/services/types";

export interface ProspectDetailTableContextValue {
    state: {
        // Search
        searchValue: string;

        // Filter
        isFilterPopoverOpen: boolean;
        filterConditions: FilterCondition[];
        pendingFilterConditions: FilterCondition[];
        pendingFilterOperator: 'and' | 'or';
        filterOperator: 'and' | 'or';
        filterBuilderKey: number;
        filterBuilderInitialConditions: FilterCondition[];
        filterBuilderInitialOperator: 'and' | 'or';
        isApplyingFilter: boolean;
        filteredTotal: number | undefined;
        unfilteredTotal: number | undefined;
        tableColumns: TableColumn[];
        tableId: string;

        // Columns visibility
        isColumnsOpen: boolean;
        visibleColumnsCount: number;
        totalColumnsCount: number;

        // CSV export
        isCsvExporting: boolean;
        csvExportProgress: number | null;

        // Saved views
        views: TableView[];
        activeViewId: string | null;
        canSaveNewView: boolean;
        canManageViews: boolean;
        isSaveDialogOpen: boolean;
        saveDialogMode: 'create' | 'rename';
        viewBeingRenamed: TableView | null;
        isSavingView: boolean;
    };
    actions: {
        // Search
        onSearchValueChange: (value: string) => void;
        onSearch: (value: string) => void | Promise<boolean | undefined>;

        // Filter
        onFilterPopoverOpenChange: (open: boolean) => void;
        onFilterChange: (conditions: FilterCondition[], operator: 'and' | 'or') => void;
        onApplyFilter: () => void;
        onApplyConditions: (conditions: FilterCondition[], operator: 'and' | 'or') => Promise<void>;
        onClearFilter: () => void;
        onClearActiveView: () => void;

        // Columns visibility
        onToggleColumns: () => void;

        // Saved views
        onApplyView: (view: TableView) => void;
        onOpenSaveViewDialog: () => void;
        onOpenRenameViewDialog: (view: TableView) => void;
        onCloseSaveViewDialog: (open: boolean) => void;
        onSaveView: (name: string) => void;
        onDeleteView: (view: TableView) => void;
    };
}

export const ProspectDetailTableContext =
    createContext<ProspectDetailTableContextValue | null>(null);

export function useProspectDetailTableContext(): ProspectDetailTableContextValue {
    const ctx = useContext(ProspectDetailTableContext);
    if (!ctx) {
        throw new Error("useProspectDetailTableContext must be used within ProspectDetailTableContext.Provider");
    }
    return ctx;
}

