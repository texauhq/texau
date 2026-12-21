import { useApiClient } from "@/hooks/useApiClient";
import { useCallback } from "react";

export type CrmSyncObjectType = "contacts" | "companies" | "deals";
export type CrmSyncDirection = "inbound" | "outbound" | "bidirectional";
export type CrmSyncConflictPolicy = "crm_wins" | "texau_wins" | "last_write_wins";

export interface CrmSyncFieldMapping {
  tableColumnId: string;
  crmProperty: string;
}

export interface CrmSyncConfig {
  id: string;
  workspaceId: string;
  tableInstanceId: string;
  connectionId: string;
  provider: string;
  /** Read-only HubSpot portal ID derived server-side from the selected connection. */
  portalId?: string;
  objectType: CrmSyncObjectType;
  direction: CrmSyncDirection;
  conflictPolicy: CrmSyncConflictPolicy;
  fieldMappings: CrmSyncFieldMapping[];
  isActive: boolean;
  status?: string;
  lastSyncedAt?: string | null;
  lastError?: string | null;
  createdAt?: string;
  updatedAt?: string;
}

/**
 * Request payload for creating or updating a table CRM sync configuration.
 * Note: `portal_id` is intentionally omitted — it is derived server-side from `connectionId`.
 */
export interface UpsertCrmSyncRequest {
  connectionId: string;
  provider?: string;
  objectType: CrmSyncObjectType;
  direction: CrmSyncDirection;
  conflictPolicy: CrmSyncConflictPolicy;
  fieldMappings: CrmSyncFieldMapping[];
  isActive: boolean;
}

export interface CrmSyncConfigResponse {
  data: CrmSyncConfig | null;
  message?: string;
}

/** Result of one sync run, as the backend sends it. A run can finish with per-record errors. */
export interface CrmSyncRunResponse {
  data?: {
    status?: string;
    pushed_count?: number;
    pulled_count?: number;
    conflicts_skipped?: number;
    errors?: string[];
  };
  message: string;
}

/** Backend wire shape (snake_case, field_mappings as a column->property map, status instead of isActive). */
interface CrmSyncWireConfig {
  id: string;
  workspace_id: string;
  table_id: string;
  connection_id: string;
  provider: string;
  portal_id?: string;
  object_type: CrmSyncObjectType;
  direction: CrmSyncDirection;
  conflict_policy: CrmSyncConflictPolicy;
  field_mappings?: Record<string, string> | null;
  status?: string;
  last_synced_at?: string | null;
  created_at?: string;
  updated_at?: string;
}

/** Maps a (possibly partial) request to the backend wire shape. Only provided keys are sent. */
export function toWireRequest(data: Partial<UpsertCrmSyncRequest>): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  if (data.connectionId !== undefined) out.connection_id = data.connectionId;
  if (data.provider !== undefined) out.provider = data.provider;
  if (data.objectType !== undefined) out.object_type = data.objectType;
  if (data.direction !== undefined) out.direction = data.direction;
  if (data.conflictPolicy !== undefined) out.conflict_policy = data.conflictPolicy;
  if (data.fieldMappings !== undefined) {
    out.field_mappings = Object.fromEntries(
      data.fieldMappings.map((m) => [m.tableColumnId, m.crmProperty])
    );
  }
  if (data.isActive !== undefined) out.status = data.isActive ? "active" : "paused";
  return out;
}

export function fromWireConfig(w: CrmSyncWireConfig | null | undefined): CrmSyncConfig | null {
  if (!w) return null;
  return {
    id: w.id,
    workspaceId: w.workspace_id,
    tableInstanceId: w.table_id,
    connectionId: w.connection_id,
    provider: w.provider,
    portalId: w.portal_id,
    objectType: w.object_type,
    direction: w.direction,
    conflictPolicy: w.conflict_policy,
    fieldMappings: Object.entries(w.field_mappings ?? {}).map(([tableColumnId, crmProperty]) => ({
      tableColumnId,
      crmProperty,
    })),
    isActive: w.status === "active",
    status: w.status,
    lastSyncedAt: w.last_synced_at ?? null,
    createdAt: w.created_at,
    updatedAt: w.updated_at,
  };
}

interface CrmSyncWireResponse {
  data: CrmSyncWireConfig | null;
  message?: string;
}

const fromWireResponse = (r: CrmSyncWireResponse): CrmSyncConfigResponse => ({
  data: fromWireConfig(r.data),
  message: r.message,
});

export const useCrmSyncApi = () => {
  const { apiClient, isAuthReady } = useApiClient();

  const getTableSync = useCallback(
    async (workspaceId: string, tableId: string): Promise<CrmSyncConfigResponse> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }
      const response = await apiClient.get<CrmSyncWireResponse>(
        `/workspaces/${workspaceId}/tables/${tableId}/sync`,
        { skipToast: true }
      );
      return fromWireResponse(response.data);
    },
    [apiClient, isAuthReady]
  );

  const createTableSync = useCallback(
    async (
      workspaceId: string,
      tableId: string,
      data: UpsertCrmSyncRequest
    ): Promise<CrmSyncConfigResponse> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }
      const response = await apiClient.post<CrmSyncWireResponse>(
        `/workspaces/${workspaceId}/tables/${tableId}/sync`,
        toWireRequest(data)
      );
      return fromWireResponse(response.data);
    },
    [apiClient, isAuthReady]
  );

  const updateTableSync = useCallback(
    async (
      workspaceId: string,
      tableId: string,
      data: Partial<UpsertCrmSyncRequest>
    ): Promise<CrmSyncConfigResponse> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }
      const response = await apiClient.put<CrmSyncWireResponse>(
        `/workspaces/${workspaceId}/tables/${tableId}/sync`,
        toWireRequest(data)
      );
      return fromWireResponse(response.data);
    },
    [apiClient, isAuthReady]
  );

  const deleteTableSync = useCallback(
    async (workspaceId: string, tableId: string): Promise<{ message: string }> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }
      const response = await apiClient.delete<{ message: string }>(
        `/workspaces/${workspaceId}/tables/${tableId}/sync`
      );
      return response.data;
    },
    [apiClient, isAuthReady]
  );

  const runTableSync = useCallback(
    async (workspaceId: string, tableId: string): Promise<CrmSyncRunResponse> => {
      if (!isAuthReady) {
        throw new Error("Authentication is not ready");
      }
      const response = await apiClient.post<CrmSyncRunResponse>(
        `/workspaces/${workspaceId}/tables/${tableId}/sync/run`,
        {}
      );
      return response.data;
    },
    [apiClient, isAuthReady]
  );

  return {
    getTableSync,
    createTableSync,
    updateTableSync,
    deleteTableSync,
    runTableSync,
    isAuthReady,
  };
};
