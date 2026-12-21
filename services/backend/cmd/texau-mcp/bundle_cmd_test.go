package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/mcpbridge"
)

func sampleValidBundleJSON() []byte {
	raw, _ := json.MarshalIndent(map[string]any{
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
	}, "", "  ")
	return raw
}

func TestBundleCLIValidate(t *testing.T) {
	dir := t.TempDir()
	validPath := filepath.Join(dir, "valid.json")
	invalidPath := filepath.Join(dir, "invalid.json")
	require.NoError(t, os.WriteFile(validPath, sampleValidBundleJSON(), 0o600))
	require.NoError(t, os.WriteFile(invalidPath, []byte(`{"format":"bad","version":2}`), 0o600))

	var stdout, stderr bytes.Buffer
	code := runBundle([]string{"validate", validPath}, os.Getenv, &stdout, &stderr)
	assert.Equal(t, 0, code, "stderr: %s", stderr.String())
	var out map[string]any
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &out))
	assert.Equal(t, true, out["valid"])

	stdout.Reset()
	stderr.Reset()
	code = runBundle([]string{"validate", invalidPath}, os.Getenv, &stdout, &stderr)
	assert.NotEqual(t, 0, code)
	out = nil
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &out))
	assert.Equal(t, false, out["valid"])
	assert.NotEmpty(t, out["errors"])
}

func TestBundleCLIExportAndImport(t *testing.T) {
	var seenQueries []string
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenQueries = append(seenQueries, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/admin/bundles/export":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(sampleValidBundleJSON())
		case "/api/v1/admin/bundles/import":
			dryRun := r.URL.Query().Get("dryRun") == "true"
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"valid":         true,
				"dryRun":        dryRun,
				"outboundHosts": []string{"api.acme.example"},
				"items":         []map[string]any{{"kind": "package", "key": "acme-crm", "action": "create"}},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer api.Close()

	dir := t.TempDir()
	tokenPath := filepath.Join(dir, "token")
	require.NoError(t, (mcpbridge.TokenStore{Path: tokenPath}).Save("session-tok", api.URL+"/api/v1"))
	env := func(key string) string {
		switch key {
		case "TEXAU_API_URL":
			return api.URL + "/api/v1"
		case "TEXAU_MCP_TOKEN_FILE":
			return tokenPath
		default:
			return ""
		}
	}

	outPath := filepath.Join(dir, "exported.json")
	var stdout, stderr bytes.Buffer
	code := runBundle([]string{"export", "--package", "acme-crm", "--out", outPath}, env, &stdout, &stderr)
	assert.Equal(t, 0, code, "stderr: %s", stderr.String())
	exported, err := os.ReadFile(outPath)
	require.NoError(t, err)
	assert.Contains(t, string(exported), "acme-crm")

	// Import defaults to dry-run.
	stdout.Reset()
	stderr.Reset()
	code = runBundle([]string{"import", outPath}, env, &stdout, &stderr)
	assert.Equal(t, 0, code, "stderr: %s", stderr.String())
	var res map[string]any
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &res))
	assert.Equal(t, true, res["dryRun"])

	// Import with --apply sets dryRun=false.
	stdout.Reset()
	stderr.Reset()
	code = runBundle([]string{"import", outPath, "--apply", "--overwrite"}, env, &stdout, &stderr)
	assert.Equal(t, 0, code, "stderr: %s", stderr.String())
	res = nil
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &res))
	assert.Equal(t, false, res["dryRun"])

	require.Len(t, seenQueries, 3)
	assert.Equal(t, "GET /api/v1/admin/bundles/export?packageKey=acme-crm", seenQueries[0])
	assert.Contains(t, seenQueries[1], "dryRun=true")
	assert.Contains(t, seenQueries[2], "dryRun=false")
	assert.Contains(t, seenQueries[2], "overwrite=true")
}
