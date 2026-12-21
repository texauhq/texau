package processor

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines"
)

func TestGuardSequencerPayload_RejectsUnresolvedVarsAndConvertsNewlines(t *testing.T) {
	// Unresolved {{var}} must fail fast.
	err := GuardSequencerPayload("smartlead", map[string]interface{}{
		"subject": "Quick question",
		"body":    "Hi {{first_name}},\nChecking in.",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unresolved")

	// Resolved newlines in HTML body convert to <br>.
	payload := map[string]interface{}{
		"subject": "Quick question",
		"body":    "Hi Alice,\nLine 2\nLine 3",
	}
	err = GuardSequencerPayload("instantly", payload)
	require.NoError(t, err)
	assert.Equal(t, "Hi Alice,<br>Line 2<br>Line 3", payload["body"])
}

func TestNormalizeCRMZeroMatchEnvelope_NeverReturnsNull(t *testing.T) {
	norm := NormalizeCRMZeroMatchEnvelope("hubspot", "hubspot-search-contacts", nil)
	m, ok := norm.(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, []interface{}{}, m["results"])
	assert.Equal(t, []interface{}{}, m["records"])
	assert.Equal(t, 0, m["total"])
	assert.Equal(t, false, m["matched"])

	normNull := NormalizeCRMZeroMatchEnvelope("salesforce", "salesforce-query", map[string]interface{}{"records": nil, "totalSize": 0})
	m2 := normNull.(map[string]interface{})
	assert.Equal(t, []interface{}{}, m2["records"])
}

func TestCheckSalesforceQuotaBreaker_TripsAt90Percent(t *testing.T) {
	hOK := http.Header{"Sforce-Limit-Info": []string{"api-usage=85000/100000"}}
	require.NoError(t, CheckSalesforceQuotaBreaker(hOK, nil))

	hTrip := http.Header{"Sforce-Limit-Info": []string{"api-usage=90000/100000"}}
	err := CheckSalesforceQuotaBreaker(hTrip, nil)
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrSalesforceQuotaBreaker))

	TripSalesforceQuotaBreaker(context.Background(), nil, "ws-sf-test", 0)
	assert.True(t, IsSalesforceQuotaBreakerTripped(context.Background(), nil, "ws-sf-test"))
	sfQuotaBreakerMem.Delete("ws-sf-test")
}

func TestNormalizeCRMZeroMatchEnvelope_LookupVsWrite(t *testing.T) {
	// Write action should not be altered
	assert.Nil(t, NormalizeCRMZeroMatchEnvelope("hubspot", "hubspot_create_contact", nil))

	// Lookup action with nil or empty results gets normalized
	res := NormalizeCRMZeroMatchEnvelope("hubspot", "hubspot_search_contacts", map[string]any{"results": []any{}})
	m, ok := res.(map[string]any)
	require.True(t, ok)
	assert.Equal(t, false, m["foundAtLeastOne"])
	assert.Equal(t, false, m["matched"])

	// Seeded PackageKey canonicalization
	assert.Equal(t, "smartlead", canonicalProviderKey("SmartleadPackage"))
	assert.Equal(t, "hubspot", canonicalProviderKey("HubspotPackage"))
	assert.Equal(t, "attio", canonicalProviderKey("attio-package"))
	assert.Equal(t, "pipedrive", canonicalProviderKey("PipedrivePackage"))
	body := map[string]any{"body": "Line 1\nLine 2"}
	require.NoError(t, GuardSequencerPayload("SmartleadPackage", body))
	assert.Equal(t, "Line 1<br>Line 2", body["body"])

	// Attio & Pipedrive lookup parity even when provider arg is empty
	attioZero := NormalizeCRMZeroMatchEnvelope("", "attio-query-records", map[string]any{"data": nil})
	attioMap, ok := attioZero.(map[string]any)
	require.True(t, ok)
	assert.Equal(t, []any{}, attioMap["data"])
	assert.Equal(t, false, attioMap["matched"])

	pipedriveZero := NormalizeCRMZeroMatchEnvelope("", "pipedrive-search-persons", nil)
	pdMap, ok := pipedriveZero.(map[string]any)
	require.True(t, ok)
	assert.Equal(t, []any{}, pdMap["results"])
	assert.Equal(t, false, pdMap["foundAtLeastOne"])

	// Pipedrive v2 nested data.items envelope
	pdV2 := NormalizeCRMZeroMatchEnvelope("pipedrive", "pipedrive-search-persons", map[string]any{
		"data": map[string]any{"items": nil},
	})
	pdV2Map := pdV2.(map[string]any)
	assert.Equal(t, []any{}, pdV2Map["data"].(map[string]any)["items"])
	assert.Equal(t, false, pdV2Map["matched"])
	assert.Equal(t, false, pdV2Map["foundAtLeastOne"])
}

func TestCatalogReplay_QAMockProviderURL(t *testing.T) {
	mockSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"replayed": true,
			"path":     r.URL.Path,
		})
	}))
	defer mockSrv.Close()

	cfg := &entities.Config{
		AppEnv:            "test",
		QAMockProviderURL: mockSrv.URL,
	}
	client := engines.NewCatalogHTTPClient(0, cfg)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://api.hubapi.com/crm/v3/objects/contacts?limit=1", nil)
	require.NoError(t, err)

	resp, err := client.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()

	var decoded map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&decoded))
	assert.Equal(t, true, decoded["replayed"])
	assert.Equal(t, "/api.hubapi.com/crm/v3/objects/contacts", decoded["path"])
	_ = clients.NewLogger(&entities.Config{LogLevel: "error"})
}
