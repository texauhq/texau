-- Four action configs drifted from the vendors' current APIs. Idempotent; keeps retryConfig,
-- rateLimitConfig and zeroMatchEnvelope by merging only the keys that change.

-- 1. Instantly list campaigns: cursor paging (starting_after / next_starting_after). The old
--    offset param is ignored by Instantly, so every page repeated. The outputs are typed array,
--    so identity_path is what makes one row per campaign and lets dedup_key work.
UPDATE public."ActionRegistry"
SET
  "actionConfig" = "actionConfig" || '{
    "query": {"limit": "{{limit}}", "search": "{{search}}", "starting_after": "{{cursor}}"},
    "pagination": {"type": "cursor", "max_count": 10000, "page_size": 50, "limit_param": "limit", "dedup_key": "campaign_id", "identity_path": "$.items[*].id", "next_value_path": "$.next_starting_after", "pagination_param": "starting_after"}
  }'::jsonb,
  "inputParameterSchema" = (
    SELECT coalesce(jsonb_agg(p), '[]'::jsonb)
    FROM jsonb_array_elements("inputParameterSchema") p
    WHERE p->>'name' <> 'starting_after'
  ),
  "updatedAt" = CURRENT_TIMESTAMP
WHERE "actionKey" = 'instantly-list-campaigns';

-- Columns that already ran saved a row count as their cursor under the old offset paging.
-- Instantly would get it as starting_after, so those columns start from the first page again.
UPDATE public."TableColumn" tc
SET "datasourceConfig" = tc."datasourceConfig" - 'current_offset'
FROM public."ActionRegistry" ar
WHERE ar."actionKey" = 'instantly-list-campaigns'
  AND tc."actionId" = ar.id
  AND tc."datasourceConfig"->>'current_offset' ~ '^[0-9]+$';

-- 2. Smartlead list campaigns: send limit/offset (max 100 per page). Campaign dropdowns read
--    only the first page, so use the full 100.
UPDATE public."ActionRegistry"
SET
  "actionConfig" = "actionConfig" || '{
    "query": {"limit": "{{limit}}", "offset": "{{offset}}"},
    "pagination": {"type": "offset", "max_count": 10000, "page_size": 100, "limit_param": "limit", "dedup_key": "campaign_id", "pagination_param": "offset"}
  }'::jsonb,
  "updatedAt" = CURRENT_TIMESTAMP
WHERE "actionKey" = 'smartlead-list-campaigns';

-- 3. Pipedrive get all leads: GET /api/v2/leads does not exist, use GET /v1/leads (start/limit).
UPDATE public."ActionRegistry"
SET
  "actionConfig" = "actionConfig" || '{
    "url": "https://api.pipedrive.com/v1/leads",
    "query": {"sort": "{{sort_by}}", "limit": "{{limit}}", "start": "{{offset}}"},
    "pagination": {"type": "offset", "dedup_key": "id", "max_count": 10000, "page_size": 50, "limit_param": "limit", "pagination_param": "start"}
  }'::jsonb,
  "updatedAt" = CURRENT_TIMESTAMP
WHERE "actionKey" = 'pipedrive-get-all-leads';

-- 4. HubSpot associations: legacy /crm-associations/v1 -> /crm/v4. The choices carry the v4
--    associationTypeId. For company pairs that is the unlabeled type (279, 280, 341, 342, 340,
--    339); the v1 ids 1, 2, 5, 6, 25, 26 mean "Primary" in v4. Engagement types are gone: v4
--    has no generic engagement object. The choices are marked number so the body sends a JSON
--    number.
UPDATE public."ActionRegistry"
SET
  "actionConfig" = "actionConfig" || '{
    "url": "https://api.hubapi.com/crm/v4/objects/{{from_object_type}}/{{from_object_id}}/associations/{{to_object_type}}/{{to_object_id}}",
    "method": "PUT",
    "body": [{"associationCategory": "HUBSPOT_DEFINED", "associationTypeId": "{{definition_id}}"}]
  }'::jsonb,
  "description" = 'Associate two CRM objects together in HubSpot (e.g., a contact with a company, or a deal with a contact). Set the object types (contacts, companies, deals, tickets, line_items) and pick the association type.',
  "inputParameterSchema" = '[{"name": "from_object_type", "type": "text", "optional": false, "input_type": "direct", "description": "Object type of the primary object (contacts, companies, deals, tickets, line_items).", "displayName": "From Object Type", "dataSemanticType": "text"}, {"name": "to_object_type", "type": "text", "optional": false, "input_type": "direct", "description": "Object type of the object to associate with (contacts, companies, deals, tickets, line_items).", "displayName": "To Object Type", "dataSemanticType": "text"}, {"name": "from_object_id", "type": "text", "optional": false, "input_type": "column", "description": "The ID of the object being associated (e.g., the Contact ID).", "displayName": "From Object Id", "dataSemanticType": "id"}, {"name": "to_object_id", "type": "text", "optional": false, "input_type": "column", "description": "The ID of the object the ''from'' object is being associated with (e.g., the Company ID).", "displayName": "To Object Id", "dataSemanticType": "id"}, {"name": "definition_id", "type": "select", "choices": [{"label": "Contact to Company", "value": "279", "type": "number"}, {"label": "Company to Contact", "value": "280", "type": "number"}, {"label": "Deal to Contact", "value": "3", "type": "number"}, {"label": "Contact to Deal", "value": "4", "type": "number"}, {"label": "Deal to Company", "value": "341", "type": "number"}, {"label": "Company to Deal", "value": "342", "type": "number"}, {"label": "Parent Company to Child Company", "value": "13", "type": "number"}, {"label": "Child Company to Parent Company", "value": "14", "type": "number"}, {"label": "Contact to Ticket", "value": "15", "type": "number"}, {"label": "Ticket to Contact", "value": "16", "type": "number"}, {"label": "Deal to Line Item", "value": "19", "type": "number"}, {"label": "Line Item to Deal", "value": "20", "type": "number"}, {"label": "Company to Ticket", "value": "340", "type": "number"}, {"label": "Ticket to Company", "value": "339", "type": "number"}, {"label": "Deal to Ticket", "value": "27", "type": "number"}, {"label": "Ticket to Deal", "value": "28", "type": "number"}], "optional": false, "input_type": "column", "description": "The ID of the type of association you want to create.", "displayName": "Definition Id"}]'::jsonb,
  "outputParameterSchema" = '[
    {"name": "from_object_id", "type": "text", "optional": true, "outputPath": "$.fromObjectId", "displayName": "From Object Id", "dataSemanticType": "id"},
    {"name": "to_object_id", "type": "text", "optional": true, "outputPath": "$.toObjectId", "displayName": "To Object Id", "dataSemanticType": "id"},
    {"name": "labels", "type": "array", "optional": true, "outputPath": "$.labels", "displayName": "Labels", "dataSemanticType": "text"}
  ]'::jsonb,
  "updatedAt" = CURRENT_TIMESTAMP
WHERE "actionKey" = 'hubspot-create-crm-association';

-- Delete removes every association between the two records (all labels). HubSpot replies 204
-- with no body; the engine turns that into {"status": "success", "success": true}.
UPDATE public."ActionRegistry"
SET
  "actionConfig" = "actionConfig" || '{
    "url": "https://api.hubapi.com/crm/v4/objects/{{from_object_type}}/{{from_object_id}}/associations/{{to_object_type}}/{{to_object_id}}",
    "method": "DELETE",
    "body": {}
  }'::jsonb,
  "description" = 'Remove the association between two HubSpot CRM objects (e.g., remove a contact from a company). Set the object types (contacts, companies, deals, tickets, line_items). All association labels between the two records are removed.',
  "inputParameterSchema" = '[{"name": "from_object_type", "type": "text", "optional": false, "input_type": "direct", "description": "Object type of the primary object (contacts, companies, deals, tickets, line_items).", "displayName": "From Object Type", "dataSemanticType": "text"}, {"name": "to_object_type", "type": "text", "optional": false, "input_type": "direct", "description": "Object type of the object to remove the association from (contacts, companies, deals, tickets, line_items).", "displayName": "To Object Type", "dataSemanticType": "text"}, {"name": "from_object_id", "type": "text", "optional": false, "input_type": "column", "description": "The ID of the primary object in the association (e.g., the Contact ID).", "displayName": "From Object Id", "dataSemanticType": "id"}, {"name": "to_object_id", "type": "text", "optional": false, "input_type": "column", "description": "The ID of the object you want to remove the association from (e.g., the Company ID).", "displayName": "To Object Id", "dataSemanticType": "id"}]'::jsonb,
  "outputParameterSchema" = '[{"name": "success", "type": "boolean", "optional": true, "outputPath": "$.success", "displayName": "Success", "dataSemanticType": "boolean"}]'::jsonb,
  "updatedAt" = CURRENT_TIMESTAMP
WHERE "actionKey" = 'hubspot-delete-crm-association';

-- Saved columns: move the old type ids to the v4 ones and fill the two new object types from
-- the saved association type, so existing columns keep running. Engagement types are left as is.
DO $$
DECLARE cfg text;
BEGIN
  FOREACH cfg IN ARRAY ARRAY['processorConfig', 'datasourceConfig', 'outConfig'] LOOP
    EXECUTE format($q$
      UPDATE public."TableColumn" tc
      SET %1$I = jsonb_set(tc.%1$I, '{input_mapping}',
            jsonb_build_object('from_object_type', m.from_type, 'to_object_type', m.to_type)
            || (tc.%1$I->'input_mapping')
            || jsonb_build_object('definition_id', m.new_id))
      FROM public."ActionRegistry" ar,
           (VALUES ('1', '279', 'contacts', 'companies'), ('2', '280', 'companies', 'contacts'),
                   ('3', '3', 'deals', 'contacts'), ('4', '4', 'contacts', 'deals'),
                   ('5', '341', 'deals', 'companies'), ('6', '342', 'companies', 'deals'),
                   ('13', '13', 'companies', 'companies'), ('14', '14', 'companies', 'companies'),
                   ('15', '15', 'contacts', 'tickets'), ('16', '16', 'tickets', 'contacts'),
                   ('19', '19', 'deals', 'line_items'), ('20', '20', 'line_items', 'deals'),
                   ('25', '340', 'companies', 'tickets'), ('26', '339', 'tickets', 'companies'),
                   ('27', '27', 'deals', 'tickets'), ('28', '28', 'tickets', 'deals')
           ) AS m(old_id, new_id, from_type, to_type)
      WHERE ar."actionKey" IN ('hubspot-create-crm-association', 'hubspot-delete-crm-association')
        AND tc."actionId" = ar.id
        AND tc.%1$I->'input_mapping'->>'definition_id' IN (m.old_id, m.new_id)
    $q$, cfg);
  END LOOP;
END $$;

-- 5. Zoho search (leads, accounts, deals, contacts): `page` is 1-based, but it got the raw offset
--    (0, 25, 50). Send {{page}} with page paging, which never shortens the last page, so the page
--    number stays right. Zoho search returns at most 2000 records.
UPDATE public."ActionRegistry"
SET
  "actionConfig" = jsonb_set("actionConfig", '{query,page}', '"{{page}}"')
    || jsonb_build_object('pagination', ("actionConfig"->'pagination') || '{"type": "page", "max_count": 2000, "page_size": 25}'::jsonb),
  "updatedAt" = CURRENT_TIMESTAMP
WHERE "actionKey" IN ('zoho-search-leads', 'zoho-search-accounts', 'zoho-search-deals', 'zoho-search-contacts');

-- 6. GoHighLevel search contacts / opportunities: the body had no paging value since 0047 removed
--    searchAfter, so page 2 repeated page 1. Use the documented `page` (1-based, up to 10000
--    records) and drop duplicate IDs. identity_path counts the records on a page, so the page
--    number does not depend on which outputs are mapped (tags, custom fields are nested lists).
UPDATE public."ActionRegistry"
SET
  "actionConfig" = jsonb_set("actionConfig", '{body,page}', '"{{page}}"')
    || jsonb_build_object('pagination', jsonb_build_object(
         'type', 'page', 'max_count', 10000, 'page_size', 25,
         'dedup_key', CASE "actionKey" WHEN 'gohighlevel-search-contacts' THEN 'contact_id' ELSE 'opportunity_id' END,
         'identity_path', CASE "actionKey" WHEN 'gohighlevel-search-contacts' THEN '$.contacts[*].id' ELSE '$.opportunities[*].id' END)),
  "updatedAt" = CURRENT_TIMESTAMP
WHERE "actionKey" IN ('gohighlevel-search-contacts', 'gohighlevel-search-opportunities');
