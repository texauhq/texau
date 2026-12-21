-- Columns the entity models write that 0001_baseline.sql never created.
-- Idempotent: hosted production may already have them.
-- planKey is text, matching WorkspaceEntitlement.PlanKey (not null, default '').
-- SubscriptionItem timestamps match the model; that insert path is Stripe-only,
-- but a missing column fails the same way on a fresh database.

ALTER TABLE public."WorkspaceEntitlement"
    ADD COLUMN IF NOT EXISTS "planKey" text NOT NULL DEFAULT '';

ALTER TABLE public."SubscriptionItem"
    ADD COLUMN IF NOT EXISTS "createdAt" timestamp(3) without time zone NOT NULL DEFAULT CURRENT_TIMESTAMP;

ALTER TABLE public."SubscriptionItem"
    ADD COLUMN IF NOT EXISTS "updatedAt" timestamp(3) without time zone NOT NULL DEFAULT CURRENT_TIMESTAMP;
