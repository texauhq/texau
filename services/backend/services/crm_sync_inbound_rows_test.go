package services

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// newCRMSyncInboundTestService returns a service whose HubSpot search answers with contacts, one
// per email, and an inbound-capable config on ws-1/tbl-1 mapping col_email and col_name.
func newCRMSyncInboundTestService(t *testing.T, direction, policy string, emails ...string) (*CRMSyncService, *InMemoryCRMSyncRepository, *fakeCRMSyncTableAdapter) {
	t.Helper()
	results := make([]map[string]interface{}, 0, len(emails))
	for i, email := range emails {
		results = append(results, map[string]interface{}{
			"id": "hs-" + string(rune('1'+i)),
			"properties": map[string]interface{}{
				"email":            email,
				"firstname":        "Remote",
				"lastmodifieddate": "2026-12-09T11:00:00Z",
			},
		})
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Path, "/search") {
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"results": results})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"results": []interface{}{}})
	}))
	t.Cleanup(srv.Close)

	repo := NewInMemoryCRMSyncRepository()
	adapter := newFakeCRMSyncTableAdapter()
	svc := NewCRMSyncService(repo, srv.URL, srv.Client())
	svc.SetCredentialResolver(&fakeCRMSyncCredResolver{tokens: map[string]string{"ws-1:c": "tok"}})
	svc.SetTableAdapter(adapter)
	if _, err := svc.CreateSyncConfig(context.Background(), &CRMSyncConfig{
		WorkspaceID: "ws-1", TableID: "tbl-1", ConnectionID: "c", Provider: CRMSyncProviderHubSpot, PortalID: "1",
		ObjectType: CRMSyncObjectContacts, Direction: direction, ConflictPolicy: policy,
		FieldMappings: map[string]string{"col_email": "email", "col_name": "firstname"},
	}); err != nil {
		t.Fatal(err)
	}
	return svc, repo, adapter
}

func TestCRMSyncInboundLinksExistingRowByEmail(t *testing.T) {
	ctx := context.Background()
	svc, repo, adapter := newCRMSyncInboundTestService(t, CRMSyncDirectionInbound, CRMSyncConflictCRMWins, "Alice@Example.com")
	adapter.SeedRow("tbl-1", "row-existing", map[string]interface{}{"col_email": "alice@example.com", "col_name": "Local"})

	res, err := svc.RunSync(ctx, "ws-1", "tbl-1")
	if err != nil {
		t.Fatalf("RunSync: %v", err)
	}
	if len(res.Errors) != 0 {
		t.Fatalf("unexpected errors: %v", res.Errors)
	}
	if got := len(adapter.rows["tbl-1"]); got != 1 {
		t.Fatalf("expected the existing row to be reused, table has %d rows", got)
	}
	if got := adapter.rows["tbl-1"]["row-existing"]["col_name"]; got != "Remote" {
		t.Fatalf("expected inbound value on the linked row, got %v", got)
	}
	cfg, _ := repo.GetSyncConfig(ctx, "ws-1", "tbl-1")
	rec, _ := repo.GetRecordMapByRowID(ctx, cfg.ID, "row-existing")
	if rec == nil || rec.ExternalRecordID != "hs-1" {
		t.Fatalf("expected row-existing to be mapped to hs-1, got %+v", rec)
	}
}

func TestCRMSyncInboundLinkKeepsLocalValuesWhenTexAuWins(t *testing.T) {
	ctx := context.Background()
	svc, repo, adapter := newCRMSyncInboundTestService(t, CRMSyncDirectionBidirectional, CRMSyncConflictTexAuWins, "alice@example.com")
	adapter.SeedRow("tbl-1", "row-existing", map[string]interface{}{"col_email": "alice@example.com", "col_name": "Local"})

	res, err := svc.RunSync(ctx, "ws-1", "tbl-1")
	if err != nil {
		t.Fatalf("RunSync: %v", err)
	}
	if got := len(adapter.rows["tbl-1"]); got != 1 {
		t.Fatalf("expected no duplicate row, table has %d rows", got)
	}
	if got := adapter.rows["tbl-1"]["row-existing"]["col_name"]; got != "Local" {
		t.Fatalf("expected the TexAu value to be kept, got %v", got)
	}
	if res.ConflictsSkipped != 1 {
		t.Fatalf("expected 1 conflict skipped, got %d", res.ConflictsSkipped)
	}
	cfg, _ := repo.GetSyncConfig(ctx, "ws-1", "tbl-1")
	if rec, _ := repo.GetRecordMapByExternalID(ctx, cfg.ID, "hs-1"); rec == nil || rec.TableRowID != "row-existing" {
		t.Fatalf("expected hs-1 to be mapped to row-existing, got %+v", rec)
	}
}

func TestCRMSyncInboundStopsAtRowLimit(t *testing.T) {
	ctx := context.Background()
	svc, _, adapter := newCRMSyncInboundTestService(t, CRMSyncDirectionInbound, CRMSyncConflictCRMWins,
		"a@example.com", "b@example.com", "c@example.com")
	// row-existing matches a@example.com, so linking it needs no new row.
	adapter.SeedRow("tbl-1", "row-existing", map[string]interface{}{"col_email": "a@example.com"})
	svc.SetRowBudget(func(context.Context, string, string) (int, int, error) { return 1, 2, nil })
	var notified []string
	svc.SetTableNotifier(func(_ context.Context, _ string, rowIDs []string) { notified = append(notified, rowIDs...) })

	res, err := svc.RunSync(ctx, "ws-1", "tbl-1")
	if err != nil {
		t.Fatalf("RunSync: %v", err)
	}
	if got := len(adapter.rows["tbl-1"]); got != 2 {
		t.Fatalf("expected 2 rows (1 linked, 1 created), got %d", got)
	}
	if res.PulledCount != 2 {
		t.Fatalf("expected 2 pulled, got %d", res.PulledCount)
	}
	if len(res.Errors) != 1 || !strings.Contains(res.Errors[0], "1 HubSpot records were not imported") {
		t.Fatalf("expected one row limit error, got %v", res.Errors)
	}
	if len(notified) != 2 {
		t.Fatalf("expected the notifier to get 2 row ids, got %v", notified)
	}
}

func TestCRMSyncInboundCreatesNoRowsWhenRowLimitUnknown(t *testing.T) {
	ctx := context.Background()
	svc, repo, adapter := newCRMSyncInboundTestService(t, CRMSyncDirectionInbound, CRMSyncConflictCRMWins, "a@example.com")
	svc.SetRowBudget(func(context.Context, string, string) (int, int, error) { return 0, 0, errors.New("db down") })

	res, err := svc.RunSync(ctx, "ws-1", "tbl-1")
	if err != nil {
		t.Fatalf("RunSync: %v", err)
	}
	if got := len(adapter.rows["tbl-1"]); got != 0 {
		t.Fatalf("expected no rows created, got %d", got)
	}
	if len(res.Errors) == 0 {
		t.Fatal("expected the failed limit check to be reported")
	}
	if cfg, _ := repo.GetSyncConfig(ctx, "ws-1", "tbl-1"); cfg.Cursor != "" {
		t.Fatalf("expected the cursor to stay unset so the records are retried, got %q", cfg.Cursor)
	}
}
