-- 0065: Attio get-record carried an empty "body", so the engine sent "{}" on a GET.
-- Attio's edge answers a GET with a body with 400 and a reset stream. Idempotent.
UPDATE public."ActionRegistry"
SET "actionConfig" = "actionConfig" - 'body', "updatedAt" = now()
WHERE "actionKey" = 'attio-get-record' AND "organizationId" IS NULL AND "actionConfig" ? 'body';
