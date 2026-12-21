package mcpbridge

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/mcpbridge/fakeapi"
)

func TestWhoamiReportsUserWorkspaceAndCaps(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{}, false, fakeapi.WorkspaceID)
	res := roundTrip(t, h.ok(t, "whoami", map[string]any{}))

	user := res["user"].(map[string]any)
	assert.Equal(t, fakeapi.UserID, user["id"])
	assert.Equal(t, fakeapi.UserFirstName+" "+fakeapi.UserLastName, user["name"])
	assert.Equal(t, fakeapi.Email, user["email"])

	ws := res["workspace"].(map[string]any)
	assert.Equal(t, fakeapi.WorkspaceID, ws["id"])
	// The workspace name is set by any member: it is under data, with the notice (M3).
	assert.NotContains(t, ws, "name")
	assert.Equal(t, UntrustedNotice, res["notice"])
	assert.Equal(t, fakeapi.WorkspaceName, res["data"].(map[string]any)["workspaceName"])
	assert.Equal(t, "OWNER", ws["role"])
	plan := ws["plan"].(map[string]any)
	assert.Equal(t, "self_host_plan", plan["key"])
	assert.Equal(t, "Self-host", plan["name"])

	assert.Equal(t, "127.0.0.1", res["apiHost"])
	assert.Equal(t, false, res["writesEnabled"])
	assert.Equal(t, float64(50), res["maxCreditsPerRun"])
	assert.Equal(t, float64(100), res["maxRowsPerRun"])
}

func TestWhoamiWithoutWorkspaceStillAnswers(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{}, true, "")
	res := roundTrip(t, h.ok(t, "whoami", map[string]any{}))
	assert.Nil(t, res["workspace"])
	assert.Contains(t, res["hint"], "list_workspaces")
	assert.Equal(t, true, res["writesEnabled"])
	assert.Equal(t, fakeapi.UserID, res["user"].(map[string]any)["id"])
}

// M5: whoami reads GET /workspaces first and sends X-Workspace-Id on GET /users/me (which
// creates a default workspace for an account with none, so it is not called then).
// N4: whoami says which opt-ins are on and which folder import_rows reads, so a person can ask
// the agent what is enabled.
func TestWhoamiReportsOptIns(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{}, false, fakeapi.WorkspaceID, noImportDir)
	res := roundTrip(t, h.ok(t, "whoami", map[string]any{}))
	assert.Equal(t, map[string]any{"writes": false, "sideEffectActions": false, "autoRun": false, "insecureHttp": false}, res["optIns"])
	assert.Nil(t, res["importDir"])

	on := newFakeHarness(t, fakeapi.Options{}, true, fakeapi.WorkspaceID, allowSideEffects, allowAutoRun,
		func(c *Config) { c.AllowInsecureHTTP = true })
	res = roundTrip(t, on.ok(t, "whoami", map[string]any{}))
	assert.Equal(t, map[string]any{"writes": true, "sideEffectActions": true, "autoRun": true, "insecureHttp": true}, res["optIns"])
	// m9: only the folder's own name, not the full path.
	assert.Equal(t, filepath.Base(testImportDir(t)), res["importDir"])
}

func TestWhoamiReadsWorkspacesFirst(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{}, true, "")
	h.ok(t, "whoami", map[string]any{})
	assert.Equal(t, []string{fakeapi.WorkspaceID}, h.fake.MeCalls(), "the first workspace goes in the header")

	none := newFakeHarness(t, fakeapi.Options{NoWorkspaces: true}, true, "")
	res := roundTrip(t, none.ok(t, "whoami", map[string]any{}))
	assert.Empty(t, none.fake.MeCalls(), "no GET /users/me for an account with no workspace")
	assert.Nil(t, res["workspace"])
	assert.Nil(t, res["user"])
	assert.Contains(t, res["hint"], "no workspace")
}

func TestWhoamiUnknownWorkspace(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{}, false, fakeapi.WorkspaceID)
	h.fails(t, "whoami", map[string]any{"workspace_id": "00000000-0000-4000-8000-000000000000"}, "not_found")
}

func TestGetCreditBalanceInCredits(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{}, false, fakeapi.WorkspaceID)
	res := roundTrip(t, h.ok(t, "get_credit_balance", map[string]any{}))
	assert.Equal(t, true, res["metered"])
	assert.Equal(t, "credits", res["unit"])
	assert.Equal(t, fakeapi.AvailableCredits, res["available"])
	assert.Equal(t, float64(200), res["total"])
	assert.Equal(t, float64(57.5), res["used"])
	assert.Equal(t, float64(92.5), res["recurring"].(map[string]any)["available"])
	assert.Equal(t, float64(50), res["addon"].(map[string]any)["available"])
}

func TestListIntegrationsLeaksNoSecret(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{}, false, fakeapi.WorkspaceID)
	res, code, wire := h.call(t, "list_integrations", map[string]any{})
	require.Empty(t, code, wire)
	assert.NotContains(t, wire, fakeapi.PlantedSecret)
	assert.NotContains(t, wire, "apiKey")
	assert.NotContains(t, wire, "accessToken")
	assert.NotContains(t, wire, "billing@acme-data.example")

	got := roundTrip(t, res)
	assert.Equal(t, UntrustedNotice, got["notice"], "integration names are user text (M3)")
	items := got["data"].([]any)
	require.Len(t, items, 1)
	item := items[0].(map[string]any)
	assert.Equal(t, fakeapi.IntegrationID, item["id"])
	assert.Equal(t, "Acme Data", item["provider"])
	assert.Equal(t, "AcmeDataPackage", item["providerKey"])
	assert.Equal(t, "Team key", item["name"])
	assert.Equal(t, "api_key", item["authType"])
	assert.Equal(t, "verified", item["status"])
	assert.Equal(t, true, item["active"])
}

func TestListActionsSearchAndPaging(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{}, false, fakeapi.WorkspaceID)

	res, code, wire := h.call(t, "list_actions", map[string]any{"query": "email"})
	require.Empty(t, code, wire)
	assert.NotContains(t, wire, fakeapi.PlantedSecret, "action configs and package auth must not be copied")
	got := roundTrip(t, res)
	assert.Equal(t, UntrustedNotice, got["notice"])
	actions := got["data"].([]any)
	require.Len(t, actions, 1)
	a := actions[0].(map[string]any)
	assert.Equal(t, fakeapi.ActionEmailFinder, a["id"])
	assert.Equal(t, "Email Finder (Acme)", a["name"])
	assert.Equal(t, "Acme Data", a["provider"])
	assert.Equal(t, float64(2), a["creditsPerRow"])
	assert.Equal(t, true, a["requiresApiKey"])
	assert.Nil(t, got["nextOffset"])

	// The list leaves out inputs and outputs (as the real GET /actions does); action_id gives them.
	one := roundTrip(t, h.ok(t, "list_actions", map[string]any{"action_id": fakeapi.ActionEmailFinder}))
	a = one["data"].([]any)[0].(map[string]any)
	assert.Equal(t, "acme-email-finder", a["key"])
	inputs := a["inputs"].([]any)
	require.Len(t, inputs, 2)
	assert.Equal(t, "full_name", inputs[0].(map[string]any)["name"])
	assert.Equal(t, true, inputs[0].(map[string]any)["required"])
	assert.Equal(t, false, inputs[0].(map[string]any)["acceptsValue"], "full_name is read as a column id")
	assert.Equal(t, true, inputs[1].(map[string]any)["acceptsValue"], "company_domain is a direct input")
	outputs := a["outputs"].([]any)
	require.Len(t, outputs, 1)
	assert.Equal(t, "email", outputs[0].(map[string]any)["name"])

	page := roundTrip(t, h.ok(t, "list_actions", map[string]any{"limit": 1}))
	require.Len(t, page["data"], 1)
	assert.Equal(t, float64(1), page["nextOffset"])
	// Active single-result actions only: the inactive and the lead-search seeds are filtered out.
	assert.Equal(t, float64(4), page["total"])
	next := roundTrip(t, h.ok(t, "list_actions", map[string]any{"limit": 1, "offset": 3}))
	require.Len(t, next["data"], 1)
	assert.NotEqual(t, page["data"].([]any)[0].(map[string]any)["id"], next["data"].([]any)[0].(map[string]any)["id"])
	assert.Nil(t, next["nextOffset"])
}

func TestListActionsAIModels(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{}, false, fakeapi.WorkspaceID)
	res := roundTrip(t, h.ok(t, "list_actions", map[string]any{"catalog": "ai_models"}))
	models := res["data"].([]any)
	require.Len(t, models, 1)
	m := models[0].(map[string]any)
	assert.Equal(t, fakeapi.ModelID, m["id"])
	assert.Equal(t, "openai", m["provider"])
	assert.Equal(t, 0.5, m["creditsPerRow"])
}

func TestListActionsRejectsBadArgs(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{}, false, fakeapi.WorkspaceID)
	h.fails(t, "list_actions", map[string]any{"limit": 0}, "invalid_arguments")
	h.fails(t, "list_actions", map[string]any{"catalog": "nope"}, "invalid_arguments")
	h.fails(t, "list_actions", map[string]any{"query": string(make([]byte, 300))}, "invalid_arguments")
}

func TestListTemplatesTableAndWaterfall(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{}, false, fakeapi.WorkspaceID)
	res := roundTrip(t, h.ok(t, "list_templates", map[string]any{}))
	assert.Equal(t, UntrustedNotice, res["notice"])
	items := res["data"].([]any)
	require.Len(t, items, 2)
	assert.Equal(t, fakeapi.TemplateID, items[0].(map[string]any)["id"])
	assert.Equal(t, "Lead list", items[0].(map[string]any)["name"])

	search := roundTrip(t, h.ok(t, "list_templates", map[string]any{"query": "webhook"}))
	require.Len(t, search["data"], 1)

	wf := roundTrip(t, h.ok(t, "list_templates", map[string]any{"kind": "waterfall"}))
	wfItems := wf["data"].([]any)
	require.Len(t, wfItems, 1)
	w := wfItems[0].(map[string]any)
	assert.Equal(t, fakeapi.WaterfallTemplateID, w["id"])
	assert.Equal(t, []any{
		map[string]any{"name": "full_name", "required": true},
		map[string]any{"name": "company_domain", "required": true},
	}, w["inputs"])
	assert.Equal(t, float64(2), w["providerCount"])
}

func TestCreditBalanceUnmetered(t *testing.T) {
	opts := fakeapi.Options{Unmetered: true}
	h := newFakeHarness(t, opts, false, fakeapi.WorkspaceID)
	res := roundTrip(t, h.ok(t, "get_credit_balance", map[string]any{}))
	assert.Equal(t, false, res["metered"])
	assert.NotContains(t, res, "available")
	assert.Equal(t, roundTrip(t, h.ok(t, "whoami", map[string]any{}))["sessionBudget"], res["sessionBudget"])
	h.fails(t, "get_credit_balance", map[string]any{"workspace_id": "00000000-0000-4000-8000-000000000000"}, "forbidden")
	tok, _ := tokenHarness(t, opts, []string{"tables:read"}, false, "")
	tok.ok(t, "get_credit_balance", map[string]any{})
	tok.fake.RevokeAPIToken(tok.token)
	tok.fails(t, "get_credit_balance", map[string]any{}, "api_token_invalid")
}

func TestCreditBalanceMeteredErrors(t *testing.T) {
	for status, code := range map[int]string{401: "token_expired", 403: "forbidden", 404: "not_found"} {
		h := newFakeHarness(t, fakeapi.Options{FailRequest: func(_, path string) int {
			if path == "/api/v1/billing/credits/current/"+fakeapi.WorkspaceID {
				return status
			}
			return 0
		}}, false, fakeapi.WorkspaceID)
		h.fails(t, "get_credit_balance", map[string]any{}, code)
	}
}
