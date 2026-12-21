package services

import (
	"encoding/json"
	"testing"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

func TestClassifyActionForV2(t *testing.T) {
	testCases := []struct {
		name   string
		action *models.ActionRegistry
		pkg    *models.ActionPackage
		labels map[string]interface{}
		want   string
	}{
		{
			name:   "texau processor multi output routes to datasource",
			action: &models.ActionRegistry{},
			pkg: &models.ActionPackage{
				IsTexauProvided: true,
			},
			labels: map[string]interface{}{"isProcessorMultiOutput": true},
			want:   actionBucketDatasource,
		},
		{
			name:   "texau non multi output routes to processor",
			action: &models.ActionRegistry{},
			pkg: &models.ActionPackage{
				IsTexauProvided: true,
			},
			labels: map[string]interface{}{"isProcessorMultiOutput": false},
			want:   actionBucketProcessor,
		},
		{
			name: "non texau crm multiple outputs routes incoming",
			action: &models.ActionRegistry{
				Categories:             models.StringArray{"CRM"},
				OutputsMultipleResults: true,
			},
			pkg:    &models.ActionPackage{},
			labels: map[string]interface{}{},
			want:   actionBucketCRMIn,
		},
		{
			name: "non texau crm outgoing routes outgoing",
			action: &models.ActionRegistry{
				Categories:             models.StringArray{" crm "},
				OutputsMultipleResults: false,
			},
			pkg:    &models.ActionPackage{},
			labels: map[string]interface{}{"direction": " outbound "},
			want:   actionBucketCRMOut,
		},
		{
			name: "non texau crm missing direction is skipped",
			action: &models.ActionRegistry{
				Categories:             models.StringArray{"crm"},
				OutputsMultipleResults: false,
			},
			pkg:    &models.ActionPackage{},
			labels: map[string]interface{}{},
			want:   "",
		},
		{
			name: "non crm action is skipped",
			action: &models.ActionRegistry{
				Categories:             models.StringArray{"email"},
				OutputsMultipleResults: true,
			},
			pkg:    &models.ActionPackage{},
			labels: map[string]interface{}{"direction": "outgoing"},
			want:   "",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := classifyActionForV2(tc.action, tc.pkg, tc.labels)
			if got != tc.want {
				t.Fatalf("classifyActionForV2() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestNormalizeActionLabels(t *testing.T) {
	testCases := []struct {
		name string
		raw  models.JSONBRaw
		want map[string]interface{}
	}{
		{
			name: "json object",
			raw:  models.JSONBRaw(`{"direction":"outgoing","isProcessorMultiOutput":true}`),
			want: map[string]interface{}{"direction": "outgoing", "isProcessorMultiOutput": true},
		},
		{
			name: "json string containing object",
			raw:  models.JSONBRaw(`"{\"direction\":\"outbound\"}"`),
			want: map[string]interface{}{"direction": "outbound"},
		},
		{
			name: "malformed falls back empty",
			raw:  models.JSONBRaw(`"not-json"`),
			want: map[string]interface{}{},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := normalizeActionLabels(tc.raw)
			if len(got) != len(tc.want) {
				t.Fatalf("normalizeActionLabels() len = %d, want %d", len(got), len(tc.want))
			}
			for key, wantValue := range tc.want {
				if got[key] != wantValue {
					t.Fatalf("normalizeActionLabels()[%q] = %#v, want %#v", key, got[key], wantValue)
				}
			}
		})
	}
}

func TestBuildActionV2Document(t *testing.T) {
	description := "Human description"
	ragDescription := "Searchable rag description"
	packageID := "pkg-id"
	iconURL := "https://cdn.example/icon.png"

	action := &models.ActionRegistry{
		ID:                     "action-id",
		ActionKey:              "test-action",
		DisplayName:            "Test Action",
		Description:            &description,
		RagDescription:         &ragDescription,
		PackageID:              &packageID,
		Categories:             models.StringArray{"crm"},
		IsPublic:               true,
		IsActive:               true,
		OutputsMultipleResults: false,
		InputParameterSchema: models.JSONBRaw(`[
			{"name":"company","optional":false,"dataSemanticType":"company"},
			{"name":"website","optional":true,"dataSemanticType":"domain"}
		]`),
		OutputParameterSchema: models.JSONBRaw(`[
			{"name":"email","dataSemanticType":"email"},
			{"name":"name","dataSemanticType":"person_name"}
		]`),
		PricingConfig: models.JSONBRaw(`{"credits":{"basic":2}}`),
	}

	pkg := &models.ActionPackage{
		PackageKey:      "hubspot",
		DisplayName:     "HubSpot",
		IsTexauProvided: false,
		IconURL:         &iconURL,
	}

	labels := map[string]interface{}{"direction": "outgoing"}

	text, payload, err := buildActionV2Document(action, pkg, labels)
	if err != nil {
		t.Fatalf("buildActionV2Document() error = %v", err)
	}

	wantText := "Test Action. Searchable rag description. Outputs: email, name. Inputs: company, website."
	if text != wantText {
		t.Fatalf("buildActionV2Document() text = %q, want %q", text, wantText)
	}

	if payload["action_id"] != "action-id" {
		t.Fatalf("payload[action_id] = %#v", payload["action_id"])
	}
	if payload["package_key"] != "hubspot" {
		t.Fatalf("payload[package_key] = %#v", payload["package_key"])
	}

	requiresInputs, ok := payload["requires_inputs"].([]map[string]string)
	if !ok {
		t.Fatalf("payload[requires_inputs] has unexpected type %T", payload["requires_inputs"])
	}
	if len(requiresInputs) != 1 || requiresInputs[0]["id"] != "company" {
		t.Fatalf("payload[requires_inputs] = %#v", requiresInputs)
	}

	providesOutputs, ok := payload["provides_outputs"].([]map[string]string)
	if !ok {
		t.Fatalf("payload[provides_outputs] has unexpected type %T", payload["provides_outputs"])
	}
	if len(providesOutputs) != 2 || providesOutputs[0]["id"] != "email" {
		t.Fatalf("payload[provides_outputs] = %#v", providesOutputs)
	}

	pricingConfig, err := json.Marshal(payload["pricing_config"])
	if err != nil {
		t.Fatalf("marshal pricing_config: %v", err)
	}
	if string(pricingConfig) != `{"credits":{"basic":2}}` {
		t.Fatalf("payload[pricing_config] = %s", pricingConfig)
	}
}
