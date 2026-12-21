package services

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestCRMSyncFieldMappingsColumnOwnershipValidation(t *testing.T) {
	wsA := "ws-alpha"
	wsB := "ws-beta"
	repoStub := &crmSyncOwnershipRepoStub{
		tables: map[string]*models.TableInstance{
			"tbl-a": {ID: "tbl-a", WorkspaceID: wsA},
			"tbl-b": {ID: "tbl-b", WorkspaceID: wsB},
		},
		columns: map[string][]models.TableColumn{
			"tbl-a": {
				{ID: "col-a1", TableInstanceID: "tbl-a"},
			},
			"tbl-b": {
				{ID: "col-b1", TableInstanceID: "tbl-b"},
			},
		},
		connections: map[string]*models.WorkspaceApiKey{
			"conn-a": {
				ID:          "conn-a",
				WorkspaceID: &wsA,
				AuthConfig:  models.JSONB{"portal_id": "49123456"},
			},
		},
	}

	svc := &service{repo: repoStub}
	ctx := context.Background()

	// Seed valid config first so UpdateTableCRMSync can be exercised too.
	if _, err := svc.CreateTableCRMSync(ctx, &CRMSyncConfig{
		WorkspaceID:   wsA,
		TableID:       "tbl-a",
		ConnectionID:  "conn-a",
		ObjectType:    CRMSyncObjectContacts,
		FieldMappings: map[string]string{"col-a1": "email"},
	}); err != nil {
		t.Fatalf("CreateTableCRMSync with valid column failed: %v", err)
	}

	t.Run("rejects column belonging to another table on create and update", func(t *testing.T) {
		cfg := &CRMSyncConfig{
			WorkspaceID:  wsA,
			TableID:      "tbl-a",
			ConnectionID: "conn-a",
			ObjectType:   CRMSyncObjectContacts,
			FieldMappings: map[string]string{
				"col-a1": "email",
				"col-b1": "phone",
			},
		}
		if _, err := svc.CreateTableCRMSync(ctx, cfg); !errors.Is(err, ErrCRMSyncInvalidInput) {
			t.Fatalf("expected ErrCRMSyncInvalidInput on create, got %v", err)
		}
		if _, err := svc.UpdateTableCRMSync(ctx, cfg); !errors.Is(err, ErrCRMSyncInvalidInput) {
			t.Fatalf("expected ErrCRMSyncInvalidInput on update, got %v", err)
		}
	})

	t.Run("rejects unknown or empty column IDs", func(t *testing.T) {
		for _, mappings := range []map[string]string{
			{"col-missing": "email"},
			{"": "email"},
			{"   ": "email"},
		} {
			_, err := svc.CreateTableCRMSync(ctx, &CRMSyncConfig{
				WorkspaceID:   wsA,
				TableID:       "tbl-a",
				ConnectionID:  "conn-a",
				ObjectType:    CRMSyncObjectContacts,
				FieldMappings: mappings,
			})
			if !errors.Is(err, ErrCRMSyncInvalidInput) {
				t.Fatalf("mappings=%v: expected ErrCRMSyncInvalidInput, got %v", mappings, err)
			}
		}
	})

	t.Run("maps postgres invalid UUID error to ErrCRMSyncInvalidInput", func(t *testing.T) {
		repoStub.colLookupFn = func(context.Context, []string, string) ([]models.TableColumn, error) {
			return nil, errors.New(`ERROR: invalid input syntax for type uuid: "not-a-uuid" (SQLSTATE 22P02)`)
		}
		defer func() { repoStub.colLookupFn = nil }()

		_, err := svc.CreateTableCRMSync(ctx, &CRMSyncConfig{
			WorkspaceID:   wsA,
			TableID:       "tbl-a",
			ConnectionID:  "conn-a",
			ObjectType:    CRMSyncObjectContacts,
			FieldMappings: map[string]string{"not-a-uuid": "email"},
		})
		if !errors.Is(err, ErrCRMSyncInvalidInput) {
			t.Fatalf("expected ErrCRMSyncInvalidInput on invalid UUID syntax, got %v", err)
		}
	})
}

type fakeOAuthRefresher struct {
	calls int32
	fn    func(ctx context.Context, workspaceID, connectionID string) (*responses.IntegrationConnectionResponse, error)
}

func (f *fakeOAuthRefresher) RefreshIntegrationToken(ctx context.Context, workspaceID, connectionID string) (*responses.IntegrationConnectionResponse, error) {
	atomic.AddInt32(&f.calls, 1)
	if f.fn != nil {
		return f.fn(ctx, workspaceID, connectionID)
	}
	return &responses.IntegrationConnectionResponse{}, nil
}

func TestServiceCRMSyncCredentialResolver_TokenRefresh(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	wsID := "ws-1"
	pkgID := "pkg-hubspot"
	orgID := "org-1"
	connID := "conn-hs"

	setup := func(expiresAt string, creds *clients.CrmCredentials) (*serviceCRMSyncCredentialResolver, *fakeSecretsManagerClient, *fakeOAuthRefresher) {
		raw, _ := json.Marshal(creds)
		sm := &fakeSecretsManagerClient{
			stored: map[string]interface{}{
				orgID + "/" + wsID + "/" + pkgID: string(raw),
			},
		}

		authCfg := models.JSONB{"auth_type": "oauth2"}
		if expiresAt != "" {
			authCfg["expires_at"] = expiresAt
		}
		apiKey := &models.WorkspaceApiKey{
			ID:             connID,
			OrganizationID: orgID,
			WorkspaceID:    &wsID,
			PackageID:      pkgID,
			AuthConfig:     authCfg,
		}
		repo := &crmSyncOwnershipRepoStub{
			connections: map[string]*models.WorkspaceApiKey{connID: apiKey},
		}
		refresher := &fakeOAuthRefresher{
			fn: func(ctx context.Context, wID, cID string) (*responses.IntegrationConnectionResponse, error) {
				updated := &clients.CrmCredentials{
					AccessToken:  "fresh-access-token",
					RefreshToken: "fresh-refresh-token",
					ExpiresIn:    1800,
					IssuedAt:     now.Format(time.RFC3339),
				}
				_ = sm.Update(ctx, orgID, wID+"/"+pkgID, updated)
				apiKey.AuthConfig["expires_at"] = now.Add(30 * time.Minute).Format(time.RFC3339)
				return &responses.IntegrationConnectionResponse{ID: cID}, nil
			},
		}
		resolver := &serviceCRMSyncCredentialResolver{
			repo:                 repo,
			secretsManagerClient: sm,
			refresher:            refresher,
			nowFn:                func() time.Time { return now },
		}
		return resolver, sm, refresher
	}

	t.Run("valid token (>2m remaining) is returned without refresh", func(t *testing.T) {
		resolver, _, refresher := setup(
			now.Add(10*time.Minute).Format(time.RFC3339),
			&clients.CrmCredentials{AccessToken: "valid-tok", RefreshToken: "rt-1"},
		)
		tok, err := resolver.ResolveAccessToken(context.Background(), wsID, connID)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if tok != "valid-tok" {
			t.Fatalf("expected valid-tok, got %q", tok)
		}
		if atomic.LoadInt32(&refresher.calls) != 0 {
			t.Fatalf("expected 0 refresh calls, got %d", refresher.calls)
		}
	})

	t.Run("token expiring within 2 minutes triggers refresh", func(t *testing.T) {
		resolver, _, refresher := setup(
			now.Add(90*time.Second).Format(time.RFC3339),
			&clients.CrmCredentials{AccessToken: "expiring-tok", RefreshToken: "rt-1"},
		)
		tok, err := resolver.ResolveAccessToken(context.Background(), wsID, connID)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if tok != "fresh-access-token" {
			t.Fatalf("expected fresh-access-token, got %q", tok)
		}
		if atomic.LoadInt32(&refresher.calls) != 1 {
			t.Fatalf("expected 1 refresh call, got %d", refresher.calls)
		}
	})

	t.Run("expired token via IssuedAt+ExpiresIn triggers refresh", func(t *testing.T) {
		resolver, _, refresher := setup(
			"",
			&clients.CrmCredentials{
				AccessToken:  "old-tok",
				RefreshToken: "rt-1",
				IssuedAt:     now.Add(-40 * time.Minute).Format(time.RFC3339),
				ExpiresIn:    1800, // expired 10 minutes ago
			},
		)
		tok, err := resolver.ResolveAccessToken(context.Background(), wsID, connID)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if tok != "fresh-access-token" {
			t.Fatalf("expected fresh-access-token, got %q", tok)
		}
		if atomic.LoadInt32(&refresher.calls) != 1 {
			t.Fatalf("expected 1 refresh call, got %d", refresher.calls)
		}
	})

	t.Run("expired token without refresh token does not fail or refresh", func(t *testing.T) {
		resolver, _, refresher := setup(
			now.Add(-5*time.Minute).Format(time.RFC3339),
			&clients.CrmCredentials{AccessToken: "static-tok", RefreshToken: ""},
		)
		tok, err := resolver.ResolveAccessToken(context.Background(), wsID, connID)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if tok != "static-tok" {
			t.Fatalf("expected static-tok, got %q", tok)
		}
		if atomic.LoadInt32(&refresher.calls) != 0 {
			t.Fatalf("expected 0 refresh calls, got %d", refresher.calls)
		}
	})

	t.Run("end-to-end service crmSync resolver refreshes expired token via RefreshIntegrationToken", func(t *testing.T) {
		t.Setenv("TEST_HS_RESOLVER_CLIENT_ID", "cid-hs")
		t.Setenv("TEST_HS_RESOLVER_CLIENT_SECRET", "csec-hs")

		var refreshHits int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			atomic.AddInt32(&refreshHits, 1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"access_token":"hs-rotated-tok","refresh_token":"hs-rotated-rt","token_type":"Bearer","expires_in":1800}`))
		}))
		t.Cleanup(srv.Close)

		secretRef := wsID + "/" + pkgID
		pkg := &models.ActionPackage{
			ID:         pkgID,
			PackageKey: "HubspotPackage",
			AuthConfig: []byte(`{"type":"oauth2","endpoints":{"token":"` + srv.URL + `"},"client":{"idEnv":"TEST_HS_RESOLVER_CLIENT_ID","secretEnv":"TEST_HS_RESOLVER_CLIENT_SECRET"}}`),
		}
		apiKey := &models.WorkspaceApiKey{
			ID:                      connID,
			OrganizationID:          orgID,
			WorkspaceID:             &wsID,
			PackageID:               pkgID,
			Package:                 pkg,
			ExternalSecretReference: &secretRef,
			AuthConfig: models.JSONB{
				"auth_type":  "oauth2",
				"expires_at": time.Now().Add(-1 * time.Minute).Format(time.RFC3339),
			},
		}
		creds := &clients.CrmCredentials{
			AccessToken:  "hs-expired-tok",
			RefreshToken: "hs-rt-1",
		}
		svc, _, _, _ := newIntegrationConnTestService(t, apiKey, pkg, creds)
		tok, err := svc.crmSync().credResolver.ResolveAccessToken(context.Background(), wsID, connID)
		if err != nil {
			t.Fatalf("ResolveAccessToken failed: %v", err)
		}
		if tok != "hs-rotated-tok" {
			t.Fatalf("expected hs-rotated-tok, got %q", tok)
		}
		if atomic.LoadInt32(&refreshHits) != 1 {
			t.Fatalf("expected 1 OAuth refresh call, got %d", refreshHits)
		}
	})
}

type blockingAdvisoryRepo struct {
	*InMemoryCRMSyncRepository
	mu     sync.Mutex
	locked map[string]bool
	waits  int32
}

func (r *blockingAdvisoryRepo) TryLockSyncConfig(_ context.Context, configID string) (func(), bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.locked == nil {
		r.locked = make(map[string]bool)
	}
	if r.locked[configID] {
		atomic.AddInt32(&r.waits, 1)
		return nil, false, nil
	}
	r.locked[configID] = true
	return func() {
		r.mu.Lock()
		delete(r.locked, configID)
		r.mu.Unlock()
	}, true, nil
}

func TestCRMSyncWebhookSerializesFieldsAndWaitsOnAdvisoryLock(t *testing.T) {
	ctx := context.Background()

	t.Run("concurrent propertyChange webhooks do not clobber LastSyncedFields", func(t *testing.T) {
		repo := NewInMemoryCRMSyncRepository()
		adapter := newFakeCRMSyncTableAdapter()
		svc := NewCRMSyncService(repo, "http://unused", http.DefaultClient)
		svc.SetTableAdapter(adapter)

		cfg, err := svc.CreateSyncConfig(ctx, &CRMSyncConfig{
			WorkspaceID: "ws-1", TableID: "tbl-1", ConnectionID: "c", Provider: CRMSyncProviderHubSpot, PortalID: "42",
			ObjectType: CRMSyncObjectContacts, Direction: CRMSyncDirectionBidirectional,
			FieldMappings: map[string]string{
				"col_email": "email",
				"col_phone": "phone",
				"col_city":  "city",
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		adapter.SeedRow("tbl-1", "row-1", map[string]interface{}{"col_email": "a@example.com"})
		_ = repo.UpsertRecordMap(ctx, &CRMSyncRecordMap{
			SyncConfigID: cfg.ID, TableRowID: "row-1", ExternalRecordID: "101",
			LastSyncedFields: map[string]string{"email": "a@example.com"},
			LastSyncedHash:   computeSyncFieldHashFromStrings(map[string]string{"email": "a@example.com"}),
		})

		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, err := svc.ProcessHubSpotWebhookEvents(ctx, []HubSpotWebhookEvent{
				{PortalID: 42, SubscriptionType: "contact.propertyChange", ObjectID: 101, PropertyName: "phone", PropertyValue: "+15550001111", OccurredAt: 1000},
			})
			if err != nil {
				t.Errorf("phone webhook error: %v", err)
			}
		}()
		go func() {
			defer wg.Done()
			_, err := svc.ProcessHubSpotWebhookEvents(ctx, []HubSpotWebhookEvent{
				{PortalID: 42, SubscriptionType: "contact.propertyChange", ObjectID: 101, PropertyName: "city", PropertyValue: "Austin", OccurredAt: 1000},
			})
			if err != nil {
				t.Errorf("city webhook error: %v", err)
			}
		}()
		wg.Wait()

		rec, err := repo.GetRecordMapByExternalID(ctx, cfg.ID, "101")
		if err != nil || rec == nil {
			t.Fatalf("expected record map, got rec=%v err=%v", rec, err)
		}
		wantFields := map[string]string{"email": "a@example.com", "phone": "+15550001111", "city": "Austin"}
		for k, want := range wantFields {
			if rec.LastSyncedFields[k] != want {
				t.Fatalf("missing or clobbered field %s: got %+v", k, rec.LastSyncedFields)
			}
		}
		if rec.LastSyncedHash != computeSyncFieldHashFromStrings(wantFields) {
			t.Fatalf("hash mismatch after concurrent webhooks: got %s", rec.LastSyncedHash)
		}
	})

	t.Run("webhook waits when poll holds advisory lock instead of dropping event", func(t *testing.T) {
		repo := &blockingAdvisoryRepo{InMemoryCRMSyncRepository: NewInMemoryCRMSyncRepository()}
		adapter := newFakeCRMSyncTableAdapter()
		svc := NewCRMSyncService(repo, "http://unused", http.DefaultClient)
		svc.SetTableAdapter(adapter)

		cfg, err := svc.CreateSyncConfig(ctx, &CRMSyncConfig{
			WorkspaceID: "ws-1", TableID: "tbl-1", ConnectionID: "c", Provider: CRMSyncProviderHubSpot, PortalID: "42",
			ObjectType: CRMSyncObjectContacts, Direction: CRMSyncDirectionBidirectional,
			FieldMappings: map[string]string{"col_email": "email"},
		})
		if err != nil {
			t.Fatal(err)
		}
		adapter.SeedRow("tbl-1", "row-1", map[string]interface{}{"col_email": "old@example.com"})
		_ = repo.UpsertRecordMap(ctx, &CRMSyncRecordMap{
			SyncConfigID: cfg.ID, TableRowID: "row-1", ExternalRecordID: "101",
			LastSyncedFields: map[string]string{"email": "old@example.com"},
		})

		releasePollLock, acquired, err := repo.TryLockSyncConfig(ctx, cfg.ID)
		if err != nil || !acquired {
			t.Fatalf("failed to take advisory lock: acquired=%v err=%v", acquired, err)
		}
		go func() {
			time.Sleep(35 * time.Millisecond)
			releasePollLock()
		}()

		res, err := svc.ProcessHubSpotWebhookEvents(ctx, []HubSpotWebhookEvent{
			{PortalID: 42, SubscriptionType: "contact.propertyChange", ObjectID: 101, PropertyName: "email", PropertyValue: "new@example.com", OccurredAt: 1000},
		})
		if err != nil {
			t.Fatalf("ProcessHubSpotWebhookEvents failed: %v", err)
		}
		if res.Processed != 1 || adapter.rows["tbl-1"]["row-1"]["col_email"] != "new@example.com" {
			t.Fatalf("expected webhook to wait and apply update, res=%+v rows=%+v", res, adapter.rows["tbl-1"])
		}
		if atomic.LoadInt32(&repo.waits) == 0 {
			t.Fatal("expected webhook to retry advisory lock while poll held it")
		}
	})

	t.Run("OccurredAt==0 leaves remoteUpdatedAt zero so last_write_wins does not treat event as 1970", func(t *testing.T) {
		repo := NewInMemoryCRMSyncRepository()
		adapter := newFakeCRMSyncTableAdapter()
		adapter.updatedAt = map[string]time.Time{"row-1": time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)}
		svc := NewCRMSyncService(repo, "http://unused", http.DefaultClient)
		svc.SetTableAdapter(adapter)

		cfg, err := svc.CreateSyncConfig(ctx, &CRMSyncConfig{
			WorkspaceID: "ws-1", TableID: "tbl-1", ConnectionID: "c", Provider: CRMSyncProviderHubSpot, PortalID: "42",
			ObjectType: CRMSyncObjectContacts, Direction: CRMSyncDirectionBidirectional, ConflictPolicy: CRMSyncConflictLastWriteWins,
			FieldMappings: map[string]string{"col_email": "email"},
		})
		if err != nil {
			t.Fatal(err)
		}
		adapter.SeedRow("tbl-1", "row-1", map[string]interface{}{"col_email": "local@example.com"})
		_ = repo.UpsertRecordMap(ctx, &CRMSyncRecordMap{
			SyncConfigID: cfg.ID, TableRowID: "row-1", ExternalRecordID: "101",
			LastSyncedFields: map[string]string{"email": "old@example.com"},
		})

		res, err := svc.ProcessHubSpotWebhookEvents(ctx, []HubSpotWebhookEvent{
			{PortalID: 42, SubscriptionType: "contact.propertyChange", ObjectID: 101, PropertyName: "email", PropertyValue: "remote@example.com", OccurredAt: 0},
		})
		if err != nil {
			t.Fatalf("ProcessHubSpotWebhookEvents failed: %v", err)
		}
		if res.ConflictsSkipped != 0 || adapter.rows["tbl-1"]["row-1"]["col_email"] != "remote@example.com" {
			t.Fatalf("OccurredAt==0 must not lose to local timestamp as 1970-01-01: res=%+v rows=%+v", res, adapter.rows["tbl-1"])
		}
	})
}

type failingCRMSyncAdapter struct {
	*fakeCRMSyncTableAdapter
	loadErr   error
	upsertErr error
}

func (a *failingCRMSyncAdapter) LoadTableRows(ctx context.Context, tableID string, columnIDs []string) ([]CRMSyncTableRow, error) {
	if a.loadErr != nil {
		return nil, a.loadErr
	}
	return a.fakeCRMSyncTableAdapter.LoadTableRows(ctx, tableID, columnIDs)
}

func (a *failingCRMSyncAdapter) UpsertRowCells(ctx context.Context, tableID string, rowID string, columnValues map[string]interface{}) (string, error) {
	if a.upsertErr != nil {
		return "", a.upsertErr
	}
	return a.fakeCRMSyncTableAdapter.UpsertRowCells(ctx, tableID, rowID, columnValues)
}

type failingUpsertMapRepo struct {
	*InMemoryCRMSyncRepository
	upsertMapErr error
}

func (r *failingUpsertMapRepo) UpsertRecordMap(ctx context.Context, rec *CRMSyncRecordMap) error {
	if r.upsertMapErr != nil {
		return r.upsertMapErr
	}
	return r.InMemoryCRMSyncRepository.UpsertRecordMap(ctx, rec)
}

func TestCRMSyncRunSyncDoesNotAdvanceCursorOnInboundFailures(t *testing.T) {
	ctx := context.Background()
	const initialCursor = "2026-12-09T10:00:00Z"
	const nextCursor = "2026-12-09T11:00:00Z"

	newPollServer := func() *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"results": []map[string]interface{}{
					{
						"id": "hs-1",
						"properties": map[string]interface{}{
							"email":            "alice@example.com",
							"lastmodifieddate": nextCursor,
						},
					},
				},
			})
		}))
	}

	t.Run("LoadTableRows failure keeps cursor", func(t *testing.T) {
		srv := newPollServer()
		defer srv.Close()

		repo := NewInMemoryCRMSyncRepository()
		adapter := &failingCRMSyncAdapter{
			fakeCRMSyncTableAdapter: newFakeCRMSyncTableAdapter(),
			loadErr:                 errors.New("db read timeout"),
		}
		svc := NewCRMSyncService(repo, srv.URL, srv.Client())
		svc.SetCredentialResolver(&fakeCRMSyncCredResolver{tokens: map[string]string{"ws-1:c": "tok"}})
		svc.SetTableAdapter(adapter)

		if _, err := svc.CreateSyncConfig(ctx, &CRMSyncConfig{
			WorkspaceID: "ws-1", TableID: "tbl-1", ConnectionID: "c", Provider: CRMSyncProviderHubSpot, PortalID: "1",
			ObjectType: CRMSyncObjectContacts, Direction: CRMSyncDirectionBidirectional,
			Cursor: initialCursor, FieldMappings: map[string]string{"col_email": "email"},
		}); err != nil {
			t.Fatal(err)
		}

		res, err := svc.RunSync(ctx, "ws-1", "tbl-1")
		if err != nil {
			t.Fatalf("RunSync returned fatal error: %v", err)
		}
		if len(res.Errors) == 0 {
			t.Fatal("expected error recorded in RunSync result")
		}
		got, _ := repo.GetSyncConfig(ctx, "ws-1", "tbl-1")
		if got.Cursor != initialCursor {
			t.Fatalf("expected cursor to remain %q after LoadTableRows error, got %q", initialCursor, got.Cursor)
		}
	})

	t.Run("UpsertRowCells failure keeps cursor", func(t *testing.T) {
		srv := newPollServer()
		defer srv.Close()

		repo := NewInMemoryCRMSyncRepository()
		adapter := &failingCRMSyncAdapter{
			fakeCRMSyncTableAdapter: newFakeCRMSyncTableAdapter(),
			upsertErr:               errors.New("cell upsert failed"),
		}
		svc := NewCRMSyncService(repo, srv.URL, srv.Client())
		svc.SetCredentialResolver(&fakeCRMSyncCredResolver{tokens: map[string]string{"ws-1:c": "tok"}})
		svc.SetTableAdapter(adapter)

		if _, err := svc.CreateSyncConfig(ctx, &CRMSyncConfig{
			WorkspaceID: "ws-1", TableID: "tbl-1", ConnectionID: "c", Provider: CRMSyncProviderHubSpot, PortalID: "1",
			ObjectType: CRMSyncObjectContacts, Direction: CRMSyncDirectionInbound,
			Cursor: initialCursor, FieldMappings: map[string]string{"col_email": "email"},
		}); err != nil {
			t.Fatal(err)
		}

		if _, err := svc.RunSync(ctx, "ws-1", "tbl-1"); err != nil {
			t.Fatalf("RunSync returned fatal error: %v", err)
		}
		got, _ := repo.GetSyncConfig(ctx, "ws-1", "tbl-1")
		if got.Cursor != initialCursor {
			t.Fatalf("expected cursor to remain %q after UpsertRowCells error, got %q", initialCursor, got.Cursor)
		}
	})

	t.Run("UpsertRecordMap failure keeps cursor", func(t *testing.T) {
		srv := newPollServer()
		defer srv.Close()

		repo := &failingUpsertMapRepo{
			InMemoryCRMSyncRepository: NewInMemoryCRMSyncRepository(),
			upsertMapErr:              errors.New("record map constraint failed"),
		}
		adapter := newFakeCRMSyncTableAdapter()
		svc := NewCRMSyncService(repo, srv.URL, srv.Client())
		svc.SetCredentialResolver(&fakeCRMSyncCredResolver{tokens: map[string]string{"ws-1:c": "tok"}})
		svc.SetTableAdapter(adapter)

		if _, err := svc.CreateSyncConfig(ctx, &CRMSyncConfig{
			WorkspaceID: "ws-1", TableID: "tbl-1", ConnectionID: "c", Provider: CRMSyncProviderHubSpot, PortalID: "1",
			ObjectType: CRMSyncObjectContacts, Direction: CRMSyncDirectionInbound,
			Cursor: initialCursor, FieldMappings: map[string]string{"col_email": "email"},
		}); err != nil {
			t.Fatal(err)
		}

		if _, err := svc.RunSync(ctx, "ws-1", "tbl-1"); err != nil {
			t.Fatalf("RunSync returned fatal error: %v", err)
		}
		got, _ := repo.GetSyncConfig(ctx, "ws-1", "tbl-1")
		if got.Cursor != initialCursor {
			t.Fatalf("expected cursor to remain %q after UpsertRecordMap error, got %q", initialCursor, got.Cursor)
		}
	})
}

func TestValidateSyncConfig_RejectsUnsupportedProvider(t *testing.T) {
	base := func(provider string) *CRMSyncConfig {
		return &CRMSyncConfig{
			WorkspaceID:   "ws",
			TableID:       "tbl",
			ConnectionID:  "conn",
			Provider:      provider,
			PortalID:      "123",
			ObjectType:    CRMSyncObjectContacts,
			FieldMappings: map[string]string{"col": "email"},
		}
	}
	if err := ValidateSyncConfig(base("")); err != nil {
		t.Fatalf("empty provider should default to hubspot, got %v", err)
	}
	if err := ValidateSyncConfig(base("hubspot")); err != nil {
		t.Fatalf("hubspot provider should be valid, got %v", err)
	}
	for _, bad := range []string{"salesforce", "pipedrive", "HubSpot"} {
		if err := ValidateSyncConfig(base(bad)); !errors.Is(err, ErrCRMSyncInvalidInput) {
			t.Fatalf("provider %q should return ErrCRMSyncInvalidInput, got %v", bad, err)
		}
	}
}

func TestPollHubSpotChanges_MixedTimestampFormatsCursorComparison(t *testing.T) {
	// Record 1: newer epoch-ms modVal (1700000000200).
	// Record 2: older epoch-ms modVal (1700000000100) + ISO updatedAt ("2023-11-14T22:13:20.100Z", which starts with '2' > '1').
	// Record 3: empty modVal + older ISO updatedAt ("2023-11-14T22:13:20.050Z").
	// Record 4: empty modVal + genuinely newer ISO updatedAt ("2023-11-14T22:13:21.000Z" == 1700000001000 ms).
	t.Run("does not fall back to UpdatedAt when modVal is present and older", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"results": []map[string]interface{}{
					{
						"id":         "1",
						"updatedAt":  "2023-11-14T22:13:20.200Z",
						"properties": map[string]interface{}{"email": "a@example.com", "lastmodifieddate": "1700000000200"},
					},
					{
						"id":         "2",
						"updatedAt":  "2023-11-14T22:13:20.100Z",
						"properties": map[string]interface{}{"email": "b@example.com", "lastmodifieddate": "1700000000100"},
					},
				},
			})
		}))
		defer srv.Close()

		svc := NewCRMSyncService(NewInMemoryCRMSyncRepository(), srv.URL, srv.Client())
		cfg := &CRMSyncConfig{ObjectType: CRMSyncObjectContacts, FieldMappings: map[string]string{"c": "email"}}
		res, err := svc.PollHubSpotChanges(context.Background(), cfg, "tok", "1700000000000")
		if err != nil {
			t.Fatalf("PollHubSpotChanges failed: %v", err)
		}
		if res.NextCursor != "1700000000200" {
			t.Fatalf("expected NextCursor=1700000000200, got %q", res.NextCursor)
		}
	})

	t.Run("compares epoch-ms and ISO-8601 updatedAt chronologically when modVal is empty", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"results": []map[string]interface{}{
					{
						"id":         "1",
						"updatedAt":  "2023-11-14T22:13:20.050Z", // 1700000000050 ms (< 1700000000200 ms)
						"properties": map[string]interface{}{"email": "a@example.com"},
					},
				},
			})
		}))
		defer srv.Close()

		svc := NewCRMSyncService(NewInMemoryCRMSyncRepository(), srv.URL, srv.Client())
		cfg := &CRMSyncConfig{ObjectType: CRMSyncObjectContacts, FieldMappings: map[string]string{"c": "email"}}
		res, err := svc.PollHubSpotChanges(context.Background(), cfg, "tok", "1700000000200")
		if err != nil {
			t.Fatalf("PollHubSpotChanges failed: %v", err)
		}
		if res.NextCursor != "1700000000200" {
			t.Fatalf("older ISO updatedAt must not overwrite newer epoch-ms cursor, got %q", res.NextCursor)
		}
	})
}

type recordedSQL struct {
	query string
	args  []driver.Value
}

type sqlCaptureState struct {
	mu      sync.Mutex
	queries []recordedSQL
	txCount int
	commits int
}

type captureDriver struct{ state *sqlCaptureState }

func (d *captureDriver) Open(string) (driver.Conn, error) {
	return &captureConn{state: d.state}, nil
}

type captureConnector struct{ state *sqlCaptureState }

func (c *captureConnector) Connect(context.Context) (driver.Conn, error) {
	return &captureConn{state: c.state}, nil
}

func (c *captureConnector) Driver() driver.Driver {
	return &captureDriver{state: c.state}
}

type captureConn struct{ state *sqlCaptureState }

func (c *captureConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("unused") }
func (c *captureConn) Close() error                        { return nil }
func (c *captureConn) Begin() (driver.Tx, error) {
	return c.BeginTx(context.Background(), driver.TxOptions{})
}
func (c *captureConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	c.state.mu.Lock()
	c.state.txCount++
	c.state.mu.Unlock()
	return &captureTx{state: c.state}, nil
}
func (c *captureConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	vals := make([]driver.Value, len(args))
	for i, a := range args {
		vals[i] = a.Value
	}
	c.state.mu.Lock()
	c.state.queries = append(c.state.queries, recordedSQL{query: query, args: vals})
	c.state.mu.Unlock()
	return driver.RowsAffected(1), nil
}
func (c *captureConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	vals := make([]driver.Value, len(args))
	for i, a := range args {
		vals[i] = a.Value
	}
	c.state.mu.Lock()
	c.state.queries = append(c.state.queries, recordedSQL{query: query, args: vals})
	c.state.mu.Unlock()
	return &emptyRows{}, nil
}

type captureTx struct{ state *sqlCaptureState }

func (t *captureTx) Commit() error {
	t.state.mu.Lock()
	t.state.commits++
	t.state.mu.Unlock()
	return nil
}
func (t *captureTx) Rollback() error { return nil }

type emptyRows struct{}

func (r *emptyRows) Columns() []string         { return nil }
func (r *emptyRows) Close() error              { return nil }
func (r *emptyRows) Next([]driver.Value) error { return io.EOF }

func TestCRMSyncUpsertRecordMap_HandlesBothUniqueConstraints(t *testing.T) {
	ctx := context.Background()

	t.Run("PostgresCRMSyncRepository deletes stale table_row_id mapping inside transaction", func(t *testing.T) {
		state := &sqlCaptureState{}
		sqlDB := sql.OpenDB(&captureConnector{state: state})
		defer func() { _ = sqlDB.Close() }()

		gormDB, err := gorm.Open(postgres.New(postgres.Config{
			Conn:                 sqlDB,
			PreferSimpleProtocol: true,
		}), &gorm.Config{})
		if err != nil {
			t.Fatalf("gorm.Open failed: %v", err)
		}

		repo := NewPostgresCRMSyncRepository(gormDB)
		err = repo.UpsertRecordMap(ctx, &CRMSyncRecordMap{
			SyncConfigID:     "cfg-1",
			TableRowID:       "row-1",
			ExternalRecordID: "ext-new",
			LastSyncedHash:   "abc",
			LastSyncedFields: map[string]string{"email": "a@example.com"},
			LastSyncOrigin:   CRMSyncOriginOutbound,
		})
		if err != nil {
			t.Fatalf("UpsertRecordMap failed: %v", err)
		}

		if state.txCount != 1 || state.commits != 1 {
			t.Fatalf("expected 1 committed transaction, got tx=%d commits=%d", state.txCount, state.commits)
		}
		if len(state.queries) != 2 {
			t.Fatalf("expected 2 statements (DELETE stale + INSERT ON CONFLICT), got %d: %+v", len(state.queries), state.queries)
		}
		delQ := state.queries[0].query
		if !strings.Contains(delQ, "DELETE FROM") ||
			!strings.Contains(delQ, "sync_config_id =") ||
			!strings.Contains(delQ, "table_row_id =") ||
			!strings.Contains(delQ, "external_record_id <>") {
			t.Fatalf("unexpected delete SQL: %s", delQ)
		}
		if len(state.queries[0].args) != 3 ||
			state.queries[0].args[0] != "cfg-1" ||
			state.queries[0].args[1] != "row-1" ||
			state.queries[0].args[2] != "ext-new" {
			t.Fatalf("unexpected delete args: %+v", state.queries[0].args)
		}
		insQ := state.queries[1].query
		if !strings.Contains(insQ, "INSERT INTO") || !strings.Contains(insQ, "ON CONFLICT") {
			t.Fatalf("unexpected upsert SQL: %s", insQ)
		}
	})

	t.Run("InMemoryCRMSyncRepository replaces stale table_row_id mapping", func(t *testing.T) {
		repo := NewInMemoryCRMSyncRepository()
		if err := repo.UpsertRecordMap(ctx, &CRMSyncRecordMap{
			SyncConfigID: "cfg-1", TableRowID: "row-1", ExternalRecordID: "ext-old", LastSyncedHash: "h1",
		}); err != nil {
			t.Fatal(err)
		}
		if err := repo.UpsertRecordMap(ctx, &CRMSyncRecordMap{
			SyncConfigID: "cfg-1", TableRowID: "row-1", ExternalRecordID: "ext-new", LastSyncedHash: "h2",
		}); err != nil {
			t.Fatal(err)
		}
		oldRec, _ := repo.GetRecordMapByExternalID(ctx, "cfg-1", "ext-old")
		if oldRec != nil {
			t.Fatalf("expected stale ext-old mapping to be removed, got %+v", oldRec)
		}
		byRow, _ := repo.GetRecordMapByRowID(ctx, "cfg-1", "row-1")
		if byRow == nil || byRow.ExternalRecordID != "ext-new" {
			t.Fatalf("expected row-1 mapped to ext-new, got %+v", byRow)
		}
	})
}
