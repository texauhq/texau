/**
 * @fileoverview Integrations API Service
 *
 * This module provides API functions for managing third-party integrations
 * within workspaces. It handles integration discovery, connection management,
 * testing, and removal operations with proper authentication and error handling.
 *
 * @author TexAu Development Team
 * @version 1.0.0
 */

import { useApiClient } from "@/hooks/useApiClient";
import { getWorkspaceFromStorage } from "@/utils/workspace";
import { useCallback } from "react";

/**
 * Authentication field configuration for integrations
 */
export interface AuthField {
  /** Unique field identifier */
  key: string;
  /** Input type for the field */
  type: "text" | "password" | "email" | "url";
  /** Human-readable label for the field */
  label: string;
  /** Optional help text for the field */
  helpText?: string;
  /** Whether the field is required for connection */
  required: boolean;
  /** Placeholder text for the input */
  placeholder?: string;
  /** Default value for the field */
  default?: string;
}

/**
 * Authentication configuration for an integration
 */
export interface AuthConfig {
  /** Array of authentication fields */
  fields: AuthField[];
  /** OAuth scopes required for the integration */
  scopes?: string[];
  /** Authentication flow type */
  authFlow?: string;
  /** Token endpoint URL for OAuth */
  tokenEndpoint?: string;
  /** Authorization URL for OAuth */
  authUrl?: string;
  /** Token URL for OAuth */
  tokenUrl?: string;
}

/**
 * Integration capabilities and features
 */
export interface Capabilities {
  /** List of supported features */
  features: string[];
  /** List of available data points */
  dataPoints: string[];
}

/**
 * Complete integration data structure
 */
export interface Integration {
  /** Unique integration identifier */
  id: string;
  /** Integration provider name */
  provider: string;
  /** Human-readable display name */
  displayName: string;
  /** Integration description */
  description: string;
  /** Integration category */
  category: string;
  /** Current status of the integration */
  status: "active" | "inactive" | "deprecated";
  /** Authentication type required */
  authType: "oauth2" | "composio" | "api_key" | "bearer_token" | "basic" | "custom";
  /** Authentication configuration */
  authConfig: AuthConfig;
  /** Base URL for the integration API */
  baseUrl: string;
  /** URL to the integration logo */
  logoUrl: string;
  /** URL to integration documentation */
  docsUrl: string;
  /** URL to integration website */
  websiteUrl: string;
  /** Integration version */
  version: string;
  /** Whether the integration is connected in the workspace */
  isConnected: boolean;
  /** Workspace-specific integration ID */
  workspaceIntegrationId: string | null;
  /** ISO timestamp when integration was connected */
  connectedAt: string | null;
  /** ISO timestamp of last connection test */
  lastTestedAt: string | null;
  /** Result of last connection test */
  lastTestStatus: "success" | "failed" | null;
  /** Integration capabilities */
  capabilities: Capabilities;
}

/**
 * Authentication field configuration for integration providers
 */
export interface ProviderAuthField {
  /** Field name/identifier */
  name: string;
  /** Input type for the field */
  type: string;
  /** Human-readable label for the field */
  label: string;
  /** Whether the field is required for connection */
  required: boolean;
  /** Placement location for the field (header, body, query, etc.) */
  placement: string;
  /** Optional description text for the field */
  description?: string;
  /** Placeholder text for the input */
  placeholder?: string;
}

/**
 * OAuth2 client configuration
 */
export interface OAuth2Client {
  /** Environment variable name for client ID */
  idEnv: string;
  /** Environment variable name for client secret */
  secretEnv: string;
}

/**
 * OAuth2 parameters configuration
 */
export interface OAuth2Params {
  /** Array of OAuth2 scopes */
  scopes?: string[];
  /** Redirect URI key */
  redirectUriKey?: string;
  /** Extra authorization parameters */
  extraAuthParams?: Record<string, any>;
  /** Extra token parameters */
  extraTokenParams?: Record<string, any>;
  /** Default redirect URI */
  defaultRedirectUri?: string;
}

/**
 * OAuth2 endpoints configuration
 */
export interface OAuth2Endpoints {
  /** Authorization endpoint URL */
  auth: string;
  /** Token endpoint URL */
  token: string;
  /** Revoke endpoint URL */
  revoke?: string;
}

/**
 * OAuth2 token strategy configuration
 */
export interface OAuth2TokenStrategy {
  /** Whether token refresh is supported */
  refresh: boolean;
  /** Field name for expires in */
  expiresInField: string;
  /** Field name for access token */
  accessTokenField: string;
  /** Field name for refresh token */
  refreshTokenField: string;
}

/**
 * Authentication configuration for an integration provider
 */
export interface ProviderAuthConfig {
  /** Authentication type (api_key, oauth2, etc.) */
  type: string;
  /** Array of authentication fields (optional for OAuth2) */
  fields?: ProviderAuthField[];
  /** OAuth2 client configuration (only for OAuth2 type) */
  client?: OAuth2Client;
  /** OAuth2 parameters (only for OAuth2 type) */
  params?: OAuth2Params;
  /** OAuth2 endpoints (only for OAuth2 type) */
  endpoints?: OAuth2Endpoints;
  /** OAuth2 grant type (only for OAuth2 type) */
  grantType?: string;
  /** OAuth2 token strategy (only for OAuth2 type) */
  tokenStrategy?: OAuth2TokenStrategy;
}

/**
 * Integration provider data structure
 */
export interface IntegrationProvider {
  /** Unique provider identifier */
  id: string;
  /** Package key identifier */
  packageKey: string;
  /** Human-readable display name */
  displayName: string;
  /** Provider description */
  description: string;
  /** URL to provider icon/logo */
  iconUrl: string;
  /** Array of category tags */
  categories: string[];
  /** Whether the provider is currently active */
  isActive: boolean;
  /** Whether the provider is connected in the workspace */
  isConnected: boolean;
  /** Connection ID (only present when isConnected is true) */
  connectionId?: string;
  /** Connection status (only present when isConnected is true) */
  connectionStatus?: string;
  /** Authentication configuration */
  authConfig: ProviderAuthConfig;
}

/**
 * API response structure for providers endpoint
 */
export interface ProvidersResponse {
  /** Array of integration provider data */
  data: IntegrationProvider[];
}

/**
 * Request body for adding API key integration
 */
export interface AddApiKeyRequest {
  /** Package identifier */
  packageId: string;
  /** Authentication credentials */
  credentials: {
    /** API key value */
    api_key: string;
    /** Additional credential fields */
    [key: string]: string;
  };
  /** Name for the API key */
  keyName: string;
  /** Description of the API key (optional) */
  description?: string;
}

/**
 * Response data for API key connection
 */
export interface ApiKeyConnectionData {
  /** Unique connection identifier */
  id: string;
  /** Package identifier */
  packageId: string;
  /** Package key */
  packageKey: string;
  /** Provider name */
  providerName: string;
  /** Key name */
  keyName: string;
  /** Description */
  description: string;
  /** Authentication type */
  authType: string;
  /** Whether the connection is active */
  isActive: boolean;
  /** Verification status */
  verificationStatus: string;
  /** ISO timestamp of last verification */
  lastVerifiedAt: string;
  /** ISO timestamp of creation */
  createdAt: string;
  /** ISO timestamp of last update */
  updatedAt: string;
}

/**
 * API response structure for add API key endpoint
 */
export interface AddApiKeyResponse {
  /** Connection data */
  data: ApiKeyConnectionData;
  /** Success message */
  message: string;
}

/**
 * Integration connection data structure
 */
export interface IntegrationConnection {
  /** Unique connection identifier */
  id: string;
  /** Package identifier */
  packageId: string;
  /** Package key */
  packageKey: string;
  /** Provider name */
  providerName: string;
  /** Provider icon URL, when the package has one */
  iconUrl?: string;
  /** Key name */
  keyName: string;
  /** Description */
  description: string;
  /** Authentication type */
  authType: string;
  /** Whether the connection is active */
  isActive: boolean;
  /** Verification status */
  verificationStatus: string;
  /** ISO timestamp of last verification */
  lastVerifiedAt: string;
  /** ISO timestamp of expiration */
  expiresAt: string;
  /** ISO timestamp of creation */
  createdAt: string;
  /** ISO timestamp of last update */
  updatedAt: string;
}

/**
 * API response structure for connections endpoint
 */
export interface ConnectionsResponse {
  /** Array of connection data */
  data: IntegrationConnection[];
  /** Pagination information */
  pagination: {
    total: number;
    page: number;
    limit: number;
    totalPages: number;
  };
}

/**
 * Request body for POST /integrations/test (v3): a typed key. Saved keys send connectionId (testConnection).
 */
export interface ProviderKeyTestRequest {
  provider: string;
  key: string;
}

/**
 * Result of a v3 key test. `balance` is a number for RichAPI, null otherwise.
 */
export interface ProviderKeyTest {
  ok: boolean;
  balance: number | null;
  charged: false;
  message?: string;
}

/**
 * Columns and schedules that use a saved key.
 */
export interface KeyDependents {
  columns: string[];
  schedules: string[];
}

/**
 * Request body for initiating OAuth flow
 */
export interface InitiateOauthRequest {
  /** Package identifier */
  packageId: string;
}

/**
 * Response data for OAuth initiation
 */
export interface InitiateOauthResponse {
  /** OAuth authorization URL to redirect user to */
  authorizationUrl: string;
  /** State parameter for OAuth security */
  state: string;
  /** Provider package key */
  provider: string;
}

/**
 * Returns true when an integration auth type uses the redirect-based OAuth / Connect Link
 * initiation flow (`POST /workspaces/:workspaceId/integrations/oauth/initiate`).
 * Both native OAuth2 and Composio-managed Connect Link providers share this flow.
 */
export function isOAuthFlowAuthType(authType?: string): boolean {
  const normalized = authType?.toLowerCase();
  return normalized === "oauth2" || normalized === "composio";
}

/**
 * Custom hook for integrations API operations
 *
 * Provides methods for managing workspace integrations including provider
 * discovery, connections, API keys, OAuth, testing, and removal with proper
 * authentication and error handling.
 *
 * @returns Object containing integrations API methods and authentication state
 *
 * @example
 * ```typescript
 * const { getProviders, isAuthReady } = useIntegrationsApi();
 *
 * useEffect(() => {
 *   if (isAuthReady) {
 *     getProviders()
 *       .then(response => console.log(response.data))
 *       .catch(error => console.error('Failed to fetch providers:', error));
 *   }
 * }, [isAuthReady]);
 * ```
 */
/** Name of the browser tab that runs the OAuth flow. */
export const OAUTH_TAB = "texau-oauth";

/**
 * Posts the state and the user's token to the backend start step, in the OAuth tab. The backend
 * checks the token, sets the state cookie on its own site, and forwards the tab to the provider.
 * Browsers drop a cookie set by the cross-site initiate fetch, so the callback needs this step.
 */
export function submitOAuthStart(apiBaseUrl: string, state: string, token: string, target = OAUTH_TAB): void {
  const form = document.createElement("form");
  form.method = "POST";
  form.action = `${apiBaseUrl}/integrations/oauth/start`;
  form.target = target;
  form.style.display = "none";
  for (const [name, value] of Object.entries({ state, token })) {
    const input = document.createElement("input");
    input.type = "hidden";
    input.name = name;
    input.value = value;
    form.appendChild(input);
  }
  document.body.appendChild(form);
  form.submit();
  form.remove();
}

export const useIntegrationsApi = () => {
  const { apiClient, isAuthReady } = useApiClient();

  /**
   * Fetches available integration providers for the current workspace
   *
   * @returns Promise resolving to providers response with array of providers
   * @throws {Error} When authentication is not ready, no workspace selected, or API request fails
   *
   * @example
   * ```typescript
   * const providers = await getProviders();
   * console.log(providers.data); // Array of integration providers
   * ```
   */
  const getProviders = useCallback(async (): Promise<ProvidersResponse> => {
    if (!isAuthReady) {
      throw new Error("Authentication is not ready");
    }

    const workspaceId = getWorkspaceFromStorage();
    if (!workspaceId) {
      throw new Error("No workspace selected");
    }

    const endpoint = `/workspaces/${workspaceId}/integrations/providers`;
    const response = await apiClient.get<ProvidersResponse>(endpoint);
    return response.data;
  }, [apiClient, isAuthReady]);

  /**
   * Removes an integration from the current workspace permanently
   *
   * @param connectionId - Connection ID to remove
   * @returns Promise resolving to removal result
   * @throws {Error} When authentication is not ready, no workspace selected, or API request fails
   *
   * @example
   * ```typescript
   * const result = await removeIntegration('connection-456');
   * if (result.message) {
   *   console.log('Integration removed successfully');
   * }
   * ```
   */
  const removeIntegration = async (connectionId: string): Promise<{ message: string }> => {
    if (!isAuthReady) {
      throw new Error("Authentication is not ready");
    }

    const workspaceId = getWorkspaceFromStorage();
    if (!workspaceId) {
      throw new Error("No workspace selected");
    }

    const endpoint = `/workspaces/${workspaceId}/integrations/connections/${connectionId}`;
    const response = await apiClient.delete<{ message: string }>(endpoint);
    return response.data;
  };

  /**
   * Tests an integration connection with provided credentials
   *
   * @param data - Test data containing workspace ID, integration ID, and credentials
   * @returns Promise resolving to test result
   * @throws {Error} When authentication is not ready or API request fails
   *
   * @example
   * ```typescript
   * const testResult = await testIntegration({
   *   workspaceId: 'workspace-123',
   *   integrationCatalogId: 'hubspot-001',
   *   credentials: { apiKey: 'test-key' }
   * });
   *
   * if (testResult.success) {
   *   console.log('Connection test passed');
   * }
   * ```
   */
  const testIntegration = async (
    data: any
  ): Promise<{ success: boolean; message: string; data?: any }> => {
    if (!isAuthReady) {
      throw new Error("Authentication is not ready");
    }

    const endpoint = `/integrations/test`;
    const response = await apiClient.post<{ success: boolean; message: string; data?: any }>(
      endpoint,
      data
    );
    return response.data;
  };

  /**
   * Connects an integration using API key credentials
   *
   * @param request - API key connection request data
   * @returns Promise resolving to API key connection response
   * @throws {Error} When authentication is not ready, no workspace selected, or API request fails
   *
   * @example
   * ```typescript
   * const result = await addApiKey({
   *   packageId: '019aa646-a348-7413-a1c8-d8514ac6a2a1',
   *   credentials: {
   *     api_key: '<your-api-key>'
   *   },
   *   keyName: 'test',
   *   description: 'test'
   * });
   * ```
   */
  // Swaps the key in place; the connection id that columns point at stays the same.
  const replaceApiKey = async (connectionId: string, apiKey: string): Promise<void> => {
    if (!isAuthReady) {
      throw new Error("Authentication is not ready");
    }

    const workspaceId = getWorkspaceFromStorage();
    if (!workspaceId) {
      throw new Error("No workspace selected");
    }

    await apiClient.put(
      `/workspaces/${workspaceId}/integrations/connections/${connectionId}/api-key`,
      { credentials: { api_key: apiKey } },
      // The key form shows its own inline error.
      { skipToast: true }
    );
  };

  const addApiKey = async (request: AddApiKeyRequest): Promise<AddApiKeyResponse> => {
    if (!isAuthReady) {
      throw new Error("Authentication is not ready");
    }

    const workspaceId = getWorkspaceFromStorage();
    if (!workspaceId) {
      throw new Error("No workspace selected");
    }

    const endpoint = `/workspaces/${workspaceId}/integrations/connect/api-key`;
    const response = await apiClient.post<AddApiKeyResponse>(endpoint, request, {
      skipToast: true, // the key form shows its own inline error
    });
    return response.data;
  };

  /**
   * Initiates OAuth flow for an integration
   *
   * @param request - OAuth initiation request data
   * @returns Promise resolving to OAuth initiation response with authorization URL
   * @throws {Error} When authentication is not ready, no workspace selected, or API request fails
   *
   * @example
   * ```typescript
   * const result = await initiateOauth({
   *   packageId: '019aa646-a423-7652-a301-03e9ad3e37eb'
   * });
   * window.location.href = result.authorizationUrl;
   * ```
   */
  const initiateOauth = async (request: InitiateOauthRequest): Promise<InitiateOauthResponse> => {
    if (!isAuthReady) {
      throw new Error("Authentication is not ready");
    }

    const workspaceId = getWorkspaceFromStorage();
    if (!workspaceId) {
      throw new Error("No workspace selected");
    }

    const endpoint = `/workspaces/${workspaceId}/integrations/oauth/initiate`;
    const response = await apiClient.post<InitiateOauthResponse>(endpoint, request, {
      // The backend binds the OAuth state to this browser with an HttpOnly cookie.
      credentials: "include",
    });
    return response.data;
  };

  /**
   * Fetches integration connections by package ID for the current workspace
   *
   * @param packageId - Package identifier to filter connections
   * @returns Promise resolving to connections response with array of connections
   * @throws {Error} When authentication is not ready, no workspace selected, or API request fails
   *
   * @example
   * ```typescript
   * const connections = await getConnectionsByPackageId('package-456');
   * console.log(connections.data); // Array of connections for the package
   * ```
   */
  const getConnectionsByPackageId = async (packageId: string): Promise<ConnectionsResponse> => {
    if (!isAuthReady) {
      throw new Error("Authentication is not ready");
    }

    const workspaceId = getWorkspaceFromStorage();
    if (!workspaceId) {
      throw new Error("No workspace selected");
    }

    const query = new URLSearchParams({ packageId }).toString();
    const endpoint = `/workspaces/${workspaceId}/integrations/connections?${query}`;
    const response = await apiClient.get<ConnectionsResponse>(endpoint);
    return response.data;
  };

  /**
   * Lists every connection in the current workspace (no package filter).
   */
  const listConnections = async (): Promise<ConnectionsResponse> => {
    if (!isAuthReady) {
      throw new Error("Authentication is not ready");
    }

    const workspaceId = getWorkspaceFromStorage();
    if (!workspaceId) {
      throw new Error("No workspace selected");
    }

    const endpoint = `/workspaces/${workspaceId}/integrations/connections`;
    const response = await apiClient.get<ConnectionsResponse>(endpoint);
    return response.data;
  };

  /**
   * Tests a provider key without charging it (v3).
   */
  const testProviderKey = async (
    request: ProviderKeyTestRequest
  ): Promise<ProviderKeyTest> => {
    if (!isAuthReady) {
      throw new Error("Authentication is not ready");
    }

    const response = await apiClient.post<ProviderKeyTest>(
      "/integrations/test",
      request
    );
    return response.data;
  };

  /**
   * Tests a saved key by its connection id. Any workspace member can run it.
   * A rejected key comes back as ok: false, not an error.
   */
  const testConnection = async (connectionId: string): Promise<ProviderKeyTest> => {
    if (!isAuthReady) {
      throw new Error("Authentication is not ready");
    }

    const workspaceId = getWorkspaceFromStorage();
    if (!workspaceId) {
      throw new Error("No workspace selected");
    }

    const response = await apiClient.post<ProviderKeyTest>(
      "/integrations/test",
      { connectionId, workspaceId },
      { skipToast: true }
    );
    return response.data;
  };

  /**
   * Lists the columns and schedules that use a saved key.
   */
  const getKeyDependents = async (keyId: string): Promise<KeyDependents> => {
    if (!isAuthReady) {
      throw new Error("Authentication is not ready");
    }

    const response = await apiClient.get<KeyDependents>(
      `/integrations/keys/${keyId}/dependents`
    );
    return response.data;
  };

  return {
    getProviders,
    removeIntegration,
    testIntegration,
    addApiKey,
    replaceApiKey,
    initiateOauth,
    getConnectionsByPackageId,
    listConnections,
    testProviderKey,
    testConnection,
    getKeyDependents,
    isAuthReady,
  };
};
