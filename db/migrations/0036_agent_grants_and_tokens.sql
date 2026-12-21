-- Agent access: one "AgentGrant" per (user, workspace, client) and the bearer tokens issued
-- under it. This release creates only personal access tokens (clientKind = 'personal',
-- kind = 'personal'); the OAuth kinds are reserved so a later authorization server can reuse
-- the tables. Tokens are stored as SHA-256 hex digests only; the plaintext is never stored.
-- "dailyCreditCeiling" is stored but not enforced yet.
CREATE TABLE IF NOT EXISTS public."AgentGrant" (
  "id" uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  "userId" uuid NOT NULL REFERENCES public."User"(id) ON DELETE CASCADE,
  "workspaceId" uuid NOT NULL REFERENCES public."Workspace"(id) ON DELETE CASCADE,
  "clientId" text,
  "clientName" text NOT NULL,
  "clientKind" text NOT NULL CHECK ("clientKind" IN ('cimd', 'dcr', 'personal')),
  "scopes" text[] NOT NULL DEFAULT '{}',
  "dailyCreditCeiling" integer,
  "expiresAt" timestamptz,
  "createdAt" timestamptz NOT NULL DEFAULT now(),
  "lastUsedAt" timestamptz,
  "revokedAt" timestamptz,
  "revokedBy" uuid,
  "revokeReason" text
);
CREATE INDEX IF NOT EXISTS idx_agent_grant_workspace_revoked ON public."AgentGrant" ("workspaceId", "revokedAt");
CREATE INDEX IF NOT EXISTS idx_agent_grant_user ON public."AgentGrant" ("userId");

CREATE TABLE IF NOT EXISTS public."AgentToken" (
  "id" uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  "grantId" uuid NOT NULL REFERENCES public."AgentGrant"(id) ON DELETE CASCADE,
  "kind" text NOT NULL CHECK ("kind" IN ('access', 'refresh', 'personal')),
  "tokenHash" text NOT NULL,
  "displayPrefix" text,
  "resource" text,
  "expiresAt" timestamptz NOT NULL,
  "usedAt" timestamptz,
  "lastUsedAt" timestamptz,
  "lastUsedIp" text,
  "createdAt" timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_agent_token_hash ON public."AgentToken" ("tokenHash");
CREATE INDEX IF NOT EXISTS idx_agent_token_grant ON public."AgentToken" ("grantId");
