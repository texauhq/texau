package mcpbridge

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/mcpbridge/fakeapi"
)

// catalogAction builds an action as db/seeds/0005_action_registry.sql stores it.
func catalogAction(categories []string, labels any, inputs ...string) responses.ActionResponse {
	var params []any
	for _, in := range inputs {
		params = append(params, map[string]any{"name": in, "optional": false})
	}
	rawLabels, _ := json.Marshal(labels)
	rawInputs, _ := json.Marshal(params)
	return responses.ActionResponse{
		ID:                   "f7000000-0000-4000-8000-0000000000aa",
		IsActive:             true,
		Categories:           categories,
		ActionLabels:         rawLabels,
		InputParameterSchema: rawInputs,
	}
}

// The cases are real catalog rows (categories, actionLabels.type and .categories, input names).
func TestClassifyActionFromSeedCatalog(t *testing.T) {
	cases := []struct {
		name   string
		action responses.ActionResponse
		want   columnRisk
	}{
		{"texau-company-enricher", catalogAction([]string{"enrichment"}, map[string]any{"type": "Enrich Data", "categories": []any{"Enrichment", "Company"}}, "company_domain"), riskSafe},
		{"texau-enrich-profile", catalogAction([]string{"enrichment"}, map[string]any{"type": "Enrich Data", "categories": []any{"Enrichment", "Profile"}}, "profile_linkedin_url"), riskSafe},
		{"texau-normalize-phone", catalogAction([]string{"enrichment"}, map[string]any{"type": "Format Data", "categories": []any{"Utility", "Phone"}}, "phone_number", "country_code"), riskSafe},
		{"texau-web-scrape", catalogAction([]string{"enrichment"}, map[string]any{"type": "Enrich Data", "categories": []any{"Website", "Scraping"}}, "url"), riskSideEffect},
		{"texau-get-web-meta-tags", catalogAction([]string{"enrichment"}, map[string]any{"type": "Enrich Data", "categories": []any{"Website", "SEO", "Metadata"}}, "url"), riskSideEffect},
		{"texau-web-tech-stack", catalogAction([]string{"enrichment"}, map[string]any{"type": "Enrich Data", "categories": []any{"Company", "Website", "Enrichment"}}, "url"), riskSideEffect},
		{"texau-find-redirect", catalogAction([]string{"enrichment"}, map[string]any{"type": "Format Data", "categories": []any{"Utility", "URL"}}, "link"), riskSideEffect},
		{"texau-post-details (url input only)", catalogAction([]string{"enrichment"}, map[string]any{"type": "Extract Data", "categories": []any{"Enrichment", "LinkedIn", "Content"}}, "url"), riskSideEffect},
		{"google-maps-reviews start_url", catalogAction([]string{"enrichment"}, map[string]any{"type": "Extract Data", "categories": []any{"Enrichment", "Reviews"}}, "start_url"), riskSideEffect},
		{"hubspot-delete-contact", catalogAction([]string{"crm"}, map[string]any{"type": "CRM", "categories": []any{"CRM"}}, "contact_id"), riskSideEffect},
		{"lemlist-delete-or-unsubscribe-lead", catalogAction([]string{"crm"}, map[string]any{"type": "Delete Data", "categories": []any{"CRM"}}, "lead_id"), riskSideEffect},
		{"instantly-add-lead-to-campaign", catalogAction([]string{"integration"}, map[string]any{"type": "Outreach", "categories": []any{"Leads"}}, "campaign_id", "email"), riskSideEffect},
		{"crm read in enrichment clothing", catalogAction([]string{"enrichment"}, map[string]any{"type": "Enrich Data", "categories": []any{"CRM"}}, "email"), riskSideEffect},
		{"no type (default deny)", catalogAction([]string{"enrichment"}, map[string]any{"categories": []any{"Enrichment"}}, "email"), riskSideEffect},
		{"unknown type (default deny)", catalogAction([]string{"enrichment"}, map[string]any{"type": "Send Data"}, "email"), riskSideEffect},
		{"no labels at all", catalogAction([]string{"enrichment"}, nil, "email"), riskSideEffect},
		{"double-encoded labels", catalogAction([]string{"enrichment"}, `{"type":"Enrich Data","categories":["Enrichment"]}`, "email"), riskSafe},
		{"unreadable labels", catalogAction([]string{"enrichment"}, `{not json`, "email"), riskSideEffect},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			v := classifyAction(tc.action)
			assert.Equal(t, tc.want, v.risk, v.reason)
			if tc.want != riskSafe {
				assert.NotEmpty(t, v.reason)
			}
		})
	}

	inactive := catalogAction([]string{"enrichment"}, map[string]any{"type": "Enrich Data"}, "email")
	inactive.IsActive = false
	assert.Equal(t, riskRefused, classifyAction(inactive).risk)
}

func TestColumnVerdicts(t *testing.T) {
	g := newColumnGuard(Config{}, nil, fakeapi.WorkspaceID)
	userAI := func(promptConfig any) responses.ColumnResponse {
		return responses.ColumnResponse{ID: "c1", ColumnType: "processor", ProcessorConfig: map[string]any{
			"prompt_id": "p1", "source": "user", "prompt_config": promptConfig,
		}}
	}
	cases := []struct {
		name string
		col  responses.ColumnResponse
		want columnRisk
	}{
		{"plain", responses.ColumnResponse{ColumnType: "static"}, riskSafe},
		{"formula", responses.ColumnResponse{ColumnType: "derived", DerivedConfig: map[string]any{"formula": "UPPER({{x}})"}}, riskSafe},
		{"http_endpoint", responses.ColumnResponse{ColumnType: "processor", ProcessorConfig: map[string]any{"http_endpoint": map[string]any{"url": "https://x.example"}}}, riskRefused},
		{"outgoing webhook", responses.ColumnResponse{ColumnType: "out", OutConfig: map[string]any{"type": "OUTGOING"}}, riskRefused},
		{"webhook config id", responses.ColumnResponse{ColumnType: "out", WebhookConfigID: strPtr("wh_1")}, riskRefused},
		{"hidden system config", responses.ColumnResponse{ColumnType: "processor", ProcessorConfig: map[string]any{"source": "system"}}, riskHidden},
		{"unknown processor", responses.ColumnResponse{ColumnType: "processor"}, riskRefused},
		{"unparseable string run_settings", responses.ColumnResponse{ColumnType: "derived", DerivedConfig: map[string]any{"run_settings": "{auto_trigger:"}}, riskRefused},
		{"run_settings neither map nor string", responses.ColumnResponse{ColumnType: "derived", DerivedConfig: map[string]any{"run_settings": 7.0}}, riskRefused},
		{"user AI, web search off", userAI(map[string]any{"use_web_search": false}), riskSafe},
		{"user AI, web search on", userAI(map[string]any{"use_web_search": true}), riskSideEffect},
		{"user AI, prompt config as JSON string with web search", userAI(`{"use_web_search":true}`), riskSideEffect},
		{"user AI, prompt config unparseable", userAI(`{nope`), riskRefused},
		{"user AI, tools on", userAI(map[string]any{"tools": []any{map[string]any{"type": "web_search"}}}), riskSideEffect},
		{"system AI, settings hidden", responses.ColumnResponse{ColumnType: "processor", ProcessorConfig: map[string]any{"source": "system", "promptId": "p1"}}, riskHidden},
		{"unknown column type", responses.ColumnResponse{ColumnType: "magic"}, riskRefused},
		{"out without action", responses.ColumnResponse{ColumnType: "out", OutConfig: map[string]any{"type": "CSV"}}, riskRefused},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			v, err := g.column(t.Context(), tc.col)
			require.NoError(t, err)
			assert.Equal(t, tc.want, v.risk, v.reason)
		})
	}
}

func strPtr(s string) *string { return &s }

func TestSideEffectOptInNeverPermitsRefusedColumns(t *testing.T) {
	strict := newColumnGuard(Config{}, nil, "")
	open := newColumnGuard(Config{AllowSideEffectActions: true}, nil, "")
	side := verdict{riskSideEffect, "x"}
	refused := verdict{riskRefused, "x"}
	assert.False(t, strict.permits(side))
	assert.True(t, open.permits(side))
	assert.False(t, open.permits(refused))
	assert.True(t, strict.permits(safeVerdict))
}

// Reviewer scenario M1 (TestReviewRunSettingsString): run_settings stored as a JSON string, as a
// template, Copilot or import may store it. The backend's normalizeConfigMap parses it.
func TestRunSettingsAsJSONString(t *testing.T) {
	trigger := responses.ColumnResponse{
		ID: "a1000000-0000-4000-8000-0000000000b1", ColumnType: "derived", ColumnOrder: 2,
		DerivedConfig: map[string]any{
			"formula":      "UPPER({{x}})",
			"run_settings": `{"auto_trigger":true,"depends_on":["a1000000-0000-4000-8000-0000000000b0"]}`,
		},
	}
	input := responses.ColumnResponse{ID: "a1000000-0000-4000-8000-0000000000b0", ColumnType: "static", ColumnOrder: 1}
	target, ok := autoTriggerTarget([]responses.ColumnResponse{input, trigger}, input.ID)
	require.True(t, ok, "a string run_settings with auto_trigger true must be seen")
	assert.Equal(t, trigger.ID, target.ID)
	assert.True(t, columnAutoTriggers(trigger))
	assert.True(t, columnAutoRuns(trigger))
}
