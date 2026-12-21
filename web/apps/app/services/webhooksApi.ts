// API service functions for webhooks
import { useApiClient } from "@/hooks/useApiClient";

import {
  CreateWebhookRequest,
  ReplayWebhookEventResponse,
  WebhookConfigResponse,
  WebhookEventsResponse,
  WebhookListResponse,
  WebhookPreset,
  WebhookPresetsResponse,
} from "./types";
import { getWorkspaceFromStorage } from "@/utils/workspace";

interface WebhookPresetColumnWire {
  name: string;
  type: string;
  payload_path?: string;
  payloadPath?: string;
}

interface WebhookPresetWire {
  key?: string;
  id?: string;
  name: string;
  description?: string;
  auth_type?: string;
  authType?: string;
  signature_header?: string;
  signatureHeader?: string;
  setup_instructions?: string[] | string;
  instructions?: string[] | string;
  docs_url?: string;
  docsUrl?: string;
  sample_payload?: Record<string, unknown>;
  examplePayload?: Record<string, unknown>;
  default_columns?: WebhookPresetColumnWire[];
  defaultColumns?: WebhookPresetColumnWire[];
}

interface WebhookPresetsWireResponse {
  data?: WebhookPresetWire[];
  message?: string;
}

/**
 * Maps a backend webhook preset (snake_case wire format) to the frontend camelCase WebhookPreset.
 * Safely tolerates already-camelCase objects as well.
 */
export function mapWebhookPresetFromWire(raw: WebhookPresetWire): WebhookPreset {
  const rawInstructions = raw.setup_instructions ?? raw.instructions;
  const instructions = Array.isArray(rawInstructions)
    ? rawInstructions.join("\n")
    : rawInstructions;

  const rawColumns = raw.default_columns ?? raw.defaultColumns;
  const defaultColumns = Array.isArray(rawColumns)
    ? rawColumns.map((col) => ({
        name: col.name,
        type: col.type,
        payloadPath: col.payload_path ?? col.payloadPath ?? "",
      }))
    : undefined;

  return {
    id: raw.key ?? raw.id ?? "",
    name: raw.name,
    description: raw.description,
    authType: raw.auth_type ?? raw.authType ?? "none",
    signatureHeader: raw.signature_header ?? raw.signatureHeader ?? "",
    instructions,
    docsUrl: raw.docs_url ?? raw.docsUrl,
    examplePayload: raw.sample_payload ?? raw.examplePayload,
    defaultColumns,
  };
}

/**
 * Custom hook for webhooks API operations
 *
 * Provides methods for managing webhook configurations including
 * fetching webhook config by ID with proper authentication and error handling.
 *
 * @returns Object containing webhooks API methods and authentication state
 *
 * @example
 * ```typescript
 * const { getWebhookConfig, isAuthReady } = useWebhooksApi();
 *
 * useEffect(() => {
 *   if (isAuthReady && webhookId) {
 *     getWebhookConfig(webhookId)
 *       .then(response => console.log(response.data))
 *       .catch(error => console.error('Failed to fetch webhook:', error));
 *   }
 * }, [isAuthReady, webhookId]);
 * ```
 */
export const useWebhooksApi = () => {
  const { apiClient, isAuthReady } = useApiClient();

  /**
   * Fetches webhook configuration by ID
   *
   * @param webhookId - Unique webhook configuration identifier
   * @returns Promise resolving to webhook config response
   * @throws {Error} When authentication is not ready, no workspace selected, or API request fails
   *
   * @example
   * ```typescript
   * const webhookConfig = await getWebhookConfig('webhook-456');
   * console.log(webhookConfig.data); // WebhookConfig object
   * ```
   */
  const getWebhookConfig = async (webhookId: string): Promise<WebhookConfigResponse> => {
    if (!isAuthReady) {
      throw new Error("Authentication is not ready");
    }

    const workspaceId = getWorkspaceFromStorage();
    if (!workspaceId) {
      throw new Error("No workspace selected");
    }

    const response = await apiClient.get<WebhookConfigResponse>(
      `/workspaces/${workspaceId}/webhooks/${webhookId}`
    );
    return response.data;
  };

  /**
   * Fetches all webhooks for the current workspace
   *
   * @param params - Optional query parameters for pagination
   * @returns Promise resolving to webhook list response
   * @throws {Error} When authentication is not ready, no workspace selected, or API request fails
   *
   * @example
   * ```typescript
   * const webhooks = await getWebhooks();
   * console.log(webhooks.data); // Array of WebhookListItem
   * ```
   */
  const getWebhooks = async (params?: {
    page?: number;
    limit?: number;
  }): Promise<WebhookListResponse> => {
    if (!isAuthReady) {
      throw new Error("Authentication is not ready");
    }

    const workspaceId = getWorkspaceFromStorage();
    if (!workspaceId) {
      throw new Error("No workspace selected");
    }

    const queryParams = new URLSearchParams();
    if (params?.page) queryParams.append("page", params.page.toString());
    if (params?.limit) queryParams.append("limit", params.limit.toString());

    const endpoint = `/workspaces/${workspaceId}/webhooks${
      queryParams.toString() ? `?${queryParams.toString()}` : ""
    }`;

    const response = await apiClient.get<WebhookListResponse>(endpoint);
    return response.data;
  };

  /**
   * Fetches webhook events/logs by webhook ID
   *
   * @param webhookId - Unique webhook identifier
   * @returns Promise resolving to webhook events response
   * @throws {Error} When authentication is not ready, no workspace selected, or API request fails
   *
   * @example
   * ```typescript
   * const events = await getWebhookEvents('webhook-456');
   * console.log(events.data); // Array of webhook events
   * ```
   */
  const getWebhookEvents = async (webhookId: string, page = 1, limit = 20): Promise<WebhookEventsResponse> => {
    if (!isAuthReady) {
      throw new Error("Authentication is not ready");
    }

    const workspaceId = getWorkspaceFromStorage();
    if (!workspaceId) {
      throw new Error("No workspace selected");
    }

    const response = await apiClient.get<WebhookEventsResponse>(
      `/workspaces/${workspaceId}/webhooks/${webhookId}/events?page=${page}&limit=${limit}`
    );
    return response.data;
  };

  /**
   * Creates a new webhook configuration
   *
   * @param data - Webhook creation data including tableInstanceId, type, auth, event, bodyMapping, etc.
   * @returns Promise resolving to created webhook config response
   * @throws {Error} When authentication is not ready, no workspace selected, or API request fails
   *
   * @example
   * ```typescript
   * const webhook = await createWebhook({
   *   tableInstanceId: 'table-456',
   *   type: 'INCOMING',
   *   auth: { type: 'hmac', hmac_key_name: 'X-Signature' },
   *   event: { event_type: 'insert_row' },
   *   bodyMapping: { 'user.email': '{{email}}' },
   *   examplePayload: { user: { email: 'test@example.com' } },
   *   isActive: true
   * });
   * ```
   */
  const createWebhook = async (data: CreateWebhookRequest): Promise<WebhookConfigResponse> => {
    if (!isAuthReady) {
      throw new Error("Authentication is not ready");
    }

    const workspaceId = getWorkspaceFromStorage();
    if (!workspaceId) {
      throw new Error("No workspace selected");
    }

    const response = await apiClient.post<WebhookConfigResponse>(
      `/workspaces/${workspaceId}/webhooks`,
      data
    );
    return response.data;
  };

  /**
   * Updates webhook configuration
   *
   * @param webhookId - Unique webhook configuration identifier
   * @param data - Partial webhook config data to update
   * @returns Promise resolving to updated webhook config response
   * @throws {Error} When authentication is not ready, no workspace selected, or API request fails
   *
   * @example
   * ```typescript
   * const updated = await updateWebhookConfig('webhook-456', {
   *   bodyMapping: { 'user.email': '{{email}}' },
   *   examplePayload: { user: { email: 'test@example.com' } }
   * });
   * ```
   */
  const updateWebhookConfig = async (
    webhookId: string,
    data: Partial<import("./types").WebhookConfig>
  ): Promise<WebhookConfigResponse> => {
    if (!isAuthReady) {
      throw new Error("Authentication is not ready");
    }

    const workspaceId = getWorkspaceFromStorage();
    if (!workspaceId) {
      throw new Error("No workspace selected");
    }

    const response = await apiClient.put<WebhookConfigResponse>(
      `/workspaces/${workspaceId}/webhooks/${webhookId}`,
      data
    );
    return response.data;
  };

  /**
   * Deletes a webhook configuration
   *
   * @param workspaceId - Unique workspace identifier
   * @param webhookId - Unique webhook configuration identifier
   * @returns Promise resolving to delete confirmation response
   * @throws {Error} When authentication is not ready or API request fails
   *
   * @example
   * ```typescript
   * const result = await deleteWebhook('workspace-123', 'webhook-456');
   * console.log(result.message); // "Webhook deleted successfully"
   * ```
   */
  const deleteWebhook = async (
    workspaceId: string,
    webhookId: string
  ): Promise<{ message: string }> => {
    if (!isAuthReady) {
      throw new Error("Authentication is not ready");
    }

    const response = await apiClient.delete<{ message: string }>(
      `/workspaces/${workspaceId}/webhooks/${webhookId}`
    );
    return response.data;
  };

  /**
   * Fetches vendor webhook presets (auth type, signature header, setup instructions).
   */
  const getWebhookPresets = async (): Promise<WebhookPresetsResponse> => {
    if (!isAuthReady) {
      throw new Error("Authentication is not ready");
    }

    const response = await apiClient.get<WebhookPresetsWireResponse>(`/webhooks/presets`);
    const rawData = response.data?.data;
    return {
      ...response.data,
      data: Array.isArray(rawData) ? rawData.map(mapWebhookPresetFromWire) : [],
    };
  };

  /**
   * Replays a failed webhook event by event ID.
   */
  const replayWebhookEvent = async (
    workspaceId: string,
    webhookId: string,
    eventId: string
  ): Promise<ReplayWebhookEventResponse> => {
    if (!isAuthReady) {
      throw new Error("Authentication is not ready");
    }

    const response = await apiClient.post<ReplayWebhookEventResponse>(
      `/workspaces/${workspaceId}/webhooks/${webhookId}/events/${eventId}/replay`,
      {}
    );
    return response.data;
  };

  return {
    getWebhookConfig,
    getWebhooks,
    getWebhookEvents,
    getWebhookPresets,
    replayWebhookEvent,
    createWebhook,
    updateWebhookConfig,
    deleteWebhook,
    isAuthReady,
  };
};
