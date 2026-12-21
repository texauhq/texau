import { env } from "@/env";
// API service functions for workspace tables
import { useApiClient } from "@/hooks/useApiClient";
import { newIdempotencyKey } from "@/lib/idempotency";
import { getWorkspaceFromStorage } from "@/utils/workspace";
import { useCallback, useMemo } from "react";
import { withoutHiddenActions } from "@/lib/richapi";
import type {
  Action,
  ActionProvidersResponse,
  ActionsResponse,
  AdvancedFilter,
  AiModelsResponse,
  CreateColumnRequest,
  CreateColumnResponse,
  CreateRowResponse,
  BulkUpdateCellsRequest,
  BulkUpdateCellsResponse,
  DeleteColumnResponse,
  DeleteMode,
  DeleteRowsResponse,
  RowSelection,
  GetActionProvidersParams,
  GetActionsParams,
  GetPackagesParams,
  GetTableStatusParams,
  GetTableStatusResponse,
  ImportCreateRequest,
  ImportCreateResponse,
  ImportUploadResponse,
  PackagesResponse,
  PromptDetail,
  PromptDetailResponse,
  PromptsResponse,
  RunTableRequest,
  RowHistoryResponse,
  RunTableResponse,
  TableRowsResponse,
  UpdateCellResponse,
  UpdateColumnRequest,
  WorkspaceTableResponse,
} from "./types";

/**
 * Workspace type for workspace selection and management
 */
export interface Workspace {
  id: string;
  name: string;
  orgId: string;
  inviteId?: string;
  role?: string;
}

/**
 * Response types from /auth/clerk endpoint
 */
export interface AutoCreatedWorkspaceResponse {
  message: string;
  data: {
    id: string; // userId
    firstName: string;
    email: string;
    workspaceId: string;
    orgId: string;
  };
}

export interface SameDomainWorkspacesResponse {
  message: string;
  data: Workspace[];
}

export interface SameDomainWorkspacesWithDataResponse {
  message: string;
  data: {
    workspaces: Workspace[];
    orgId?: string;
    email?: string;
    firstName?: string;
    lastName?: string;
    id?: string;
  };
}

export interface InvitedWorkspacesResponse {
  message: string;
  data: {
    workspaces: Workspace[];
  };
}

export type AuthClerkResponse =
  | AutoCreatedWorkspaceResponse
  | SameDomainWorkspacesResponse
  | SameDomainWorkspacesWithDataResponse
  | InvitedWorkspacesResponse;

/**
 * Request payload for Clerk authentication
 */
export interface AuthenticateWithClerkRequest {
  token: string;
  firstName: string;
  lastName: string;
}

/** GET /workspaces/slug-check. reason is set when available is false. */
export interface SlugCheck {
  available: boolean;
  reason?: "invalid" | "reserved" | "taken";
}

/**
 * Request payload for creating a workspace
 */
export interface CreateWorkspaceRequest {
  name: string;
  /** Workspace URL slug. Omit it and the backend picks one from the name. */
  slug?: string;
  /** Leave it out when it is not known: the backend then uses the caller's own organization. */
  organisationId?: string;
  planKey?: string;
  term?: "MONTHLY" | "YEARLY";
  baseUrl?: string; // Base URL for backend to construct success/cancel URLs
  successUrl?: string; // Alternative: frontend sends full URL
  cancelUrl?: string; // Alternative: frontend sends full URL
  promoCode?: string;
}

/**
 * Response from creating a workspace
 */
export interface CreateWorkspaceResponse {
  message: string;
  data: {
    id: string;
    name: string;
    organisationId: string;
    createdAt: string;
    updatedAt: string;
  };
  checkout?: {
    sessionId: string;
    checkoutUrl: string;
    isBillingPortal: boolean;
  };
}

/**
 * Response from joining a workspace
 */
export interface JoinWorkspaceResponse {
  message: string;
  data: {
    workspaceId: string;
    userId: string;
    role: string;
  };
}

/**
 * Response from accepting a workspace invitation
 */
export interface AcceptWorkspaceInviteResponse {
  message: string;
  data: {
    workspaceId: string;
    userId: string;
    inviteId: string;
    role: string;
  };
}

/**
 * Waterfall template item from GET /waterfall-templates
 */
export interface WaterfallTemplate {
  id: string;
  templateKey: string;
  templateName: string;
  description: string;
  isSystemTemplate?: boolean;
  isPublic?: boolean;
  category?: string;
  tags?: string[];
  useCase?: string;
  version?: number;
  parentId?: string | null; // For waterfall child templates (APAC, EMEA, North America, etc.)
  stopOnFirstSuccess?: boolean;
  maxProvidersToTry?: number;
  aggregatedInputMapping?: Array<{
    name: string;
    type: string;
    optional?: boolean;
    description?: string;
    displayName?: string;
  }>;
  validationConfig?: string;
  actionSequence?: string[];
  actionSequenceDetails?: Array<{
    actionId: string;
    actionName: string;
    iconUrl?: string;
    sequenceOrder: number;
    packageName: string;
  }>;
  additionalSettings?: Record<string, unknown>;
  runSettings?: Record<string, unknown>;
  conditionConfig?: string;
  usageCount?: number;
  isPremium?: boolean;
  creditCostEstimate?: number;
  isActive?: boolean;
  isFeatured?: boolean;
  createdAt?: string;
  updatedAt?: string;
}

/**
 * Response from GET /waterfall-templates (list with pagination)
 */
export interface WaterfallTemplatesListResponse {
  data: WaterfallTemplate[];
  pagination?: {
    total: number;
    page: number;
    limit: number;
    totalPages: number;
  };
}

/**
 * Response from GET /tables/:tableId/waterfall-groups/:id
 */
export interface WaterfallGroupTableColumn {
  id: string;
  columnName: string;
  displayName: string;
  columnType: string;
  dataType: string;
  columnOrder: number;
  actionId?: string;
  accountId?: string;
}

export interface WaterfallGroupActionSequence {
  actionId: string;
  actionOutKey: string;
  attributeType: string;
  sequenceOrder: number;
}

export interface WaterfallGroupActionSequenceDetail {
  actionId: string;
  actionName: string;
  iconUrl?: string;
  sequenceOrder: number;
  packageName?: string;
}

export interface WaterfallGroupData {
  id: string;
  tableInstanceId: string;
  name: string;
  description: string;
  stopOnFirstSuccess: boolean;
  maxProvidersToTry: number;
  aggregatedRequiredInputColumnIds: string[];
  aggregatedRequiredInputColumnNames: string[];
  aggregatedInputMapping?: Record<string, string>;
  additionalSettings: Record<string, unknown>;
  runSettings: Record<string, unknown>;
  tableColumns: WaterfallGroupTableColumn[];
  waterFallActionSequences: WaterfallGroupActionSequence[];
  actionSequenceDetails: WaterfallGroupActionSequenceDetail[];
  createdAt: string;
  updatedAt: string;
}

export interface WaterfallGroupResponse {
  data: WaterfallGroupData;
  message: string;
}

/**
 * Custom hook for workspace tables API operations.
 *
 * Provides a comprehensive set of methods for managing workspace tables, including:
 * - Table CRUD operations (create, read, update, delete)
 * - Row and column management
 * - Data import/export functionality
 * - Table execution and status monitoring
 * - Package and action provider management
 * - Waterfall configuration management
 *
 * All methods include:
 * - Automatic authentication checks
 * - Proper error handling
 * - Type-safe request/response handling
 * - Consistent API client usage
 *
 * @returns {Object} Hook return value
 * @returns {Function} returns.getWorkspaceTable - Fetch a workspace table with columns
 * @returns {Function} returns.getTableRows - Fetch paginated table rows
 * @returns {Function} returns.updateCellValue - Update a cell value in a row
 * @returns {Function} returns.createColumn - Create a new column
 * @returns {Function} returns.deleteColumn - Delete a column
 * @returns {Function} returns.createTable - Create a new workspace table
 * @returns {Function} returns.createRow - Create new rows in a table
 * @returns {Function} returns.deleteRows - Delete multiple rows
 * @returns {Function} returns.uploadImportFile - Upload a file for import
 * @returns {Function} returns.createImport - Create and process an import
 * @returns {Function} returns.runTable - Execute a table job
 * @returns {Function} returns.getTableStatus - Get execution status for table targets
 * @returns {Function} returns.getPackages - Fetch paginated packages
 * @returns {Function} returns.getActions - Fetch paginated actions
 * @returns {Function} returns.getActionProviders - Fetch action providers with fallback
 * @returns {Function} returns.getAction - Fetch a single action by ID
 * @returns {boolean} returns.isAuthReady - Authentication readiness state
 *
 * @example
 * ```tsx
 * const { getWorkspaceTable, isAuthReady } = useWorkspaceTablesApi();
 *
 * useEffect(() => {
 *   if (isAuthReady) {
 *     getWorkspaceTable(tableId).then(data => {
 *       console.log('Table:', data);
 *     });
 *   }
 * }, [isAuthReady, tableId]);
 * ```
 */
export const useWorkspaceTablesApi = () => {
  const { apiClient, isAuthReady } = useApiClient();

  /**
   * Fetches a workspace table with its column definitions
   *
   * @param tableId - Unique table identifier
   * @returns Promise resolving to table response with columns
   * @throws {Error} When authentication is not ready or API request fails
   */
  const getWorkspaceTable = useCallback(
    async (tableId: string): Promise<WorkspaceTableResponse> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const response = await apiClient.get<WorkspaceTableResponse>(`/tables/${tableId}`);
      return response.data;
    },
    [apiClient, isAuthReady],
  );

  /**
   * Fetches paginated rows for a workspace table with optional search filtering, sorting, and advanced filtering.
   *
   * Retrieves table data with pagination support, optional text search across row values, server-side sorting, and advanced filter conditions.
   * The search term filters rows based on matching cell values.
   *
   * @param {string} tableId - Unique table identifier
   * @param {number} [page=1] - Page number (1-based indexing)
   * @param {number} [limit=20] - Number of items per page
   * @param {string} [searchTerm] - Optional search term to filter rows by matching cell values
   * @param {string} [sortBy] - Optional column ID to sort by
   * @param {'asc' | 'desc'} [sortOrder] - Optional sort order ('asc' or 'desc')
   * @param {object} [filter] - Optional advanced filter with operator and conditions
   * @param {object} filter.advancedFilter - Advanced filter configuration
   * @param {'and' | 'or'} filter.advancedFilter.operator - Logical operator for combining conditions
   * @param {Array} filter.advancedFilter.conditions - Array of filter conditions
   * @param {string} filter.advancedFilter.conditions[].columnId - Column ID to filter on
   * @param {string} filter.advancedFilter.conditions[].operator - Filter operator (e.g., 'contains', 'is', 'is_not')
   * @param {string} [filter.advancedFilter.conditions[].value] - Filter value
   * @returns {Promise<TableRowsResponse>} Promise resolving to paginated rows response
   * @throws {Error} When authentication is not ready or API request fails
   *
   * @example
   * ```tsx
   * // Get first page with 20 rows
   * const rows = await getTableRows(tableId, 1, 20);
   *
   * // Search for rows containing "example"
   * const filteredRows = await getTableRows(tableId, 1, 20, "example");
   *
   * // Sort by column ID ascending
   * const sortedRows = await getTableRows(tableId, 1, 20, undefined, "columnId", "asc");
   *
   * // Filter with advanced conditions
   * const filteredRows = await getTableRows(tableId, 1, 20, undefined, undefined, undefined, {
   *   advancedFilter: {
   *     operator: "and",
   *     conditions: [{ columnId: "col1", operator: "contains", value: "test" }]
   *   }
   * });
   * ```
   */
  const getTableRows = useCallback(
    async (
      tableId: string,
      page = 1,
      limit = 20,
      searchTerm?: string,
      sortBy?: string,
      sortOrder?: "asc" | "desc",
      filter?: { advancedFilter: AdvancedFilter },
    ): Promise<TableRowsResponse> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const queryParams = new URLSearchParams({
        page: page.toString(),
        limit: limit.toString(),
      });

      if (searchTerm) {
        queryParams.append("search", searchTerm);
      }

      if (sortBy) {
        queryParams.append("sortBy", sortBy);
      }

      if (sortOrder) {
        queryParams.append("sortOrder", sortOrder);
      }

      if (filter) {
        queryParams.append("filter", JSON.stringify(filter));
      }

      const endpoint = `/tables/${tableId}/data?${queryParams.toString()}`;
      const response = await apiClient.get<TableRowsResponse>(endpoint);
      return response.data;
    },
    [apiClient, isAuthReady],
  );

  /**
   * Updates a cell value in a table row.
   *
   * Modifies the value of a specific cell identified by row and column IDs.
   * The value type should match the column's data type (string, number, boolean, etc.).
   *
   * @param {string} tableId - Unique table identifier
   * @param {string} rowId - Unique row identifier
   * @param {string} columnId - Unique column identifier
   * @param {any} value - New cell value (type should match column data type)
   * @returns {Promise<UpdateCellResponse>} Promise resolving to updated cell response
   * @throws {Error} When authentication is not ready or API request fails
   *
   * @example
   * ```tsx
   * // Update a text cell
   * await updateCellValue(tableId, rowId, columnId, "New Value");
   *
   * // Update a number cell
   * await updateCellValue(tableId, rowId, columnId, 42);
   * ```
   */
  const updateCellValue = useCallback(
    async (
      tableId: string,
      rowId: string,
      columnId: string,
      value: unknown,
      options?: { isManualOverride?: boolean },
    ): Promise<UpdateCellResponse> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const response = await apiClient.patch<UpdateCellResponse>(`/tables/${tableId}/cell`, {
        rowId,
        columnId,
        ...(value !== undefined ? { value } : {}),
        ...(options?.isManualOverride !== undefined
          ? {
              isManualOverride: options.isManualOverride,
              ...(value === undefined ? { overrideOnly: true } : {}),
            }
          : {}),
      });
      return response.data;
    },
    [apiClient, isAuthReady],
  );

  /**
   * Bulk updates multiple cell values in a single request.
   *
   * Primarily used for clipboard paste/fill operations to avoid one request per cell.
   *
   * @param {string} tableId - Unique table identifier
   * @param {BulkUpdateCellsRequest} payload - Bulk cell update payload
   * @returns {Promise<BulkUpdateCellsResponse>} Promise resolving to bulk update response
   * @throws {Error} When authentication is not ready or API request fails
   */
  const bulkUpdateCells = useCallback(
    async (tableId: string, payload: BulkUpdateCellsRequest): Promise<BulkUpdateCellsResponse> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const response = await apiClient.patch<BulkUpdateCellsResponse>(
        `/tables/${tableId}/cells/bulk`,
        payload,
      );
      return response.data;
    },
    [apiClient, isAuthReady],
  );

  /**
   * Fetches the recorded changes for one row, newest first.
   *
   * The endpoint returns the bare `{ items, page, limit, total }` body, so this returns
   * `response.data` directly like the other functions here.
   *
   * @param {string} tableId - Unique table identifier
   * @param {string} rowId - Unique row identifier
   * @param {number} [page=1] - Page number (1-based)
   * @param {number} [limit=50] - Items per page (the server caps it at 100)
   * @throws {Error} When authentication is not ready or API request fails
   */
  const getRowHistory = useCallback(
    async (tableId: string, rowId: string, page = 1, limit = 50): Promise<RowHistoryResponse> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const query = new URLSearchParams({ page: String(page), limit: String(limit) });
      const response = await apiClient.get<RowHistoryResponse>(
        `/tables/${tableId}/rows/${rowId}/history?${query.toString()}`,
      );
      return response.data;
    },
    [apiClient, isAuthReady],
  );

  /**
   * Creates a new column in a workspace table.
   *
   * Adds a new column definition to the table with specified name, type, and configuration.
   * The column will be available for all existing and future rows in the table.
   *
   * @param {string} tableId - Unique table identifier
   * @param {CreateColumnRequest} columnData - Column creation data including name, type, and optional settings
   * @returns {Promise<CreateColumnResponse>} Promise resolving to created column response with full column details
   * @throws {Error} When authentication is not ready or API request fails
   *
   * @example
   * ```tsx
   * await createColumn(tableId, {
   *   name: "Email",
   *   type: "text",
   *   displayName: "Email Address"
   * });
   * ```
   */
  const createColumn = useCallback(
    async (tableId: string, columnData: CreateColumnRequest): Promise<CreateColumnResponse> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const response = await apiClient.post<CreateColumnResponse>(
        `/tables/${tableId}/columns`,
        columnData,
      );
      return response.data;
    },
    [apiClient, isAuthReady],
  );

  /**
   * Updates a table column with a specified ID
   *
   * @param tableId - Unique table identifier
   * @param columnId - Unique column identifier
   * @param columnData - Column update data
   * @returns Promise resolving to update column response
   * @throws {Error} When authentication is not ready or API request fails
   */
  const updateColumn = useCallback(
    async (
      tableId: string,
      columnId: string,
      columnData: Partial<UpdateColumnRequest>,
    ): Promise<CreateColumnResponse> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const endpoint = `/tables/${tableId}/columns/${columnId}`;
      const response = await apiClient.patch<CreateColumnResponse>(endpoint, columnData);
      return response.data;
    },
    [apiClient, isAuthReady],
  );

  /**
   * Bulk-updates column visibility for a table.
   *
   * Currently used for "Hide all" / "Show all" column actions in the table UI.
   * Endpoint: PATCH /tables/:tableId/columns/visibility
   *
   * @param tableId - Unique table identifier
   * @param params.isVisible - Target visibility for affected columns
   * @param params.allColumns - When true, applies to all columns in the table
   */
  const updateColumnsVisibility = useCallback(
    async (
      tableId: string,
      params: {
        isVisible: boolean;
        allColumns?: boolean;
        /** Only these columns; implies allColumns: false */
        columnIds?: string[];
      },
    ): Promise<void> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      await apiClient.patch(`/tables/${tableId}/columns/visibility`, {
        isVisible: params.isVisible,
        allColumns: params.allColumns ?? !params.columnIds,
        ...(params.columnIds ? { columnIds: params.columnIds } : {}),
      });
    },
    [apiClient, isAuthReady],
  );

  /**
   * Deletes a table column with a specified ID from a table instance
   *
   * @param tableId - Unique table identifier
   * @param columnId - Unique column identifier
   * @param mode - Optional deletion mode: 'cascade' or 'parent-only'. If omitted, returns error if dependencies exist
   * @returns Promise resolving to delete column response
   * @throws {Error} When authentication is not ready, no workspace selected, or API request fails
   */
  const deleteColumn = useCallback(
    async (tableId: string, columnId: string, mode?: DeleteMode): Promise<DeleteColumnResponse> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const workspaceId = getWorkspaceFromStorage();
      if (!workspaceId) {
        throw new Error("No workspace selected");
      }

      let endpoint = `/workspaces/${workspaceId}/tables/${tableId}/column/${columnId}`;
      if (mode) {
        endpoint += `?mode=${mode}`;
      }
      const response = await apiClient.delete<DeleteColumnResponse>(endpoint, { skipToast: true });
      return response.data;
    },
    [apiClient, isAuthReady],
  );

  /**
   * Deletes a waterfall group (and all associated waterfall columns) from a table instance
   *
   * @param tableId - Unique table identifier
   * @param waterfallGroupId - Unique waterfall group identifier
   * @param force - When true, deletes even if columns outside the group depend on it (breaks those columns)
   * @returns Promise resolving to delete column response
   * @throws {Error} When authentication is not ready or API request fails
   */
  const deleteWaterfallGroup = useCallback(
    async (tableId: string, waterfallGroupId: string, force?: boolean): Promise<DeleteColumnResponse> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const baseEndpoint = `/tables/${tableId}/waterfall-groups/${waterfallGroupId}`;
      const params = new URLSearchParams();
      if (force) params.set("force", "true");
      const endpoint = params.size ? `${baseEndpoint}?${params}` : baseEndpoint;
      const response = await apiClient.delete<DeleteColumnResponse>(endpoint, { skipToast: true });
      return response.data;
    },
    [apiClient, isAuthReady],
  );

  /**
   * Deletes multiple rows from a table instance
   *
   * @param tableId - Unique table identifier
   * @param rowIdsOrSelection - Row ids (`{rowIds}`) or `{selection}`. Exactly one shape is sent.
   * @returns Promise resolving to delete rows response
   * @throws {Error} When authentication is not ready, no workspace selected, or API request fails
   */
  const deleteRows = useCallback(
    async (
      tableId: string,
      rowIdsOrSelection: string[] | { selection: RowSelection },
    ): Promise<DeleteRowsResponse> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const workspaceId = getWorkspaceFromStorage();
      if (!workspaceId) {
        throw new Error("No workspace selected");
      }

      const body = Array.isArray(rowIdsOrSelection)
        ? { rowIds: rowIdsOrSelection }
        : { selection: rowIdsOrSelection.selection };
      const endpoint = `/workspaces/${workspaceId}/tables/${tableId}/rows`;
      const response = await apiClient.delete<DeleteRowsResponse>(endpoint, {
        body: JSON.stringify(body),
        headers: {
          "Content-Type": "application/json",
        },
      });
      return response.data;
    },
    [apiClient, isAuthReady],
  );

  /**
   * Creates a new workspace table
   *
   * @param name - Table name
   * @param description - Table description
   * @param defaultRowLimit - Default row limit
   * @param maxRowLimit - Maximum row limit
   * @param settings - Table settings
   * @param rowCount - Initial row count
   * @param isActive - Whether the table is active
   * @returns Promise resolving to created table response
   * @throws {Error} When authentication is not ready, no workspace selected, or API request fails
   */
  const createTable = useCallback(
    async (
      workbookId: string,
      name: string,
      description: string,
      defaultRowLimit: number,
      maxRowLimit: number,
      settings: Record<string, unknown>,
      rowCount: number,
      isActive: boolean,
    ): Promise<WorkspaceTableResponse> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const workspaceId = getWorkspaceFromStorage();
      if (!workspaceId) {
        throw new Error("No workspace selected");
      }

      const response = await apiClient.post<WorkspaceTableResponse>("/tables", {
        workspaceId: workspaceId,
        workbookId,
        name: name,
        description: description,
        defaultRowLimit: defaultRowLimit,
        maxRowLimit: maxRowLimit,
        settings: settings,
        rowCount: rowCount,
        isActive: isActive,
      });
      return response.data;
    },
    [apiClient, isAuthReady],
  );

  /**
   * Creates a new table populated with selected columns (and their row data) copied from a
   * source table anywhere in the workspace. The backend assigns the new table to the same
   * workbook. Used by the Guided Setup "Get data from existing table" flow.
   *
   * @param payload.sourceTableId - The table to copy from
   * @param payload.columnIds - IDs of the source columns to copy (never empty)
   * @param payload.newTableName - Name for the newly created table
   * @returns Promise resolving to the newly created table
   * @throws {Error} When authentication is not ready or the API request fails
   */
  const copyFromTable = useCallback(
    async (
      payload: { sourceTableId: string; columnIds: string[]; newTableName: string },
    ): Promise<WorkspaceTableResponse> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const response = await apiClient.post<WorkspaceTableResponse>(
        "/tables/copy-columns-from",
        payload,
      );
      return response.data;
    },
    [apiClient, isAuthReady],
  );

  const createRow = useCallback(
    async (tableId: string, count: number, sourceRowId?: string): Promise<CreateRowResponse> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const response = await apiClient.post<CreateRowResponse>(`/tables/${tableId}/rows`, {
        count,
        sourceRowId,
      });
      return response.data;
    },
    [apiClient, isAuthReady],
  );

  /**
   * Uploads a CSV or Excel file for import
   *
   * @param file - The file to upload (CSV or Excel)
   * @returns Promise resolving to upload response with import details
   * @throws {Error} When authentication is not ready, no workspace selected, or API request fails
   */
  const uploadImportFile = useCallback(
    async (file: File): Promise<ImportUploadResponse> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const workspaceId = getWorkspaceFromStorage();
      if (!workspaceId) {
        throw new Error("No workspace selected");
      }

      const formData = new FormData();
      formData.append("file", file);

      const response = await apiClient.post<ImportUploadResponse>(
        `/workspaces/${workspaceId}/imports/upload`,
        formData,
      );
      return response.data;
    },
    [apiClient, isAuthReady],
  );

  /**
   * Creates and processes a CSV import with the provided configuration
   *
   * @param importRequest - Import creation request with mappings and settings
   * @returns Promise resolving to import creation response
   * @throws {Error} When authentication is not ready, no workspace selected, or API request fails
   */
  const createImport = useCallback(
    async (
      importRequest: Omit<ImportCreateRequest, "workspaceId">,
    ): Promise<ImportCreateResponse> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const workspaceId = getWorkspaceFromStorage();
      if (!workspaceId) {
        throw new Error("No workspace selected");
      }

      const response = await apiClient.post<ImportCreateResponse>(
        `/workspaces/${workspaceId}/imports/create`,
        {
          ...importRequest,
          workspaceId,
        },
      );
      return response.data;
    },
    [apiClient, isAuthReady],
  );

  /**
   * Executes a table job with the specified configuration.
   *
   * Triggers an asynchronous execution job that processes table data according to
   * the provided configuration. This can include running actions, enrichments,
   * or other data processing operations on table rows.
   *
   * The job runs asynchronously, and its status can be monitored using getTableStatus.
   *
   * @param {string} tableId - Unique table identifier
   * @param {Partial<RunTableRequest>} runData - Table execution request data including
   *                                             target rows, columns, actions, and execution settings
   * @returns {Promise<RunTableResponse>} Promise resolving to job creation response with job ID and status
   * @throws {Error} When authentication is not ready or API request fails
   *
   * @example
   * ```tsx
   * const job = await runTable(tableId, {
   *   rowIds: ["row1", "row2"],
   *   columnIds: ["col1"],
   *   actionId: "action-123"
   * });
   * ```
   */
  const runTable = useCallback(
    async (
      tableId: string,
      runData: Partial<RunTableRequest>,
      options?: { idempotencyKey?: string },
    ): Promise<RunTableResponse> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const idempotencyKey = options?.idempotencyKey ?? newIdempotencyKey();
      const response = await apiClient.post<RunTableResponse>(
        `/tables/${tableId}/run`,
        runData,
        { headers: { "Idempotency-Key": idempotencyKey } },
      );
      return response.data;
    },
    [apiClient, isAuthReady],
  );

  const cancelJobs = useCallback(
    /** With a jobId, stops only that job. Without one, stops every job on the table. */
    async (tableId: string, jobId?: string): Promise<{ message: string }> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const response = await apiClient.post<{ message: string }>(
        `/tables/${tableId}/cancel-jobs`,
        jobId ? { jobId } : undefined,
      );
      return response.data;
    },
    [apiClient, isAuthReady],
  );

  /**
   * Gets the status of a table execution target
   *
   * @param tableId - Unique table identifier
   * @param params - Status query parameters
   * @param params.targetType - Type of target to get status for (cell, row, or column)
   * @param params.rowIds - Array of Row IDs (required when targetType is "row")
   * @param params.cellId - Cell ID (required when targetType is "cell")
   * @param params.columnId - Column ID (required when targetType is "column")
   * @returns Promise resolving to status response
   * @throws {Error} When authentication is not ready or API request fails
   */
  /** Ids of the table's jobs that are still queued or running. */
  const getActiveJobIds = useCallback(
    async (tableId: string): Promise<string[]> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }
      const response = await apiClient.get<{ jobs?: { jobId?: string }[] }>(`/tables/${tableId}/jobs/active`);
      return (response.data?.jobs ?? []).flatMap((job) => (job.jobId ? [job.jobId] : []));
    },
    [apiClient, isAuthReady],
  );

  const getTableStatus = useCallback(
    async (tableId: string, params: GetTableStatusParams): Promise<GetTableStatusResponse> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const queryParams = new URLSearchParams({
        targetType: params.targetType,
      });

      if (params.rowIds && params.rowIds.length > 0) {
        // Join rowIds as comma-separated values
        queryParams.append("rowIds", params.rowIds.join(","));
      }

      if (params.cellId) {
        queryParams.append("cellId", params.cellId);
      }

      if (params.columnId) {
        queryParams.append("columnId", params.columnId);
      }

      if (params.jobId) {
        queryParams.append("jobId", params.jobId);
      }

      const endpoint = `/tables/${tableId}/status?${queryParams.toString()}`;
      const response = await apiClient.get<GetTableStatusResponse>(endpoint);
      return response.data;
    },
    [apiClient, isAuthReady],
  );

  /**
   * Fetches paginated packages with filtering and sorting options
   *
   * @param params - Query parameters for filtering and pagination
   * @param params.page - Page number (default: 1)
   * @param params.limit - Number of items per page (default: 15)
   * @param params.search - Optional search term to filter packages
   * @param params.categories - Optional array of category strings to filter by
   * @param params.isActive - Optional boolean filter for active packages
   * @param params.isSystemPackage - Optional boolean filter for system packages
   * @param params.sortBy - Field to sort by (default: "createdAt")
   * @param params.sortOrder - Sort order: "asc" or "desc" (default: "desc")
   * @returns Promise resolving to paginated packages response
   * @throws {Error} When authentication is not ready or API request fails
   */
  const getPackages = useCallback(
    async (params: GetPackagesParams = {}): Promise<PackagesResponse> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const queryParams = new URLSearchParams();

      // Set defaults and add to query params
      const page = params.page ?? 1;
      const limit = params.limit ?? 50;
      const sortBy = params.sortBy ?? "createdAt";
      const sortOrder = params.sortOrder ?? "desc";

      queryParams.append("page", page.toString());
      queryParams.append("limit", limit.toString());
      queryParams.append("sortBy", sortBy);
      queryParams.append("sortOrder", sortOrder);

      if (params.search) {
        queryParams.append("search", params.search);
      }

      if (params.categories && params.categories.length > 0) {
        // Handle array parameters - append each category
        params.categories.forEach((category) => {
          queryParams.append("categories", category);
        });
      }

      if (params.isActive !== undefined) {
        queryParams.append("isActive", params.isActive.toString());
      }

      if (params.isSystemPackage !== undefined) {
        queryParams.append("isSystemPackage", params.isSystemPackage.toString());
      }

      const endpoint = `/packages?${queryParams.toString()}`;
      const response = await apiClient.get<PackagesResponse>(endpoint);
      return response.data;
    },
    [apiClient, isAuthReady],
  );

  /**
   * Fetches paginated actions with filtering and sorting options
   *
   * @param params - Query parameters for filtering and pagination
   * @param params.search - Optional search term to filter actions
   * @param params.packageId - Optional package ID to filter actions by package
   * @param params.categories - Optional array of category strings to filter by
   * @param params.isPublic - Optional boolean filter for public actions
   * @param params.isActive - Optional boolean filter for active actions
   * @param params.page - Page number (default: 1)
   * @param params.limit - Number of items per page (default: 100)
   * @param params.sortBy - Field to sort by (default: "createdAt")
   * @param params.sortOrder - Sort order: "asc" or "desc" (default: "desc")
   * @returns Promise resolving to paginated actions response
   * @throws {Error} When authentication is not ready or API request fails
   */
  const getActions = useCallback(
    async (params: GetActionsParams = {}): Promise<ActionsResponse> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const queryParams = new URLSearchParams();

      // Set defaults and add to query params
      const page = params.page ?? 1;
      const limit = params.limit ?? 25;
      const sortBy = params.sortBy ?? "";
      const sortOrder = params.sortOrder ?? "";

      queryParams.append("page", page.toString());
      queryParams.append("limit", limit.toString());
      queryParams.append("sortBy", sortBy);
      queryParams.append("sortOrder", sortOrder);

      if (params.search) {
        queryParams.append("search", params.search);
      }

      if (params.packageId) {
        queryParams.append("packageId", params.packageId);
      }

      if (params.categories && params.categories.length > 0) {
        // Handle array parameters - append each category
        params.categories.forEach((category) => {
          queryParams.append("categories", category);
        });
      }

      if (params.isPublic !== undefined) {
        queryParams.append("isPublic", params.isPublic.toString());
      }

      if (params.isActive !== undefined) {
        queryParams.append("isActive", params.isActive.toString());
      }

      if (params.dataSemanticType) {
        queryParams.append("dataSemanticType", params.dataSemanticType);
      }

      if (params.outputsMultipleResults !== undefined) {
        queryParams.append("outputsMultipleResults", params.outputsMultipleResults.toString());
      }

      if (params.tags) {
        queryParams.append("tags", params.tags);
      }

      if (params.crmDirection) {
        queryParams.append("crmDirection", params.crmDirection);
      }

      const endpoint = `/actions?${queryParams.toString()}`;
      const response = await apiClient.get<ActionsResponse>(endpoint);
      const body = response.data;
      // Waterfall-internal actions are not pickable on their own.
      return body?.data
        ? { ...body, data: { all: withoutHiddenActions(body.data.all), suggested: withoutHiddenActions(body.data.suggested) } }
        : body;
    },
    [apiClient, isAuthReady],
  );

  /**
   * Fetches action providers filtered by data semantic type.
   *
   * Action providers are enrichment services that can be used in waterfall configurations.
   * This method supports filtering by data semantic type (e.g., "email", "phone", "companyDomain").
   *
   * Features:
   * - Filters providers by data semantic type if provided
   * - Falls back to mock data if API request fails (for development/testing)
   * - Returns all available providers if no filter is specified
   *
   * @param {GetActionProvidersParams} [params] - Optional query parameters
   * @param {string} [params.dataSemanticType] - Filter providers by data semantic type
   *                                              (e.g., "email", "phone", "companyDomain", "workEmail")
   * @returns {Promise<ActionProvidersResponse>} Promise resolving to action providers response
   * @throws {Error} When authentication is not ready
   *
   * @example
   * ```tsx
   * // Get all email-related providers
   * const providers = await getActionProviders({ dataSemanticType: "email" });
   *
   * // Get all providers
   * const allProviders = await getActionProviders();
   * ```
   */
  const getActionProviders = useCallback(
    async (params: GetActionProvidersParams = {}): Promise<ActionProvidersResponse> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const queryParams = new URLSearchParams();

      if (params.dataSemanticType) {
        queryParams.append("dataSemanticType", params.dataSemanticType);
      }

      const queryString = queryParams.toString();
      const endpoint = `/providers${queryString ? `?${queryString}` : ""}`;
      const response = await apiClient.get<ActionProvidersResponse>(endpoint);
      return response.data;
    },
    [apiClient, isAuthReady],
  );

  /**
   * Fetches choices for an action input (for use with DynamicSelect).
   * Endpoint: GET /actions/{actionId}/input-parameters/{inputParameterName}/choices?accountId={accountId}
   * Returns data in shape { data: { choices: { value: string; label: string }[] } }.
   *
   * @param actionId - Unique action identifier
   * @param inputParameterName - Input parameter name (e.g. contact_id)
   * @param accountId - Optional connected account ID; passed when available
   * @returns Promise resolving to { data: { choices: [...] } }
   * @throws {Error} When authentication is not ready or API request fails
   */
  const getActionChoices = useCallback(
    async (
      actionId: string,
      inputParameterName: string,
      accountId?: string,
    ): Promise<{ data: { choices: { value: string; label: string }[] } }> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const queryParams = new URLSearchParams();
      if (accountId) {
        queryParams.append("accountId", accountId);
      }
      const queryString = queryParams.toString();
      const endpoint = `/actions/${actionId}/input-parameters/${encodeURIComponent(
        inputParameterName,
      )}/choices${queryString ? `?${queryString}` : ""}`;
      const response = await apiClient.get<{
        choices: { value: string; label: string }[];
      }>(endpoint);
      return { data: response.data };
    },
    [apiClient, isAuthReady],
  );

  /**
   * Fetches a single action by ID with full details including waterfall configuration
   *
   * @param actionId - Unique action identifier
   * @param tableId - Optional table identifier to pass as query parameter
   * @returns Promise resolving to action response with full details
   * @throws {Error} When authentication is not ready or API request fails
   */
  const getAction = useCallback(
    async (actionId: string, tableId?: string): Promise<Action> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const queryParams = new URLSearchParams();
      if (tableId) {
        queryParams.append("tableId", tableId);
      }

      const queryString = queryParams.toString();
      const endpoint = `/actions/${actionId}${queryString ? `?${queryString}` : ""}`;
      const response = await apiClient.get<Action | { data: Action }>(endpoint);
      // The backend wraps the single-action payload in { data: … }; unwrap here so
      // every caller gets a plain Action (Action itself has no `data` field).
      const body = response.data as { data?: Action };
      return body.data ?? (response.data as Action);
    },
    [apiClient, isAuthReady],
  );

  /**
   * Fetches a single waterfall group by id.
   * Endpoint: GET /tables/:tableId/waterfall-groups/:id
   *
   * @param tableId - Unique table identifier
   * @param id - Waterfall group identifier
   * @returns Promise resolving to waterfall group response (data + message)
   * @throws {Error} When authentication is not ready or API request fails
   */
  const createWaterfallGroup = useCallback(
    async (
      tableId: string,
      payload: {
        name: string;
        description?: string;
        runSettings?: Record<string, unknown>;
        aggregatedInputMapping?: Record<string, unknown>;
        waterFallActionSequences: Array<{
          actionId: string;
          actionOutKey: string;
          attributeType: string;
          sequenceOrder: number;
          accountId?: string;
        }>;
      }
    ): Promise<WaterfallGroupResponse> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }
      const response = await apiClient.post<WaterfallGroupResponse>(
        `/tables/${tableId}/waterfall-groups`,
        payload
      );
      return response.data;
    },
    [apiClient, isAuthReady]
  );

  const getWaterfallGroup = useCallback(
    async (tableId: string, id: string): Promise<WaterfallGroupResponse> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const response = await apiClient.get<WaterfallGroupResponse>(
        `/tables/${tableId}/waterfall-groups/${id}`,
      );
      return response.data;
    },
    [apiClient, isAuthReady],
  );

  /**
   * Fetches the list of waterfall templates.
   * Endpoint: GET /waterfall-templates
   *
   * @param params - Optional params (e.g. limit)
   * @returns Promise resolving to list of waterfall templates with pagination
   */
  const getWaterfallTemplates = useCallback(
    async (params?: {
      limit?: number;
      page?: number;
      isPublic?: boolean;
    }): Promise<WaterfallTemplatesListResponse> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }
      const query = new URLSearchParams();
      if (params?.limit != null) query.set("limit", String(params.limit));
      if (params?.page != null) query.set("page", String(params.page));
      if (params?.isPublic != null) query.set("isPublic", String(params.isPublic));
      const queryString = query.toString();
      const endpoint = `/waterfall-templates${queryString ? `?${queryString}` : ""}`;
      const response = await apiClient.get<WaterfallTemplatesListResponse>(endpoint);
      return response.data;
    },
    [apiClient, isAuthReady],
  );

  /**
   * Fetches a single waterfall template by id.
   * Endpoint: GET /waterfall-templates/{id}
   *
   * @param id - Waterfall template id
   * @returns Promise resolving to the waterfall template
   */
  const getWaterfallTemplate = useCallback(
    async (id: string): Promise<WaterfallTemplate> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }
      const response = await apiClient.get<WaterfallTemplate>(`/waterfall-templates/${id}`);
      return response.data;
    },
    [apiClient, isAuthReady],
  );

  /**
   * Fetches available AI models for prompt configuration
   *
   * @returns Promise resolving to AI models response with list of available models
   * @throws {Error} When authentication is not ready or API request fails
   *
   * @example
   * ```tsx
   * const models = await getAiModels();
   * console.log(models.data); // Array of AI models
   * ```
   */
  const getAiModels = useCallback(async (): Promise<AiModelsResponse> => {
    if (!isAuthReady) {
      throw new Error("Authentication is not ready");
    }

    const response = await apiClient.get<AiModelsResponse>("/ai-models");
    return response.data;
  }, [apiClient, isAuthReady]);

  /**
   * Fetches a list of prompts for a workspace
   *
   * @param workspaceId - Unique workspace identifier
   * @param page - Page number (default: 1)
   * @param limit - Number of items per page (default: 20)
   * @param source - Filter by source type ('user' | 'system')
   * @param isFavorite - Filter by favorite status
   * @returns Promise resolving to prompts response
   */
  const getPrompts = useCallback(
    async (
      workspaceId: string,
      page = 1,
      limit = 20,
      source?: "user" | "system",
      isFavorite?: boolean,
      search?: string,
    ): Promise<PromptsResponse> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const params = new URLSearchParams({
        page: page.toString(),
        limit: limit.toString(),
      });

      if (source) {
        params.append("source", source);
      }

      if (isFavorite !== undefined) {
        params.append("isFavorite", isFavorite.toString());
      }

      if (search) {
        params.append("search", search);
      }

      const response = await apiClient.get<PromptsResponse>(
        `/workspaces/${workspaceId}/prompts?${params.toString()}`,
      );
      return response.data;
    },
    [apiClient, isAuthReady],
  );

  /**
   * Fetches a single prompt by ID
   *
   * @param workspaceId - Unique workspace identifier
   * @param promptId - Unique prompt identifier
   * @returns Promise resolving to prompt detail response
   */
  const getPromptById = useCallback(
    async (workspaceId: string, promptId: string): Promise<PromptDetailResponse> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const response = await apiClient.get<PromptDetailResponse>(
        `/workspaces/${workspaceId}/prompts/${promptId}`,
      );
      return response.data;
    },
    [apiClient, isAuthReady],
  );

  /**
   * Deletes a prompt by ID
   *
   * @param workspaceId - Unique workspace identifier
   * @param promptId - Unique prompt identifier
   * @returns Promise resolving to delete response
   */
  const deletePrompt = useCallback(
    async (workspaceId: string, promptId: string): Promise<{ message: string }> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const response = await apiClient.delete<{ message: string }>(
        `/workspaces/${workspaceId}/prompts/${promptId}`,
      );
      return response.data;
    },
    [apiClient, isAuthReady],
  );

  /**
   * Toggles favorite status for a prompt template
   *
   * @param templateId - Unique template identifier
   * @returns Promise resolving to the updated response with isFavorite status
   */
  const toggleFavorite = useCallback(
    async (templateId: string): Promise<{ isFavorite: boolean; message: string }> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const response = await apiClient.put<{
        isFavorite: boolean;
        message: string;
      }>(`/favorites`, {
        itemId: templateId,
        itemType: "prompt",
      });
      return response.data;
    },
    [apiClient, isAuthReady],
  );

  /**
   * Creates a new prompt
   *
   * @param workspaceId - Unique workspace identifier
   * @param promptData - Prompt data to create
   * @returns Promise resolving to the created prompt detail
   */
  const createPrompt = useCallback(
    async (
      workspaceId: string,
      promptData: {
        name: string;
        description: string;
        modelId: string;
        userPrompt: string;
        systemPrompt: string;
        temperature: string;
        outputType: string;
        maxInputCharacter: number;
        maxOutputTokens: number;
        outputColumnFormat?: string | Record<string, unknown>;
        tableId?: string;
        use_web_search?: boolean;
      },
    ): Promise<PromptDetail> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const response = await apiClient.post<{
        data: PromptDetail;
        message: string;
      }>(`/workspaces/${workspaceId}/prompts`, promptData);
      return response.data.data;
    },
    [apiClient, isAuthReady],
  );

  /**
   * Updates an existing prompt
   *
   * @param workspaceId - Unique workspace identifier
   * @param promptId - Unique prompt identifier
   * @param promptData - Prompt data to update (requires all fields for PUT)
   * @returns Promise resolving to updated prompt detail (not wrapped in response object)
   */
  const updatePrompt = useCallback(
    async (
      workspaceId: string,
      promptId: string,
      promptData: {
        name: string;
        description: string;
        modelId: string;
        userPrompt: string;
        systemPrompt: string;
        temperature: string;
        outputType: string;
        maxInputCharacter: number;
        maxOutputTokens: number;
        outputColumnFormat: string | Record<string, unknown>;
        tableId?: string;
        use_web_search?: boolean;
      },
    ): Promise<PromptDetail> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const response = await apiClient.put<{
        data: PromptDetail;
        message: string;
      }>(`/workspaces/${workspaceId}/prompts/${promptId}`, promptData);
      return response.data.data;
    },
    [apiClient, isAuthReady],
  );

  /**
   * Generates optimized prompts using AI based on user description and available columns
   *
   * @param workspaceId - Unique workspace identifier
   * @param data - Generation request containing description and available columns
   * @returns Promise resolving to generated prompts with column mappings
   *
   * @example
   * ```tsx
   * const result = await generatePromptFromDescription(workspaceId, {
   *   description: 'Extract company name and email from LinkedIn profiles',
   *   availableColumns: [
   *     { id: 'col-1', name: 'LinkedIn URL', dataType: 'text', semanticType: 'url' }
   *   ],
   *   outputFormat: 'json'
   * });
   * ```
   */
  const generatePromptFromDescription = useCallback(
    async (
      workspaceId: string,
      data: {
        description: string;
        availableColumns: Array<{
          id: string;
          name: string;
          dataType: string;
          semanticType?: string;
        }>;
        outputFormat?: "json" | "text";
        modelId?: string;
      },
    ): Promise<{
      data: {
        systemPrompt: string;
        userPrompt: string;
        suggestedMappings: Array<{
          variableName: string;
          columnId: string;
          columnName: string;
          confidence: "high" | "medium" | "low";
        }>;
        explanation?: string;
        temperature: string;
        outputType: string;
      };
      message: string;
    }> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const response = await apiClient.post<{
        data: {
          systemPrompt: string;
          userPrompt: string;
          suggestedMappings: Array<{
            variableName: string;
            columnId: string;
            columnName: string;
            confidence: "high" | "medium" | "low";
          }>;
          explanation?: string;
          temperature: string;
          outputType: string;
        };
        message: string;
      }>(`/workspaces/${workspaceId}/prompts/generate`, data);

      return response.data;
    },
    [apiClient, isAuthReady],
  );

  /**
   * Tests a prompt with the provided AI model and input data
   *
   * Uses the workspace test-ai endpoint to validate prompt configuration
   * and preview AI-generated output.
   *
   * @param workspaceId - Unique workspace identifier (required for x-workspace-id header)
   * @param promptData - Complete prompt data including system prompt, user prompt, model config
   * @param inputs - Input values for {{uuid}} variables
   * @returns Promise resolving to test response with AI-generated output
   *
   * @example
   * ```tsx
   * const result = await testPrompt(workspaceId, {
   *   id: 'prompt-uuid',
   *   systemPrompt: 'You are a helpful assistant.',
   *   userPrompt: 'Analyze: {{variable-id}}',
   *   modelId: 'model-uuid',
   *   maxInputCharacter: 10000,
   *   maxOutputTokens: 1000,
   *   temperature: '0.7'
   * }, { 'variable-id': 'test value' });
   * ```
   */
  const testPrompt = useCallback(
    async (
      workspaceId: string,
      promptData: {
        id: string;
        systemPrompt?: string;
        userPrompt: string;
        modelId: string;
        maxInputCharacter: number;
        maxOutputTokens: number;
        temperature?: string;
      },
      inputs: Record<string, string>,
    ): Promise<{ data: { results: Array<{ rowId: string; content: string }> } }> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      // Replace {{uuid}} or {{uuid?}} variables with actual input values
      let resolvedPrompt = promptData.userPrompt;
      Object.entries(inputs).forEach(([variableId, value]) => {
        // Replace both {{uuid?}} and {{uuid}} patterns
        const regexOptional = new RegExp(`\\{\\{${variableId}\\?\\}\\}`, "g");
        const regexRequired = new RegExp(`\\{\\{${variableId}\\}\\}`, "g");
        resolvedPrompt = resolvedPrompt.replace(regexOptional, value);
        resolvedPrompt = resolvedPrompt.replace(regexRequired, value);
      });

      // Prepare payload matching the workspace test-ai API format
      const payload = {
        valueMapping: inputs,
        modelId: promptData.modelId,
        userPrompt: resolvedPrompt,
        systemPrompt: promptData.systemPrompt || "",
        temperature: Number.parseFloat(promptData.temperature || "0.7"),
      };

      try {
        // Don't pass custom headers - apiClient already adds X-Workspace-Id from localStorage
        const response = await apiClient.post<{
          data: { results: Array<{ rowId: string; content: string }> };
        }>(`/workspaces/test-ai`, payload);
        return response.data;
      } catch (error: unknown) {
        const apiError = error as { response?: { status?: number } };
        // If endpoint doesn't exist (404), provide helpful error message
        if (apiError?.response?.status === 404) {
          throw new Error(
            "Prompt test endpoint not found (404). Please contact your backend team to ensure the /api/v1/workspaces/test-ai endpoint is implemented.",
          );
        }
        throw error;
      }
    },
    [apiClient, isAuthReady],
  );

  /**
   * Authenticates with the backend using Clerk token.
   *
   * This endpoint is special - it doesn't use Bearer token authentication.
   * Instead, it sends the Clerk token in the request body along with user details.
   * Used during the workspace selection flow after user signs up.
   *
   * @param request - Authentication request containing Clerk token and user details
   * @returns Promise resolving to authentication response (can be auto-created workspace,
   *          same domain workspaces, or invited workspaces)
   * @throws {Error} When API request fails
   *
   * @example
   * ```tsx
   * const response = await authenticateWithClerk({
   *   token: clerkToken,
   *   firstName: 'John',
   *   lastName: 'Doe'
   * });
   * ```
   */
  const authenticateWithClerk = useCallback(
    async (request: AuthenticateWithClerkRequest): Promise<AuthClerkResponse> => {
      const baseUrl = env.NEXT_PUBLIC_API_URL;
      if (!baseUrl) {
        throw new Error("NEXT_PUBLIC_API_URL is not set. Please add it to your .env.local file.");
      }

      const response = await fetch(`${baseUrl}/auth/clerk`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
        },
        body: JSON.stringify(request),
      });

      if (!response.ok) {
        const errorData = await response.json().catch(() => ({}));
        throw new Error(
          errorData.message || `API request failed: ${response.status} ${response.statusText}`,
        );
      }

      return (await response.json()) as AuthClerkResponse;
    },
    [],
  );

  /**
   * Joins an existing workspace.
   *
   * Allows a user to join a workspace they have access to (e.g., same domain workspaces).
   * Requires authentication via Bearer token.
   *
   * @param workspaceId - Unique workspace identifier to join
   * @returns Promise resolving to join workspace response
   * @throws {Error} When authentication is not ready or API request fails
   *
   * @example
   * ```tsx
   * const result = await joinWorkspace('workspace-123');
   * ```
   */
  const joinWorkspace = useCallback(
    async (workspaceId: string): Promise<JoinWorkspaceResponse> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const response = await apiClient.post<JoinWorkspaceResponse>(
        `/workspaces/${workspaceId}/join`,
      );
      return response.data;
    },
    [apiClient, isAuthReady],
  );

  /**
   * Accepts a workspace invitation.
   *
   * Allows a user to accept an invitation to join a workspace.
   * Requires authentication via Bearer token.
   *
   * @param workspaceId - Unique workspace identifier
   * @param inviteId - Unique invitation identifier
   * @returns Promise resolving to accept invitation response
   * @throws {Error} When authentication is not ready or API request fails
   *
   * @example
   * ```tsx
   * const result = await acceptWorkspaceInvite('workspace-123', 'invite-456');
   * ```
   */
  const acceptWorkspaceInvite = useCallback(
    async (workspaceId: string, inviteId: string): Promise<AcceptWorkspaceInviteResponse> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const response = await apiClient.post<AcceptWorkspaceInviteResponse>(
        `/workspaces/${workspaceId}/invites/${inviteId}/accept`,
      );
      return response.data;
    },
    [apiClient, isAuthReady],
  );

  /**
   * Creates a new workspace.
   *
   * Creates a new workspace with the specified name and organization ID.
   * Requires authentication via Bearer token.
   *
   * @param request - Workspace creation request containing name and organisationId
   * @returns Promise resolving to created workspace response
   * @throws {Error} When authentication is not ready or API request fails
   *
   * @example
   * ```tsx
   * const workspace = await createWorkspace({
   *   name: "My Workspace",
   *   organisationId: "org-123"
   * });
   * ```
   */
  const createWorkspace = useCallback(
    async (request: CreateWorkspaceRequest): Promise<CreateWorkspaceResponse> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const response = await apiClient.post<CreateWorkspaceResponse>("/workspaces", request);
      return response.data;
    },
    [apiClient, isAuthReady],
  );

  /** Renames a workspace and, with slug set, changes its URL. */
  const updateWorkspace = useCallback(
    async (workspaceId: string, request: { name: string; slug?: string }): Promise<void> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }
      await apiClient.put(`/workspaces/${workspaceId}`, request);
    },
    [apiClient, isAuthReady],
  );

  /**
   * Checks whether a workspace URL slug is free. Empty slugs are never available.
   */
  const checkWorkspaceSlug = useCallback(
    async (slug: string): Promise<SlugCheck> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const response = await apiClient.get<SlugCheck>(
        `/workspaces/slug-check?slug=${encodeURIComponent(slug)}`
      );
      return response.data;
    },
    [apiClient, isAuthReady],
  );

  /**
   * Saves a table as a template.
   *
   * Converts an existing table into a reusable template that can be cloned by other users.
   * Requires workspace admin permissions.
   *
   * @param tableId - Unique table identifier
   * @param templateData - Template creation data including workspaceId
   * @returns Promise resolving to template creation response
   * @throws {Error} When authentication is not ready or API request fails
   *
   * @example
   * ```tsx
   * const result = await saveTableAsTemplate(tableId, {
   *   workspaceId: "workspace-uuid",
   *   templateName: "Customer Onboarding",
   *   description: "Automated customer data enrichment",
   *   category: "CRM",
   *   tags: ["customer", "enrichment"],
   *   useCase: "Lead qualification"
   * });
   * ```
   */
  const saveTableAsTemplate = useCallback(
    async (
      tableId: string,
      templateData: {
        workspaceId: string;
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
      },
    ): Promise<{ templateId: string; message: string }> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const response = await apiClient.post<{
        templateId: string;
        message: string;
      }>(`/tables/${tableId}/save-as-template`, templateData);
      return response.data;
    },
    [apiClient, isAuthReady],
  );

  /**
   * Validates a formula for a derived column.
   *
   * Checks if the formula syntax is valid and returns validation results.
   *
   * @param tableId - Unique table identifier
   * @param formula - Formula string to validate
   * @returns Promise resolving to validation response
   * @throws {Error} When authentication is not ready or formula is invalid
   *
   * @example
   * ```tsx
   * try {
   *   const result = await validateFormula(tableId, "IF({{column-id}} > 10, TRUE, FALSE)");
   *   if (result.data.valid) {
   *     // Formula is valid
   *   } else {
   *     // Check result.data.errors for detailed error messages
   *   }
   * } catch (error) {
   *   // Formula is invalid, error contains details
   * }
   * ```
   */
  const validateFormula = useCallback(
    async (
      tableId: string,
      formula: string,
    ): Promise<{
      data: {
        valid: boolean;
        errors?: Array<{
          type: string;
          message: string;
          line: number;
          column: number;
          position: number;
        }>;
      };
      message: string;
    }> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const response = await apiClient.post<{
        data: {
          valid: boolean;
          errors?: Array<{
            type: string;
            message: string;
            line: number;
            column: number;
            position: number;
          }>;
        };
        message: string;
      }>(`/formulas/validate`, {
        formula,
        table_id: tableId,
      });
      return response.data;
    },
    [apiClient, isAuthReady],
  );

  /**
   * Tests an AI column configuration with the provided prompts and model.
   *
   * Executes a test run of the AI column to validate the configuration and
   * preview the output before creating the actual column.
   *
   * @param tableId - Unique table identifier
   * @param payload - Test configuration including prompts, model, and row IDs
   * @returns Promise resolving to test response with AI-generated output
   * @throws {Error} When authentication is not ready or test fails
   *
   * @example
   * ```tsx
   * const testResult = await testAiColumn(tableId, {
   *   rowIds: ["row-uuid"],
   *   modelId: "model-uuid",
   *   systemPrompt: "You are a helpful assistant.",
   *   userPrompt: "Analyze this data: {{column-uuid}}",
   *   maxInputCharacter: 10000,
   *   maxOutputTokens: 1000,
   *   promptId: "prompt-uuid"
   * });
   * ```
   */
  const testAiColumn = useCallback(
    async (
      tableId: string,
      payload:
        | {
            // For system prompts - minimal payload with promptId
            promptId: string;
            ValueMapping: Record<string, string>;
            modelId: string;
          }
        | {
            // For user prompts - full configuration
            valueMapping: Record<string, string>;
            modelId: string;
            systemPrompt: string;
            userPrompt: string;
            maxInputCharacter: number;
            maxOutputTokens: number;
            promptId?: string;
            useWebSearch?: boolean;
          },
    ): Promise<any> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }

      const response = await apiClient.post<{ data: unknown }>(`/workspaces/test-ai`, payload);
      return response.data;
    },
    [apiClient, isAuthReady],
  );

  // Memoize return object to prevent reference changes on rerenders
  return useMemo(
    () => ({
      getWorkspaceTable,
      getTableRows,
      updateCellValue,
      bulkUpdateCells,
      getRowHistory,
      createColumn,
      updateColumn,
      updateColumnsVisibility,
      deleteColumn,
      deleteWaterfallGroup,
      createWaterfallGroup,
      createTable,
      copyFromTable,
      createRow,
      uploadImportFile,
      createImport,
      deleteRows,
      runTable,
      cancelJobs,
      getActiveJobIds,
      getTableStatus,
      getPackages,
      getActions,
      getActionProviders,
      getActionChoices,
      getAction,
      getWaterfallGroup,
      getWaterfallTemplates,
      getWaterfallTemplate,
      getAiModels,
      getPrompts,
      getPromptById,
      createPrompt,
      updatePrompt,
      deletePrompt,
      generatePromptFromDescription,
      toggleFavorite,
      testPrompt,
      authenticateWithClerk,
      joinWorkspace,
      acceptWorkspaceInvite,
      createWorkspace,
      updateWorkspace,
      checkWorkspaceSlug,
      saveTableAsTemplate,
      validateFormula,
      testAiColumn,
      isAuthReady,
    }),
    [
      getWorkspaceTable,
      getTableRows,
      updateCellValue,
      bulkUpdateCells,
      createColumn,
      updateColumn,
      updateColumnsVisibility,
      deleteColumn,
      deleteWaterfallGroup,
      createWaterfallGroup,
      createTable,
      copyFromTable,
      createRow,
      uploadImportFile,
      createImport,
      deleteRows,
      runTable,
      cancelJobs,
      getActiveJobIds,
      getTableStatus,
      getPackages,
      getActions,
      getActionProviders,
      getActionChoices,
      getAction,
      getWaterfallGroup,
      getWaterfallTemplates,
      getWaterfallTemplate,
      getAiModels,
      getPrompts,
      getPromptById,
      createPrompt,
      updatePrompt,
      deletePrompt,
      generatePromptFromDescription,
      toggleFavorite,
      testPrompt,
      authenticateWithClerk,
      joinWorkspace,
      acceptWorkspaceInvite,
      createWorkspace,
      updateWorkspace,
      checkWorkspaceSlug,
      saveTableAsTemplate,
      validateFormula,
      testAiColumn,
      isAuthReady,
    ],
  );
};
