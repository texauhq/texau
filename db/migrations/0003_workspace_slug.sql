-- Workspace URL slug (app.texau.com/<slug>). Unique across live workspaces.
-- This file adds the column and fills it for live workspaces that have none. It is safe to run
-- again: it only touches rows where slug IS NULL. The unique index is in
-- 0004_workspace_slug_index.sql, which must run after this file and outside a transaction.
-- The rule matches wsslug.From and wsslug.WithSuffix in services/backend/pkg/wsslug:
-- accents dropped, lowercase, other characters become "-", at most 40 characters,
-- under 3 characters gets "-workspace", and a taken or reserved slug gets "-2", "-3" and so on.
ALTER TABLE "Workspace" ADD COLUMN IF NOT EXISTS slug TEXT;

DO $$
DECLARE
  reserved TEXT[] := ARRAY[
    'about-you','actions','admin','api','app','authenticateuser','billing','config','create-workspace',
    'dashboard','docs','find-leads','globaltemplates','help','invite','landing','login','logout',
    'notifications','oauth-status','onboarding','providers','schedulers','search','select-workspace',
    'settings','sign-in','sign-up','static','status','support','template','templates','texau',
    'webhooks','workbooks','workspaces','www','next'];
  ws RECORD;
  base TEXT;
  candidate TEXT;
  n INT;
BEGIN
  FOR ws IN SELECT id, name FROM "Workspace" WHERE slug IS NULL AND "deletedAt" IS NULL ORDER BY "createdAt", id LOOP
    base := regexp_replace(normalize(lower(ws.name), NFD), '[̀-ͯ]', '', 'g');
    base := btrim(regexp_replace(base, '[^a-z0-9]+', '-', 'g'), '-');
    base := rtrim(left(base, 40), '-');
    IF length(base) < 3 THEN
      base := btrim(base || '-workspace', '-');
    END IF;
    n := 1;
    LOOP
      IF n = 1 THEN
        candidate := base;
      ELSE
        candidate := rtrim(left(base, 40 - length('-' || n)), '-') || '-' || n;
      END IF;
      EXIT WHEN NOT (candidate = ANY(reserved))
        AND NOT EXISTS (SELECT 1 FROM "Workspace" WHERE slug = candidate AND "deletedAt" IS NULL);
      n := n + 1;
    END LOOP;
    UPDATE "Workspace" SET slug = candidate WHERE id = ws.id;
  END LOOP;
END $$;
