package services

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/composio"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

type fakeComposioClient struct {
	createLinkFn  func(ctx context.Context, req composio.ConnectLinkRequest) (*composio.ConnectLinkResponse, error)
	managedAuthFn func(ctx context.Context, toolkit string) (string, error)
	getAccountFn  func(ctx context.Context, connectedAccountID string) (*composio.ConnectedAccount, error)
	deleteFn      func(ctx context.Context, connectedAccountID string) error
	createCalls   []composio.ConnectLinkRequest
	getCalls      []string
	deleteCalls   []string
	callOrderLog  []string
}

func (f *fakeComposioClient) HealthCheck(ctx context.Context) error { return nil }

func (f *fakeComposioClient) ManagedAuthConfigID(ctx context.Context, toolkit string) (string, error) {
	f.callOrderLog = append(f.callOrderLog, "composio.ManagedAuthConfigID")
	if f.managedAuthFn != nil {
		return f.managedAuthFn(ctx, toolkit)
	}
	return "ac_managed_" + toolkit, nil
}

func (f *fakeComposioClient) CreateConnectLink(ctx context.Context, req composio.ConnectLinkRequest) (*composio.ConnectLinkResponse, error) {
	f.createCalls = append(f.createCalls, req)
	f.callOrderLog = append(f.callOrderLog, "composio.CreateConnectLink")
	if f.createLinkFn != nil {
		return f.createLinkFn(ctx, req)
	}
	return &composio.ConnectLinkResponse{
		ConnectedAccountID: "ca_default",
		RedirectURL:        "https://connect.composio.dev/link/default",
	}, nil
}

func (f *fakeComposioClient) GetConnectedAccount(ctx context.Context, connectedAccountID string) (*composio.ConnectedAccount, error) {
	f.getCalls = append(f.getCalls, connectedAccountID)
	f.callOrderLog = append(f.callOrderLog, "composio.GetConnectedAccount")
	if f.getAccountFn != nil {
		return f.getAccountFn(ctx, connectedAccountID)
	}
	return nil, errors.New("unexpected GetConnectedAccount call")
}

func (f *fakeComposioClient) DeleteConnectedAccount(ctx context.Context, connectedAccountID string) error {
	f.deleteCalls = append(f.deleteCalls, connectedAccountID)
	f.callOrderLog = append(f.callOrderLog, "composio.DeleteConnectedAccount")
	if f.deleteFn != nil {
		return f.deleteFn(ctx, connectedAccountID)
	}
	return nil
}

func (f *fakeComposioClient) ExecuteTool(ctx context.Context, toolSlug string, req composio.ExecuteToolRequest) (*composio.ExecuteToolResponse, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeComposioClient) ExecuteProxy(ctx context.Context, req composio.ExecuteProxyRequest) (*composio.ExecuteProxyResponse, error) {
	return nil, errors.New("not implemented")
}

type composioRepoStub struct {
	*nopRepo
	pkg          *models.ActionPackage
	packages     []models.ActionPackage
	connections  []models.WorkspaceApiKey
	createdKey   *models.WorkspaceApiKey
	existingKey  *models.WorkspaceApiKey
	updatedID    string
	updatedCols  map[string]interface{}
	deletedID    string
	callOrderLog *[]string
}

func (r *composioRepoStub) GetPackagesWithAuthConfig(ctx context.Context) ([]models.ActionPackage, error) {
	if len(r.packages) > 0 {
		return r.packages, nil
	}
	if r.pkg != nil {
		return []models.ActionPackage{*r.pkg}, nil
	}
	return nil, nil
}

func (r *composioRepoStub) GetPackageByID(ctx context.Context, id string) (*models.ActionPackage, error) {
	if r.pkg != nil && r.pkg.ID == id {
		return r.pkg, nil
	}
	return nil, errors.New("package not found")
}

func (r *composioRepoStub) GetWorkspaceIntegrationConnections(ctx context.Context, workspaceID string, packageID string) ([]models.WorkspaceApiKey, error) {
	return r.connections, nil
}

func (r *composioRepoStub) GetWorkspaceIntegrationConnection(ctx context.Context, workspaceID, packageID string) (*models.WorkspaceApiKey, error) {
	return nil, nil
}

func (r *composioRepoStub) CreateWorkspaceApiKey(ctx context.Context, key *models.WorkspaceApiKey) error {
	if key.ID == "" {
		key.ID = "key-created-1"
	}
	r.createdKey = key
	if r.callOrderLog != nil {
		*r.callOrderLog = append(*r.callOrderLog, "repo.CreateWorkspaceApiKey")
	}
	return nil
}

func (r *composioRepoStub) GetWorkspaceApiKeyByIDAndWorkspace(ctx context.Context, id, workspaceID string) (*models.WorkspaceApiKey, error) {
	if r.existingKey != nil && r.existingKey.ID == id {
		return r.existingKey, nil
	}
	return nil, errors.New("connection not found")
}

func (r *composioRepoStub) UpdateWorkspaceApiKey(ctx context.Context, id string, updates map[string]interface{}) error {
	r.updatedID = id
	r.updatedCols = updates
	return nil
}

func (r *composioRepoStub) DeleteWorkspaceApiKey(ctx context.Context, id string) error {
	r.deletedID = id
	if r.callOrderLog != nil {
		*r.callOrderLog = append(*r.callOrderLog, "repo.DeleteWorkspaceApiKey")
	}
	return nil
}

func newComposioTestService(cfg *entities.Config, repo *composioRepoStub, compClient composio.Client) (*service, *integrationMemRedis) {
	logger := logrus.New()
	logger.SetOutput(io.Discard)
	mr := &integrationMemRedis{data: map[string]string{}}
	svc := &service{
		config:         cfg,
		repo:           repo,
		redisClient:    mr,
		composioClient: compClient,
		logger:         &clients.Logger{Logger: logger},
	}
	return svc, mr
}

func sampleSalesforceComposioPackage() *models.ActionPackage {
	return &models.ActionPackage{
		ID:          "pkg-sf-1",
		PackageKey:  "salesforce-package",
		DisplayName: "Salesforce",
		IsActive:    true,
		AuthConfig:  []byte(`{"type":"composio","toolkit":"salesforce","authConfigIdEnv":"COMPOSIO_SALESFORCE_AUTH_CONFIG_ID"}`),
	}
}

func TestComposioAvailability_CloudFailClosedVsOSSFallbackVsUnsetAPIKey(t *testing.T) {
	pkg := sampleSalesforceComposioPackage()

	t.Run("unset COMPOSIO_API_KEY hides package even on OSS", func(t *testing.T) {
		t.Setenv("COMPOSIO_SALESFORCE_AUTH_CONFIG_ID", "ac_sf_123")
		repo := &composioRepoStub{nopRepo: &nopRepo{}, pkg: pkg}
		cfg := &entities.Config{
			Features:                   edition.Defaults(edition.OSS),
			ComposioAPIKey:             "",
			ComposioManagedAuthAllowed: true,
		}
		svc, _ := newComposioTestService(cfg, repo, nil)

		if !svc.oauthUnconfigured(pkg) {
			t.Fatal("expected Composio package to be unconfigured when COMPOSIO_API_KEY is empty")
		}
		providers, err := svc.GetIntegrationProviders(context.Background(), "ws-1", "", "")
		if err != nil {
			t.Fatalf("GetIntegrationProviders: %v", err)
		}
		if len(providers.Data) != 0 {
			t.Fatalf("expected 0 providers, got %d", len(providers.Data))
		}
		if _, err := svc.InitiateOAuthFlow(context.Background(), "ws-1", "org-1", "user-1", pkg.ID); err == nil {
			t.Fatal("expected InitiateOAuthFlow to fail when COMPOSIO_API_KEY is empty")
		}
	})

	t.Run("cloud fail-closed when ComposioManagedAuthAllowed=false and authConfigIdEnv unset", func(t *testing.T) {
		t.Setenv("COMPOSIO_SALESFORCE_AUTH_CONFIG_ID", "")
		repo := &composioRepoStub{nopRepo: &nopRepo{}, pkg: pkg}
		fc := &fakeComposioClient{}
		cfg := &entities.Config{
			Features:                   edition.Defaults(edition.Hosted),
			ComposioAPIKey:             "ck_live_123",
			ComposioManagedAuthAllowed: false,
		}
		svc, _ := newComposioTestService(cfg, repo, fc)

		if !svc.oauthUnconfigured(pkg) {
			t.Fatal("expected Cloud fail-closed when authConfigIdEnv is empty")
		}
		providers, err := svc.GetIntegrationProviders(context.Background(), "ws-1", "", "")
		if err != nil {
			t.Fatalf("GetIntegrationProviders: %v", err)
		}
		if len(providers.Data) != 0 {
			t.Fatalf("expected 0 providers on Cloud without authConfigIdEnv, got %d", len(providers.Data))
		}
		if _, err := svc.InitiateOAuthFlow(context.Background(), "ws-1", "org-1", "user-1", pkg.ID); err == nil {
			t.Fatal("expected InitiateOAuthFlow to fail closed on Cloud without authConfigIdEnv")
		}
		if len(fc.createCalls) != 0 {
			t.Fatalf("expected 0 CreateConnectLink calls, got %d", len(fc.createCalls))
		}
	})

	t.Run("cloud enabled when custom authConfigIdEnv is set", func(t *testing.T) {
		t.Setenv("COMPOSIO_SALESFORCE_AUTH_CONFIG_ID", "ac_sf_custom_99")
		repo := &composioRepoStub{nopRepo: &nopRepo{}, pkg: pkg}
		fc := &fakeComposioClient{}
		cfg := &entities.Config{
			Features:                   edition.Defaults(edition.Hosted),
			ComposioAPIKey:             "ck_live_123",
			ComposioManagedAuthAllowed: false,
			BackendURL:                 "https://api.texau.test",
		}
		svc, _ := newComposioTestService(cfg, repo, fc)

		if svc.oauthUnconfigured(pkg) {
			t.Fatal("expected package to be configured when authConfigIdEnv is set")
		}
		providers, err := svc.GetIntegrationProviders(context.Background(), "ws-1", "", "")
		if err != nil {
			t.Fatalf("GetIntegrationProviders: %v", err)
		}
		if len(providers.Data) != 1 || providers.Data[0].PackageKey != "salesforce-package" {
			t.Fatalf("expected salesforce-package in providers, got %+v", providers.Data)
		}
		resp, err := svc.InitiateOAuthFlow(context.Background(), "ws-1", "org-1", "user-1", pkg.ID)
		if err != nil {
			t.Fatalf("InitiateOAuthFlow: %v", err)
		}
		if resp.AuthorizationURL != "https://connect.composio.dev/link/default" || resp.State == "" {
			t.Fatalf("unexpected init response: %+v", resp)
		}
		if len(fc.createCalls) != 1 {
			t.Fatalf("expected 1 CreateConnectLink call, got %d", len(fc.createCalls))
		}
		call := fc.createCalls[0]
		if call.AuthConfigID != "ac_sf_custom_99" || call.UserID != "ws_ws-1" || call.Toolkit != "salesforce" {
			t.Fatalf("unexpected CreateConnectLink request: %+v", call)
		}
		parsedCB, err := url.Parse(call.CallbackURL)
		if err != nil || parsedCB.Path != "/api/v1/integrations/composio/callback" || parsedCB.Query().Get("state") != resp.State {
			t.Fatalf("unexpected callback URL: %q", call.CallbackURL)
		}
	})

	t.Run("OSS managed-auth fallback allows empty authConfigIdEnv", func(t *testing.T) {
		t.Setenv("COMPOSIO_SALESFORCE_AUTH_CONFIG_ID", "")
		repo := &composioRepoStub{nopRepo: &nopRepo{}, pkg: pkg}
		fc := &fakeComposioClient{}
		cfg := &entities.Config{
			Features:                   edition.Defaults(edition.OSS),
			ComposioAPIKey:             "ck_oss_123",
			ComposioManagedAuthAllowed: true,
			BackendURL:                 "http://localhost:8080",
		}
		svc, _ := newComposioTestService(cfg, repo, fc)

		if svc.oauthUnconfigured(pkg) {
			t.Fatal("expected OSS managed-auth fallback to allow empty authConfigIdEnv")
		}
		providers, err := svc.GetIntegrationProviders(context.Background(), "ws-1", "", "")
		if err != nil {
			t.Fatalf("GetIntegrationProviders: %v", err)
		}
		if len(providers.Data) != 1 {
			t.Fatalf("expected 1 provider on OSS with managed auth, got %d", len(providers.Data))
		}
		resp, err := svc.InitiateOAuthFlow(context.Background(), "ws-1", "org-1", "user-1", pkg.ID)
		if err != nil {
			t.Fatalf("InitiateOAuthFlow: %v", err)
		}
		if resp.State == "" || len(fc.createCalls) != 1 {
			t.Fatalf("expected CreateConnectLink to be called, resp=%+v calls=%d", resp, len(fc.createCalls))
		}
		if fc.createCalls[0].AuthConfigID != "ac_managed_salesforce" || fc.createCalls[0].Toolkit != "salesforce" || fc.createCalls[0].UserID != "ws_ws-1" {
			t.Fatalf("unexpected OSS CreateConnectLink call: %+v", fc.createCalls[0])
		}
	})
}

func TestHandleComposioCallback_StateCookieAndTenantIsolation(t *testing.T) {
	pkg := sampleSalesforceComposioPackage()

	seedState := func(t *testing.T, mr *integrationMemRedis, state, workspaceID, connectedAccountID string) {
		t.Helper()
		b, err := json.Marshal(&OAuthState{
			WorkspaceID:        workspaceID,
			OrganizationID:     "org-1",
			UserID:             "user-1",
			PackageID:          pkg.ID,
			Provider:           pkg.PackageKey,
			ConnectedAccountID: connectedAccountID,
			Toolkit:            "salesforce",
			CreatedAt:          time.Now(),
		})
		if err != nil {
			t.Fatal(err)
		}
		mr.data["integration:oauth:state:"+state] = string(b)
	}

	t.Run("missing state query param returns missing_state without consuming state", func(t *testing.T) {
		repo := &composioRepoStub{nopRepo: &nopRepo{}, pkg: pkg}
		fc := &fakeComposioClient{}
		cfg := &entities.Config{FrontendURL: "https://app.texau.test", ComposioAPIKey: "ck_1"}
		svc, mr := newComposioTestService(cfg, repo, fc)
		seedState(t, mr, "st-1", "ws-1", "ca_1")

		redir, err := svc.HandleComposioCallback(context.Background(), "", "ca_1", "success", "st-1")
		if err != nil || !strings.Contains(redir, "/oauth-status?error=missing_state") {
			t.Fatalf("expected missing_state redirect, got redir=%q err=%v", redir, err)
		}
		if _, ok := mr.data["integration:oauth:state:st-1"]; !ok {
			t.Fatal("missing_state must not consume Redis state")
		}
		if len(fc.deleteCalls) != 0 {
			t.Fatalf("expected 0 DeleteConnectedAccount calls, got %+v", fc.deleteCalls)
		}
	})

	t.Run("missing or mismatched cookie consumes state, revokes connected account, and blocks replay", func(t *testing.T) {
		for _, tc := range []struct {
			name         string
			state        string
			browserState string
			accountID    string
		}{
			{name: "missing cookie", state: "st-missing-cookie", browserState: "", accountID: "ca_missing_1"},
			{name: "mismatched cookie", state: "st-mismatch-cookie", browserState: "st-other", accountID: "ca_mismatch_1"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				repo := &composioRepoStub{nopRepo: &nopRepo{}, pkg: pkg}
				fc := &fakeComposioClient{
					getAccountFn: func(ctx context.Context, id string) (*composio.ConnectedAccount, error) {
						return &composio.ConnectedAccount{
							ID:      id,
							Status:  "ACTIVE",
							UserID:  "ws_ws-1",
							Toolkit: &composio.ConnectedAccountToolkit{Slug: "salesforce"},
						}, nil
					},
				}
				cfg := &entities.Config{FrontendURL: "https://app.texau.test", ComposioAPIKey: "ck_1"}
				svc, mr := newComposioTestService(cfg, repo, fc)
				seedState(t, mr, tc.state, "ws-1", tc.accountID)

				// Victim hits callback without matching cookie -> state consumed & account revoked.
				redir, err := svc.HandleComposioCallback(context.Background(), tc.state, tc.accountID, "success", tc.browserState)
				if err != nil || !strings.Contains(redir, "/oauth-status?error=invalid_state") {
					t.Fatalf("expected invalid_state redirect, got redir=%q err=%v", redir, err)
				}
				if _, ok := mr.data["integration:oauth:state:"+tc.state]; ok {
					t.Fatal("mismatched/missing cookie must consume Composio Redis state")
				}
				if len(fc.deleteCalls) != 1 || fc.deleteCalls[0] != tc.accountID {
					t.Fatalf("expected DeleteConnectedAccount(%q), got %+v", tc.accountID, fc.deleteCalls)
				}
				if len(fc.getCalls) != 0 || repo.createdKey != nil {
					t.Fatalf("rejected callback must not fetch account or create key: getCalls=%d createdKey=%v", len(fc.getCalls), repo.createdKey)
				}

				// Subsequent replay by attacker with the original matching cookie MUST fail with invalid_state.
				replayRedir, replayErr := svc.HandleComposioCallback(context.Background(), tc.state, tc.accountID, "success", tc.state)
				if replayErr != nil || !strings.Contains(replayRedir, "/oauth-status?error=invalid_state") {
					t.Fatalf("expected replay to fail with invalid_state, got redir=%q err=%v", replayRedir, replayErr)
				}
				if len(fc.getCalls) != 0 || repo.createdKey != nil {
					t.Fatalf("replayed callback must not fetch account or create key: getCalls=%d createdKey=%v", len(fc.getCalls), repo.createdKey)
				}
			})
		}
	})

	t.Run("rejects cross-tenant account.UserID mismatch", func(t *testing.T) {
		for _, badUserID := range []string{"ws_other-workspace", "", "ws-1"} {
			repo := &composioRepoStub{nopRepo: &nopRepo{}, pkg: pkg}
			fc := &fakeComposioClient{
				getAccountFn: func(ctx context.Context, id string) (*composio.ConnectedAccount, error) {
					return &composio.ConnectedAccount{
						ID:      id,
						Status:  "ACTIVE",
						UserID:  badUserID,
						Toolkit: &composio.ConnectedAccountToolkit{Slug: "salesforce"},
					}, nil
				},
			}
			cfg := &entities.Config{FrontendURL: "https://app.texau.test", ComposioAPIKey: "ck_1"}
			svc, mr := newComposioTestService(cfg, repo, fc)
			seedState(t, mr, "st-tenant", "ws-1", "ca_1")

			redir, err := svc.HandleComposioCallback(context.Background(), "st-tenant", "ca_1", "success", "st-tenant")
			if err != nil {
				t.Fatalf("badUserID=%q: unexpected error: %v", badUserID, err)
			}
			if !strings.Contains(redir, "/oauth-status?error=tenant_mismatch") {
				t.Fatalf("badUserID=%q: expected tenant_mismatch redirect, got %q", badUserID, redir)
			}
			if repo.createdKey != nil {
				t.Fatalf("badUserID=%q: cross-tenant account must NEVER be saved", badUserID)
			}
		}
	})

	t.Run("failure after state consumed deletes the orphaned Composio account", func(t *testing.T) {
		repo := &composioRepoStub{nopRepo: &nopRepo{}, pkg: pkg}
		fc := &fakeComposioClient{
			getAccountFn: func(ctx context.Context, id string) (*composio.ConnectedAccount, error) {
				return &composio.ConnectedAccount{ID: id, Status: "INITIATED", UserID: "ws_ws-1"}, nil
			},
		}
		cfg := &entities.Config{FrontendURL: "https://app.texau.test", ComposioAPIKey: "ck_1"}
		svc, mr := newComposioTestService(cfg, repo, fc)
		seedState(t, mr, "st-orphan", "ws-1", "ca_1")

		redir, _ := svc.HandleComposioCallback(context.Background(), "st-orphan", "ca_1", "success", "st-orphan")
		if !strings.Contains(redir, "error=connection_not_active") {
			t.Fatalf("unexpected redirect %q", redir)
		}
		if len(fc.deleteCalls) != 1 || fc.deleteCalls[0] != "ca_1" {
			t.Fatalf("expected orphaned account ca_1 deleted, got %+v", fc.deleteCalls)
		}
	})

	t.Run("tenant mismatch never deletes the foreign account", func(t *testing.T) {
		repo := &composioRepoStub{nopRepo: &nopRepo{}, pkg: pkg}
		fc := &fakeComposioClient{
			getAccountFn: func(ctx context.Context, id string) (*composio.ConnectedAccount, error) {
				return &composio.ConnectedAccount{ID: id, Status: "ACTIVE", UserID: "ws_other"}, nil
			},
		}
		cfg := &entities.Config{FrontendURL: "https://app.texau.test", ComposioAPIKey: "ck_1"}
		svc, mr := newComposioTestService(cfg, repo, fc)
		seedState(t, mr, "st-foreign", "ws-1", "ca_1")

		_, _ = svc.HandleComposioCallback(context.Background(), "st-foreign", "ca_1", "success", "st-foreign")
		if len(fc.deleteCalls) != 0 {
			t.Fatalf("foreign account must not be deleted, got %+v", fc.deleteCalls)
		}
	})

	t.Run("succeeds on matching ws_<id> and stores WorkspaceApiKey", func(t *testing.T) {
		repo := &composioRepoStub{nopRepo: &nopRepo{}, pkg: pkg}
		fc := &fakeComposioClient{
			getAccountFn: func(ctx context.Context, id string) (*composio.ConnectedAccount, error) {
				return &composio.ConnectedAccount{
					ID:      "ca_sf_42",
					Status:  "ACTIVE",
					UserID:  "ws_ws-1",
					Toolkit: &composio.ConnectedAccountToolkit{Slug: "salesforce"},
				}, nil
			},
		}
		cfg := &entities.Config{FrontendURL: "https://app.texau.test", ComposioAPIKey: "ck_1"}
		svc, mr := newComposioTestService(cfg, repo, fc)
		seedState(t, mr, "st-ok", "ws-1", "ca_sf_42")

		redir, err := svc.HandleComposioCallback(context.Background(), "st-ok", "ca_sf_42", "success", "st-ok")
		if err != nil {
			t.Fatalf("HandleComposioCallback: %v", err)
		}
		if redir != "https://app.texau.test/oauth-status?success=salesforce-package" {
			t.Fatalf("unexpected redirect URL: %q", redir)
		}
		if repo.createdKey == nil {
			t.Fatal("expected WorkspaceApiKey to be created")
		}
		if repo.createdKey.VerificationStatus != models.VerificationStatusVerified || !repo.createdKey.IsActive {
			t.Fatalf("unexpected key status: %+v", repo.createdKey)
		}
		if repo.createdKey.AuthConfig["auth_type"] != "composio" ||
			repo.createdKey.AuthConfig["composio_connected_account_id"] != "ca_sf_42" ||
			repo.createdKey.AuthConfig["composio_user_id"] != "ws_ws-1" ||
			repo.createdKey.AuthConfig["toolkit"] != "salesforce" {
			t.Fatalf("unexpected AuthConfig stored: %+v", repo.createdKey.AuthConfig)
		}
	})
}

func TestComposio_TestConnectionAndDisconnect(t *testing.T) {
	pkg := sampleSalesforceComposioPackage()
	wsID := "ws-1"

	makeConn := func() *models.WorkspaceApiKey {
		return &models.WorkspaceApiKey{
			ID:             "conn-1",
			OrganizationID: "org-1",
			WorkspaceID:    &wsID,
			PackageID:      pkg.ID,
			Package:        pkg,
			AuthConfig: models.JSONB{
				"auth_type":                     "composio",
				"composio_connected_account_id": "ca_sf_42",
				"composio_user_id":              "ws_ws-1",
				"toolkit":                       "salesforce",
			},
			IsActive:           true,
			VerificationStatus: models.VerificationStatusVerified,
		}
	}

	t.Run("TestIntegrationConnection returns Success=true when ACTIVE", func(t *testing.T) {
		repo := &composioRepoStub{nopRepo: &nopRepo{}, pkg: pkg, existingKey: makeConn()}
		fc := &fakeComposioClient{
			getAccountFn: func(ctx context.Context, id string) (*composio.ConnectedAccount, error) {
				return &composio.ConnectedAccount{ID: id, Status: "ACTIVE", UserID: "ws_ws-1"}, nil
			},
		}
		svc, _ := newComposioTestService(&entities.Config{ComposioAPIKey: "ck_1"}, repo, fc)

		res, err := svc.TestIntegrationConnection(context.Background(), wsID, "conn-1")
		if err != nil {
			t.Fatalf("TestIntegrationConnection: %v", err)
		}
		if !res.Success || res.AccountID != "ca_sf_42" {
			t.Fatalf("expected Success=true, got %+v", res)
		}
		if repo.updatedCols["verificationStatus"] != models.VerificationStatusVerified {
			t.Fatalf("expected VerificationStatusVerified update, got %+v", repo.updatedCols)
		}
	})

	t.Run("TestIntegrationConnection returns Success=false and VerificationStatusError when EXPIRED", func(t *testing.T) {
		repo := &composioRepoStub{nopRepo: &nopRepo{}, pkg: pkg, existingKey: makeConn()}
		fc := &fakeComposioClient{
			getAccountFn: func(ctx context.Context, id string) (*composio.ConnectedAccount, error) {
				return &composio.ConnectedAccount{ID: id, Status: "EXPIRED", UserID: "ws_ws-1"}, nil
			},
		}
		svc, _ := newComposioTestService(&entities.Config{ComposioAPIKey: "ck_1"}, repo, fc)

		res, err := svc.TestIntegrationConnection(context.Background(), wsID, "conn-1")
		if err != nil {
			t.Fatalf("TestIntegrationConnection: %v", err)
		}
		if res.Success {
			t.Fatalf("expected Success=false for EXPIRED account, got %+v", res)
		}
		if repo.updatedCols["verificationStatus"] != models.VerificationStatusError {
			t.Fatalf("expected VerificationStatusError update, got %+v", repo.updatedCols)
		}
	})

	t.Run("DisconnectIntegration revokes on Composio before deleting DB record", func(t *testing.T) {
		var order []string
		fc := &fakeComposioClient{}
		fc.deleteFn = func(ctx context.Context, id string) error {
			order = append(order, "composio.DeleteConnectedAccount:"+id)
			return nil
		}
		repo := &composioRepoStub{
			nopRepo:      &nopRepo{},
			pkg:          pkg,
			existingKey:  makeConn(),
			callOrderLog: &order,
		}
		svc, _ := newComposioTestService(&entities.Config{ComposioAPIKey: "ck_1"}, repo, fc)

		if err := svc.DisconnectIntegration(context.Background(), wsID, "conn-1"); err != nil {
			t.Fatalf("DisconnectIntegration: %v", err)
		}
		if len(fc.deleteCalls) != 1 || fc.deleteCalls[0] != "ca_sf_42" {
			t.Fatalf("expected DeleteConnectedAccount(ca_sf_42), got %+v", fc.deleteCalls)
		}
		if repo.deletedID != "conn-1" {
			t.Fatalf("expected DeleteWorkspaceApiKey(conn-1), got %q", repo.deletedID)
		}
		if len(order) != 2 || order[0] != "composio.DeleteConnectedAccount:ca_sf_42" || order[1] != "repo.DeleteWorkspaceApiKey" {
			t.Fatalf("expected Composio revoke BEFORE DB delete, got order: %+v", order)
		}
	})

	t.Run("TestIntegrationConnection rejects empty or mismatched account.UserID", func(t *testing.T) {
		for _, badUserID := range []string{"", "ws_other"} {
			repo := &composioRepoStub{nopRepo: &nopRepo{}, pkg: pkg, existingKey: makeConn()}
			fc := &fakeComposioClient{
				getAccountFn: func(ctx context.Context, id string) (*composio.ConnectedAccount, error) {
					return &composio.ConnectedAccount{ID: id, Status: "ACTIVE", UserID: badUserID}, nil
				},
			}
			svc, _ := newComposioTestService(&entities.Config{ComposioAPIKey: "ck_1"}, repo, fc)

			res, err := svc.TestIntegrationConnection(context.Background(), wsID, "conn-1")
			if err != nil {
				t.Fatalf("badUserID=%q: TestIntegrationConnection: %v", badUserID, err)
			}
			if res.Success {
				t.Fatalf("badUserID=%q: expected Success=false, got %+v", badUserID, res)
			}
			if repo.updatedCols["verificationStatus"] != models.VerificationStatusError {
				t.Fatalf("badUserID=%q: expected VerificationStatusError, got %+v", badUserID, repo.updatedCols)
			}
		}
	})

	t.Run("DisconnectIntegration treats 404 from Composio as success and deletes DB record", func(t *testing.T) {
		fc := &fakeComposioClient{
			deleteFn: func(ctx context.Context, id string) error {
				return &composio.APIError{StatusCode: http.StatusNotFound, Message: "not found"}
			},
		}
		repo := &composioRepoStub{nopRepo: &nopRepo{}, pkg: pkg, existingKey: makeConn()}
		svc, _ := newComposioTestService(&entities.Config{ComposioAPIKey: "ck_1"}, repo, fc)

		if err := svc.DisconnectIntegration(context.Background(), wsID, "conn-1"); err != nil {
			t.Fatalf("expected 404 to be treated as success, got: %v", err)
		}
		if len(fc.deleteCalls) != 1 || fc.deleteCalls[0] != "ca_sf_42" {
			t.Fatalf("expected DeleteConnectedAccount(ca_sf_42), got %+v", fc.deleteCalls)
		}
		if repo.deletedID != "conn-1" {
			t.Fatalf("expected DB record to be deleted on 404, got deletedID=%q", repo.deletedID)
		}
	})

	t.Run("DisconnectIntegration preserves DB row on Composio 500 error", func(t *testing.T) {
		fc := &fakeComposioClient{
			deleteFn: func(ctx context.Context, id string) error {
				return &composio.APIError{StatusCode: http.StatusInternalServerError, Message: "internal error"}
			},
		}
		repo := &composioRepoStub{nopRepo: &nopRepo{}, pkg: pkg, existingKey: makeConn()}
		svc, _ := newComposioTestService(&entities.Config{ComposioAPIKey: "ck_1"}, repo, fc)

		if err := svc.DisconnectIntegration(context.Background(), wsID, "conn-1"); err == nil {
			t.Fatal("expected error when Composio returns 500")
		}
		if repo.deletedID != "" {
			t.Fatalf("DB record must be preserved when Composio revoke fails, got deletedID=%q", repo.deletedID)
		}
	})

	t.Run("DisconnectIntegration removes the local record when composioClient is nil", func(t *testing.T) {
		repo := &composioRepoStub{nopRepo: &nopRepo{}, pkg: pkg, existingKey: makeConn()}
		svc, _ := newComposioTestService(&entities.Config{}, repo, nil)

		if err := svc.DisconnectIntegration(context.Background(), wsID, "conn-1"); err != nil {
			t.Fatalf("expected local disconnect without Composio, got %v", err)
		}
		if repo.deletedID != "conn-1" {
			t.Fatalf("expected local DeleteWorkspaceApiKey(conn-1), got deletedID=%q", repo.deletedID)
		}
	})
}

type workspaceDeleteComposioRepoStub struct {
	*composioRepoStub
	workspace        *models.Workspace
	member           *models.WorkspaceMember
	user             *models.User
	deletedWorkspace string
	softDeletedWS    string
}

func (r *workspaceDeleteComposioRepoStub) GetWorkspaceMember(_ context.Context, workspaceID, userID string) (*models.WorkspaceMember, error) {
	return r.member, nil
}

func (r *workspaceDeleteComposioRepoStub) GetWorkspaceByID(_ context.Context, workspaceID string) (*models.Workspace, error) {
	return r.workspace, nil
}

func (r *workspaceDeleteComposioRepoStub) GetOrganizationByID(_ context.Context, _ string) (*models.Organization, error) {
	return &models.Organization{ID: "org-1", PlanTier: "pro"}, nil
}

func (r *workspaceDeleteComposioRepoStub) GetSubscriptionByWorkspaceID(_ context.Context, _ string) (*models.Subscription, error) {
	return nil, nil
}

func (r *workspaceDeleteComposioRepoStub) DeleteWorkspace(_ context.Context, workspaceID string) error {
	r.deletedWorkspace = workspaceID
	return nil
}

func (r *workspaceDeleteComposioRepoStub) SoftDeleteWorkspace(_ context.Context, workspaceID string) error {
	r.softDeletedWS = workspaceID
	return nil
}

func (r *workspaceDeleteComposioRepoStub) GetUserByID(_ context.Context, _ string) (*models.User, error) {
	return r.user, nil
}

func (r *workspaceDeleteComposioRepoStub) CreateAuditLog(_ context.Context, _ models.AuditLog) error {
	return nil
}

func TestComposio_WorkspaceDeletionRevokesConnectedAccounts(t *testing.T) {
	wsID := "ws-del-1"
	conns := []models.WorkspaceApiKey{
		{
			ID:          "conn-comp-1",
			WorkspaceID: &wsID,
			AuthConfig: models.JSONB{
				"auth_type":                     "composio",
				"composio_connected_account_id": "ca_active_1",
			},
		},
		{
			ID:          "conn-comp-404",
			WorkspaceID: &wsID,
			AuthConfig: models.JSONB{
				"auth_type":                     "composio",
				"composio_connected_account_id": "ca_already_gone_404",
			},
		},
		{
			ID:          "conn-comp-500",
			WorkspaceID: &wsID,
			AuthConfig: models.JSONB{
				"auth_type":                     "composio",
				"composio_connected_account_id": "ca_transient_500",
			},
		},
		{
			ID:          "conn-oauth-hubspot",
			WorkspaceID: &wsID,
			AuthConfig: models.JSONB{
				"auth_type": "oauth2",
			},
		},
	}

	makeDeleteFn := func() func(ctx context.Context, id string) error {
		return func(_ context.Context, id string) error {
			switch id {
			case "ca_already_gone_404":
				return &composio.APIError{StatusCode: http.StatusNotFound, Message: "not found"}
			case "ca_transient_500":
				return &composio.APIError{StatusCode: http.StatusInternalServerError, Message: "transient upstream failure"}
			default:
				return nil
			}
		}
	}

	t.Run("DeleteWorkspace revokes composio connections without blocking on 404 or 500", func(t *testing.T) {
		baseRepo := &composioRepoStub{nopRepo: &nopRepo{}, connections: conns}
		repo := &workspaceDeleteComposioRepoStub{
			composioRepoStub: baseRepo,
			workspace:        &models.Workspace{ID: wsID, OrgID: "org-1", Name: "Test WS"},
			member:           &models.WorkspaceMember{WorkspaceID: wsID, UserID: "user-1", Role: models.WorkspaceRoleOwner},
			user:             &models.User{ID: "user-1", Email: "owner@example.com", FirstName: "Test", LastName: "Owner"},
		}
		fc := &fakeComposioClient{deleteFn: makeDeleteFn()}
		svc, _ := newComposioTestService(&entities.Config{ComposioAPIKey: "ck_1"}, baseRepo, fc)
		svc.repo = repo

		if err := svc.DeleteWorkspace(context.Background(), wsID, "user-1"); err != nil {
			t.Fatalf("DeleteWorkspace should not be blocked by 404/500 Composio errors, got: %v", err)
		}
		if repo.deletedWorkspace != wsID {
			t.Fatalf("expected DeleteWorkspace(%q) to be called, got %q", wsID, repo.deletedWorkspace)
		}
		if len(fc.deleteCalls) != 3 ||
			fc.deleteCalls[0] != "ca_active_1" ||
			fc.deleteCalls[1] != "ca_already_gone_404" ||
			fc.deleteCalls[2] != "ca_transient_500" {
			t.Fatalf("expected 3 Composio revocations, got %+v", fc.deleteCalls)
		}
	})

	t.Run("AdminDeleteWorkspace revokes composio connections without blocking on 404 or 500", func(t *testing.T) {
		baseRepo := &composioRepoStub{nopRepo: &nopRepo{}, connections: conns}
		repo := &workspaceDeleteComposioRepoStub{
			composioRepoStub: baseRepo,
			workspace:        &models.Workspace{ID: wsID, OrgID: "org-1", Name: "Test WS"},
		}
		fc := &fakeComposioClient{deleteFn: makeDeleteFn()}
		svc, _ := newComposioTestService(&entities.Config{ComposioAPIKey: "ck_1"}, baseRepo, fc)
		svc.repo = repo

		if err := svc.AdminDeleteWorkspace(context.Background(), wsID); err != nil {
			t.Fatalf("AdminDeleteWorkspace should not be blocked by 404/500 Composio errors, got: %v", err)
		}
		if repo.softDeletedWS != wsID {
			t.Fatalf("expected SoftDeleteWorkspace(%q) to be called, got %q", wsID, repo.softDeletedWS)
		}
		if len(fc.deleteCalls) != 3 ||
			fc.deleteCalls[0] != "ca_active_1" ||
			fc.deleteCalls[1] != "ca_already_gone_404" ||
			fc.deleteCalls[2] != "ca_transient_500" {
			t.Fatalf("expected 3 Composio revocations, got %+v", fc.deleteCalls)
		}
	})
}

func TestStartOAuthFlow_OnlyStarterOnlyOnce(t *testing.T) {
	t.Setenv("COMPOSIO_SALESFORCE_AUTH_CONFIG_ID", "")
	pkg := sampleSalesforceComposioPackage()
	repo := &composioRepoStub{nopRepo: &nopRepo{}, pkg: pkg}
	cfg := &entities.Config{
		Features:                   edition.Defaults(edition.OSS),
		ComposioAPIKey:             "ck_oss_123",
		ComposioManagedAuthAllowed: true,
		BackendURL:                 "http://localhost:8080",
	}
	svc, _ := newComposioTestService(cfg, repo, &fakeComposioClient{})
	ctx := context.Background()

	resp, err := svc.InitiateOAuthFlow(ctx, "ws-1", "org-1", "user-1", pkg.ID)
	if err != nil {
		t.Fatalf("InitiateOAuthFlow: %v", err)
	}
	if _, err := svc.StartOAuthFlow(ctx, resp.State, "attacker"); err == nil {
		t.Fatal("another user must not start this connection")
	}
	got, err := svc.StartOAuthFlow(ctx, resp.State, "user-1")
	if err != nil || got != resp.AuthorizationURL {
		t.Fatalf("StartOAuthFlow = %q, %v; want %q", got, err, resp.AuthorizationURL)
	}
	if _, err := svc.StartOAuthFlow(ctx, resp.State, "user-1"); err == nil {
		t.Fatal("a start link must work only once")
	}
}
