package data

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// Migration 0063 and seed 0010 must leave the drifted actions on the vendors' current APIs.
func TestMigration0063_ActionAPIDrift(t *testing.T) {
	state := loadEffectiveCatalog(t, findRepoRoot(t))

	cfg := func(key string) (map[string]any, *catalogAction) {
		for _, a := range state.Actions {
			if a.ActionKey == key {
				var m map[string]any
				require.NoError(t, json.Unmarshal([]byte(a.ActionConfigRaw), &m), key)
				return m, a
			}
		}
		t.Fatalf("action %s not found", key)
		return nil, nil
	}
	sub := func(m map[string]any, k string) map[string]any {
		v, ok := m[k].(map[string]any)
		require.True(t, ok, "%s missing", k)
		return v
	}

	c, a := cfg("instantly-list-campaigns")
	require.Equal(t, "{{cursor}}", sub(c, "query")["starting_after"])
	require.Equal(t, "{{limit}}", sub(c, "query")["limit"])
	p := sub(c, "pagination")
	require.Equal(t, "cursor", p["type"])
	require.Equal(t, "$.next_starting_after", p["next_value_path"])
	require.Equal(t, "campaign_id", p["dedup_key"])
	require.Equal(t, "$.items[*].id", p["identity_path"], "outputs are typed array; without this a page is one row")
	require.LessOrEqual(t, p["page_size"], float64(100))
	require.NotContains(t, a.InputSchemaRaw, `"starting_after"`)
	require.Contains(t, a.InputSchemaRaw, `"search"`)

	c, _ = cfg("smartlead-list-campaigns")
	require.Equal(t, "{{limit}}", sub(c, "query")["limit"])
	require.Equal(t, "{{offset}}", sub(c, "query")["offset"])
	p = sub(c, "pagination")
	require.Equal(t, "offset", p["type"])
	require.Equal(t, "limit", p["limit_param"])
	require.Equal(t, "campaign_id", p["dedup_key"])
	require.EqualValues(t, 100, p["page_size"], "campaign dropdowns read one page; 100 is Smartlead's max")

	c, _ = cfg("pipedrive-get-all-leads")
	require.Equal(t, "https://api.pipedrive.com/v1/leads", c["url"])
	require.Equal(t, "{{offset}}", sub(c, "query")["start"])
	require.Equal(t, "{{sort_by}}", sub(c, "query")["sort"])
	require.Equal(t, "start", sub(c, "pagination")["pagination_param"])
	require.Equal(t, true, c["zeroMatchEnvelope"])

	c, a = cfg("hubspot-create-crm-association")
	require.Equal(t, "PUT", c["method"])
	require.Equal(t, "https://api.hubapi.com/crm/v4/objects/{{from_object_type}}/{{from_object_id}}/associations/{{to_object_type}}/{{to_object_id}}", c["url"])
	require.Equal(t, []any{map[string]any{"associationCategory": "HUBSPOT_DEFINED", "associationTypeId": "{{definition_id}}"}}, c["body"])
	for _, n := range []string{"from_object_type", "to_object_type", "definition_id"} {
		require.Contains(t, a.InputSchemaRaw, `"`+n+`"`)
	}
	require.Contains(t, a.InputSchemaRaw, `"type": "number"`)
	require.Contains(t, a.OutputSchemaRaw, "$.fromObjectId")
	// v4 type ids: the unlabeled company types, not the Primary labels (1, 2, 5, 6, 25, 26).
	for _, v := range []string{"279", "280", "341", "342", "340", "339"} {
		require.Contains(t, a.InputSchemaRaw, `"value": "`+v+`"`)
	}
	for _, v := range []string{"1", "2", "5", "6", "25", "26", "7", "18"} {
		require.NotContains(t, a.InputSchemaRaw, `"value": "`+v+`"`)
	}
	require.NotContains(t, a.InputSchemaRaw, "Engagement")

	c, a = cfg("hubspot-delete-crm-association")
	require.Equal(t, "DELETE", c["method"])
	require.Equal(t, "https://api.hubapi.com/crm/v4/objects/{{from_object_type}}/{{from_object_id}}/associations/{{to_object_type}}/{{to_object_id}}", c["url"])
	require.Empty(t, c["body"], "the v1 body must not be sent with DELETE")
	require.Contains(t, a.InputSchemaRaw, `"from_object_type"`)
	require.NotContains(t, a.InputSchemaRaw, `"definition_id"`)
	require.Contains(t, a.OutputSchemaRaw, "$.success", "HubSpot replies 204; the engine fills success: true")

	for _, key := range []string{"zoho-search-leads", "zoho-search-accounts", "zoho-search-deals", "zoho-search-contacts"} {
		c, _ = cfg(key)
		require.Equal(t, "{{page}}", sub(c, "query")["page"], key)
		require.Equal(t, "{{limit}}", sub(c, "query")["per_page"], key)
		p = sub(c, "pagination")
		require.Equal(t, "page", p["type"], key)
		require.Equal(t, float64(2000), p["max_count"], key)
		require.NotEmpty(t, p["dedup_key"], key)
	}

	for key, want := range map[string][2]string{
		"gohighlevel-search-contacts":      {"contact_id", "$.contacts[*].id"},
		"gohighlevel-search-opportunities": {"opportunity_id", "$.opportunities[*].id"},
	} {
		c, _ = cfg(key)
		require.Equal(t, "{{page}}", sub(c, "body")["page"], key)
		require.NotContains(t, sub(c, "body"), "searchAfter", key)
		p = sub(c, "pagination")
		require.Equal(t, "page", p["type"], key)
		require.Equal(t, want[0], p["dedup_key"], key)
		require.Equal(t, want[1], p["identity_path"], "%s: nested outputs (tags, custom fields) must not set the page length", key)
		require.NotContains(t, p, "next_value_path", key)
	}
}
