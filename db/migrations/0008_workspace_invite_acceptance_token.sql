-- Local-mode invite acceptance secret. Stored as a SHA-256 hex digest, never
-- the plaintext. Nullable: hosted (Clerk) invites leave it null and keep
-- accepting by invite id. The column is written with an explicit UPDATE, not
-- by the GORM insert, so a hosted database that has not applied this file
-- still creates invites.
ALTER TABLE public."WorkspaceInvite"
    ADD COLUMN IF NOT EXISTS "acceptanceTokenHash" text;

CREATE INDEX IF NOT EXISTS "WorkspaceInvite_acceptanceTokenHash_idx"
    ON public."WorkspaceInvite" ("acceptanceTokenHash")
    WHERE "acceptanceTokenHash" IS NOT NULL;
