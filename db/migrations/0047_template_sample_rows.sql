-- Add sampleRows JSONB column to TableTemplate so cloned workbooks can be seeded
-- with up to 5 sample rows instead of a single empty row.
ALTER TABLE public."TableTemplate"
    ADD COLUMN IF NOT EXISTS "sampleRows" jsonb NOT NULL DEFAULT '[]'::jsonb;
