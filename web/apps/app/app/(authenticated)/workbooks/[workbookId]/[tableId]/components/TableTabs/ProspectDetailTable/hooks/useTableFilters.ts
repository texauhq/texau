import { useCallback, useEffect, useRef, useState } from "react";
import type { ApiFilter } from "@/services/types";
import type { FilterCondition } from "@/components/FilterBuilder";
import { toast } from "@repo/design-system/lib/utils";
import { isConditionComplete } from "../toolbarLogic";

const FILTER_DEBOUNCE_MS = 400;

export function useTableFilters(args: {
    tableId: string | null;
    getTableRows: (
        tableId: string,
        page: number,
        pageSize: number,
        searchValue?: string,
        sortBy?: string,
        sortOrder?: 'asc' | 'desc',
        filter?: any
    ) => Promise<{ data: any[]; pagination: { totalPages: number; total?: number } }>;
    pageSize: number;
    getAppliedSearch: () => string;
    onFilterApplied?: (filter?: ApiFilter) => void;
    getAppliedSort: () => { sortBy?: string; sortOrder?: 'asc' | 'desc' };
    transformFilterToApiFormat: (conditions: FilterCondition[], operator: 'and' | 'or') => any;
    setData: (updater: any) => void;
    setTotalPages: (n: number) => void;
    setCurrentPage: (n: number) => void;
    setLoading: (b: boolean) => void;
    totalRows: number;
    setTotalRows?: (n: number) => void;
}) {
    const {
        tableId,
        getTableRows,
        pageSize,
        getAppliedSearch,
        onFilterApplied,
        getAppliedSort,
        transformFilterToApiFormat,
        setData,
        setTotalPages,
        setCurrentPage,
        setLoading,
        totalRows,
        setTotalRows,
    } = args;

    const [filterConditions, setFilterConditions] = useState<FilterCondition[]>([]);
    const [filterOperator, setFilterOperator] = useState<'and' | 'or'>('and');
    const [isFilterPopoverOpen, setIsFilterPopoverOpen] = useState(false);

    const [pendingFilterConditions, setPendingFilterConditions] = useState<FilterCondition[]>([]);
    const [pendingFilterOperator, setPendingFilterOperator] = useState<'and' | 'or'>('and');
    const [isApplyingFilter, setIsApplyingFilter] = useState(false);
    const [filteredTotal, setFilteredTotal] = useState<number | undefined>(undefined);
    const [unfilteredTotal, setUnfilteredTotal] = useState<number | undefined>(undefined);

    const debounceRef = useRef<ReturnType<typeof setTimeout> | null>(null);
    const requestIdRef = useRef(0);
    const activeTableRef = useRef(tableId);
    activeTableRef.current = tableId;
    const activeCountRef = useRef(0);
    activeCountRef.current = filterConditions.length;
    // Latest applied rules and any edit still waiting on the debounce, so close can stay a stable callback.
    const appliedRef = useRef({ conditions: filterConditions, operator: filterOperator });
    appliedRef.current = { conditions: filterConditions, operator: filterOperator };
    const unsentEditRef = useRef<{ conditions: FilterCondition[]; operator: 'and' | 'or' } | null>(null);

    useEffect(() => {
        if (filterConditions.length === 0) setUnfilteredTotal(totalRows);
    }, [filterConditions.length, totalRows]);

    // Search, sort and refresh refetch under the active filter and report the filtered total.
    const prevTotalRowsRef = useRef(totalRows);
    useEffect(() => {
        if (prevTotalRowsRef.current !== totalRows && filterConditions.length > 0) setFilteredTotal(totalRows);
        prevTotalRowsRef.current = totalRows;
    }, [totalRows, filterConditions.length]);

    useEffect(() => () => {
        if (debounceRef.current) clearTimeout(debounceRef.current);
        requestIdRef.current++;
    }, [tableId]);

    // Drops the pending timer and makes any in-flight response stale.
    const cancelPendingFilter = useCallback(() => {
        if (debounceRef.current) clearTimeout(debounceRef.current);
        requestIdRef.current++;
        setIsApplyingFilter(false);
        setLoading(false);
        return requestIdRef.current;
    }, [setLoading]);

    const isStaleRequest = useCallback((id: number | undefined) => id !== undefined && id !== requestIdRef.current, []);

    // Track initial values when popover opens - these should remain stable while popover is open
    const [filterBuilderKey, setFilterBuilderKey] = useState(0);
    const [filterBuilderInitialConditions, setFilterBuilderInitialConditions] = useState<FilterCondition[]>([]);
    const [filterBuilderInitialOperator, setFilterBuilderInitialOperator] = useState<'and' | 'or'>('and');
    const hasInitializedFilterBuilderRef = useRef(false);

    useEffect(() => {
        if (isFilterPopoverOpen && !hasInitializedFilterBuilderRef.current) {
            if (pendingFilterConditions.length === 0) {
                setPendingFilterConditions(filterConditions);
                setPendingFilterOperator(filterOperator);
                setFilterBuilderInitialConditions(filterConditions);
                setFilterBuilderInitialOperator(filterOperator);
            } else {
                setFilterBuilderInitialConditions(pendingFilterConditions);
                setFilterBuilderInitialOperator(pendingFilterOperator);
            }

            setFilterBuilderKey(prev => prev + 1);
            hasInitializedFilterBuilderRef.current = true;
        } else if (!isFilterPopoverOpen) {
            hasInitializedFilterBuilderRef.current = false;
        }
    }, [isFilterPopoverOpen, pendingFilterConditions, filterConditions, filterOperator, pendingFilterOperator]);

    // Fetches rows for the given conditions; only the newest request may update state.
    const runFilter = useCallback(async (conditions: FilterCondition[], operator: 'and' | 'or'): Promise<boolean> => {
        if (!tableId) return false;

        const requestId = ++requestIdRef.current;
        const filter = conditions.length === 0 ? undefined : transformFilterToApiFormat(conditions, operator);

        setIsApplyingFilter(true);
        setLoading(true);

        try {
            for (;;) {
                const search = getAppliedSearch();
                const sort = getAppliedSort();
                const result = await getTableRows(tableId, 1, pageSize, search, sort.sortBy, sort.sortOrder, filter);
                if (activeTableRef.current !== tableId || requestId !== requestIdRef.current) return false;
                if (getAppliedSearch() !== search || getAppliedSort() !== sort) continue;

                onFilterApplied?.(filter);
                setFilterConditions(conditions);
                setFilterOperator(operator);
                setData(result.data);
                setCurrentPage(1);
                setTotalPages(result.pagination.totalPages);
                setFilteredTotal(conditions.length === 0 ? undefined : result.pagination.total);
                // The Run count and the unfiltered total must not keep the last filtered total.
                if (result.pagination.total != null) setTotalRows?.(result.pagination.total);
                return true;
            }
        } catch (error) {
            if (activeTableRef.current !== tableId || requestId !== requestIdRef.current) return false;
            console.error('[ProspectDetailTable] Filter failed:', error);
            toast.error('Failed to apply filter. Please try again.');
            return false;
        } finally {
            if (requestId === requestIdRef.current) {
                setIsApplyingFilter(false);
                setLoading(false);
            }
        }
    }, [
        tableId,
        getTableRows,
        pageSize,
        getAppliedSearch,
        onFilterApplied,
        getAppliedSort,
        transformFilterToApiFormat,
        setCurrentPage,
        setData,
        setTotalPages,
        setLoading,
        setTotalRows,
    ]);

    const applyConditions = useCallback(async (conditions: FilterCondition[], operator: 'and' | 'or') => {
        if (debounceRef.current) clearTimeout(debounceRef.current);
        unsentEditRef.current = null;
        setPendingFilterConditions(conditions);
        setPendingFilterOperator(operator);
        await runFilter(conditions, operator);
    }, [runFilter]);

    const handleFilterChange = useCallback((conditions: FilterCondition[], operator: 'and' | 'or') => {
        setPendingFilterConditions(conditions);
        setPendingFilterOperator(operator);
        unsentEditRef.current = { conditions, operator };

        if (debounceRef.current) clearTimeout(debounceRef.current);
        debounceRef.current = setTimeout(() => {
            unsentEditRef.current = null;
            const complete = conditions.filter(isConditionComplete);
            if (complete.length === 0 && activeCountRef.current === 0) {
                // Nothing to filter by: drop any in-flight request for a rule that was removed.
                requestIdRef.current++;
                setIsApplyingFilter(false);
                setLoading(false);
                return;
            }
            void runFilter(complete, operator);
        }, FILTER_DEBOUNCE_MS);
    }, [runFilter, setLoading]);

    const handleApplyFilter = useCallback(async () => {
        if (debounceRef.current) clearTimeout(debounceRef.current);
        unsentEditRef.current = null;
        await runFilter(pendingFilterConditions, pendingFilterOperator);
    }, [runFilter, pendingFilterConditions, pendingFilterOperator]);

    const handleClearFilter = useCallback(async () => {
        if (!tableId) return;

        if (debounceRef.current) clearTimeout(debounceRef.current);
        unsentEditRef.current = null;
        setPendingFilterConditions([]);
        setPendingFilterOperator('and');

        if (await runFilter([], 'and')) toast.success('Filters cleared');
    }, [tableId, runFilter]);

    const handleFilterPopoverOpenChange = useCallback(
        (open: boolean) => {
            setIsFilterPopoverOpen(open);
            if (open) return;
            const edit = unsentEditRef.current;
            if (edit) {
                // Closing inside the debounce: apply the edit now so pending and the grid agree.
                if (debounceRef.current) clearTimeout(debounceRef.current);
                unsentEditRef.current = null;
                const complete = edit.conditions.filter(isConditionComplete);
                // Same skip as the debounced path: no complete rule and no active filter means nothing to fetch.
                if (complete.length > 0 || activeCountRef.current > 0) {
                    void runFilter(complete, edit.operator);
                    return;
                }
                requestIdRef.current++;
                setIsApplyingFilter(false);
                setLoading(false);
            }
            setPendingFilterConditions(appliedRef.current.conditions);
            setPendingFilterOperator(appliedRef.current.operator);
        },
        [runFilter, setLoading]
    );

    return {
        filterConditions,
        filterOperator,
        setFilterConditions,
        setPendingFilterConditions,
        setPendingFilterOperator,
        setFilteredTotal,
        setFilterOperator,
        isFilterPopoverOpen,
        pendingFilterConditions,
        pendingFilterOperator,
        isApplyingFilter,
        filterBuilderKey,
        filterBuilderInitialConditions,
        filterBuilderInitialOperator,
        filteredTotal,
        unfilteredTotal,
        applyConditions,
        cancelPendingFilter,
        isStaleRequest,
        handleFilterChange,
        handleApplyFilter,
        handleClearFilter,
        handleFilterPopoverOpenChange,
    };
}

