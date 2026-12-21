package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestSyncHashNormalisation(t *testing.T) {
	a := ComputeSyncFieldHash(map[string]interface{}{"email": " Alice@Example.COM ", "amount": "10.0", "phone": "+15551234567", "zip": "02134"})
	b := ComputeSyncFieldHash(map[string]interface{}{"email": "alice@example.com", "amount": 10, "phone": "+15551234567", "zip": "02134"})
	if a != b {
		t.Fatalf("cosmetic differences must hash equal")
	}
	// Leading zeros and '+' are identifiers, not numbers.
	if ComputeSyncFieldHash(map[string]interface{}{"zip": "02134"}) == ComputeSyncFieldHash(map[string]interface{}{"zip": "2134"}) {
		t.Fatalf("zip with leading zero must stay distinct")
	}
	if a == ComputeSyncFieldHash(map[string]interface{}{"email": "bob@example.com", "amount": 10, "phone": "+15551234567", "zip": "02134"}) {
		t.Fatalf("different emails must hash differently")
	}
}

func TestValidateSyncConfigConflictPolicy(t *testing.T) {
	base := func(policy string) *CRMSyncConfig {
		return &CRMSyncConfig{
			WorkspaceID: "ws", TableID: "tbl", ConnectionID: "c", Provider: CRMSyncProviderHubSpot, PortalID: "1",
			ObjectType: CRMSyncObjectContacts, Direction: CRMSyncDirectionBidirectional, ConflictPolicy: policy,
			FieldMappings: map[string]string{"col": "email"},
		}
	}
	for _, ok := range []string{"crm_wins", "texau_wins", "last_write_wins"} {
		if err := ValidateSyncConfig(base(ok)); err != nil {
			t.Fatalf("policy %q should be valid: %v", ok, err)
		}
	}
	for _, bad := range []string{"hubspot_wins", "newest_wins"} {
		if err := ValidateSyncConfig(base(bad)); !errors.Is(err, ErrCRMSyncInvalidInput) {
			t.Fatalf("policy %q should be rejected, got %v", bad, err)
		}
	}
}

func TestCRMSyncWebhookDirectionAndUnmappedRecords(t *testing.T) {
	ctx := context.Background()
	repo := NewInMemoryCRMSyncRepository()
	adapter := newFakeCRMSyncTableAdapter()
	svc := NewCRMSyncService(repo, "http://unused", http.DefaultClient)
	svc.SetTableAdapter(adapter)

	mk := func(table, direction string) {
		if _, err := svc.CreateSyncConfig(ctx, &CRMSyncConfig{
			WorkspaceID: "ws-1", TableID: table, ConnectionID: "c", Provider: CRMSyncProviderHubSpot, PortalID: "42",
			ObjectType: CRMSyncObjectContacts, Direction: direction, FieldMappings: map[string]string{"col_email": "email"},
		}); err != nil {
			t.Fatal(err)
		}
	}
	mk("tbl-out", CRMSyncDirectionOutbound)
	mk("tbl-in", CRMSyncDirectionInbound)

	res, err := svc.ProcessHubSpotWebhookEvents(ctx, []HubSpotWebhookEvent{
		{PortalID: 42, SubscriptionType: "contact.propertyChange", ObjectID: 7, PropertyName: "email", PropertyValue: "x@example.com"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(adapter.rows["tbl-out"]) != 0 {
		t.Fatalf("outbound config must not receive inbound webhook writes: %+v", adapter.rows["tbl-out"])
	}
	// Unmapped record: a one-property event must not create a half-empty row, even for inbound.
	if len(adapter.rows["tbl-in"]) != 0 || res.Processed != 0 {
		t.Fatalf("unmapped webhook record must not create a row: rows=%+v processed=%d", adapter.rows["tbl-in"], res.Processed)
	}

	// Once mapped (e.g. by the poll), the inbound config applies the change.
	inCfg, _ := repo.GetSyncConfig(ctx, "ws-1", "tbl-in")
	_ = repo.UpsertRecordMap(ctx, &CRMSyncRecordMap{SyncConfigID: inCfg.ID, TableRowID: "row-1", ExternalRecordID: "7", LastSyncedFields: map[string]string{"email": "old@example.com"}})
	if _, err := svc.ProcessHubSpotWebhookEvents(ctx, []HubSpotWebhookEvent{
		{PortalID: 42, SubscriptionType: "contact.propertyChange", ObjectID: 7, PropertyName: "email", PropertyValue: "new@example.com"},
	}); err != nil {
		t.Fatal(err)
	}
	if adapter.rows["tbl-in"]["row-1"]["col_email"] != "new@example.com" {
		t.Fatalf("mapped record should be updated: %+v", adapter.rows["tbl-in"])
	}
}

// mapErrRepo fails GetRecordMapByRowID to simulate a DB outage.
type mapErrRepo struct{ *InMemoryCRMSyncRepository }

func (mapErrRepo) GetRecordMapByRowID(context.Context, string, string) (*CRMSyncRecordMap, error) {
	return nil, errors.New("db down")
}

func TestCRMSyncRunSyncSkipsRowOnMapLookupError(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"results": []interface{}{}})
	}))
	defer srv.Close()

	repo := mapErrRepo{NewInMemoryCRMSyncRepository()}
	adapter := newFakeCRMSyncTableAdapter()
	adapter.SeedRow("tbl-1", "row-1", map[string]interface{}{"col_email": "a@example.com"})
	svc := NewCRMSyncService(repo, srv.URL, srv.Client())
	svc.SetCredentialResolver(&fakeCRMSyncCredResolver{tokens: map[string]string{"ws-1:c": "tok"}})
	svc.SetTableAdapter(adapter)
	ctx := context.Background()
	if _, err := svc.CreateSyncConfig(ctx, &CRMSyncConfig{
		WorkspaceID: "ws-1", TableID: "tbl-1", ConnectionID: "c", Provider: CRMSyncProviderHubSpot, PortalID: "1",
		ObjectType: CRMSyncObjectContacts, Direction: CRMSyncDirectionOutbound, FieldMappings: map[string]string{"col_email": "email"},
	}); err != nil {
		t.Fatal(err)
	}
	res, err := svc.RunSync(ctx, "ws-1", "tbl-1")
	if err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt32(&calls) != 0 || res.PushedCount != 0 {
		t.Fatalf("row with failed map lookup must not be pushed (calls=%d pushed=%d)", calls, res.PushedCount)
	}
	if len(res.Errors) != 1 || !strings.Contains(res.Errors[0], "map lookup failed") {
		t.Fatalf("expected a map lookup error, got %v", res.Errors)
	}
}

func TestCRMSyncPushDedupesEmailsAndMatchesByTraceID(t *testing.T) {
	var gotInputs []map[string]interface{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Inputs []map[string]interface{} `json:"inputs"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		gotInputs = body.Inputs
		// Respond in reverse order and without the email property: only the trace id identifies rows.
		out := []map[string]interface{}{}
		for i := len(body.Inputs) - 1; i >= 0; i-- {
			out = append(out, map[string]interface{}{
				"id":                 fmt.Sprintf("hs-%d", i),
				"objectWriteTraceId": body.Inputs[i]["objectWriteTraceId"],
				"properties":         map[string]interface{}{},
			})
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"results": out})
	}))
	defer srv.Close()

	svc := NewCRMSyncService(NewInMemoryCRMSyncRepository(), srv.URL, srv.Client())
	cfg := &CRMSyncConfig{ObjectType: CRMSyncObjectContacts, FieldMappings: map[string]string{"c": "email"}}
	res, err := svc.PushBatchToHubSpot(context.Background(), cfg, "tok", []CRMSyncRecord{
		{TableRowID: "r1", Properties: map[string]interface{}{"email": "A@example.com"}},
		{TableRowID: "r2", Properties: map[string]interface{}{"email": "a@example.com"}},
		{TableRowID: "r3", Properties: map[string]interface{}{"email": "b@example.com"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(gotInputs) != 2 {
		t.Fatalf("duplicate email must be dropped from the batch, sent %d inputs", len(gotInputs))
	}
	if len(res.Failed) != 1 || res.Failed[0].TableRowID != "r2" || !strings.Contains(res.Failed[0].Error, "duplicate") {
		t.Fatalf("expected r2 reported as skipped duplicate, got %+v", res.Failed)
	}
	byRow := map[string]string{}
	for _, s := range res.Synced {
		byRow[s.TableRowID] = s.ExternalRecordID
	}
	if byRow["r1"] != "hs-0" || byRow["r3"] != "hs-1" {
		t.Fatalf("results must map by trace id, got %+v", byRow)
	}
}

func TestCRMSyncDealsCreateMatchesByTraceID(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Inputs []map[string]interface{} `json:"inputs"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		out := []map[string]interface{}{}
		for i := len(body.Inputs) - 1; i >= 0; i-- {
			out = append(out, map[string]interface{}{
				"id": fmt.Sprintf("deal-%v", body.Inputs[i]["objectWriteTraceId"]), "objectWriteTraceId": body.Inputs[i]["objectWriteTraceId"],
				"properties": map[string]interface{}{},
			})
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"results": out})
	}))
	defer srv.Close()

	svc := NewCRMSyncService(NewInMemoryCRMSyncRepository(), srv.URL, srv.Client())
	cfg := &CRMSyncConfig{ObjectType: CRMSyncObjectDeals, FieldMappings: map[string]string{"c": "dealname"}}
	res, err := svc.PushBatchToHubSpot(context.Background(), cfg, "tok", []CRMSyncRecord{
		{TableRowID: "r1", Properties: map[string]interface{}{"dealname": "one"}},
		{TableRowID: "r2", Properties: map[string]interface{}{"dealname": "two"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range res.Synced {
		if s.ExternalRecordID != "deal-"+s.TableRowID {
			t.Fatalf("row %s mapped to wrong record %s", s.TableRowID, s.ExternalRecordID)
		}
	}
}

func TestCRMSyncPollRestartsWindowBefore10kCap(t *testing.T) {
	var filterValues []string
	var page int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			After        string `json:"after"`
			FilterGroups []struct {
				Filters []struct {
					PropertyName string `json:"propertyName"`
					Value        string `json:"value"`
				} `json:"filters"`
			} `json:"filterGroups"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		f := body.FilterGroups[0].Filters[0]
		if f.PropertyName != "lastmodifieddate" {
			t.Errorf("contacts must filter on lastmodifieddate, got %s", f.PropertyName)
		}
		if body.After == "" {
			filterValues = append(filterValues, f.Value)
		}
		results := []map[string]interface{}{}
		if len(filterValues) == 1 {
			for i := 0; i < 100; i++ {
				n := page*100 + i
				results = append(results, map[string]interface{}{"id": fmt.Sprint(n), "properties": map[string]interface{}{"lastmodifieddate": fmt.Sprintf("%013d", 1700000000000+n)}})
			}
			page++
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"results": results, "paging": map[string]interface{}{"next": map[string]string{"after": fmt.Sprint(page)}}})
			return
		}
		// Second window: boundary record repeated (id 9899) plus one new record.
		results = append(results,
			map[string]interface{}{"id": "9899", "properties": map[string]interface{}{"lastmodifieddate": fmt.Sprintf("%013d", 1700000000000+9899)}},
			map[string]interface{}{"id": "new", "properties": map[string]interface{}{"lastmodifieddate": fmt.Sprintf("%013d", 1700000000000+9900)}})
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"results": results})
	}))
	defer srv.Close()

	svc := NewCRMSyncService(NewInMemoryCRMSyncRepository(), srv.URL, srv.Client())
	cfg := &CRMSyncConfig{ObjectType: CRMSyncObjectContacts, FieldMappings: map[string]string{"c": "email"}}
	res, err := svc.PollHubSpotChanges(context.Background(), cfg, "tok", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(filterValues) != 2 || filterValues[1] != fmt.Sprintf("%013d", 1700000000000+9899) {
		t.Fatalf("window must restart from last seen modified date, got %v", filterValues)
	}
	if len(res.Changes) != 9901 {
		t.Fatalf("expected 9900 + 1 new (boundary dup dropped), got %d", len(res.Changes))
	}
	if res.NextCursor != fmt.Sprintf("%013d", 1700000000000+9900) {
		t.Fatalf("unexpected cursor %s", res.NextCursor)
	}
}

func TestCRMSyncRunSyncDoesNotRevertConcurrentConfigEdit(t *testing.T) {
	ctx := context.Background()
	repo := NewInMemoryCRMSyncRepository()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// User edits the config while the run is in flight.
		cur, _ := repo.GetSyncConfig(ctx, "ws-1", "tbl-1")
		cur.FieldMappings = map[string]string{"col_email": "email", "col_phone": "phone"}
		_, _ = repo.UpdateSyncConfig(ctx, cur)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"results": []map[string]interface{}{
			{"id": "1", "properties": map[string]interface{}{"email": "a@example.com", "lastmodifieddate": "2026-12-09T10:00:00Z"}},
		}})
	}))
	defer srv.Close()
	svc := NewCRMSyncService(repo, srv.URL, srv.Client())
	svc.SetCredentialResolver(&fakeCRMSyncCredResolver{tokens: map[string]string{"ws-1:c": "tok"}})
	svc.SetTableAdapter(newFakeCRMSyncTableAdapter())
	if _, err := svc.CreateSyncConfig(ctx, &CRMSyncConfig{
		WorkspaceID: "ws-1", TableID: "tbl-1", ConnectionID: "c", Provider: CRMSyncProviderHubSpot, PortalID: "1",
		ObjectType: CRMSyncObjectContacts, Direction: CRMSyncDirectionInbound, FieldMappings: map[string]string{"col_email": "email"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RunSync(ctx, "ws-1", "tbl-1"); err != nil {
		t.Fatal(err)
	}
	got, _ := repo.GetSyncConfig(ctx, "ws-1", "tbl-1")
	if got.FieldMappings["col_phone"] != "phone" {
		t.Fatalf("run overwrote the concurrent edit: %+v", got.FieldMappings)
	}
	if got.Cursor != "2026-12-09T10:00:00Z" || got.LastSyncedAt == nil {
		t.Fatalf("progress not saved: cursor=%q last=%v", got.Cursor, got.LastSyncedAt)
	}
}

func TestHubSpotErrorIncludesTruncatedBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"Property values were not valid"}` + strings.Repeat("x", 2000)))
	}))
	defer srv.Close()
	svc := NewCRMSyncServiceWithDB(nil, srv.URL, srv.Client())
	err := svc.doHubSpotJSONRequest(context.Background(), http.MethodPost, "/p", "tok", nil, nil)
	if err == nil || !strings.Contains(err.Error(), "Property values were not valid") {
		t.Fatalf("error should carry the HubSpot message, got %v", err)
	}
	if len(err.Error()) > 700 {
		t.Fatalf("body must be truncated, error length %d", len(err.Error()))
	}
}

func TestInboundLosesConflict(t *testing.T) {
	older, newer := time.Unix(100, 0), time.Unix(200, 0)
	cases := []struct {
		policy       string
		localChanged bool
		local        time.Time
		remote       time.Time
		want         bool
	}{
		{CRMSyncConflictTexAuWins, false, newer, older, false},
		{CRMSyncConflictTexAuWins, true, older, newer, true},
		{CRMSyncConflictCRMWins, true, newer, older, false},
		{CRMSyncConflictLastWriteWins, true, newer, older, true},
		{CRMSyncConflictLastWriteWins, true, older, newer, false},
		{CRMSyncConflictLastWriteWins, true, time.Time{}, newer, false},
	}
	for _, c := range cases {
		if got := inboundLosesConflict(c.policy, c.localChanged, c.local, c.remote); got != c.want {
			t.Fatalf("%+v: got %v", c, got)
		}
	}
}

func TestCRMSyncWebhookAppliesConflictPolicy(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		policy      string
		localAt     time.Time
		wantCell    string
		wantSkipped int
	}{
		{CRMSyncConflictTexAuWins, time.UnixMilli(1000), "local@example.com", 1},
		{CRMSyncConflictCRMWins, time.UnixMilli(9000), "new@example.com", 0},
		{CRMSyncConflictLastWriteWins, time.UnixMilli(9000), "local@example.com", 1},
		{CRMSyncConflictLastWriteWins, time.UnixMilli(1000), "new@example.com", 0},
	} {
		repo := NewInMemoryCRMSyncRepository()
		adapter := newFakeCRMSyncTableAdapter()
		adapter.updatedAt = map[string]time.Time{"row-1": tc.localAt}
		svc := NewCRMSyncService(repo, "http://unused", http.DefaultClient)
		svc.SetTableAdapter(adapter)
		cfg, err := svc.CreateSyncConfig(ctx, &CRMSyncConfig{
			WorkspaceID: "ws-1", TableID: "tbl", ConnectionID: "c", Provider: CRMSyncProviderHubSpot, PortalID: "42",
			ObjectType: CRMSyncObjectContacts, Direction: CRMSyncDirectionBidirectional, ConflictPolicy: tc.policy,
			FieldMappings: map[string]string{"col_email": "email"},
		})
		if err != nil {
			t.Fatal(err)
		}
		// The row was edited in TexAu after the last sync (old -> local).
		adapter.SeedRow("tbl", "row-1", map[string]interface{}{"col_email": "local@example.com"})
		_ = repo.UpsertRecordMap(ctx, &CRMSyncRecordMap{SyncConfigID: cfg.ID, TableRowID: "row-1", ExternalRecordID: "7", LastSyncedFields: map[string]string{"email": "old@example.com"}})

		res, err := svc.ProcessHubSpotWebhookEvents(ctx, []HubSpotWebhookEvent{
			{PortalID: 42, SubscriptionType: "contact.propertyChange", ObjectID: 7, PropertyName: "email", PropertyValue: "new@example.com", OccurredAt: 5000},
		})
		if err != nil {
			t.Fatal(err)
		}
		if got := adapter.rows["tbl"]["row-1"]["col_email"]; got != tc.wantCell || res.ConflictsSkipped != tc.wantSkipped {
			t.Fatalf("%s local=%v: cell=%v skipped=%d", tc.policy, tc.localAt, got, res.ConflictsSkipped)
		}
	}
}
