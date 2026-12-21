package services

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

type zohoCaptureRepo struct {
	*oauthRedirectRepoStub
	created *models.WorkspaceApiKey
}

func (r *zohoCaptureRepo) CreateWorkspaceApiKey(_ context.Context, k *models.WorkspaceApiKey) error {
	r.created = k
	return nil
}

type zohoTokenTransport struct{ urls []string }

func (z *zohoTokenTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	z.urls = append(z.urls, req.URL.String())
	return &http.Response{
		StatusCode: 200,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(`{"access_token":"at","refresh_token":"rt","expires_in":3600,"api_domain":"https://www.zohoapis.eu"}`)),
		Request:    req,
	}, nil
}

func runZohoCallback(t *testing.T, accountsServer string) (string, *zohoTokenTransport, *zohoCaptureRepo) {
	t.Helper()
	t.Setenv("ZOHO_CRM_CLIENT_ID", "zid")
	t.Setenv("ZOHO_CRM_CLIENT_SECRET", "zsecret")
	pkg := models.ActionPackage{
		ID:          "019c896e-90ee-7cd5-a72c-8f239e82a76d",
		PackageKey:  "zoho-crm-package",
		DisplayName: "Zoho CRM",
		AuthConfig:  []byte(`{"type":"oauth2","multiDataCenter":true,"client":{"idEnv":"ZOHO_CRM_CLIENT_ID","secretEnv":"ZOHO_CRM_CLIENT_SECRET"},"params":{"scopes":["ZohoCRM.modules.ALL"]},"endpoints":{"auth":"https://accounts.zoho.com/oauth/v2/auth","token":"https://accounts.zoho.com/oauth/v2/token"}}`),
	}
	mr := &integrationMemRedis{data: map[string]string{}}
	stateJSON, err := json.Marshal(&OAuthState{WorkspaceID: "ws-1", OrganizationID: "org-1", UserID: "u-1", PackageID: pkg.ID, Provider: "zoho-crm-package", CreatedAt: time.Now()})
	require.NoError(t, err)
	mr.data["integration:oauth:state:st"] = string(stateJSON)

	rt := &zohoTokenTransport{}
	repo := &zohoCaptureRepo{oauthRedirectRepoStub: &oauthRedirectRepoStub{nopRepo: &nopRepo{}, packages: []models.ActionPackage{pkg}}}
	logger := logrus.New()
	logger.SetOutput(io.Discard)
	svc := &service{
		config:                &entities.Config{FrontendURL: "https://app.texau.test", BackendURL: "https://api.texau.test"},
		repo:                  repo,
		redisClient:           mr,
		secretsManagerClient:  &fakeSecretsManagerClient{},
		integrationHTTPClient: &http.Client{Transport: rt},
		logger:                &clients.Logger{Logger: logger},
	}
	redirect, err := svc.HandleOAuthCallback(context.Background(), "zoho-crm-package", "code", "st", "st", accountsServer)
	require.NoError(t, err)
	return redirect, rt, repo
}

func TestZohoCallback_StoresDataCenter(t *testing.T) {
	cases := []struct{ name, accounts, wantToken, wantAPI string }{
		{"eu", "https://accounts.zoho.eu", "https://accounts.zoho.eu/oauth/v2/token", "https://www.zohoapis.eu"},
		{"us", "https://accounts.zoho.com", "https://accounts.zoho.com/oauth/v2/token", "https://www.zohoapis.eu"}, // reply's api_domain wins
		{"india", "https://accounts.zoho.in", "https://accounts.zoho.in/oauth/v2/token", "https://www.zohoapis.eu"},
		{"no param uses the configured token host", "", "https://accounts.zoho.com/oauth/v2/token", "https://www.zohoapis.eu"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			redirect, rt, repo := runZohoCallback(t, tc.accounts)
			require.Contains(t, redirect, "/oauth-status?success=")
			require.Equal(t, []string{tc.wantToken}, rt.urls)
			require.NotNil(t, repo.created)
			wantAccounts := tc.accounts
			if wantAccounts == "" {
				wantAccounts = "https://accounts.zoho.com"
			}
			require.Equal(t, wantAccounts, repo.created.AuthConfig["accounts_server"])
			require.Equal(t, tc.wantAPI, repo.created.AuthConfig["api_domain"])
		})
	}
}

func TestZohoCallback_RejectsNonZohoAccountsServer(t *testing.T) {
	redirect, rt, repo := runZohoCallback(t, "https://evil.example.com")
	require.Contains(t, redirect, "error=invalid_accounts_server")
	require.Empty(t, rt.urls, "no token request may leave for a non-Zoho host")
	require.Nil(t, repo.created)
}

func TestResolveAPIDomain_IgnoresNonZohoReplyDomain(t *testing.T) {
	require.Equal(t, "https://www.zohoapis.com.au", resolveAPIDomain("https://evil.com", "https://accounts.zoho.com.au"))
}

func TestRefreshTokenURL(t *testing.T) {
	multi := map[string]interface{}{"multiDataCenter": true}
	tu := "https://accounts.zoho.com/oauth/v2/token"

	got, ok := refreshTokenURL(tu, multi, map[string]interface{}{"accounts_server": "https://accounts.zoho.eu"})
	require.True(t, ok)
	require.Equal(t, "https://accounts.zoho.eu/oauth/v2/token", got)

	got, ok = refreshTokenURL(tu, multi, map[string]interface{}{"auth_type": "oauth2"})
	require.True(t, ok)
	require.Equal(t, "https://accounts.zoho.in/oauth/v2/token", got, "old connections default to India")

	_, ok = refreshTokenURL(tu, multi, map[string]interface{}{"accounts_server": "https://evil.com"})
	require.False(t, ok)

	got, ok = refreshTokenURL("https://app.hubspot.com/t", map[string]interface{}{}, nil)
	require.True(t, ok)
	require.Equal(t, "https://app.hubspot.com/t", got)
}

func TestConnectionTestEndpoint(t *testing.T) {
	multi := map[string]interface{}{"multiDataCenter": true}
	ep := "https://www.zohoapis.in/crm/v7/users"

	require.Equal(t, "https://www.zohoapis.eu/crm/v7/users", connectionTestEndpoint(ep, multi, map[string]interface{}{"api_domain": "https://www.zohoapis.eu"}))
	require.Equal(t, ep, connectionTestEndpoint(ep, multi, map[string]interface{}{"auth_type": "oauth2"}), "old connections stay on India")
	require.Equal(t, ep, connectionTestEndpoint(ep, multi, map[string]interface{}{"api_domain": "https://evil.com"}))
	require.Equal(t, ep, connectionTestEndpoint(ep, map[string]interface{}{}, map[string]interface{}{"api_domain": "https://www.zohoapis.eu"}))
}
