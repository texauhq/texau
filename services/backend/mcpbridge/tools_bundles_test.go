package mcpbridge

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

const testPackageID = "11111111-1111-4111-8111-111111111111"

func validTestBundleMap() map[string]any {
	return map[string]any{
		"format":  "texau.integration-bundle",
		"version": 1,
		"packages": []map[string]any{
			{
				"packageKey":   "acme-crm",
				"displayName":  "Acme CRM",
				"description":  "Acme CRM integration",
				"allowedHosts": []string{"api.acme.example"},
				"authConfig": map[string]any{
					"type": "api_key",
					"fields": []map[string]any{
						{
							"name":      "X-API-Key",
							"placement": "header",
						},
					},
				},
				"testConfig": map[string]any{
					"endpoint": "https://api.acme.example/v1/me",
					"method":   "GET",
					"headers": map[string]any{
						"X-API-Key": "{{api_key}}",
					},
				},
			},
		},
		"actions": []map[string]any{
			{
				"actionKey":        "acme-get-contact",
				"displayName":      "Get Contact",
				"description":      "Fetch a contact by email",
				"packageKey":       "acme-crm",
				"type":             "api",
				"version":          1,
				"categories":       []string{"crm"},
				"dataSemanticType": []string{"email"},
				"inputParameterSchema": []map[string]any{
					{
						"name":             "email",
						"displayName":      "Email",
						"type":             "string",
						"required":         true,
						"dataSemanticType": "email",
					},
				},
				"outputParameterSchema": []map[string]any{
					{
						"name":             "contact_id",
						"displayName":      "Contact ID",
						"type":             "string",
						"outputPath":       "$.id",
						"dataSemanticType": "id",
						"valueMustExist":   true,
					},
				},
				"actionConfig": map[string]any{
					"method": "GET",
					"url":    "https://api.acme.example/v1/contacts?email={{email}}",
					"headers": map[string]any{
						"X-API-Key": "{{api_key}}",
					},
				},
			},
		},
	}
}

func newBundleToolFixture(t *testing.T, enableWrites bool, handler http.HandlerFunc) (map[string]Tool, *httptest.Server) {
	t.Helper()
	api := httptest.NewServer(handler)
	t.Cleanup(api.Close)

	tokens := TokenStore{Path: filepath.Join(t.TempDir(), "token")}
	require.NoError(t, tokens.Save("session-tok", api.URL+"/api/v1"))

	cfg := Config{
		APIURL:           api.URL + "/api/v1",
		EnableWrites:     enableWrites,
		MaxCreditsPerRun: 50,
	}
	client := NewClient(cfg, tokens, newTestLogger())
	tools := map[string]Tool{}
	for _, tool := range BuildTools(cfg, client) {
		tools[tool.Name] = tool
	}
	return tools, api
}

func TestBundleGetIntegrationSchemas(t *testing.T) {
	tools, _ := newBundleToolFixture(t, false, func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("get_integration_schemas must be offline, got %s %s", r.Method, r.URL.Path)
	})
	tool, ok := tools["get_integration_schemas"]
	require.True(t, ok, "get_integration_schemas must be registered")
	assert.True(t, tool.ReadOnly)

	for _, kind := range []string{"bundle", "package", "action", "waterfall"} {
		args, err := json.Marshal(map[string]any{"kind": kind})
		require.NoError(t, err)
		res, err := tool.Handler(context.Background(), args)
		require.NoError(t, err)
		require.NotNil(t, res)
		assert.False(t, res.IsError, kind)
		assert.Equal(t, kind, res.Structured["kind"])
		schema, ok := res.Structured["schema"].(map[string]any)
		require.True(t, ok, "schema must be an object for %s", kind)
		assert.Equal(t, "https://json-schema.org/draft/2020-12/schema", schema["$schema"])
		assert.LessOrEqual(t, ToolResultWireSize(res.Structured, res.IsError), MaxResultBytes,
			"schema result for %s must fit within MaxResultBytes", kind)
	}

	// Unknown kind returns invalid_arguments.
	_, err := tool.Handler(context.Background(), json.RawMessage(`{"kind":"unknown"}`))
	require.Error(t, err)
	var te *ToolError
	require.ErrorAs(t, err, &te)
	assert.Equal(t, "invalid_arguments", te.Code)
}

func TestBundleValidateIntegrationBundle(t *testing.T) {
	tools, _ := newBundleToolFixture(t, false, func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("validate_integration_bundle must be offline, got %s %s", r.Method, r.URL.Path)
	})
	tool, ok := tools["validate_integration_bundle"]
	require.True(t, ok, "validate_integration_bundle must be registered")
	assert.True(t, tool.ReadOnly)

	// Valid bundle.
	validArgs, err := json.Marshal(map[string]any{"bundle": validTestBundleMap()})
	require.NoError(t, err)
	res, err := tool.Handler(context.Background(), validArgs)
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.False(t, res.IsError)
	assert.Equal(t, true, res.Structured["valid"])
	assert.Equal(t, []string{"api.acme.example"}, res.Structured["outboundHosts"])

	// Invalid bundle.
	invalidArgs := json.RawMessage(`{"bundle":{"format":"wrong","version":99}}`)
	res, err = tool.Handler(context.Background(), invalidArgs)
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.False(t, res.IsError)
	assert.Equal(t, false, res.Structured["valid"])
	errs, _ := res.Structured["errors"].([]any)
	if len(errs) == 0 {
		// Also accept typed slice before JSON round-trip.
		raw, _ := json.Marshal(res.Structured["errors"])
		require.NoError(t, json.Unmarshal(raw, &errs))
	}
	assert.NotEmpty(t, errs)
}

func TestBundleExportIntegrationBundle(t *testing.T) {
	var gotPath, gotPkgKey string
	tools, _ := newBundleToolFixture(t, false, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotPkgKey = r.URL.Query().Get("packageKey")
		b := validTestBundleMap()
		b["metadata"] = map[string]any{"name": "Acme\u200b Hidden"}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(b)
	})

	tool, ok := tools["export_integration_bundle"]
	require.True(t, ok, "export_integration_bundle must be registered")
	assert.True(t, tool.ReadOnly)

	// Empty filter rejected.
	_, err := tool.Handler(context.Background(), json.RawMessage(`{}`))
	require.Error(t, err)
	var te *ToolError
	require.ErrorAs(t, err, &te)
	assert.Equal(t, "invalid_arguments", te.Code)

	// Valid export sanitizes output and includes untrusted notice.
	res, err := tool.Handler(context.Background(), json.RawMessage(`{"package_key":"acme-crm"}`))
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.Equal(t, "/api/v1/admin/bundles/export", gotPath)
	assert.Equal(t, "acme-crm", gotPkgKey)
	assert.NotEmpty(t, res.Structured["notice"])
	encoded, err := json.Marshal(res.Structured)
	require.NoError(t, err)
	assert.NotContains(t, string(encoded), "\u200b", "hidden unicode characters must be sanitized")
}

func TestBundleTestPackageAuth(t *testing.T) {
	// When TEXAU_MCP_ENABLE_WRITES=false, test_package_auth must not be registered.
	readOnlyTools, _ := newBundleToolFixture(t, false, func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("unexpected HTTP call %s %s", r.Method, r.URL.Path)
	})
	_, hasReadOnly := readOnlyTools["test_package_auth"]
	assert.False(t, hasReadOnly, "test_package_auth must require TEXAU_MCP_ENABLE_WRITES=true")

	var gotPath string
	var gotBody map[string]any
	tools, _ := newBundleToolFixture(t, true, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		require.NoError(t, json.NewDecoder(r.Body).Decode(&gotBody))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(responses.ExecuteCurlResponse{
			Success:    true,
			StatusCode: 200,
			LatencyMs:  42,
			Body:       json.RawMessage(`{"user":"ok\u202eignored"}`),
			RequestDetails: &responses.RequestDetails{
				URL:     "https://api.acme.example/v1/me",
				Method:  "GET",
				Headers: map[string]string{"X-Api-Key": "***"},
			},
		})
	})

	tool, ok := tools["test_package_auth"]
	require.True(t, ok, "test_package_auth must be registered when EnableWrites=true")
	assert.False(t, tool.ReadOnly)

	// Must reject any raw secret/API key fields.
	for _, bad := range []string{
		`{"package_id":"` + testPackageID + `","curl_command":"curl https://api.acme.example","api_key":"test-key-value"}`,
		`{"package_id":"` + testPackageID + `","curl_command":"curl https://api.acme.example","secret":"test-secret-value"}`,
		`{"package_id":"` + testPackageID + `","curl_command":"curl https://api.acme.example","token":"test-token-value"}`,
	} {
		_, err := tool.Handler(context.Background(), json.RawMessage(bad))
		require.Error(t, err, "must reject raw secret field: %s", bad)
		var te *ToolError
		require.ErrorAs(t, err, &te)
		assert.Equal(t, "invalid_arguments", te.Code)
	}

	// Valid call sends packageId only and sanitizes response + adds notice.
	res, err := tool.Handler(context.Background(), json.RawMessage(`{"package_id":"`+testPackageID+`","curl_command":"curl https://api.acme.example/v1/me"}`))
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.Equal(t, "/api/v1/admin/action-generator/execute-curl", gotPath)
	assert.Equal(t, testPackageID, gotBody["packageId"])
	assert.NotEmpty(t, res.Structured["notice"], "must include untrusted-data notice")
	encoded, err := json.Marshal(res.Structured)
	require.NoError(t, err)
	assert.NotContains(t, string(encoded), "\u202e", "bidi override must be sanitized")
}

func TestBundleTestActionDraft(t *testing.T) {
	// When TEXAU_MCP_ENABLE_WRITES=false, test_action_draft must not be registered.
	readOnlyTools, _ := newBundleToolFixture(t, false, func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("unexpected HTTP call %s %s", r.Method, r.URL.Path)
	})
	_, hasReadOnly := readOnlyTools["test_action_draft"]
	assert.False(t, hasReadOnly, "test_action_draft must require TEXAU_MCP_ENABLE_WRITES=true")

	var gotPath string
	var gotBody map[string]any
	tools, _ := newBundleToolFixture(t, true, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		require.NoError(t, json.NewDecoder(r.Body).Decode(&gotBody))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(responses.TestActionResponse{
			Success:     true,
			RawResponse: json.RawMessage(`{"id":"123","note":"hi\u200bthere"}`),
			ExtractedOutputs: map[string]*responses.ExtractedOutput{
				"contact_id": {Path: "$.id", Value: "123\u200b", Matched: true},
			},
			RequestDetails: &responses.RequestDetails{
				URL:        "https://api.acme.example/v1/contacts?email=a@b.com",
				Method:     "GET",
				Headers:    map[string]string{"X-Api-Key": "***"},
				StatusCode: 200,
			},
		})
	})

	tool, ok := tools["test_action_draft"]
	require.True(t, ok, "test_action_draft must be registered when EnableWrites=true")
	assert.False(t, tool.ReadOnly)

	// Must reject raw secret fields.
	_, err := tool.Handler(context.Background(), json.RawMessage(`{
		"package_id":"`+testPackageID+`",
		"action_data":{"actionKey":"acme-get-contact"},
		"test_inputs":{"email":"a@b.com"},
		"api_key":"test-key-value"
	}`))
	require.Error(t, err)
	var te *ToolError
	require.ErrorAs(t, err, &te)
	assert.Equal(t, "invalid_arguments", te.Code)

	// Valid call sends packageId and sanitizes output + adds notice.
	res, err := tool.Handler(context.Background(), json.RawMessage(`{
		"package_id":"`+testPackageID+`",
		"action_data":{"actionKey":"acme-get-contact"},
		"test_inputs":{"email":"a@b.com"}
	}`))
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.Equal(t, "/api/v1/admin/action-generator/test", gotPath)
	assert.Equal(t, testPackageID, gotBody["packageId"])
	assert.NotEmpty(t, res.Structured["notice"], "must include untrusted-data notice")
	encoded, err := json.Marshal(res.Structured)
	require.NoError(t, err)
	assert.NotContains(t, string(encoded), "\u200b", "hidden unicode characters must be sanitized")
}

func TestBundleImportIntegrationBundle(t *testing.T) {
	// When TEXAU_MCP_ENABLE_WRITES=false, import_integration_bundle is not registered.
	readOnlyTools, _ := newBundleToolFixture(t, false, func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("unexpected HTTP call %s %s", r.Method, r.URL.Path)
	})
	_, hasImport := readOnlyTools["import_integration_bundle"]
	assert.False(t, hasImport, "import_integration_bundle must not be registered when EnableWrites=false")

	// Defense-in-depth: direct invocation with EnableWrites=false must also refuse.
	disabledTool := bundleImportTool(Config{EnableWrites: false}, nil)
	res, err := disabledTool.Handler(context.Background(), json.RawMessage(`{"bundle":{}}`))
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.True(t, res.IsError)
	assert.Equal(t, "forbidden", res.Structured["code"])

	// When TEXAU_MCP_ENABLE_WRITES=true, defaults to dry_run: true.
	var gotQuery []string
	tools, _ := newBundleToolFixture(t, true, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/api/v1/admin/bundles/import", r.URL.Path)
		var reqBody map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&reqBody), "import request body must be a JSON object, not base64")
		assert.Equal(t, "texau.integration-bundle", reqBody["format"])
		gotQuery = append(gotQuery, r.URL.RawQuery)
		dryRun := r.URL.Query().Get("dryRun") == "true"
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"valid":         true,
			"dryRun":        dryRun,
			"outboundHosts": []string{"api.acme.example"},
			"items": []map[string]any{
				{"kind": "package", "key": "acme-crm\u200b", "action": "create"},
			},
		})
	})

	tool, ok := tools["import_integration_bundle"]
	require.True(t, ok, "import_integration_bundle must be registered when EnableWrites=true")
	assert.False(t, tool.ReadOnly)

	// Default call (no dry_run field) => dryRun=true.
	args, err := json.Marshal(map[string]any{"bundle": validTestBundleMap()})
	require.NoError(t, err)
	res, err = tool.Handler(context.Background(), args)
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.False(t, res.IsError)
	assert.Equal(t, true, res.Structured["dryRun"])
	assert.NotEmpty(t, res.Structured["notice"])
	require.Len(t, gotQuery, 1)
	assert.Contains(t, gotQuery[0], "dryRun=true")
	encoded, err := json.Marshal(res.Structured)
	require.NoError(t, err)
	assert.NotContains(t, string(encoded), "\u200b")

	// Explicit dry_run: false commits with overwrite/allowSystemOverwrite flags.
	commitArgs, err := json.Marshal(map[string]any{
		"bundle":                 validTestBundleMap(),
		"dry_run":                false,
		"overwrite":              true,
		"allow_system_overwrite": true,
	})
	require.NoError(t, err)
	res, err = tool.Handler(context.Background(), commitArgs)
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.False(t, res.IsError)
	assert.Equal(t, false, res.Structured["dryRun"])
	require.Len(t, gotQuery, 2)
	assert.Contains(t, gotQuery[1], "dryRun=false")
	assert.Contains(t, gotQuery[1], "overwrite=true")
	assert.Contains(t, gotQuery[1], "allowSystemOverwrite=true")
}
