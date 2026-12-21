// Personal access tokens: /api/v1/agent-tokens (see docs/public/api/API_REFERENCE.md).
//
// The create response carries the plaintext token once. Callers keep it in
// component state only; nothing here stores, logs or tracks it. Every call
// passes skipToast so the page shows the server's message inline.
import { useApiClient } from '@/hooks/useApiClient';
import type { AgentScope } from '@/lib/agentTokens';
import { useCallback, useMemo } from 'react';

export type AgentTokenStatus = 'active' | 'expired' | 'revoked';

export interface AgentToken {
  id: string;
  name: string;
  userId: string;
  workspaceId: string;
  scopes: string[];
  tokenPrefix: string;
  status: AgentTokenStatus;
  createdAt: string;
  expiresAt: string;
  lastUsedAt: string | null;
  lastUsedIp: string | null;
  revokedAt: string | null;
}

export interface CreatedAgentToken extends AgentToken {
  token: string;
}

export interface CreateAgentTokenRequest {
  name: string;
  workspaceId: string;
  scopes: AgentScope[];
  expiresInDays: number;
}

const BASE = '/agent-tokens';

export const useAgentTokensApi = () => {
  const { apiClient, isAuthReady } = useApiClient();

  // The caller's own tokens, in every workspace, newest first.
  const listOwn = useCallback(async (): Promise<AgentToken[]> => {
    const response = await apiClient.get<{ data: AgentToken[] }>(BASE, {
      skipToast: true,
    });
    return response.data.data ?? [];
  }, [apiClient]);

  // Every personal token in a workspace. Admins and owners only.
  const listWorkspace = useCallback(
    async (workspaceId: string): Promise<AgentToken[]> => {
      const response = await apiClient.get<{ data: AgentToken[] }>(
        `${BASE}?workspaceId=${encodeURIComponent(workspaceId)}`,
        { skipToast: true }
      );
      return response.data.data ?? [];
    },
    [apiClient]
  );

  const create = useCallback(
    async (body: CreateAgentTokenRequest): Promise<CreatedAgentToken> => {
      const response = await apiClient.post<{ data: CreatedAgentToken }>(
        BASE,
        body,
        { skipToast: true }
      );
      return response.data.data;
    },
    [apiClient]
  );

  const revoke = useCallback(
    async (id: string): Promise<void> => {
      await apiClient.delete(`${BASE}/${encodeURIComponent(id)}`, {
        skipToast: true,
      });
    },
    [apiClient]
  );

  return useMemo(
    () => ({ isAuthReady, listOwn, listWorkspace, create, revoke }),
    [isAuthReady, listOwn, listWorkspace, create, revoke]
  );
};

export { errorMessage } from '@/lib/errorMessage';
