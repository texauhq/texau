package utils

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// ---------------------------------------------------------------------------
// Test doubles
// ---------------------------------------------------------------------------

// fakeUpdater is a test double for CredentialsUpdater that records every call.
type fakeUpdater struct {
	calls []refreshCall
	err   error // if non-nil, returned on every UpdateRefreshToken call
}

type refreshCall struct {
	accountID       string
	newRefreshToken string
}

func (f *fakeUpdater) UpdateRefreshToken(_ context.Context, accountID, newRefreshToken string) error {
	f.calls = append(f.calls, refreshCall{accountID, newRefreshToken})
	return f.err
}

type fakeCredentialsFetcher struct {
	calls       int
	creds       map[string]interface{}
	err         error
	workspaceID string
}

func (f *fakeCredentialsFetcher) GetCredentials(_ context.Context, workspaceID, _, _, _ string, _ map[string]interface{}) (map[string]interface{}, error) {
	f.calls++
	f.workspaceID = workspaceID
	return f.creds, f.err
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// newTestAuthHelper creates an AuthHelper backed by a minimal logger.
func newTestAuthHelper(t *testing.T, httpClient *http.Client) *AuthHelper {
	t.Helper()
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	return NewAuthHelper(logger, httpClient)
}

// tokenEndpointServer spins up an httptest.Server that returns resp as JSON on every
// request. If requestCount is non-nil it is atomically incremented on each call.
func tokenEndpointServer(t *testing.T, requestCount *int64, resp map[string]interface{}) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requestCount != nil {
			atomic.AddInt64(requestCount, 1)
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(resp); err != nil {
			http.Error(w, "encode error", http.StatusInternalServerError)
		}
	}))
}

// authConfigFor returns a minimal authConfig whose token endpoint points at tokenURL.
// Pass tokenExpiresIn = 0 to omit the field entirely.
func authConfigFor(tokenURL string, tokenExpiresIn int) map[string]interface{} {
	cfg := map[string]interface{}{
		"endpoints": map[string]interface{}{
			"token": tokenURL,
		},
	}
	if tokenExpiresIn > 0 {
		cfg["tokenExpiresIn"] = tokenExpiresIn
	}
	return cfg
}

// refreshCreds returns minimal credentials that trigger the refresh-token flow.
func refreshCreds() map[string]interface{} {
	return map[string]interface{}{
		"client_id":     "test-client-id",
		"client_secret": "test-client-secret",
		"refresh_token": "old-refresh-token",
	}
}

// seedCache injects an entry directly into the LRU cache for testing.
// Because tests live in package utils, the unexported tokenCache field is accessible.
func seedCache(h *AuthHelper, accountID string, token string, expiresAt time.Time) {
	h.tokenCache.Set(accountID, &entities.OAuthTokenCacheEntry{
		Token:     token,
		ExpiresAt: expiresAt,
	})
}

func executionRequestWithAccount(accountID string) *ExecutionRequest {
	return &ExecutionRequest{
		Node: &entities.Node{
			ColumnConfig: &entities.ColumnConfig{
				AccountID: accountID,
			},
		},
	}
}

// ---------------------------------------------------------------------------
// ResolveAuthCredentials
// ---------------------------------------------------------------------------

func TestResolveAuthCredentials_AuthTypeNone_ReturnsNilWithoutFetcherCall(t *testing.T) {
	srv := tokenEndpointServer(t, nil, map[string]interface{}{"access_token": "unused"})
	defer srv.Close()

	h := newTestAuthHelper(t, srv.Client())
	fetcher := &fakeCredentialsFetcher{creds: map[string]interface{}{"api_key": "x"}}

	creds, err := h.ResolveAuthCredentials(
		context.Background(),
		executionRequestWithAccount("acct-none"),
		"none",
		map[string]interface{}{"type": "none"},
		"",
		fetcher,
	)

	require.NoError(t, err)
	assert.Nil(t, creds)
	assert.Equal(t, 0, fetcher.calls, "credentials fetcher must not be called for auth type none")
}

func TestResolveAuthCredentials_CredentialsFetcherError_ReturnsError(t *testing.T) {
	srv := tokenEndpointServer(t, nil, map[string]interface{}{"access_token": "unused"})
	defer srv.Close()

	h := newTestAuthHelper(t, srv.Client())
	fetcher := &fakeCredentialsFetcher{err: fmt.Errorf("fetch failed")}

	creds, err := h.ResolveAuthCredentials(
		context.Background(),
		executionRequestWithAccount("acct-err"),
		"api_key",
		map[string]interface{}{"type": "api_key"},
		"",
		fetcher,
	)

	require.ErrorContains(t, err, "fetch failed")
	assert.Nil(t, creds)
	assert.Equal(t, 1, fetcher.calls)
}

func TestResolveAuthCredentials_CredentialsFetcherReturnsNil_ReturnsNilNoError(t *testing.T) {
	srv := tokenEndpointServer(t, nil, map[string]interface{}{"access_token": "unused"})
	defer srv.Close()

	h := newTestAuthHelper(t, srv.Client())
	fetcher := &fakeCredentialsFetcher{creds: nil}

	creds, err := h.ResolveAuthCredentials(
		context.Background(),
		executionRequestWithAccount("acct-missing"),
		"api_key",
		map[string]interface{}{"type": "api_key"},
		"",
		fetcher,
	)

	require.NoError(t, err)
	assert.Nil(t, creds)
	assert.Equal(t, 1, fetcher.calls)
}

func TestResolveAuthCredentials_OAuth2_BearerAuthorizationHeader(t *testing.T) {
	var calls int64
	srv := tokenEndpointServer(t, &calls, map[string]interface{}{"access_token": "bearer-token"})
	defer srv.Close()

	h := newTestAuthHelper(t, srv.Client())
	fetcher := &fakeCredentialsFetcher{
		creds: refreshCreds(),
	}
	authConfig := authConfigFor(srv.URL+"/token", 3600)
	authConfig["type"] = "oauth2"

	creds, err := h.ResolveAuthCredentials(
		context.Background(),
		executionRequestWithAccount("acct-bearer"),
		"oauth2",
		authConfig,
		"non-zoho-package",
		fetcher,
	)

	require.NoError(t, err)
	require.NotNil(t, creds)
	assert.Equal(t, "Bearer bearer-token", creds["Authorization"])
	assert.Equal(t, 1, fetcher.calls)
	assert.Equal(t, int64(1), atomic.LoadInt64(&calls), "token endpoint should be called once")
}

func TestResolveAuthCredentials_OAuth2_ZohoAuthorizationHeader(t *testing.T) {
	var calls int64
	srv := tokenEndpointServer(t, &calls, map[string]interface{}{"access_token": "zoho-token"})
	defer srv.Close()

	h := newTestAuthHelper(t, srv.Client())
	fetcher := &fakeCredentialsFetcher{
		creds: refreshCreds(),
	}
	authConfig := authConfigFor(srv.URL+"/token", 3600)
	authConfig["type"] = "oauth2"

	creds, err := h.ResolveAuthCredentials(
		context.Background(),
		executionRequestWithAccount("acct-zoho"),
		"oauth2",
		authConfig,
		zohoActionPackageID,
		fetcher,
	)

	require.NoError(t, err)
	require.NotNil(t, creds)
	assert.Equal(t, "Zoho-oauthtoken zoho-token", creds["Authorization"])
	assert.Equal(t, 1, fetcher.calls)
	assert.Equal(t, int64(1), atomic.LoadInt64(&calls), "token endpoint should be called once")
}

// ---------------------------------------------------------------------------
// GetOAuth2Token — cache hit / miss / expiry
// ---------------------------------------------------------------------------

// TestGetOAuth2Token_CacheHit_ReturnsTokenWithoutHTTPCall verifies that a
// still-valid cached entry is returned immediately and the token endpoint is
// never called.
func TestGetOAuth2Token_CacheHit_ReturnsTokenWithoutHTTPCall(t *testing.T) {
	var calls int64
	srv := tokenEndpointServer(t, &calls, map[string]interface{}{"access_token": "fresh-token"})
	defer srv.Close()

	h := newTestAuthHelper(t, srv.Client())
	seedCache(h, "acct-1", "cached-token", time.Now().Add(1*time.Hour))

	token, err := h.GetOAuth2Token(
		context.Background(), "acct-1",
		authConfigFor(srv.URL+"/token", 3600),
		refreshCreds(),
	)

	require.NoError(t, err)
	assert.Equal(t, "cached-token", token)
	assert.Equal(t, int64(0), atomic.LoadInt64(&calls), "token endpoint must not be called on cache hit")
}

// TestGetOAuth2Token_CacheMiss_FetchesAndStoresInCache verifies that on a cache
// miss the token endpoint is called exactly once and the result is cached so that
// a second call does not trigger another request.
func TestGetOAuth2Token_CacheMiss_FetchesAndStoresInCache(t *testing.T) {
	var calls int64
	srv := tokenEndpointServer(t, &calls, map[string]interface{}{"access_token": "brand-new-token"})
	defer srv.Close()

	h := newTestAuthHelper(t, srv.Client())
	cfg := authConfigFor(srv.URL+"/token", 3600)
	creds := refreshCreds()

	// First call: cache miss → hit server
	tok1, err := h.GetOAuth2Token(context.Background(), "acct-2", cfg, creds)
	require.NoError(t, err)
	assert.Equal(t, "brand-new-token", tok1)
	assert.Equal(t, int64(1), atomic.LoadInt64(&calls))

	// Second call: same accountID → must be served from cache
	tok2, err := h.GetOAuth2Token(context.Background(), "acct-2", cfg, creds)
	require.NoError(t, err)
	assert.Equal(t, "brand-new-token", tok2)
	assert.Equal(t, int64(1), atomic.LoadInt64(&calls), "second call must be served from cache, no additional HTTP request")
}

// TestGetOAuth2Token_ExpiredCacheEntry_RefetchesToken verifies that an expired
// cache entry is ignored and a fresh token is fetched from the server.
func TestGetOAuth2Token_ExpiredCacheEntry_RefetchesToken(t *testing.T) {
	var calls int64
	srv := tokenEndpointServer(t, &calls, map[string]interface{}{"access_token": "refreshed-token"})
	defer srv.Close()

	h := newTestAuthHelper(t, srv.Client())
	// Seed an already-expired entry
	seedCache(h, "acct-3", "stale-token", time.Now().Add(-10*time.Second))

	token, err := h.GetOAuth2Token(
		context.Background(), "acct-3",
		authConfigFor(srv.URL+"/token", 3600),
		refreshCreds(),
	)

	require.NoError(t, err)
	assert.Equal(t, "refreshed-token", token)
	assert.Equal(t, int64(1), atomic.LoadInt64(&calls), "expired entry must trigger a token fetch")
}

// TestGetOAuth2Token_EmptyAccountID_SkipsCaching verifies that when accountID
// is an empty string the cache is bypassed and every call hits the server.
func TestGetOAuth2Token_EmptyAccountID_SkipsCaching(t *testing.T) {
	var calls int64
	srv := tokenEndpointServer(t, &calls, map[string]interface{}{"access_token": "tok"})
	defer srv.Close()

	h := newTestAuthHelper(t, srv.Client())
	cfg := authConfigFor(srv.URL+"/token", 3600)
	creds := refreshCreds()

	_, err := h.GetOAuth2Token(context.Background(), "", cfg, creds)
	require.NoError(t, err)
	_, err = h.GetOAuth2Token(context.Background(), "", cfg, creds)
	require.NoError(t, err)

	assert.Equal(t, int64(2), atomic.LoadInt64(&calls), "empty accountID must bypass cache on every call")
}

// ---------------------------------------------------------------------------
// GetOAuth2Token — TTL / expiry buffer
// ---------------------------------------------------------------------------

// TestGetOAuth2Token_CachedEntry_TTLHas5MinuteBuffer verifies that the cached
// entry's ExpiresAt = now + tokenExpiresIn - 300 s (5-minute safety buffer).
func TestGetOAuth2Token_CachedEntry_TTLHas5MinuteBuffer(t *testing.T) {
	srv := tokenEndpointServer(t, nil, map[string]interface{}{"access_token": "tok"})
	defer srv.Close()

	h := newTestAuthHelper(t, srv.Client())

	const tokenExpiresIn = 3600 // 1 hour
	before := time.Now()
	_, err := h.GetOAuth2Token(
		context.Background(), "acct-ttl",
		authConfigFor(srv.URL+"/token", tokenExpiresIn),
		refreshCreds(),
	)
	require.NoError(t, err)
	after := time.Now()

	raw, ok := h.tokenCache.Get("acct-ttl")
	require.True(t, ok, "entry should be present in cache after fetch")
	entry := raw.(*entities.OAuthTokenCacheEntry)

	expected := time.Duration(tokenExpiresIn-300) * time.Second
	// Allow ±2 s to account for test execution time
	lowerBound := before.Add(expected - 2*time.Second)
	upperBound := after.Add(expected + 2*time.Second)
	assert.True(t,
		!entry.ExpiresAt.Before(lowerBound) && !entry.ExpiresAt.After(upperBound),
		"ExpiresAt %v should be within [%v, %v] (tokenExpiresIn - 5 min buffer)",
		entry.ExpiresAt, lowerBound, upperBound,
	)
}

// TestGetOAuth2Token_DefaultTTL_WhenConfigFieldAbsent verifies that when
// authConfig has no tokenExpiresIn field the cache entry still uses the 1-hour
// default minus the 5-minute buffer (3300 s).
func TestGetOAuth2Token_DefaultTTL_WhenConfigFieldAbsent(t *testing.T) {
	srv := tokenEndpointServer(t, nil, map[string]interface{}{"access_token": "tok"})
	defer srv.Close()

	h := newTestAuthHelper(t, srv.Client())

	before := time.Now()
	_, err := h.GetOAuth2Token(
		context.Background(), "acct-default-ttl",
		authConfigFor(srv.URL+"/token", 0), // 0 → field omitted
		refreshCreds(),
	)
	require.NoError(t, err)
	after := time.Now()

	raw, ok := h.tokenCache.Get("acct-default-ttl")
	require.True(t, ok)
	entry := raw.(*entities.OAuthTokenCacheEntry)

	// Default TTL = 3600 − 300 = 3300 s
	expected := time.Duration(3300) * time.Second
	lowerBound := before.Add(expected - 2*time.Second)
	upperBound := after.Add(expected + 2*time.Second)
	assert.True(t,
		!entry.ExpiresAt.Before(lowerBound) && !entry.ExpiresAt.After(upperBound),
		"ExpiresAt %v should use default TTL (3600 s − 300 s buffer)",
		entry.ExpiresAt,
	)
}

// ---------------------------------------------------------------------------
// GetOAuth2Token — refresh token rotation
// ---------------------------------------------------------------------------

// TestGetOAuth2Token_RotatedRefreshToken_CallsUpdater verifies that when the
// token endpoint returns a new refresh_token, UpdateRefreshToken is called once
// with the correct accountID and new token value.
func TestGetOAuth2Token_RotatedRefreshToken_CallsUpdater(t *testing.T) {
	srv := tokenEndpointServer(t, nil, map[string]interface{}{
		"access_token":  "access-tok",
		"refresh_token": "new-refresh-token",
	})
	defer srv.Close()

	h := newTestAuthHelper(t, srv.Client())
	updater := &fakeUpdater{}
	h.SetCredentialsUpdater(updater)

	_, err := h.GetOAuth2Token(
		context.Background(), "acct-rot",
		authConfigFor(srv.URL+"/token", 3600),
		refreshCreds(),
	)

	require.NoError(t, err)
	require.Len(t, updater.calls, 1, "UpdateRefreshToken should be called exactly once")
	assert.Equal(t, "acct-rot", updater.calls[0].accountID)
	assert.Equal(t, "new-refresh-token", updater.calls[0].newRefreshToken)
}

// TestGetOAuth2Token_NoRotation_UpdaterNotCalled verifies that when the provider
// does not include a refresh_token in its response, UpdateRefreshToken is never
// called.
func TestGetOAuth2Token_NoRotation_UpdaterNotCalled(t *testing.T) {
	srv := tokenEndpointServer(t, nil, map[string]interface{}{
		"access_token": "access-tok",
		// intentionally no refresh_token field
	})
	defer srv.Close()

	h := newTestAuthHelper(t, srv.Client())
	updater := &fakeUpdater{}
	h.SetCredentialsUpdater(updater)

	_, err := h.GetOAuth2Token(
		context.Background(), "acct-norot",
		authConfigFor(srv.URL+"/token", 3600),
		refreshCreds(),
	)

	require.NoError(t, err)
	assert.Empty(t, updater.calls, "UpdateRefreshToken must not be called when provider does not rotate the refresh token")
}

// TestGetOAuth2Token_UpdaterError_IsNonFatal verifies that if UpdateRefreshToken
// returns an error the overall GetOAuth2Token call still succeeds and returns the
// access token. The error is only logged as WARN, not propagated.
func TestGetOAuth2Token_UpdaterError_IsNonFatal(t *testing.T) {
	srv := tokenEndpointServer(t, nil, map[string]interface{}{
		"access_token":  "access-tok",
		"refresh_token": "new-rt",
	})
	defer srv.Close()

	h := newTestAuthHelper(t, srv.Client())
	updater := &fakeUpdater{err: fmt.Errorf("secrets manager unavailable")}
	h.SetCredentialsUpdater(updater)

	token, err := h.GetOAuth2Token(
		context.Background(), "acct-fault",
		authConfigFor(srv.URL+"/token", 3600),
		refreshCreds(),
	)

	require.NoError(t, err, "UpdateRefreshToken failure must not be propagated as an error")
	assert.Equal(t, "access-tok", token)
	// Updater was still called
	require.Len(t, updater.calls, 1)
}

// TestGetOAuth2Token_NoUpdater_RotationSilentlySkipped verifies that when no
// CredentialsUpdater is wired (nil), a rotated refresh token is simply discarded
// without panicking or returning an error.
func TestGetOAuth2Token_NoUpdater_RotationSilentlySkipped(t *testing.T) {
	srv := tokenEndpointServer(t, nil, map[string]interface{}{
		"access_token":  "access-tok",
		"refresh_token": "new-rt",
	})
	defer srv.Close()

	h := newTestAuthHelper(t, srv.Client())
	// No SetCredentialsUpdater call — credentialsUpdater is nil

	token, err := h.GetOAuth2Token(
		context.Background(), "acct-no-updater",
		authConfigFor(srv.URL+"/token", 3600),
		refreshCreds(),
	)

	require.NoError(t, err)
	assert.Equal(t, "access-tok", token)
}

// ---------------------------------------------------------------------------
// GetOAuth2Token — error paths
// ---------------------------------------------------------------------------

// TestGetOAuth2Token_TokenEndpointNonOKStatus_ReturnsError verifies that a
// non-200 response from the token endpoint surfaces as an error.
func TestGetOAuth2Token_TokenEndpointNonOKStatus_ReturnsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"Token has been expired"}`))
	}))
	defer srv.Close()

	h := newTestAuthHelper(t, srv.Client())
	_, err := h.GetOAuth2Token(
		context.Background(), "acct-err",
		authConfigFor(srv.URL+"/token", 3600),
		refreshCreds(),
	)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "401")
}

// ---------------------------------------------------------------------------
// RefreshOAuth2Token — standalone tests
// ---------------------------------------------------------------------------

// TestRefreshOAuth2Token_ReturnsNewRefreshToken verifies that when the provider
// rotates the refresh token, RefreshOAuth2Token returns both the new access token
// and the new refresh token.
func TestRefreshOAuth2Token_ReturnsNewRefreshToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"access_token":  "access-abc",
			"refresh_token": "rotated-refresh-xyz",
		})
	}))
	defer srv.Close()

	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	h := NewAuthHelper(logger, srv.Client())

	accessToken, newRefreshToken, err := h.RefreshOAuth2Token(
		context.Background(),
		srv.URL,
		refreshCreds(),
		map[string]interface{}{},
	)

	require.NoError(t, err)
	assert.Equal(t, "access-abc", accessToken)
	assert.Equal(t, "rotated-refresh-xyz", newRefreshToken)
}

// TestRefreshOAuth2Token_NoRotation_EmptyNewRefreshToken verifies that when the
// provider does not include a refresh_token in its response, the second return
// value is an empty string.
func TestRefreshOAuth2Token_NoRotation_EmptyNewRefreshToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"access_token": "access-abc",
			// intentionally no refresh_token
		})
	}))
	defer srv.Close()

	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	h := NewAuthHelper(logger, srv.Client())

	accessToken, newRefreshToken, err := h.RefreshOAuth2Token(
		context.Background(),
		srv.URL,
		refreshCreds(),
		map[string]interface{}{},
	)

	require.NoError(t, err)
	assert.Equal(t, "access-abc", accessToken)
	assert.Equal(t, "", newRefreshToken, "empty string expected when provider does not rotate")
}

// TestRefreshOAuth2Token_CustomTokenStrategy verifies that tokenStrategy
// overrides for accessTokenField and refreshTokenField are respected.
func TestRefreshOAuth2Token_CustomTokenStrategy(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"id_token":  "custom-access-token",
			"new_token": "custom-refresh-token",
		})
	}))
	defer srv.Close()

	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	h := NewAuthHelper(logger, srv.Client())

	authConfig := map[string]interface{}{
		"tokenStrategy": map[string]interface{}{
			"accessTokenField":  "id_token",
			"refreshTokenField": "new_token",
		},
	}

	accessToken, newRefreshToken, err := h.RefreshOAuth2Token(
		context.Background(),
		srv.URL,
		refreshCreds(),
		authConfig,
	)

	require.NoError(t, err)
	assert.Equal(t, "custom-access-token", accessToken)
	assert.Equal(t, "custom-refresh-token", newRefreshToken)
}

// TestRefreshOAuth2Token_ServerError_ReturnsError verifies that a non-200
// response from the token endpoint is returned as an error.
func TestRefreshOAuth2Token_ServerError_ReturnsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid_client"}`))
	}))
	defer srv.Close()

	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	h := NewAuthHelper(logger, srv.Client())

	_, _, err := h.RefreshOAuth2Token(
		context.Background(),
		srv.URL,
		refreshCreds(),
		map[string]interface{}{},
	)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "400")
}

func TestResolveAuthCredentials_PassesExecutingWorkspaceToFetcher(t *testing.T) {
	h := newTestAuthHelper(t, http.DefaultClient)
	fetcher := &fakeCredentialsFetcher{creds: map[string]interface{}{"api_key": "x"}}
	req := executionRequestWithAccount("acct-1")
	req.WorkspaceID = "workspace-a"

	_, err := h.ResolveAuthCredentials(context.Background(), req, "api_key", map[string]interface{}{"type": "api_key"}, "", fetcher)

	require.NoError(t, err)
	assert.Equal(t, "workspace-a", fetcher.workspaceID)
}

func TestOAuth2TokenErrors_ExcludeResponseSecrets(t *testing.T) {
	for _, tc := range []struct {
		name string
		call func(*AuthHelper, string, map[string]any) error
	}{
		{"refresh", func(h *AuthHelper, u string, c map[string]any) error {
			_, _, err := h.RefreshOAuth2Token(context.Background(), u, c, nil)
			return err
		}},
		{"client credentials", func(h *AuthHelper, u string, c map[string]any) error {
			_, err := h.GetClientCredentialsToken(context.Background(), u, c, nil)
			return err
		}},
		{"authorization code", func(h *AuthHelper, u string, c map[string]any) error {
			_, err := h.ExchangeAuthCodeForToken(context.Background(), u, c, nil)
			return err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, reply := range []struct {
				status           int
				body, diagnostic string
			}{
				{400, `{"error":"invalid_grant","error_description":"Bearer SYNTHETIC denied","other":"SYNTHETIC"}`, "400"},
				{502, "upstream returned SYNTHETIC", "502"},
				{200, `{"expires_in":120,"refresh_token":"SYNTHETIC"}`, "expires_in"},
			} {
				s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					w.WriteHeader(reply.status)
					_, _ = fmt.Fprint(w, reply.body)
				}))
				var logs bytes.Buffer
				logger := clients.NewLogger(&entities.Config{LogLevel: "debug"})
				logger.SetOutput(&logs)
				err := tc.call(NewAuthHelper(logger, s.Client()), s.URL, map[string]any{"client_id": "id", "client_secret": "fixture"})
				s.Close()
				require.Error(t, err)
				assert.ErrorContains(t, err, reply.diagnostic)
				assert.NotContains(t, err.Error(), "SYNTHETIC")
				assert.NotContains(t, logs.String(), "SYNTHETIC")
			}
		})
	}
}

type recordingTransport struct{ urls []string }

func (r *recordingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r.urls = append(r.urls, req.URL.String())
	return &http.Response{
		StatusCode: 200,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(`{"access_token":"t"}`)),
		Request:    req,
	}, nil
}

func TestGetOAuth2Token_MultiDataCenter_RefreshUsesStoredAccountsServer(t *testing.T) {
	cases := []struct{ name, stored, want string }{
		{"eu", "https://accounts.zoho.eu", "https://accounts.zoho.eu/oauth/v2/token"},
		{"us", "https://accounts.zoho.com", "https://accounts.zoho.com/oauth/v2/token"},
		{"old connection defaults to india", "", "https://accounts.zoho.in/oauth/v2/token"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rt := &recordingTransport{}
			h := newTestAuthHelper(t, &http.Client{Transport: rt})
			creds := refreshCreds()
			if tc.stored != "" {
				creds["accounts_server"] = tc.stored
			}
			cfg := authConfigFor("https://accounts.zoho.com/oauth/v2/token", 3600)
			cfg["multiDataCenter"] = true
			_, err := h.GetOAuth2Token(context.Background(), "", cfg, creds)
			require.NoError(t, err)
			require.Equal(t, []string{tc.want}, rt.urls)
		})
	}
}

func TestGetOAuth2Token_MultiDataCenter_RejectsNonZohoAccountsServer(t *testing.T) {
	rt := &recordingTransport{}
	h := newTestAuthHelper(t, &http.Client{Transport: rt})
	creds := refreshCreds()
	creds["accounts_server"] = "https://evil.example.com"
	cfg := authConfigFor("https://accounts.zoho.com/oauth/v2/token", 3600)
	cfg["multiDataCenter"] = true
	_, err := h.GetOAuth2Token(context.Background(), "", cfg, creds)
	require.Error(t, err)
	assert.Empty(t, rt.urls)
}

func TestResolveDataCenterURL(t *testing.T) {
	tpl := "{{zoho_api_domain}}/crm/v8/Campaigns?fields=id,Campaign_Name"
	got, err := ResolveDataCenterURL(tpl, map[string]interface{}{"api_domain": "https://www.zohoapis.eu"})
	if err != nil || got != "https://www.zohoapis.eu/crm/v8/Campaigns?fields=id,Campaign_Name" {
		t.Fatalf("got %q, %v", got, err)
	}
	// Fails closed: no stored host, or a host that is not Zoho, must not leave a usable URL.
	for _, creds := range []map[string]interface{}{nil, {"api_domain": ""}, {"api_domain": "https://evil.com"}, {"api_domain": "https://www.zohoapis.eu.evil.com"}} {
		if got, err := ResolveDataCenterURL(tpl, creds); err == nil || got != "" {
			t.Fatalf("creds %v: want error, got %q", creds, got)
		}
	}
	// URLs without the placeholder pass through for every other provider.
	if got, err := ResolveDataCenterURL("https://api.hubapi.com/x", nil); err != nil || got != "https://api.hubapi.com/x" {
		t.Fatalf("got %q, %v", got, err)
	}
}
