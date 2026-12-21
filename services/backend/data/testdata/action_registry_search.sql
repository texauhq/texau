-- Add PostgreSQL-native full-text and typo-tolerant search for ActionRegistry.

CREATE EXTENSION IF NOT EXISTS pg_trgm;

ALTER TABLE "ActionRegistry"
    ADD COLUMN IF NOT EXISTS "searchVector" tsvector;

CREATE OR REPLACE FUNCTION update_action_registry_search_vector()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
    action_tags text;
BEGIN
    SELECT COALESCE(string_agg(tag, ' '), '')
    INTO action_tags
    FROM jsonb_array_elements_text(
        CASE
            WHEN jsonb_typeof(COALESCE(NEW."actionLabels", '{}'::jsonb) -> 'tags') = 'array'
                THEN COALESCE(NEW."actionLabels", '{}'::jsonb) -> 'tags'
            ELSE '[]'::jsonb
        END
    ) AS tag;

    NEW."searchVector" :=
        setweight(to_tsvector('english', COALESCE(NEW."displayName", '')), 'A') ||
        setweight(to_tsvector('english', COALESCE(NEW."actionName", '')), 'A') ||
        setweight(to_tsvector('english', COALESCE(NEW."actionKey", '')), 'A') ||
        setweight(to_tsvector('english', COALESCE(NEW."description", '')), 'B') ||
        setweight(to_tsvector('english', COALESCE(NEW."ragDescription", '')), 'B') ||
        setweight(to_tsvector('english', COALESCE(array_to_string(NEW."categories", ' '), '')), 'C') ||
        setweight(to_tsvector('english', action_tags), 'C') ||
        setweight(
            to_tsvector(
                'english',
                regexp_replace(
                    COALESCE(array_to_string(NEW."dataSemanticType", ' '), ''),
                    '([a-z0-9])([A-Z])',
                    E'\\1 \\2',
                    'g'
                )
            ),
            'C'
        );

    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS action_registry_search_vector_trigger ON "ActionRegistry";

CREATE TRIGGER action_registry_search_vector_trigger
BEFORE INSERT OR UPDATE OF
    "displayName",
    "actionName",
    "actionKey",
    "description",
    "ragDescription",
    "categories",
    "actionLabels",
    "dataSemanticType"
ON "ActionRegistry"
FOR EACH ROW
EXECUTE FUNCTION update_action_registry_search_vector();

-- Populate the search vector for existing actions through the same trigger used
-- for future writes.
UPDATE "ActionRegistry"
SET "displayName" = "displayName"
WHERE "searchVector" IS NULL;

ALTER TABLE "ActionRegistry"
    ALTER COLUMN "searchVector" SET NOT NULL;

CREATE INDEX IF NOT EXISTS "idx_action_registry_search_vector"
    ON "ActionRegistry" USING GIN ("searchVector");

CREATE INDEX IF NOT EXISTS "idx_action_registry_display_name_trgm"
    ON "ActionRegistry" USING GIN (LOWER("displayName") gin_trgm_ops);
