package services

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

func TestResolveOAuthRedirectURI(t *testing.T) {
	t.Run("uses env override derived from client idEnv", func(t *testing.T) {
		t.Setenv("HUBSPOT_REDIRECT_URI", "https://custom.example.com/oauth/hubspot")
		authConfig := map[string]interface{}{
			"client": map[string]interface{}{
				"idEnv":     "HUBSPOT_CLIENT_ID",
				"secretEnv": "HUBSPOT_CLIENT_SECRET",
			},
			"params": map[string]interface{}{
				"defaultRedirectUri": "https://default.example.com/callback",
			},
		}

		got := resolveOAuthRedirectURI("https://api.texau.test", authConfig, "HubspotPackage")
		want := "https://custom.example.com/oauth/hubspot"
		if got != want {
			t.Fatalf("resolveOAuthRedirectURI() = %q, want %q", got, want)
		}
	})

	t.Run("falls back to params.defaultRedirectUri when env var is unset", func(t *testing.T) {
		t.Setenv("HUBSPOT_REDIRECT_URI", "")
		authConfig := map[string]interface{}{
			"client": map[string]interface{}{
				"idEnv":     "HUBSPOT_CLIENT_ID",
				"secretEnv": "HUBSPOT_CLIENT_SECRET",
			},
			"params": map[string]interface{}{
				"defaultRedirectUri": "https://default.example.com/api/v1/integrations/callback/HubspotPackage",
			},
		}

		got := resolveOAuthRedirectURI("https://api.texau.test", authConfig, "HubspotPackage")
		want := "https://default.example.com/api/v1/integrations/callback/HubspotPackage"
		if got != want {
			t.Fatalf("resolveOAuthRedirectURI() = %q, want %q", got, want)
		}
	})

	t.Run("falls back to backendURL callback path when env and defaultRedirectUri are empty", func(t *testing.T) {
		t.Setenv("HUBSPOT_REDIRECT_URI", "")
		authConfig := map[string]interface{}{
			"client": map[string]interface{}{
				"idEnv":     "HUBSPOT_CLIENT_ID",
				"secretEnv": "HUBSPOT_CLIENT_SECRET",
			},
			"params": map[string]interface{}{
				"defaultRedirectUri": "",
			},
		}

		got := resolveOAuthRedirectURI("https://api.texau.test/", authConfig, "HubspotPackage")
		want := "https://api.texau.test/api/v1/integrations/callback/HubspotPackage"
		if got != want {
			t.Fatalf("resolveOAuthRedirectURI() = %q, want %q", got, want)
		}
	})
}

type oauthRedirectRepoStub struct {
	*nopRepo
	packages []models.ActionPackage
}

func (r *oauthRedirectRepoStub) GetPackageByID(ctx context.Context, packageID string) (*models.ActionPackage, error) {
	for i := range r.packages {
		if r.packages[i].ID == packageID {
			return &r.packages[i], nil
		}
	}
	return nil, errors.New("package not found")
}

func (r *oauthRedirectRepoStub) GetActionPackageByKey(ctx context.Context, packageKey string) (*models.ActionPackage, error) {
	for i := range r.packages {
		if r.packages[i].PackageKey == packageKey {
			return &r.packages[i], nil
		}
	}
	return nil, errors.New("package not found")
}

func (r *oauthRedirectRepoStub) GetPackagesWithAuthConfig(ctx context.Context) ([]models.ActionPackage, error) {
	return r.packages, nil
}

func (r *oauthRedirectRepoStub) GetWorkspaceIntegrationConnection(ctx context.Context, workspaceID string, packageID string) (*models.WorkspaceApiKey, error) {
	return nil, nil
}

func (r *oauthRedirectRepoStub) CreateWorkspaceApiKey(ctx context.Context, apiKey *models.WorkspaceApiKey) error {
	return nil
}

func TestInitiateOAuthFlow_UsesResolvedRedirectURI(t *testing.T) {
	t.Setenv("HUBSPOT_CLIENT_ID", "hs-client-id")
	t.Setenv("HUBSPOT_CLIENT_SECRET", "hs-client-secret")
	t.Setenv("HUBSPOT_REDIRECT_URI", "https://hubspot-override.example.com/api/v1/integrations/callback/hubspot")

	pkg := models.ActionPackage{
		ID:          "019aa646-a423-7652-a301-03e9ad3e37eb",
		PackageKey:  "HubspotPackage",
		DisplayName: "HubSpot",
		AuthConfig:  []byte(`{"type":"oauth2","client":{"idEnv":"HUBSPOT_CLIENT_ID","secretEnv":"HUBSPOT_CLIENT_SECRET"},"params":{"scopes":["crm.objects.contacts.read"],"defaultRedirectUri":""},"endpoints":{"auth":"https://app.hubspot.com/oauth/authorize","token":"https://api.hubapi.com/oauth/v1/token"}}`),
	}
	mr := &integrationMemRedis{data: map[string]string{}}
	logger := logrus.New()
	logger.SetOutput(io.Discard)
	svc := &service{
		config: &entities.Config{
			FrontendURL: "https://app.texau.test",
			BackendURL:  "https://api.texau.test",
		},
		repo:        &oauthRedirectRepoStub{nopRepo: &nopRepo{}, packages: []models.ActionPackage{pkg}},
		redisClient: mr,
		logger:      &clients.Logger{Logger: logger},
	}

	resp, err := svc.InitiateOAuthFlow(context.Background(), "ws-1", "org-1", "user-1", pkg.ID)
	if err != nil {
		t.Fatalf("InitiateOAuthFlow() error = %v", err)
	}
	parsed, err := url.Parse(resp.AuthorizationURL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	gotRedirect := parsed.Query().Get("redirect_uri")
	wantRedirect := "https://hubspot-override.example.com/api/v1/integrations/callback/hubspot"
	if gotRedirect != wantRedirect {
		t.Fatalf("redirect_uri = %q, want %q", gotRedirect, wantRedirect)
	}
}

func TestHandleOAuthCallback_ProviderAliasAndRedirectURI(t *testing.T) {
	var capturedRedirectURI string
	tokenServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err == nil {
			capturedRedirectURI = r.Form.Get("redirect_uri")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"at-123","refresh_token":"rt-123","token_type":"Bearer","expires_in":1700,"scope":"crm.objects.contacts.read"}`))
	}))
	t.Cleanup(tokenServer.Close)

	t.Setenv("HUBSPOT_CLIENT_ID", "hs-client-id")
	t.Setenv("HUBSPOT_CLIENT_SECRET", "hs-client-secret")
	t.Setenv("HUBSPOT_REDIRECT_URI", "https://hubspot-override.example.com/api/v1/integrations/callback/hubspot")

	pkg := models.ActionPackage{
		ID:          "019aa646-a423-7652-a301-03e9ad3e37eb",
		PackageKey:  "HubspotPackage",
		DisplayName: "HubSpot",
		AuthConfig:  []byte(`{"type":"oauth2","client":{"idEnv":"HUBSPOT_CLIENT_ID","secretEnv":"HUBSPOT_CLIENT_SECRET"},"params":{"scopes":["crm.objects.contacts.read"],"defaultRedirectUri":""},"endpoints":{"auth":"https://app.hubspot.com/oauth/authorize","token":"` + tokenServer.URL + `"}}`),
	}

	mr := &integrationMemRedis{data: map[string]string{}}
	stateJSON, err := json.Marshal(&OAuthState{
		WorkspaceID:    "ws-1",
		OrganizationID: "org-1",
		UserID:         "user-1",
		PackageID:      pkg.ID,
		Provider:       "HubspotPackage",
		CreatedAt:      time.Now(),
	})
	if err != nil {
		t.Fatal(err)
	}
	mr.data["integration:oauth:state:state-hs"] = string(stateJSON)

	logger := logrus.New()
	logger.SetOutput(io.Discard)
	svc := &service{
		config: &entities.Config{
			FrontendURL: "https://app.texau.test",
			BackendURL:  "https://api.texau.test",
		},
		repo:                  &oauthRedirectRepoStub{nopRepo: &nopRepo{}, packages: []models.ActionPackage{pkg}},
		redisClient:           mr,
		secretsManagerClient:  &fakeSecretsManagerClient{},
		integrationHTTPClient: &http.Client{},
		logger:                &clients.Logger{Logger: logger},
	}

	// Callback arrives on alias path /callback/hubspot while packageKey is HubspotPackage
	redirectURL, err := svc.HandleOAuthCallback(context.Background(), "hubspot", "auth-code-123", "state-hs", "state-hs", "")
	if err != nil {
		t.Fatalf("HandleOAuthCallback() error = %v", err)
	}
	if !stringContainsService(redirectURL, "/oauth-status?success=") {
		t.Fatalf("expected success redirect, got %q", redirectURL)
	}
	wantRedirect := "https://hubspot-override.example.com/api/v1/integrations/callback/hubspot"
	if capturedRedirectURI != wantRedirect {
		t.Fatalf("token exchange redirect_uri = %q, want %q", capturedRedirectURI, wantRedirect)
	}
}

func TestHandleOAuthCallback_CaseInsensitiveAndNonOverrideRedirectURI(t *testing.T) {
	var capturedRedirectURI string
	tokenServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err == nil {
			capturedRedirectURI = r.Form.Get("redirect_uri")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"at-456","refresh_token":"rt-456","token_type":"Bearer","expires_in":1700,"scope":"crm.objects.contacts.read"}`))
	}))
	t.Cleanup(tokenServer.Close)

	t.Setenv("HUBSPOT_CLIENT_ID", "hs-client-id")
	t.Setenv("HUBSPOT_CLIENT_SECRET", "hs-client-secret")
	t.Setenv("HUBSPOT_REDIRECT_URI", "")

	pkg := models.ActionPackage{
		ID:          "019aa646-a423-7652-a301-03e9ad3e37eb",
		PackageKey:  "HubspotPackage",
		DisplayName: "HubSpot",
		AuthConfig:  []byte(`{"type":"oauth2","client":{"idEnv":"HUBSPOT_CLIENT_ID","secretEnv":"HUBSPOT_CLIENT_SECRET"},"params":{"scopes":["crm.objects.contacts.read"],"defaultRedirectUri":""},"endpoints":{"auth":"https://app.hubspot.com/oauth/authorize","token":"` + tokenServer.URL + `"}}`),
	}

	mr := &integrationMemRedis{data: map[string]string{}}
	stateJSON, err := json.Marshal(&OAuthState{
		WorkspaceID:    "ws-1",
		OrganizationID: "org-1",
		UserID:         "user-1",
		PackageID:      pkg.ID,
		Provider:       "hubspot",
		CreatedAt:      time.Now(),
	})
	if err != nil {
		t.Fatal(err)
	}
	mr.data["integration:oauth:state:state-hs-ci"] = string(stateJSON)

	logger := logrus.New()
	logger.SetOutput(io.Discard)
	svc := &service{
		config: &entities.Config{
			FrontendURL: "https://app.texau.test",
			BackendURL:  "https://api.texau.test",
		},
		repo:                  &oauthRedirectRepoStub{nopRepo: &nopRepo{}, packages: []models.ActionPackage{pkg}},
		redisClient:           mr,
		secretsManagerClient:  &fakeSecretsManagerClient{},
		integrationHTTPClient: &http.Client{},
		logger:                &clients.Logger{Logger: logger},
	}

	redirectURL, err := svc.HandleOAuthCallback(context.Background(), "HUBSPOT", "auth-code-123", "state-hs-ci", "state-hs-ci", "")
	if err != nil {
		t.Fatalf("HandleOAuthCallback() error = %v", err)
	}
	if !stringContainsService(redirectURL, "/oauth-status?success=") {
		t.Fatalf("expected success redirect, got %q", redirectURL)
	}
	wantRedirect := "https://api.texau.test/api/v1/integrations/callback/HubspotPackage"
	if capturedRedirectURI != wantRedirect {
		t.Fatalf("token exchange redirect_uri = %q, want %q", capturedRedirectURI, wantRedirect)
	}
}
