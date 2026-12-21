import { useEffect, useMemo } from "react";
import { useDispatch, useSelector } from "react-redux";
import { setLoading, setError, setData } from "@/store/slices/apiSlice";
import { useWorkspaceTablesApi } from "@/services/workspaceTablesApi";
import { TableColumn } from "@/services/types";
import { RootState } from "@/store/types";

/**
 * Cache duration for table columns data in milliseconds.
 * Data is considered stale after this duration and will be refetched.
 * 
 * @constant {number}
 * @default 300000 (5 minutes)
 */
const CACHE_DURATION = 5 * 60 * 1000;

/**
 * Custom hook to fetch and cache table columns using Redux store.
 * 
 * This hook provides a cached, reactive way to fetch table columns with the following features:
 * - Automatic caching with configurable duration (5 minutes default)
 * - Redux-based state management for loading, error, and data states
 * - Prevents duplicate requests when data is already loading
 * - Supports force refresh to bypass cache
 * - Returns a manual refresh function for on-demand updates
 * 
 * The hook automatically fetches columns when:
 * - tableId is provided and valid
 * - Authentication is ready
 * - No valid cached data exists
 * - forceRefresh option is not set
 * 
 * @param {string | null | undefined} tableId - The table ID to fetch columns for. If null/undefined, no fetch occurs.
 * @param {Object} [options] - Optional configuration object
 * @param {boolean} [options.forceRefresh] - If true, bypasses cache and forces a fresh fetch
 * 
 * @returns {Object} Hook return value
 * @returns {TableColumn[]} returns.columns - Array of table columns, empty array if not loaded or loading
 * @returns {boolean} returns.isLoading - True if columns are currently being fetched
 * @returns {string | null} returns.error - Error message if fetch failed, null otherwise
 * @returns {() => void} returns.refresh - Function to manually trigger a fresh fetch (bypasses cache)
 * 
 * @example
 * ```tsx
 * // Basic usage
 * const { columns, isLoading, error } = useTableColumns(tableId);
 * 
 * // Force refresh
 * const { columns, refresh } = useTableColumns(tableId, { forceRefresh: true });
 * 
 * // Manual refresh
 * const { columns, refresh } = useTableColumns(tableId);
 * // Later...
 * refresh(); // Triggers a fresh fetch
 * ```
 */
export const useTableColumns = (
    tableId: string | null | undefined,
    options?: { forceRefresh?: boolean }
) => {
    const dispatch = useDispatch();
    const { getWorkspaceTable, isAuthReady } = useWorkspaceTablesApi();
    const endpoint = tableId ? `tableColumns/${tableId}` : null;

    /** Cached data from Redux store for the current endpoint */
    const cachedData = useSelector((state: RootState) =>
        endpoint ? state.api[endpoint] : null
    );

    /**
     * Determines if the cached data is still valid.
     * Cache is invalid if:
     * - No cached data exists
     * - No lastFetched timestamp exists
     * - forceRefresh option is enabled
     * - Cache duration has expired
     *
     * @type {boolean}
     */
    const isCacheValid = useMemo(() => {
        if (!cachedData?.data || !cachedData.lastFetched) return false;
        if (options?.forceRefresh) return false;
        return Date.now() - cachedData.lastFetched < CACHE_DURATION;
    }, [cachedData, options?.forceRefresh]);

    /**
     * Fetches table columns when needed.
     * 
     * Fetch conditions:
     * - tableId must be provided
     * - Authentication must be ready
     * - Endpoint must be valid
     * - Cache must be invalid or forceRefresh is enabled
     * - No existing fetch in progress
     * 
     * Updates Redux store with loading state, data, or error.
     */
    useEffect(() => {
        if (!tableId || !isAuthReady || !endpoint) return;

        // If we have valid cached data, don't fetch
        if (isCacheValid) return;

        // If already loading, don't fetch again
        if (cachedData?.loading) return;

        const fetchColumns = async () => {
            try {
                dispatch(setLoading({ endpoint, loading: true }));

                const response = await getWorkspaceTable(tableId);
                const columns = response.data.columns || [];

                dispatch(setData({ endpoint, data: columns }));
            } catch (error) {
                const errorMessage =
                    error instanceof Error
                        ? error.message
                        : "Failed to fetch table columns";
                dispatch(setError({ endpoint, error: errorMessage }));
            }
        };

        fetchColumns();
    }, [
        tableId,
        isAuthReady,
        endpoint,
        isCacheValid,
        cachedData?.loading,
        getWorkspaceTable,
        dispatch,
    ]);

    /**
     * Memoized table columns array.
     * Returns cached data if valid, otherwise returns empty array.
     * 
     * @type {TableColumn[]}
     */
    const columns: TableColumn[] = useMemo(() => {
        if (isCacheValid && cachedData?.data) {
            return cachedData.data as TableColumn[];
        }
        return [];
    }, [isCacheValid, cachedData?.data]);

    /** Loading state from Redux store, defaults to false */
    const isLoading = cachedData?.loading ?? false;
    /** Error state from Redux store, defaults to null */
    const error = cachedData?.error ?? null;

    /**
     * Manually triggers a fresh fetch of table columns, bypassing cache.
     * 
     * This function:
     * - Validates tableId, authentication, and endpoint before fetching
     * - Dispatches loading state to Redux
     * - Fetches columns from the API
     * - Updates Redux store with new data or error
     * 
     * @returns {void}
     */
    const refresh = () => {
        if (!tableId || !isAuthReady || !endpoint) return;

        const fetchColumns = async () => {
            try {
                dispatch(setLoading({ endpoint, loading: true }));

                const response = await getWorkspaceTable(tableId);
                const columns = response.data.columns || [];

                dispatch(setData({ endpoint, data: columns }));
            } catch (error) {
                const errorMessage =
                    error instanceof Error
                        ? error.message
                        : "Failed to fetch table columns";
                dispatch(setError({ endpoint, error: errorMessage }));
            }
        };

        fetchColumns();
    };

    return {
        columns,
        isLoading,
        error,
        refresh,
    };
};

