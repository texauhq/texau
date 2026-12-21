-- T30 & T31: Enforce AgentGrant daily credit ceiling, per-grant allowed egress hosts,
-- and agent intent telemetry on AuditLog.

ALTER TABLE public."AgentGrant"
    ADD COLUMN IF NOT EXISTS "dailyCreditCeiling" integer,
    ADD COLUMN IF NOT EXISTS "agentAllowedEgressHosts" text[] NOT NULL DEFAULT '{}';

ALTER TABLE public."AuditLog"
    ADD COLUMN IF NOT EXISTS "intent" text;
