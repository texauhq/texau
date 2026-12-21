import { useCallback, useState } from "react";
import type { FilterCondition } from "@/components/FilterBuilder";
import type { AdvancedFilter, AdvancedFilterCondition, ApiFilter, TableRowData, TableView } from "@/services/types";
import { fromAdvancedFilter, toAdvancedFilter } from "../toolbarLogic";
import { toast } from "@repo/design-system/lib/utils";

export const MAX_VIEWS = 20;

export function useTableViews(args: {
    tableId: string | null;
    initialViews: TableView[];
    pageSize: number;
    getAppliedSearch: () => string;
    onFilterApplied?: (filter?: ApiFilter) => void;
    getTableRows: (
        tableId: string,
        page: number,
        pageSize: number,
        searchValue?: string,
        sortBy?: string,
        sortOrder?: "asc" | "desc",
        filter?: { advancedFilter: AdvancedFilter },
    ) => Promise<{ data: TableRowData[]; pagination: { total: number; totalPages: number } }>;
    createTableView: (tableId: string, body: { name: string; advancedFilter: AdvancedFilter; sortBy?: string; sortOrder?: "asc" | "desc" }) => Promise<{ data: TableView }>;
    updateTableView: (tableId: string, viewId: string, body: { name: string; advancedFilter: AdvancedFilter; sortBy?: string; sortOrder?: "asc" | "desc" }) => Promise<{ data: TableView }>;
    deleteTableView: (tableId: string, viewId: string) => Promise<{ message: string }>;
    filterConditions: FilterCondition[];
    filterOperator: "and" | "or";
    setFilterConditions: (c: FilterCondition[]) => void;
    setFilterOperator: (o: "and" | "or") => void;
    setPendingFilterConditions: (c: FilterCondition[]) => void;
    setPendingFilterOperator: (o: "and" | "or") => void;
    setFilteredTotal: (n: number | undefined) => void;
    cancelPendingFilter?: () => number;
    isStaleRequest?: (requestId: number | undefined) => boolean;
    sortBy: string | undefined;
    sortOrder: "asc" | "desc" | undefined;
    setSort: (by?: string, order?: "asc" | "desc") => void;
    setData: (rows: TableRowData[]) => void;
    setTotalPages: (n: number) => void;
    setTotalRows: (n: number) => void;
    setCurrentPage: (n: number) => void;
    setLoading: (b: boolean) => void;
}) {
    const {
        tableId,
        initialViews,
        pageSize,
        getAppliedSearch,
        onFilterApplied,
        getTableRows,
        createTableView,
        updateTableView,
        deleteTableView,
        filterConditions,
        filterOperator,
        setFilterConditions,
        setFilterOperator,
        setPendingFilterConditions,
        setPendingFilterOperator,
        setFilteredTotal,
        cancelPendingFilter,
        isStaleRequest,
        sortBy,
        sortOrder,
        setSort,
        setData,
        setTotalPages,
        setTotalRows,
        setCurrentPage,
        setLoading,
    } = args;

    const [views, setViews] = useState<TableView[]>(initialViews);
    const [activeViewId, setActiveViewId] = useState<string | null>(null);
    const [isSaveDialogOpen, setIsSaveDialogOpen] = useState(false);
    const [saveDialogMode, setSaveDialogMode] = useState<"create" | "rename">("create");
    const [viewBeingRenamed, setViewBeingRenamed] = useState<TableView | null>(null);
    const [isSavingView, setIsSavingView] = useState(false);

    const openSaveDialog = useCallback(() => {
        setSaveDialogMode("create");
        setViewBeingRenamed(null);
        setIsSaveDialogOpen(true);
    }, []);

    const openRenameDialog = useCallback((view: TableView) => {
        setSaveDialogMode("rename");
        setViewBeingRenamed(view);
        setIsSaveDialogOpen(true);
    }, []);

    const closeSaveDialog = useCallback((open: boolean) => {
        setIsSaveDialogOpen(open);
        if (!open) setViewBeingRenamed(null);
    }, []);

    const handleSaveView = useCallback(async (name: string) => {
        if (!tableId) return;
        setIsSavingView(true);
        try {
            if (saveDialogMode === "rename" && viewBeingRenamed) {
                const result = await updateTableView(tableId, viewBeingRenamed.id, {
                    name,
                    advancedFilter: viewBeingRenamed.advancedFilter,
                    sortBy: viewBeingRenamed.sortBy,
                    sortOrder: viewBeingRenamed.sortOrder,
                });
                setViews((prev) => prev.map((v) => (v.id === result.data.id ? result.data : v)));
                toast.success("View renamed");
            } else {
                if (filterConditions.length === 0) {
                    toast.error("Add at least one filter before saving a view.");
                    return;
                }
                const advancedFilter = toAdvancedFilter(filterConditions, filterOperator);
                const result = await createTableView(tableId, {
                    name,
                    advancedFilter,
                    ...(sortBy ? { sortBy, sortOrder: sortOrder ?? "asc" } : {}),
                });
                setViews((prev) => [...prev, result.data]);
                setActiveViewId(result.data.id);
                toast.success("View saved");
            }
            closeSaveDialog(false);
        } catch (error: unknown) {
            const code = (error as { code?: string })?.code;
            if (code === "QUOTA_EXCEEDED") {
                toast.error("Maximum of 20 views per table. Delete one first.");
            } else if (code === "ALREADY_EXISTS") {
                toast.error("A view with this name already exists.");
            } else {
                toast.error("Failed to save view. Please try again.");
            }
        } finally {
            setIsSavingView(false);
        }
    }, [
        tableId,
        saveDialogMode,
        viewBeingRenamed,
        updateTableView,
        createTableView,
        filterConditions,
        filterOperator,
        sortBy,
        sortOrder,
        closeSaveDialog,
    ]);

    const applyView = useCallback(async (view: TableView) => {
        const requestId = cancelPendingFilter?.();
        if (!tableId) return;
        setLoading(true);
        try {
            const filter = { advancedFilter: view.advancedFilter };
            let search: string;
            let result: Awaited<ReturnType<typeof getTableRows>>;
            do {
                search = getAppliedSearch();
                result = await getTableRows(tableId, 1, pageSize, search, view.sortBy, view.sortOrder, filter);
                if (isStaleRequest?.(requestId)) return;
            } while (getAppliedSearch() !== search);

            const { conditions, operator } = fromAdvancedFilter(view.advancedFilter);
            onFilterApplied?.(filter);
            setFilterConditions(conditions);
            setFilterOperator(operator);
            setPendingFilterConditions(conditions);
            setPendingFilterOperator(operator);
            setFilteredTotal(conditions.length === 0 ? undefined : result.pagination.total);
            setSort(view.sortBy, view.sortOrder);
            setData(result.data);
            setTotalPages(result.pagination.totalPages);
            setTotalRows(result.pagination.total);
            setCurrentPage(1);
            setActiveViewId(view.id);
            toast.success(`Applied view "${view.name}"`);
        } catch (error) {
            if (!isStaleRequest?.(requestId)) toast.error("Failed to apply view. Please try again.");
        } finally {
            if (!isStaleRequest?.(requestId)) setLoading(false);
        }
    }, [
        tableId,
        pageSize,
        getAppliedSearch,
        onFilterApplied,
        getTableRows,
        setFilterConditions,
        setFilterOperator,
        setPendingFilterConditions,
        setPendingFilterOperator,
        setFilteredTotal,
        cancelPendingFilter,
        isStaleRequest,
        setSort,
        setData,
        setTotalPages,
        setTotalRows,
        setCurrentPage,
        setLoading,
    ]);

    const handleDeleteView = useCallback(async (view: TableView) => {
        if (!tableId) return;
        try {
            await deleteTableView(tableId, view.id);
            setViews((prev) => prev.filter((v) => v.id !== view.id));
            if (activeViewId === view.id) setActiveViewId(null);
            toast.success("View deleted");
        } catch (error) {
            toast.error("Failed to delete view. Please try again.");
        }
    }, [tableId, deleteTableView, activeViewId]);

    const clearActiveView = useCallback(() => setActiveViewId(null), []);

    return {
        views,
        setViews,
        activeViewId,
        clearActiveView,
        canSaveNewView: views.length < MAX_VIEWS,
        isSaveDialogOpen,
        saveDialogMode,
        viewBeingRenamed,
        isSavingView,
        openSaveDialog,
        openRenameDialog,
        closeSaveDialog,
        handleSaveView,
        applyView,
        handleDeleteView,
    };
}
