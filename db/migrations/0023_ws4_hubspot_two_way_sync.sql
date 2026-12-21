-- WS4: HubSpot Two-Way Sync schema, record mapping, and CellData -> TableRow.updatedAt trigger.
-- Note: The migration runner executes each file inside a single transaction; do not add BEGIN/COMMIT.

CREATE TABLE IF NOT EXISTS public.crm_sync_configs (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id uuid NOT NULL REFERENCES public."Workspace"(id) ON DELETE CASCADE,
    table_id uuid NOT NULL REFERENCES public."TableInstance"(id) ON DELETE CASCADE,
    connection_id uuid NOT NULL REFERENCES public."OrganizationApiKey"(id) ON DELETE CASCADE,
    provider text NOT NULL DEFAULT 'hubspot',
    portal_id text NOT NULL,
    object_type text NOT NULL CHECK (object_type IN ('contacts', 'companies', 'deals')),
    field_mappings jsonb NOT NULL DEFAULT '{}'::jsonb,
    direction text NOT NULL DEFAULT 'bidirectional' CHECK (direction IN ('outbound', 'inbound', 'bidirectional')),
    conflict_policy text NOT NULL DEFAULT 'last_write_wins' CHECK (conflict_policy IN ('last_write_wins', 'crm_wins', 'texau_wins')),
    cursor text,
    last_synced_at timestamp with time zone,
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'paused', 'error')),
    created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uq_crm_sync_configs_workspace_table UNIQUE (workspace_id, table_id)
);

CREATE INDEX IF NOT EXISTS idx_crm_sync_configs_portal_provider
    ON public.crm_sync_configs (provider, portal_id);

CREATE INDEX IF NOT EXISTS idx_crm_sync_configs_status
    ON public.crm_sync_configs (status);

CREATE TABLE IF NOT EXISTS public.crm_sync_record_map (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    sync_config_id uuid NOT NULL REFERENCES public.crm_sync_configs(id) ON DELETE CASCADE,
    table_row_id uuid NOT NULL REFERENCES public."TableRow"(id) ON DELETE CASCADE,
    external_record_id text NOT NULL,
    last_synced_hash text NOT NULL DEFAULT '',
    last_synced_fields jsonb NOT NULL DEFAULT '{}'::jsonb,
    last_sync_origin text NOT NULL DEFAULT 'outbound' CHECK (last_sync_origin IN ('outbound', 'inbound')),
    last_synced_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uq_crm_sync_record_map_config_row UNIQUE (sync_config_id, table_row_id),
    CONSTRAINT uq_crm_sync_record_map_config_external UNIQUE (sync_config_id, external_record_id)
);

CREATE INDEX IF NOT EXISTS idx_crm_sync_record_map_table_row_id
    ON public.crm_sync_record_map (table_row_id);

-- Keep "TableRow"."updatedAt" authoritative whenever any cell in the row is inserted or updated
-- so record-level CRM conflict resolution (last_write_wins) has an accurate row timestamp.
CREATE OR REPLACE FUNCTION public.touch_table_row_updated_at()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    UPDATE public."TableRow"
    SET "updatedAt" = (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')
    WHERE id = NEW."rowId";
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS trg_cell_data_touch_table_row_updated_at ON public."CellData";

CREATE TRIGGER trg_cell_data_touch_table_row_updated_at
AFTER INSERT OR UPDATE ON public."CellData"
FOR EACH ROW
EXECUTE FUNCTION public.touch_table_row_updated_at();
