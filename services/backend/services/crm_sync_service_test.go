package services

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

func TestComputeSyncFieldHashCanonicalization(t *testing.T) {
	h1 := ComputeSyncFieldHash(map[string]interface{}{
		"phone": "  +15551234567  ",
		"email": "alice@example.com",
		"score": 42,
	})
	h2 := ComputeSyncFieldHash(map[string]interface{}{
		"email": "alice@example.com ",
		"score": "42",
		"phone": "+15551234567",
	})
	if h1 != h2 {
		t.Fatalf("expected canonical hashes to match, got %s vs %s", h1, h2)
	}
	if len(h1) != 64 {
		t.Fatalf("expected 64-char hex sha256 digest, got %d chars (%q)", len(h1), h1)
	}
}

func TestCRMSyncEchoLoopPrevention(t *testing.T) {
	// HubSpot normalizes outbound phone "(555) 123-4567" -> "+15551234567" in its batch response.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/crm/v3/objects/contacts/batch/upsert" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"status": "COMPLETE",
			"results": []map[string]interface{}{
				{
					"id": "hs-contact-101",
					"properties": map[string]interface{}{
						"email":            "alice@example.com",
						"phone":            "+15551234567", // Normalized by HubSpot!
						"hs_object_id":     "hs-contact-101",
						"lastmodifieddate": "2026-12-09T10:00:00Z",
					},
				},
			},
		})
	}))
	defer srv.Close()

	repo := NewInMemoryCRMSyncRepository()
	svc := NewCRMSyncService(repo, srv.URL, srv.Client())

	cfg, err := svc.CreateSyncConfig(context.Background(), &CRMSyncConfig{
		WorkspaceID:  "ws-1",
		TableID:      "tbl-1",
		ConnectionID: "conn-1",
		Provider:     CRMSyncProviderHubSpot,
		PortalID:     "998877",
		ObjectType:   CRMSyncObjectContacts,
		FieldMappings: map[string]string{
			"col_email": "email",
			"col_phone": "phone",
		},
		Direction:      CRMSyncDirectionBidirectional,
		ConflictPolicy: CRMSyncConflictLastWriteWins,
		Status:         CRMSyncStatusActive,
	})
	if err != nil {
		t.Fatalf("CreateSyncConfig failed: %v", err)
	}

	rawOutbound := map[string]interface{}{
		"email": "alice@example.com",
		"phone": "(555) 123-4567",
	}
	res, err := svc.PushBatchToHubSpot(context.Background(), cfg, "tok-secret", []CRMSyncRecord{
		{TableRowID: "row-1", Properties: rawOutbound},
	})
	if err != nil {
		t.Fatalf("PushBatchToHubSpot failed: %v", err)
	}
	if len(res.Synced) != 1 {
		t.Fatalf("expected 1 synced record, got %d", len(res.Synced))
	}

	rawOutboundHash := ComputeSyncFieldHash(rawOutbound)
	normalizedHash := ComputeSyncFieldHash(map[string]interface{}{
		"email": "alice@example.com",
		"phone": "+15551234567",
	})

	stored, err := repo.GetRecordMapByExternalID(context.Background(), cfg.ID, "hs-contact-101")
	if err != nil || stored == nil {
		t.Fatalf("expected stored record map, got rec=%v err=%v", stored, err)
	}
	if stored.LastSyncedHash == rawOutboundHash {
		t.Fatalf("AG2 violation: last_synced_hash was computed from raw outbound payload instead of HubSpot normalized response")
	}
	if stored.LastSyncedHash != normalizedHash {
		t.Fatalf("expected last_synced_hash=%s, got %s", normalizedHash, stored.LastSyncedHash)
	}

	// Inbound event echoing HubSpot's normalized value MUST be detected as echo and skipped.
	if !IsEchoUpdate(stored.LastSyncedHash, map[string]interface{}{
		"email": "alice@example.com",
		"phone": "+15551234567",
	}) {
		t.Fatalf("expected inbound normalized phone to be detected as echo")
	}

	// Genuine inbound edit in HubSpot MUST NOT be treated as an echo.
	if IsEchoUpdate(stored.LastSyncedHash, map[string]interface{}{
		"email": "alice@example.com",
		"phone": "+15559990000",
	}) {
		t.Fatalf("expected genuine inbound phone change NOT to be treated as echo")
	}
}

func TestVerifyHubSpotSignatureV3(t *testing.T) {
	const (
		secret = "hs-client-secret-test"
		method = "POST"
		uri    = "https://api.example.com/webhooks/hubspot"
	)
	body := []byte(`[{"eventId":1,"portalId":12345,"subscriptionType":"contact.propertyChange","objectId":101,"propertyName":"phone","propertyValue":"+15551234567"}]`)
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)

	sign := func(sec, m, u string, b []byte, ts string) string {
		mac := hmac.New(sha256.New, []byte(sec))
		mac.Write([]byte(m + u + string(b) + ts))
		return base64.StdEncoding.EncodeToString(mac.Sum(nil))
	}

	t.Run("valid signature within 5-minute window", func(t *testing.T) {
		ts := strconv.FormatInt(now.Add(-2*time.Minute).UnixMilli(), 10)
		sig := sign(secret, method, uri, body, ts)
		if err := VerifyHubSpotSignatureV3(secret, method, uri, body, ts, sig, now); err != nil {
			t.Fatalf("expected valid signature to pass, got %v", err)
		}
	})

	t.Run("tampered body rejected", func(t *testing.T) {
		ts := strconv.FormatInt(now.UnixMilli(), 10)
		sig := sign(secret, method, uri, body, ts)
		tampered := append([]byte(nil), body...)
		tampered[0] = ' '
		err := VerifyHubSpotSignatureV3(secret, method, uri, tampered, ts, sig, now)
		if !errors.Is(err, ErrHubSpotSignatureInvalid) {
			t.Fatalf("expected ErrHubSpotSignatureInvalid, got %v", err)
		}
	})

	t.Run("tampered signature rejected", func(t *testing.T) {
		ts := strconv.FormatInt(now.UnixMilli(), 10)
		err := VerifyHubSpotSignatureV3(secret, method, uri, body, ts, "aW52YWxpZA==", now)
		if !errors.Is(err, ErrHubSpotSignatureInvalid) {
			t.Fatalf("expected ErrHubSpotSignatureInvalid, got %v", err)
		}
	})

	t.Run("expired timestamp >5 minutes old rejected", func(t *testing.T) {
		ts := strconv.FormatInt(now.Add(-5*time.Minute-time.Second).UnixMilli(), 10)
		sig := sign(secret, method, uri, body, ts)
		err := VerifyHubSpotSignatureV3(secret, method, uri, body, ts, sig, now)
		if !errors.Is(err, ErrHubSpotTimestampExpired) {
			t.Fatalf("expected ErrHubSpotTimestampExpired, got %v", err)
		}
	})

	t.Run("future timestamp >5 minutes ahead rejected", func(t *testing.T) {
		ts := strconv.FormatInt(now.Add(5*time.Minute+time.Second).UnixMilli(), 10)
		sig := sign(secret, method, uri, body, ts)
		err := VerifyHubSpotSignatureV3(secret, method, uri, body, ts, sig, now)
		if !errors.Is(err, ErrHubSpotTimestampExpired) {
			t.Fatalf("expected ErrHubSpotTimestampExpired, got %v", err)
		}
	})

	t.Run("missing client secret rejected", func(t *testing.T) {
		ts := strconv.FormatInt(now.UnixMilli(), 10)
		err := VerifyHubSpotSignatureV3("", method, uri, body, ts, "sig", now)
		if !errors.Is(err, ErrHubSpotSecretUnavailable) {
			t.Fatalf("expected ErrHubSpotSecretUnavailable, got %v", err)
		}
	})
}

func TestCRMSyncContactsBatchChunkingAnd429Retry(t *testing.T) {
	var (
		mu         sync.Mutex
		chunkSizes []int
		callCount  int32
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/crm/v3/objects/contacts/batch/upsert" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		n := atomic.AddInt32(&callCount, 1)
		// Simulate 429 Too Many Requests on the 2nd HTTP call (first attempt of chunk 2).
		if n == 2 {
			w.Header().Set("Retry-After", "2")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"message":"rate limit"}`))
			return
		}

		var payload struct {
			Inputs []struct {
				ID         string                 `json:"id"`
				IDProperty string                 `json:"idProperty"`
				Properties map[string]interface{} `json:"properties"`
			} `json:"inputs"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode error: %v", err)
		}
		for _, inp := range payload.Inputs {
			if inp.IDProperty != "email" {
				t.Fatalf("expected idProperty=email, got %q", inp.IDProperty)
			}
		}

		mu.Lock()
		chunkSizes = append(chunkSizes, len(payload.Inputs))
		mu.Unlock()

		results := make([]map[string]interface{}, 0, len(payload.Inputs))
		for i, inp := range payload.Inputs {
			results = append(results, map[string]interface{}{
				"id":         fmt.Sprintf("hs-%d-%d", n, i),
				"properties": inp.Properties,
			})
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"status":  "COMPLETE",
			"results": results,
		})
	}))
	defer srv.Close()

	repo := NewInMemoryCRMSyncRepository()
	svc := NewCRMSyncService(repo, srv.URL, srv.Client())
	var slept []time.Duration
	svc.sleepFn = func(_ context.Context, d time.Duration) error {
		slept = append(slept, d)
		return nil
	}

	records := make([]CRMSyncRecord, 250)
	for i := 0; i < 250; i++ {
		records[i] = CRMSyncRecord{
			TableRowID: fmt.Sprintf("row-%d", i),
			Properties: map[string]interface{}{
				"email":     fmt.Sprintf("user%d@example.com", i),
				"firstname": fmt.Sprintf("User%d", i),
			},
		}
	}

	cfg := &CRMSyncConfig{
		ID:         "cfg-contacts",
		ObjectType: CRMSyncObjectContacts,
		FieldMappings: map[string]string{
			"c1": "email",
			"c2": "firstname",
		},
	}

	res, err := svc.PushBatchToHubSpot(context.Background(), cfg, "tok", records)
	if err != nil {
		t.Fatalf("PushBatchToHubSpot failed: %v", err)
	}
	if len(res.Synced) != 250 {
		t.Fatalf("expected 250 synced contacts, got %d", len(res.Synced))
	}
	if len(chunkSizes) != 3 || chunkSizes[0] != 100 || chunkSizes[1] != 100 || chunkSizes[2] != 50 {
		t.Fatalf("expected chunk sizes [100 100 50], got %v", chunkSizes)
	}
	if len(slept) != 1 || slept[0] != 2*time.Second {
		t.Fatalf("expected 1 retry sleep of 2s from Retry-After, got %v", slept)
	}
}

func TestCRMSyncCompaniesSearchThenCreateUpdate(t *testing.T) {
	var (
		calledPaths  []string
		updatedIDs   []string
		createdNames []string
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calledPaths = append(calledPaths, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")

		switch r.URL.Path {
		case "/crm/v3/objects/companies/search":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"results": []map[string]interface{}{
					{
						"id":         "comp-existing-1",
						"properties": map[string]interface{}{"domain": "acme.com"},
					},
				},
			})
		case "/crm/v3/objects/companies/batch/update":
			var body struct {
				Inputs []struct {
					ID         string                 `json:"id"`
					Properties map[string]interface{} `json:"properties"`
				} `json:"inputs"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			results := make([]map[string]interface{}, 0, len(body.Inputs))
			for _, inp := range body.Inputs {
				updatedIDs = append(updatedIDs, inp.ID)
				results = append(results, map[string]interface{}{
					"id":         inp.ID,
					"properties": inp.Properties,
				})
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"results": results})
		case "/crm/v3/objects/companies/batch/create":
			var body struct {
				Inputs []struct {
					Properties map[string]interface{} `json:"properties"`
				} `json:"inputs"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			results := make([]map[string]interface{}, 0, len(body.Inputs))
			for i, inp := range body.Inputs {
				createdNames = append(createdNames, fmt.Sprintf("%v", inp.Properties["name"]))
				results = append(results, map[string]interface{}{
					"id":         fmt.Sprintf("comp-new-%d", i+1),
					"properties": inp.Properties,
				})
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"results": results})
		default:
			t.Fatalf("unexpected companies endpoint (must never call batch/upsert): %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	svc := NewCRMSyncService(NewInMemoryCRMSyncRepository(), srv.URL, srv.Client())
	cfg := &CRMSyncConfig{
		ID:         "cfg-companies",
		ObjectType: CRMSyncObjectCompanies,
		FieldMappings: map[string]string{
			"c_domain": "domain",
			"c_name":   "name",
		},
	}

	res, err := svc.PushBatchToHubSpot(context.Background(), cfg, "tok", []CRMSyncRecord{
		{TableRowID: "row-acme", Properties: map[string]interface{}{"domain": "acme.com", "name": "Acme Corp"}},
		{TableRowID: "row-newco", Properties: map[string]interface{}{"domain": "newco.io", "name": "NewCo"}},
	})
	if err != nil {
		t.Fatalf("PushBatchToHubSpot companies failed: %v", err)
	}
	if len(res.Synced) != 2 {
		t.Fatalf("expected 2 synced companies, got %d", len(res.Synced))
	}
	if len(updatedIDs) != 1 || updatedIDs[0] != "comp-existing-1" {
		t.Fatalf("expected comp-existing-1 to be updated, got %v", updatedIDs)
	}
	if len(createdNames) != 1 || createdNames[0] != "NewCo" {
		t.Fatalf("expected NewCo to be created, got %v", createdNames)
	}
	if len(calledPaths) != 3 ||
		calledPaths[0] != "/crm/v3/objects/companies/search" ||
		calledPaths[1] != "/crm/v3/objects/companies/batch/update" ||
		calledPaths[2] != "/crm/v3/objects/companies/batch/create" {
		t.Fatalf("unexpected call sequence: %v", calledPaths)
	}
}

func TestCRMSyncDealsBatchCreateAndUpdate(t *testing.T) {
	var updatedIDs []string
	var createdCount int

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/crm/v3/objects/deals/batch/update":
			var body struct {
				Inputs []struct {
					ID         string                 `json:"id"`
					Properties map[string]interface{} `json:"properties"`
				} `json:"inputs"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			results := make([]map[string]interface{}, 0, len(body.Inputs))
			for _, inp := range body.Inputs {
				updatedIDs = append(updatedIDs, inp.ID)
				results = append(results, map[string]interface{}{
					"id":         inp.ID,
					"properties": inp.Properties,
				})
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"results": results})
		case "/crm/v3/objects/deals/batch/create":
			var body struct {
				Inputs []struct {
					Properties map[string]interface{} `json:"properties"`
				} `json:"inputs"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			createdCount += len(body.Inputs)
			results := make([]map[string]interface{}, 0, len(body.Inputs))
			for i, inp := range body.Inputs {
				results = append(results, map[string]interface{}{
					"id":         fmt.Sprintf("deal-created-%d", i+1),
					"properties": inp.Properties,
				})
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"results": results})
		default:
			t.Fatalf("unexpected deals path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	svc := NewCRMSyncService(NewInMemoryCRMSyncRepository(), srv.URL, srv.Client())
	cfg := &CRMSyncConfig{
		ID:         "cfg-deals",
		ObjectType: CRMSyncObjectDeals,
		FieldMappings: map[string]string{
			"c_name":   "dealname",
			"c_amount": "amount",
		},
	}

	res, err := svc.PushBatchToHubSpot(context.Background(), cfg, "tok", []CRMSyncRecord{
		{TableRowID: "row-1", ExternalRecordID: "deal-42", Properties: map[string]interface{}{"dealname": "Enterprise", "amount": "50000"}},
		{TableRowID: "row-2", Properties: map[string]interface{}{"dealname": "Starter", "amount": "5000"}},
	})
	if err != nil {
		t.Fatalf("PushBatchToHubSpot deals failed: %v", err)
	}
	if len(res.Synced) != 2 {
		t.Fatalf("expected 2 synced deals, got %d", len(res.Synced))
	}
	if len(updatedIDs) != 1 || updatedIDs[0] != "deal-42" {
		t.Fatalf("expected deal-42 updated, got %v", updatedIDs)
	}
	if createdCount != 1 {
		t.Fatalf("expected 1 deal created, got %d", createdCount)
	}
}

func TestCRMSyncDeletionUnlinksOnlyAndWebhookRouting(t *testing.T) {
	repo := NewInMemoryCRMSyncRepository()
	svc := NewCRMSyncService(repo, "http://127.0.0.1:0", nil)

	cfg, err := svc.CreateSyncConfig(context.Background(), &CRMSyncConfig{
		WorkspaceID:  "ws-1",
		TableID:      "tbl-1",
		ConnectionID: "conn-1",
		Provider:     CRMSyncProviderHubSpot,
		PortalID:     "777001",
		ObjectType:   CRMSyncObjectContacts,
		FieldMappings: map[string]string{
			"c_phone": "phone",
		},
	})
	if err != nil {
		t.Fatalf("CreateSyncConfig failed: %v", err)
	}

	// Pre-seed a synced record map whose hash matches phone="+15551234567".
	_ = repo.UpsertRecordMap(context.Background(), &CRMSyncRecordMap{
		SyncConfigID:     cfg.ID,
		TableRowID:       "row-1",
		ExternalRecordID: "101",
		LastSyncedHash:   ComputeSyncFieldHash(map[string]interface{}{"phone": "+15551234567"}),
		LastSyncOrigin:   CRMSyncOriginOutbound,
	})
	_ = repo.UpsertRecordMap(context.Background(), &CRMSyncRecordMap{
		SyncConfigID:     cfg.ID,
		TableRowID:       "row-2",
		ExternalRecordID: "202",
		LastSyncedHash:   ComputeSyncFieldHash(map[string]interface{}{"phone": "+15550000000"}),
		LastSyncOrigin:   CRMSyncOriginOutbound,
	})

	procRes, err := svc.ProcessHubSpotWebhookEvents(context.Background(), []HubSpotWebhookEvent{
		// Echo event -> skipped
		{EventID: 1, PortalID: 777001, SubscriptionType: "contact.propertyChange", ObjectID: 101, PropertyName: "phone", PropertyValue: "+15551234567"},
		// Deletion event -> unlinks record 202 in crm_sync_record_map only
		{EventID: 2, PortalID: 777001, SubscriptionType: "contact.deletion", ObjectID: 202},
		// Unknown portal -> unmatched
		{EventID: 3, PortalID: 999999, SubscriptionType: "contact.propertyChange", ObjectID: 303, PropertyName: "phone", PropertyValue: "+15551112222"},
	})
	if err != nil {
		t.Fatalf("ProcessHubSpotWebhookEvents failed: %v", err)
	}
	if procRes.SkippedEchoes != 1 || procRes.Unlinked != 1 || procRes.UnmatchedPortals != 1 {
		t.Fatalf("unexpected webhook process result: %+v", procRes)
	}

	// Verify record 202 was unlinked, while record 101 remains linked.
	rec202, _ := repo.GetRecordMapByExternalID(context.Background(), cfg.ID, "202")
	if rec202 != nil {
		t.Fatalf("expected record 202 to be unlinked from crm_sync_record_map")
	}
	rec101, _ := repo.GetRecordMapByExternalID(context.Background(), cfg.ID, "101")
	if rec101 == nil {
		t.Fatalf("expected record 101 to remain linked")
	}
}

func TestCRMSyncPollHubSpotChanges(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/crm/v3/objects/contacts/search" {
			t.Fatalf("unexpected poll path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"results": []map[string]interface{}{
				{
					"id": "101",
					"properties": map[string]interface{}{
						"email":            "alice@example.com",
						"phone":            "+15551234567",
						"lastmodifieddate": "2026-12-09T11:00:00Z",
					},
				},
				{
					"id": "102",
					"properties": map[string]interface{}{
						"email":            "bob@example.com",
						"phone":            "+15558889999",
						"lastmodifieddate": "2026-12-09T11:05:00Z",
					},
				},
			},
		})
	}))
	defer srv.Close()

	repo := NewInMemoryCRMSyncRepository()
	svc := NewCRMSyncService(repo, srv.URL, srv.Client())
	cfg := &CRMSyncConfig{
		ID:         "cfg-poll",
		ObjectType: CRMSyncObjectContacts,
		FieldMappings: map[string]string{
			"c1": "email",
			"c2": "phone",
		},
	}

	// Contact 101 was just pushed by TexAu -> should be skipped as echo.
	_ = repo.UpsertRecordMap(context.Background(), &CRMSyncRecordMap{
		SyncConfigID:     cfg.ID,
		TableRowID:       "row-1",
		ExternalRecordID: "101",
		LastSyncedHash: ComputeSyncFieldHash(map[string]interface{}{
			"email": "alice@example.com",
			"phone": "+15551234567",
		}),
		LastSyncOrigin: CRMSyncOriginOutbound,
	})

	pollRes, err := svc.PollHubSpotChanges(context.Background(), cfg, "tok", "2026-12-09T10:45:00Z")
	if err != nil {
		t.Fatalf("PollHubSpotChanges failed: %v", err)
	}
	if pollRes.SkippedEchoes != 1 {
		t.Fatalf("expected 1 skipped echo, got %d", pollRes.SkippedEchoes)
	}
	if len(pollRes.Changes) != 1 || pollRes.Changes[0].ID != "102" {
		t.Fatalf("expected only contact 102 in changes, got %+v", pollRes.Changes)
	}
	if pollRes.NextCursor != "2026-12-09T11:05:00Z" {
		t.Fatalf("expected NextCursor=2026-12-09T11:05:00Z, got %q", pollRes.NextCursor)
	}
}

func TestFetchHubSpotPortalID(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oauth/v1/access-tokens/valid-token":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"token":      "valid-token",
				"hub_id":     49123456,
				"hub_domain": "acme.hubspot.com",
			})
		case "/oauth/v1/access-tokens/missing-hub":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"token": "missing-hub",
			})
		default:
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	defer srv.Close()

	origBase := HubSpotAPIBaseURL
	HubSpotAPIBaseURL = srv.URL
	defer func() { HubSpotAPIBaseURL = origBase }()

	portalID, err := FetchHubSpotPortalID(context.Background(), "valid-token")
	if err != nil {
		t.Fatalf("FetchHubSpotPortalID failed: %v", err)
	}
	if portalID != "49123456" {
		t.Fatalf("expected portalID=49123456, got %q", portalID)
	}

	if _, err := FetchHubSpotPortalID(context.Background(), "bad-token"); err == nil {
		t.Fatalf("expected error on 401 response")
	}
	if _, err := FetchHubSpotPortalID(context.Background(), "missing-hub"); err == nil {
		t.Fatalf("expected error when hub_id is missing")
	}
}

type crmSyncOwnershipRepoStub struct {
	nopRepo
	tables      map[string]*models.TableInstance
	columns     map[string][]models.TableColumn
	connections map[string]*models.WorkspaceApiKey
	colLookupFn func(ctx context.Context, columnIDs []string, tableInstanceID string) ([]models.TableColumn, error)
}

func (r *crmSyncOwnershipRepoStub) GetTableByID(_ context.Context, id string, workspaceID string) (*models.TableInstance, error) {
	tbl, ok := r.tables[id]
	if !ok || tbl.WorkspaceID != workspaceID {
		return nil, errors.New("table not found")
	}
	return tbl, nil
}

func (r *crmSyncOwnershipRepoStub) GetColumnsByIDs(ctx context.Context, columnIDs []string, tableInstanceID string) ([]models.TableColumn, error) {
	if r.colLookupFn != nil {
		return r.colLookupFn(ctx, columnIDs, tableInstanceID)
	}
	want := make(map[string]bool, len(columnIDs))
	for _, id := range columnIDs {
		want[id] = true
	}
	var out []models.TableColumn
	for _, col := range r.columns[tableInstanceID] {
		if want[col.ID] {
			out = append(out, col)
		}
	}
	return out, nil
}

func (r *crmSyncOwnershipRepoStub) GetWorkspaceApiKeyByIDAndWorkspace(_ context.Context, id string, workspaceID string) (*models.WorkspaceApiKey, error) {
	conn, ok := r.connections[id]
	if !ok || conn.WorkspaceID == nil || *conn.WorkspaceID != workspaceID {
		return nil, errors.New("API key not found in workspace")
	}
	return conn, nil
}

func TestCRMSyncConfigOwnershipAndSpoofingPrevention(t *testing.T) {
	wsA := "ws-alpha"
	wsB := "ws-beta"

	repoStub := &crmSyncOwnershipRepoStub{
		tables: map[string]*models.TableInstance{
			"tbl-a": {ID: "tbl-a", WorkspaceID: wsA},
			"tbl-b": {ID: "tbl-b", WorkspaceID: wsB},
		},
		columns: map[string][]models.TableColumn{
			"tbl-a": {
				{ID: "col_email", TableInstanceID: "tbl-a"},
				{ID: "col_phone", TableInstanceID: "tbl-a"},
			},
			"tbl-b": {
				{ID: "col_other_table", TableInstanceID: "tbl-b"},
			},
		},
		connections: map[string]*models.WorkspaceApiKey{
			"conn-a": {
				ID:          "conn-a",
				WorkspaceID: &wsA,
				AuthConfig:  models.JSONB{"portal_id": "49123456"},
			},
			"conn-a-no-portal": {
				ID:          "conn-a-no-portal",
				WorkspaceID: &wsA,
				AuthConfig:  models.JSONB{},
			},
			"conn-b": {
				ID:          "conn-b",
				WorkspaceID: &wsB,
				AuthConfig:  models.JSONB{"portal_id": "88888888"},
			},
		},
	}

	svc := &service{repo: repoStub}
	ctx := context.Background()

	t.Run("client-supplied portal_id is ignored in favor of connection portal_id", func(t *testing.T) {
		created, err := svc.CreateTableCRMSync(ctx, &CRMSyncConfig{
			WorkspaceID:  wsA,
			TableID:      "tbl-a",
			ConnectionID: "conn-a",
			PortalID:     "99999999-spoofed",
			ObjectType:   CRMSyncObjectContacts,
			FieldMappings: map[string]string{
				"col_email": "email",
			},
		})
		if err != nil {
			t.Fatalf("CreateTableCRMSync failed: %v", err)
		}
		if created.PortalID != "49123456" {
			t.Fatalf("expected derived portal_id=49123456, got %q", created.PortalID)
		}

		updated, err := svc.UpdateTableCRMSync(ctx, &CRMSyncConfig{
			WorkspaceID:  wsA,
			TableID:      "tbl-a",
			ConnectionID: "conn-a",
			PortalID:     "11111111-spoofed-update",
			ObjectType:   CRMSyncObjectContacts,
			FieldMappings: map[string]string{
				"col_email": "email",
				"col_phone": "phone",
			},
		})
		if err != nil {
			t.Fatalf("UpdateTableCRMSync failed: %v", err)
		}
		if updated.PortalID != "49123456" {
			t.Fatalf("expected derived portal_id=49123456 on update, got %q", updated.PortalID)
		}
	})

	t.Run("cross-workspace connection_id is rejected", func(t *testing.T) {
		_, err := svc.CreateTableCRMSync(ctx, &CRMSyncConfig{
			WorkspaceID:  wsA,
			TableID:      "tbl-a",
			ConnectionID: "conn-b", // owned by wsB
			ObjectType:   CRMSyncObjectContacts,
			FieldMappings: map[string]string{
				"col_email": "email",
			},
		})
		if !errors.Is(err, ErrCRMSyncInvalidInput) {
			t.Fatalf("expected ErrCRMSyncInvalidInput for cross-workspace connection_id, got %v", err)
		}
	})

	t.Run("connection missing portal_id is rejected", func(t *testing.T) {
		_, err := svc.CreateTableCRMSync(ctx, &CRMSyncConfig{
			WorkspaceID:  wsA,
			TableID:      "tbl-a",
			ConnectionID: "conn-a-no-portal",
			PortalID:     "49123456", // client tries to supply it anyway
			ObjectType:   CRMSyncObjectContacts,
			FieldMappings: map[string]string{
				"col_email": "email",
			},
		})
		if !errors.Is(err, ErrCRMSyncInvalidInput) {
			t.Fatalf("expected ErrCRMSyncInvalidInput when connection lacks portal_id, got %v", err)
		}
	})

	t.Run("cross-workspace table_id is rejected on create, update, and get", func(t *testing.T) {
		_, err := svc.CreateTableCRMSync(ctx, &CRMSyncConfig{
			WorkspaceID:  wsA,
			TableID:      "tbl-b", // owned by wsB
			ConnectionID: "conn-a",
			ObjectType:   CRMSyncObjectContacts,
			FieldMappings: map[string]string{
				"col_email": "email",
			},
		})
		if !errors.Is(err, ErrCRMSyncInvalidInput) {
			t.Fatalf("expected ErrCRMSyncInvalidInput for cross-workspace table_id on create, got %v", err)
		}

		_, err = svc.UpdateTableCRMSync(ctx, &CRMSyncConfig{
			WorkspaceID:  wsA,
			TableID:      "tbl-b",
			ConnectionID: "conn-a",
			ObjectType:   CRMSyncObjectContacts,
			FieldMappings: map[string]string{
				"col_email": "email",
			},
		})
		if !errors.Is(err, ErrCRMSyncInvalidInput) {
			t.Fatalf("expected ErrCRMSyncInvalidInput for cross-workspace table_id on update, got %v", err)
		}

		_, err = svc.GetTableCRMSync(ctx, wsA, "tbl-b")
		if !errors.Is(err, ErrCRMSyncConfigNotFound) {
			t.Fatalf("expected ErrCRMSyncConfigNotFound for cross-workspace table_id on get, got %v", err)
		}
	})

	t.Run("empty field_mappings is rejected", func(t *testing.T) {
		_, err := svc.UpdateTableCRMSync(ctx, &CRMSyncConfig{
			WorkspaceID:   wsA,
			TableID:       "tbl-a",
			ConnectionID:  "conn-a",
			ObjectType:    CRMSyncObjectContacts,
			FieldMappings: map[string]string{},
		})
		if !errors.Is(err, ErrCRMSyncInvalidInput) {
			t.Fatalf("expected ErrCRMSyncInvalidInput for empty field_mappings, got %v", err)
		}
	})
}

func TestCRMSyncMultiFieldWebhookEchoLoopDetection(t *testing.T) {
	// Push a 3-field contact (email, phone, company); HubSpot normalizes phone.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"status": "COMPLETE",
			"results": []map[string]interface{}{
				{
					"id": "501",
					"properties": map[string]interface{}{
						"email":   "alice@example.com",
						"phone":   "+15551234567",
						"company": "Acme Corp",
					},
				},
			},
		})
	}))
	defer srv.Close()

	repo := NewInMemoryCRMSyncRepository()
	svc := NewCRMSyncService(repo, srv.URL, srv.Client())
	ctx := context.Background()

	cfg, err := svc.CreateSyncConfig(ctx, &CRMSyncConfig{
		WorkspaceID:  "ws-1",
		TableID:      "tbl-1",
		ConnectionID: "conn-1",
		Provider:     CRMSyncProviderHubSpot,
		PortalID:     "555001",
		ObjectType:   CRMSyncObjectContacts,
		FieldMappings: map[string]string{
			"col_email":   "email",
			"col_phone":   "phone",
			"col_company": "company",
		},
	})
	if err != nil {
		t.Fatalf("CreateSyncConfig failed: %v", err)
	}

	_, err = svc.PushBatchToHubSpot(ctx, cfg, "tok", []CRMSyncRecord{
		{
			TableRowID: "row-501",
			Properties: map[string]interface{}{
				"email":   "alice@example.com",
				"phone":   "(555) 123-4567",
				"company": "Acme Corp",
			},
		},
	})
	if err != nil {
		t.Fatalf("PushBatchToHubSpot failed: %v", err)
	}

	baseline, err := repo.GetRecordMapByExternalID(ctx, cfg.ID, "501")
	if err != nil || baseline == nil {
		t.Fatalf("expected baseline record map, got rec=%v err=%v", baseline, err)
	}
	origHash := baseline.LastSyncedHash
	if baseline.LastSyncedFields["email"] != "alice@example.com" ||
		baseline.LastSyncedFields["phone"] != "+15551234567" ||
		baseline.LastSyncedFields["company"] != "Acme Corp" {
		t.Fatalf("unexpected LastSyncedFields after push: %+v", baseline.LastSyncedFields)
	}

	// 1. Single-property webhook echoing phone, plus an unmapped property and an empty subscriptionType.
	res, err := svc.ProcessHubSpotWebhookEvents(ctx, []HubSpotWebhookEvent{
		{EventID: 1, PortalID: 555001, SubscriptionType: "contact.propertyChange", ObjectID: 501, PropertyName: "phone", PropertyValue: " +15551234567 "},
		{EventID: 2, PortalID: 555001, SubscriptionType: "contact.propertyChange", ObjectID: 501, PropertyName: "lifecyclestage", PropertyValue: "customer"},
		{EventID: 3, PortalID: 555001, SubscriptionType: "", ObjectID: 501, PropertyName: "phone", PropertyValue: "+15550000000"},
	})
	if err != nil {
		t.Fatalf("ProcessHubSpotWebhookEvents failed: %v", err)
	}
	if res.SkippedEchoes != 1 || res.Processed != 0 {
		t.Fatalf("expected SkippedEchoes=1 Processed=0, got %+v", res)
	}

	// Baseline hash and all 3 fields MUST remain intact (uncorrupted).
	afterEcho, _ := repo.GetRecordMapByExternalID(ctx, cfg.ID, "501")
	if afterEcho.LastSyncedHash != origHash {
		t.Fatalf("echo corrupted LastSyncedHash: want %s, got %s", origHash, afterEcho.LastSyncedHash)
	}
	if len(afterEcho.LastSyncedFields) != 3 || afterEcho.LastSyncedFields["company"] != "Acme Corp" {
		t.Fatalf("echo corrupted LastSyncedFields: %+v", afterEcho.LastSyncedFields)
	}

	// 2. Genuine non-echo webhook changing phone MUST merge into LastSyncedFields and recompute full 3-field hash.
	res2, err := svc.ProcessHubSpotWebhookEvents(ctx, []HubSpotWebhookEvent{
		{EventID: 4, PortalID: 555001, SubscriptionType: "contact.propertyChange", ObjectID: 501, PropertyName: "phone", PropertyValue: "+15559998888"},
	})
	if err != nil {
		t.Fatalf("ProcessHubSpotWebhookEvents non-echo failed: %v", err)
	}
	if res2.Processed != 1 || res2.SkippedEchoes != 0 {
		t.Fatalf("expected Processed=1 SkippedEchoes=0, got %+v", res2)
	}

	afterChange, _ := repo.GetRecordMapByExternalID(ctx, cfg.ID, "501")
	wantMergedHash := ComputeSyncFieldHash(map[string]interface{}{
		"email":   "alice@example.com",
		"phone":   "+15559998888",
		"company": "Acme Corp",
	})
	if afterChange.LastSyncedHash != wantMergedHash {
		t.Fatalf("expected merged 3-field hash %s, got %s", wantMergedHash, afterChange.LastSyncedHash)
	}
	if afterChange.LastSyncedFields["email"] != "alice@example.com" ||
		afterChange.LastSyncedFields["phone"] != "+15559998888" ||
		afterChange.LastSyncedFields["company"] != "Acme Corp" {
		t.Fatalf("unexpected merged LastSyncedFields: %+v", afterChange.LastSyncedFields)
	}
}

func TestCRMSyncRetryAfterCapAndSanitizedErrors(t *testing.T) {
	if got := parseRetryAfter("3600", 0); got != HubSpotMaxRetryAfter {
		t.Fatalf("expected Retry-After integer seconds to be capped at %v, got %v", HubSpotMaxRetryAfter, got)
	}
	futureDate := time.Now().UTC().Add(10 * time.Minute).Format(http.TimeFormat)
	if got := parseRetryAfter(futureDate, 0); got != HubSpotMaxRetryAfter {
		t.Fatalf("expected Retry-After HTTP-date to be capped at %v, got %v", HubSpotMaxRetryAfter, got)
	}

	// Non-2xx HubSpot errors carry a truncated response body so users can see why a write failed.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"secret-pii-email@victim.com failed validation"}`))
	}))
	defer srv.Close()

	svc := NewCRMSyncServiceWithDB(nil, srv.URL, srv.Client())
	err := svc.doHubSpotJSONRequest(context.Background(), http.MethodPost, "/crm/v3/objects/contacts/batch/upsert", "tok", map[string]string{"a": "b"}, nil)
	if err == nil {
		t.Fatalf("expected error on 400 response")
	}
	if !strings.Contains(err.Error(), "failed validation") {
		t.Fatalf("expected HubSpot response body in error, got: %v", err)
	}
	if !strings.Contains(err.Error(), "status 400") {
		t.Fatalf("expected status code in error, got: %v", err)
	}
}

type fakeCRMSyncCredResolver struct {
	tokens map[string]string
	err    error
}

func (f *fakeCRMSyncCredResolver) ResolveAccessToken(_ context.Context, workspaceID, connectionID string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	if tok, ok := f.tokens[workspaceID+":"+connectionID]; ok {
		return tok, nil
	}
	return "", errors.New("token not found")
}

type fakeCRMSyncTableAdapter struct {
	mu      sync.Mutex
	rows    map[string]map[string]map[string]interface{} // tableID -> rowID -> colID -> val
	nextSeq int
	// updatedAt is the per-row local edit time returned by LoadTableRowsByID (test-only).
	updatedAt map[string]time.Time
}

func newFakeCRMSyncTableAdapter() *fakeCRMSyncTableAdapter {
	return &fakeCRMSyncTableAdapter{
		rows: make(map[string]map[string]map[string]interface{}),
	}
}

func (f *fakeCRMSyncTableAdapter) SeedRow(tableID, rowID string, vals map[string]interface{}) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.rows[tableID] == nil {
		f.rows[tableID] = make(map[string]map[string]interface{})
	}
	cp := make(map[string]interface{}, len(vals))
	for k, v := range vals {
		cp[k] = v
	}
	f.rows[tableID][rowID] = cp
}

func (f *fakeCRMSyncTableAdapter) LoadTableRows(_ context.Context, tableID string, columnIDs []string) ([]CRMSyncTableRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	colSet := make(map[string]bool, len(columnIDs))
	for _, c := range columnIDs {
		colSet[c] = true
	}
	var out []CRMSyncTableRow
	for rowID, cols := range f.rows[tableID] {
		vals := make(map[string]interface{})
		for c, v := range cols {
			if len(colSet) == 0 || colSet[c] {
				vals[c] = v
			}
		}
		out = append(out, CRMSyncTableRow{RowID: rowID, Values: vals})
	}
	return out, nil
}

func (f *fakeCRMSyncTableAdapter) LoadTableRowsByID(ctx context.Context, tableID string, rowIDs []string, columnIDs []string) ([]CRMSyncTableRow, error) {
	all, _ := f.LoadTableRows(ctx, tableID, columnIDs)
	want := make(map[string]bool, len(rowIDs))
	for _, id := range rowIDs {
		want[id] = true
	}
	var out []CRMSyncTableRow
	for _, r := range all {
		if want[r.RowID] {
			r.UpdatedAt = f.updatedAt[r.RowID]
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *fakeCRMSyncTableAdapter) UpsertRowCells(_ context.Context, tableID string, rowID string, columnValues map[string]interface{}) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.rows[tableID] == nil {
		f.rows[tableID] = make(map[string]map[string]interface{})
	}
	if rowID == "" {
		f.nextSeq++
		rowID = fmt.Sprintf("inbound-row-%d", f.nextSeq)
	}
	if f.rows[tableID][rowID] == nil {
		f.rows[tableID][rowID] = make(map[string]interface{})
	}
	for c, v := range columnValues {
		f.rows[tableID][rowID][c] = v
	}
	return rowID, nil
}

type fakeCRMSyncEventPublisher struct {
	mu       sync.Mutex
	messages []struct {
		Exchange   string
		RoutingKey string
		Body       []byte
	}
}

func (p *fakeCRMSyncEventPublisher) PublishToExchange(_ context.Context, exchange, routingKey string, body []byte) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.messages = append(p.messages, struct {
		Exchange   string
		RoutingKey string
		Body       []byte
	}{Exchange: exchange, RoutingKey: routingKey, Body: append([]byte(nil), body...)})
	return nil
}

func TestCRMSyncRunSyncBidirectionalEndToEnd(t *testing.T) {
	var pushedEmails []string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer hs-oauth-token-123" {
			t.Errorf("unexpected auth header: %q", r.Header.Get("Authorization"))
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/crm/v3/objects/contacts/batch/upsert":
			var body struct {
				Inputs []struct {
					ID         string                 `json:"id"`
					Properties map[string]interface{} `json:"properties"`
				} `json:"inputs"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			results := make([]map[string]interface{}, 0, len(body.Inputs))
			for _, inp := range body.Inputs {
				pushedEmails = append(pushedEmails, inp.ID)
				// HubSpot normalizes Alice's phone on outbound push.
				results = append(results, map[string]interface{}{
					"id": "hs-101",
					"properties": map[string]interface{}{
						"email": "alice@example.com",
						"phone": "+15551234567",
					},
				})
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"status": "COMPLETE", "results": results})

		case "/crm/v3/objects/contacts/search":
			// Return two contacts:
			//  - hs-101 matches the normalized outbound write (MUST be skipped as echo)
			//  - hs-202 is a brand-new inbound contact from HubSpot (MUST be written to tableAdapter)
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"results": []map[string]interface{}{
					{
						"id": "hs-101",
						"properties": map[string]interface{}{
							"email":            "alice@example.com",
							"phone":            "+15551234567",
							"lastmodifieddate": "2026-12-09T11:00:00Z",
						},
					},
					{
						"id": "hs-202",
						"properties": map[string]interface{}{
							"email":            "bob@example.com",
							"phone":            "+15559990000",
							"lastmodifieddate": "2026-12-09T11:15:00Z",
						},
					},
				},
			})

		default:
			t.Fatalf("unexpected HubSpot path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	repo := NewInMemoryCRMSyncRepository()
	tableAdapter := newFakeCRMSyncTableAdapter()
	tableAdapter.SeedRow("tbl-1", "row-alice", map[string]interface{}{
		"col_email": "alice@example.com",
		"col_phone": "(555) 123-4567",
	})
	pub := &fakeCRMSyncEventPublisher{}
	creds := &fakeCRMSyncCredResolver{
		tokens: map[string]string{"ws-1:conn-1": "hs-oauth-token-123"},
	}

	svc := NewCRMSyncService(repo, srv.URL, srv.Client())
	svc.SetCredentialResolver(creds)
	svc.SetTableAdapter(tableAdapter)
	svc.SetEventPublisher(pub)

	ctx := context.Background()
	cfg, err := svc.CreateSyncConfig(ctx, &CRMSyncConfig{
		WorkspaceID:  "ws-1",
		TableID:      "tbl-1",
		ConnectionID: "conn-1",
		Provider:     CRMSyncProviderHubSpot,
		PortalID:     "49123456",
		ObjectType:   CRMSyncObjectContacts,
		Direction:    CRMSyncDirectionBidirectional,
		FieldMappings: map[string]string{
			"col_email": "email",
			"col_phone": "phone",
		},
	})
	if err != nil {
		t.Fatalf("CreateSyncConfig failed: %v", err)
	}

	// Pre-seed a previously synced record map for hs-101 so inbound polling suppresses its echo,
	// while row-alice's un-normalized phone differs from LastSyncedHash and triggers an outbound push.
	_ = repo.UpsertRecordMap(ctx, &CRMSyncRecordMap{
		SyncConfigID:     cfg.ID,
		TableRowID:       "row-alice",
		ExternalRecordID: "hs-101",
		LastSyncedHash:   ComputeSyncFieldHash(map[string]interface{}{"email": "alice@example.com", "phone": "+15551234567"}),
		LastSyncedFields: map[string]string{"email": "alice@example.com", "phone": "+15551234567"},
		LastSyncOrigin:   CRMSyncOriginOutbound,
	})

	res, err := svc.RunSync(ctx, "ws-1", "tbl-1")
	if err != nil {
		t.Fatalf("RunSync failed: %v", err)
	}
	if res.PushedCount != 1 {
		t.Fatalf("expected PushedCount=1, got %d (errors=%v)", res.PushedCount, res.Errors)
	}
	if res.PulledCount != 1 {
		t.Fatalf("expected PulledCount=1, got %d (errors=%v)", res.PulledCount, res.Errors)
	}
	if res.SkippedEchoes != 1 {
		t.Fatalf("expected SkippedEchoes=1, got %d", res.SkippedEchoes)
	}
	if len(res.Errors) != 0 {
		t.Fatalf("expected no errors, got %v", res.Errors)
	}
	if len(pushedEmails) != 1 || pushedEmails[0] != "alice@example.com" {
		t.Fatalf("expected alice@example.com pushed, got %v", pushedEmails)
	}

	// Verify Bob was written into the table adapter as a new row and cursor advanced.
	bobRow := tableAdapter.rows["tbl-1"]["inbound-row-1"]
	if bobRow == nil || bobRow["col_email"] != "bob@example.com" || bobRow["col_phone"] != "+15559990000" {
		t.Fatalf("expected Bob written to tableAdapter, got %+v", tableAdapter.rows["tbl-1"])
	}
	updatedCfg, err := repo.GetSyncConfig(ctx, "ws-1", "tbl-1")
	if err != nil {
		t.Fatalf("GetSyncConfig failed: %v", err)
	}
	if updatedCfg.Cursor != "2026-12-09T11:15:00Z" {
		t.Fatalf("expected Cursor=2026-12-09T11:15:00Z, got %q", updatedCfg.Cursor)
	}

	// Verify table.rows.mutated event was published for the inbound row.
	if len(pub.messages) != 1 {
		t.Fatalf("expected 1 published event, got %d", len(pub.messages))
	}
	if pub.messages[0].Exchange != ExchangeTexauEventsName || pub.messages[0].RoutingKey != RoutingKeyTableRowsMutated {
		t.Fatalf("unexpected publish target: %s / %s", pub.messages[0].Exchange, pub.messages[0].RoutingKey)
	}
	var ev TableRowsMutatedEvent
	if err := json.Unmarshal(pub.messages[0].Body, &ev); err != nil {
		t.Fatalf("failed to unmarshal TableRowsMutatedEvent: %v", err)
	}
	if ev.WorkspaceID != "ws-1" || ev.TableID != "tbl-1" || len(ev.RowIDs) != 1 || ev.RowIDs[0] != "inbound-row-1" {
		t.Fatalf("unexpected TableRowsMutatedEvent payload: %+v", ev)
	}
}

func TestCRMSyncWebhookLiveInboundWriteAndPeriodicPollAll(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"results": []map[string]interface{}{
				{
					"id": "hs-poll-1",
					"properties": map[string]interface{}{
						"email":            "polled@example.com",
						"phone":            "+15557778888",
						"lastmodifieddate": "2026-12-09T12:00:00Z",
					},
				},
			},
		})
	}))
	defer srv.Close()

	repo := NewInMemoryCRMSyncRepository()
	tableAdapter := newFakeCRMSyncTableAdapter()
	tableAdapter.SeedRow("tbl-1", "row-1", map[string]interface{}{
		"col_email": "alice@example.com",
		"col_phone": "+15551234567",
	})
	pub := &fakeCRMSyncEventPublisher{}
	creds := &fakeCRMSyncCredResolver{
		tokens: map[string]string{"ws-1:conn-1": "tok-1"},
	}

	svc := NewCRMSyncService(repo, srv.URL, srv.Client())
	svc.SetCredentialResolver(creds)
	svc.SetTableAdapter(tableAdapter)
	svc.SetEventPublisher(pub)

	ctx := context.Background()
	cfg, err := svc.CreateSyncConfig(ctx, &CRMSyncConfig{
		WorkspaceID:  "ws-1",
		TableID:      "tbl-1",
		ConnectionID: "conn-1",
		Provider:     CRMSyncProviderHubSpot,
		PortalID:     "888001",
		ObjectType:   CRMSyncObjectContacts,
		Direction:    CRMSyncDirectionInbound,
		Status:       CRMSyncStatusActive,
		FieldMappings: map[string]string{
			"col_email": "email",
			"col_phone": "phone",
		},
	})
	if err != nil {
		t.Fatalf("CreateSyncConfig active failed: %v", err)
	}
	// Create a paused config that RunPeriodicPollAll must skip.
	_, err = svc.CreateSyncConfig(ctx, &CRMSyncConfig{
		WorkspaceID:  "ws-1",
		TableID:      "tbl-paused",
		ConnectionID: "conn-1",
		Provider:     CRMSyncProviderHubSpot,
		PortalID:     "888001",
		ObjectType:   CRMSyncObjectContacts,
		Direction:    CRMSyncDirectionInbound,
		Status:       CRMSyncStatusPaused,
		FieldMappings: map[string]string{
			"col_email": "email",
		},
	})
	if err != nil {
		t.Fatalf("CreateSyncConfig paused failed: %v", err)
	}

	_ = repo.UpsertRecordMap(ctx, &CRMSyncRecordMap{
		SyncConfigID:     cfg.ID,
		TableRowID:       "row-1",
		ExternalRecordID: "101",
		LastSyncedFields: map[string]string{"email": "alice@example.com", "phone": "+15551234567"},
		LastSyncedHash:   ComputeSyncFieldHash(map[string]interface{}{"email": "alice@example.com", "phone": "+15551234567"}),
		LastSyncOrigin:   CRMSyncOriginOutbound,
	})

	// Non-echo webhook must update row-1's col_phone in tableAdapter and publish table.rows.mutated.
	whRes, err := svc.ProcessHubSpotWebhookEvents(ctx, []HubSpotWebhookEvent{
		{EventID: 1, PortalID: 888001, SubscriptionType: "contact.propertyChange", ObjectID: 101, PropertyName: "phone", PropertyValue: "+15550009999"},
	})
	if err != nil {
		t.Fatalf("ProcessHubSpotWebhookEvents failed: %v", err)
	}
	if whRes.Processed != 1 || whRes.SkippedEchoes != 0 {
		t.Fatalf("unexpected webhook result: %+v", whRes)
	}
	if got := tableAdapter.rows["tbl-1"]["row-1"]["col_phone"]; got != "+15550009999" {
		t.Fatalf("expected col_phone=+15550009999 in tableAdapter, got %v", got)
	}

	// RunPeriodicPollAll must run only the 1 active config and pull hs-poll-1.
	results, errs := svc.RunPeriodicPollAll(ctx)
	if len(errs) != 0 {
		t.Fatalf("expected no RunPeriodicPollAll errors, got %v", errs)
	}
	if len(results) != 1 || results[0].PulledCount != 1 {
		t.Fatalf("expected 1 active poll result with PulledCount=1, got %+v", results)
	}
}

func TestCRMSyncRunSyncBidirectionalInboundFirstAndSkipsUnchangedOutbound(t *testing.T) {
	var (
		mu         sync.Mutex
		callOrder  []string
		pushedRows []string
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		callOrder = append(callOrder, r.URL.Path)
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/crm/v3/objects/contacts/search":
			// HubSpot edited hs-101's phone from +15550001111 -> +15559998888.
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"results": []map[string]interface{}{
					{
						"id": "hs-101",
						"properties": map[string]interface{}{
							"email":            "hubspot-edited@example.com",
							"phone":            "+15559998888",
							"lastmodifieddate": "2026-12-09T12:30:00Z",
						},
					},
				},
			})

		case "/crm/v3/objects/contacts/batch/upsert":
			var body struct {
				Inputs []struct {
					ID         string                 `json:"id"`
					Properties map[string]interface{} `json:"properties"`
				} `json:"inputs"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			results := make([]map[string]interface{}, 0, len(body.Inputs))
			for idx, inp := range body.Inputs {
				mu.Lock()
				pushedRows = append(pushedRows, inp.ID)
				mu.Unlock()
				results = append(results, map[string]interface{}{
					"id":         fmt.Sprintf("hs-pushed-%d", idx+1),
					"properties": inp.Properties,
				})
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"status": "COMPLETE", "results": results})

		default:
			t.Fatalf("unexpected HubSpot path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	repo := NewInMemoryCRMSyncRepository()
	tableAdapter := newFakeCRMSyncTableAdapter()
	// 1. Row edited in HubSpot: inbound must pull +15559998888 first, and outbound must NOT overwrite it.
	tableAdapter.SeedRow("tbl-1", "row-hs-edited", map[string]interface{}{
		"col_email": "hubspot-edited@example.com",
		"col_phone": "+15550001111",
	})
	// 2. Unchanged row: hash already matches LastSyncedHash -> must be skipped on outbound.
	tableAdapter.SeedRow("tbl-1", "row-unchanged", map[string]interface{}{
		"col_email": "unchanged@example.com",
		"col_phone": "+15552223333",
	})
	// 3. Locally edited row: hash differs from LastSyncedHash -> must be pushed on outbound.
	tableAdapter.SeedRow("tbl-1", "row-local-edit", map[string]interface{}{
		"col_email": "local-edit@example.com",
		"col_phone": "+15554445555",
	})
	// 4. Brand-new row with no record map -> must be pushed on outbound.
	tableAdapter.SeedRow("tbl-1", "row-new", map[string]interface{}{
		"col_email": "new@example.com",
		"col_phone": "+15556667777",
	})

	creds := &fakeCRMSyncCredResolver{
		tokens: map[string]string{"ws-1:conn-1": "tok-bi"},
	}
	svc := NewCRMSyncService(repo, srv.URL, srv.Client())
	svc.SetCredentialResolver(creds)
	svc.SetTableAdapter(tableAdapter)

	ctx := context.Background()
	cfg, err := svc.CreateSyncConfig(ctx, &CRMSyncConfig{
		WorkspaceID:  "ws-1",
		TableID:      "tbl-1",
		ConnectionID: "conn-1",
		Provider:     CRMSyncProviderHubSpot,
		PortalID:     "999001",
		ObjectType:   CRMSyncObjectContacts,
		Direction:    CRMSyncDirectionBidirectional,
		FieldMappings: map[string]string{
			"col_email": "email",
			"col_phone": "phone",
		},
	})
	if err != nil {
		t.Fatalf("CreateSyncConfig failed: %v", err)
	}

	_ = repo.UpsertRecordMap(ctx, &CRMSyncRecordMap{
		SyncConfigID:     cfg.ID,
		TableRowID:       "row-hs-edited",
		ExternalRecordID: "hs-101",
		LastSyncedHash:   ComputeSyncFieldHash(map[string]interface{}{"email": "hubspot-edited@example.com", "phone": "+15550001111"}),
		LastSyncOrigin:   CRMSyncOriginOutbound,
	})
	_ = repo.UpsertRecordMap(ctx, &CRMSyncRecordMap{
		SyncConfigID:     cfg.ID,
		TableRowID:       "row-unchanged",
		ExternalRecordID: "hs-102",
		LastSyncedHash:   ComputeSyncFieldHash(map[string]interface{}{"email": "unchanged@example.com", "phone": "+15552223333"}),
		LastSyncOrigin:   CRMSyncOriginOutbound,
	})
	_ = repo.UpsertRecordMap(ctx, &CRMSyncRecordMap{
		SyncConfigID:     cfg.ID,
		TableRowID:       "row-local-edit",
		ExternalRecordID: "hs-103",
		LastSyncedHash:   ComputeSyncFieldHash(map[string]interface{}{"email": "local-edit@example.com", "phone": "+15550000000"}),
		LastSyncOrigin:   CRMSyncOriginOutbound,
	})

	res, err := svc.RunSync(ctx, "ws-1", "tbl-1")
	if err != nil {
		t.Fatalf("RunSync failed: %v", err)
	}
	if len(res.Errors) != 0 {
		t.Fatalf("expected no errors, got %v", res.Errors)
	}
	if res.PulledCount != 1 {
		t.Fatalf("expected PulledCount=1, got %d", res.PulledCount)
	}
	if res.PushedCount != 2 {
		t.Fatalf("expected PushedCount=2 (local-edit + new only), got %d", res.PushedCount)
	}

	// Verify inbound (/search) executed BEFORE outbound (/batch/upsert).
	if len(callOrder) != 2 || callOrder[0] != "/crm/v3/objects/contacts/search" || callOrder[1] != "/crm/v3/objects/contacts/batch/upsert" {
		t.Fatalf("expected inbound /search before outbound /batch/upsert, got %v", callOrder)
	}

	// Verify HubSpot's edit is preserved in tableAdapter and was NOT pushed back.
	if got := tableAdapter.rows["tbl-1"]["row-hs-edited"]["col_phone"]; got != "+15559998888" {
		t.Fatalf("expected HubSpot edit +15559998888 preserved, got %v", got)
	}
	sort.Strings(pushedRows)
	expectedPushed := []string{"local-edit@example.com", "new@example.com"}
	if len(pushedRows) != len(expectedPushed) || pushedRows[0] != expectedPushed[0] || pushedRows[1] != expectedPushed[1] {
		t.Fatalf("expected pushed emails %v, got %v", expectedPushed, pushedRows)
	}
}

func TestCRMSyncRunSyncRejectsPausedAndSerializesConcurrentRuns(t *testing.T) {
	var (
		mu          sync.Mutex
		inFlight    int
		maxInFlight int
		totalCalls  int
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		inFlight++
		totalCalls++
		if inFlight > maxInFlight {
			maxInFlight = inFlight
		}
		mu.Unlock()

		time.Sleep(40 * time.Millisecond)

		mu.Lock()
		inFlight--
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"results": []map[string]interface{}{}})
	}))
	defer srv.Close()

	repo := NewInMemoryCRMSyncRepository()
	creds := &fakeCRMSyncCredResolver{
		tokens: map[string]string{"ws-1:conn-1": "tok-lock"},
	}
	svc := NewCRMSyncService(repo, srv.URL, srv.Client())
	svc.SetCredentialResolver(creds)

	ctx := context.Background()
	_, err := svc.CreateSyncConfig(ctx, &CRMSyncConfig{
		WorkspaceID:   "ws-1",
		TableID:       "tbl-paused",
		ConnectionID:  "conn-1",
		Provider:      CRMSyncProviderHubSpot,
		PortalID:      "999002",
		ObjectType:    CRMSyncObjectContacts,
		Direction:     CRMSyncDirectionInbound,
		Status:        CRMSyncStatusPaused,
		FieldMappings: map[string]string{"col_email": "email"},
	})
	if err != nil {
		t.Fatalf("CreateSyncConfig paused failed: %v", err)
	}
	if _, err := svc.RunSync(ctx, "ws-1", "tbl-paused"); !errors.Is(err, ErrCRMSyncInvalidInput) {
		t.Fatalf("expected ErrCRMSyncInvalidInput for paused config, got %v", err)
	}

	_, err = svc.CreateSyncConfig(ctx, &CRMSyncConfig{
		WorkspaceID:   "ws-1",
		TableID:       "tbl-active",
		ConnectionID:  "conn-1",
		Provider:      CRMSyncProviderHubSpot,
		PortalID:      "999002",
		ObjectType:    CRMSyncObjectContacts,
		Direction:     CRMSyncDirectionInbound,
		Status:        CRMSyncStatusActive,
		FieldMappings: map[string]string{"col_email": "email"},
	})
	if err != nil {
		t.Fatalf("CreateSyncConfig active failed: %v", err)
	}

	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, runErr := svc.RunSync(ctx, "ws-1", "tbl-active")
			errs <- runErr
		}()
	}
	wg.Wait()
	close(errs)
	for runErr := range errs {
		if runErr != nil {
			t.Fatalf("concurrent RunSync failed: %v", runErr)
		}
	}
	if totalCalls != 2 {
		t.Fatalf("expected 2 serialized HubSpot calls, got %d", totalCalls)
	}
	if maxInFlight != 1 {
		t.Fatalf("expected per-config mutex to serialize concurrent RunSync (maxInFlight=1), got %d", maxInFlight)
	}
}
