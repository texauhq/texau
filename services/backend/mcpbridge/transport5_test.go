package mcpbridge

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/mcpbridge/fakeapi"
)

// countingTransport records every request instead of sending it.
type countingTransport struct{ n atomic.Int32 }

func (c *countingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	c.n.Add(1)
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"data":{}}`)), Header: http.Header{}, Request: r}, nil
}

var testAPIToken = "txp_" + strings.Repeat("B", 43)

func remoteHTTPClient(t *testing.T, allow bool, save func(TokenStore, string)) (*Client, *countingTransport) {
	t.Helper()
	apiURL := "http://texau.example.com/api/v1"
	store := TokenStore{Path: filepath.Join(t.TempDir(), "texau", "token")}
	if save != nil {
		save(store, apiURL)
	}
	c := NewClient(Config{APIURL: apiURL, MaxCreditsPerRun: 50, TokenFile: store.Path, AllowInsecureHTTP: allow}, store, nil)
	tr := &countingTransport{}
	c.httpClient.Transport = tr
	return c, tr
}

func requireToolCode(t *testing.T, err error, code string) *ToolError {
	t.Helper()
	var te *ToolError
	require.True(t, errors.As(err, &te), "want a ToolError, got %v", err)
	require.Equal(t, code, te.Code, te.Message)
	return te
}

// Review 5, I5-1: a password or token must never be sent over plain HTTP to another machine.
func TestCredentialsAreNeverSentOverPlainHTTPToAnotherMachine(t *testing.T) {
	t.Run("password login", func(t *testing.T) {
		c, tr := remoteHTTPClient(t, false, nil)
		_, err := c.Login(context.Background(), "a@example.com", "secret")
		te := requireToolCode(t, err, "insecure_transport")
		assert.Contains(t, te.Message, "TEXAU_MCP_ALLOW_INSECURE_HTTP")
		assert.Contains(t, te.Message, "https://")
		assert.Zero(t, tr.n.Load(), "a request was sent")
	})
	t.Run("token login", func(t *testing.T) {
		c, tr := remoteHTTPClient(t, false, nil)
		_, err := c.LoginWithAPIToken(context.Background(), testAPIToken)
		_ = requireToolCode(t, err, "insecure_transport")
		assert.Zero(t, tr.n.Load())
	})
	t.Run("stored session", func(t *testing.T) {
		c, tr := remoteHTTPClient(t, false, func(s TokenStore, u string) { require.NoError(t, s.Save("sess", u)) })
		err := c.Do(context.Background(), http.MethodGet, "/tables", nil, "ws", nil, nil)
		_ = requireToolCode(t, err, "insecure_transport")
		assert.Zero(t, tr.n.Load())
	})
	t.Run("stored API token", func(t *testing.T) {
		c, tr := remoteHTTPClient(t, false, func(s TokenStore, u string) { require.NoError(t, s.SaveAPIToken(testAPIToken, u)) })
		err := c.Do(context.Background(), http.MethodGet, "/tables", nil, "", nil, nil)
		_ = requireToolCode(t, err, "insecure_transport")
		_, err = c.APITokenInfo(context.Background(), true)
		_ = requireToolCode(t, err, "insecure_transport")
		assert.Zero(t, tr.n.Load())
	})
	t.Run("logout sends nothing but deletes the file", func(t *testing.T) {
		c, tr := remoteHTTPClient(t, false, func(s TokenStore, u string) { require.NoError(t, s.Save("sess", u)) })
		require.NoError(t, c.Logout(context.Background()))
		assert.Zero(t, tr.n.Load())
		_, err := os.Stat(c.tokens.Path)
		assert.True(t, os.IsNotExist(err))
	})
	t.Run("the opt-in allows it", func(t *testing.T) {
		c, tr := remoteHTTPClient(t, true, func(s TokenStore, u string) { require.NoError(t, s.Save("sess", u)) })
		require.NoError(t, c.Do(context.Background(), http.MethodGet, "/tables", nil, "ws", nil, nil))
		assert.Equal(t, int32(1), tr.n.Load())
	})
	t.Run("loopback and https are fine", func(t *testing.T) {
		for _, u := range []string{"http://localhost:8080/api/v1", "http://127.0.0.2/api/v1", "http://[::1]:8080/api/v1", "https://texau.example.com/api/v1"} {
			store := TokenStore{Path: filepath.Join(t.TempDir(), "token")}
			require.NoError(t, store.Save("sess", u))
			c := NewClient(Config{APIURL: u, MaxCreditsPerRun: 50}, store, nil)
			tr := &countingTransport{}
			c.httpClient.Transport = tr
			require.NoError(t, c.Do(context.Background(), http.MethodGet, "/tables", nil, "ws", nil, nil), u)
			assert.Equal(t, int32(1), tr.n.Load(), u)
		}
	})
}

func TestLoadConfigReadsTheInsecureHTTPOptIn(t *testing.T) {
	for raw, want := range map[string]bool{"true": true, "TRUE": false, "1": false, "": false} {
		cfg, err := LoadConfig(func(k string) string {
			if k == "TEXAU_MCP_ALLOW_INSECURE_HTTP" {
				return raw
			}
			return ""
		})
		require.NoError(t, err)
		assert.Equal(t, want, cfg.AllowInsecureHTTP, raw)
	}
}

// The bridge never follows a redirect: one to another host is refused before anything is
// sent there, and one on the same host is an error, not a silent retry elsewhere.
func TestRedirectsAreNeverFollowed(t *testing.T) {
	var other atomic.Int32
	elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		other.Add(1)
	}))
	t.Cleanup(elsewhere.Close)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/same") {
			http.Redirect(w, r, "/api/v1/tables", http.StatusFound)
			return
		}
		http.Redirect(w, r, elsewhere.URL+"/api/v1/tables", http.StatusTemporaryRedirect)
	}))
	t.Cleanup(srv.Close)
	c, _, _ := newClientFor(t, srv.URL+"/api/v1", "sess")

	err := c.Do(context.Background(), http.MethodPost, "/tables", nil, "ws", map[string]any{"a": 1}, nil)
	te := requireToolCode(t, err, "upstream_error")
	assert.Contains(t, te.Message, "redirect")
	assert.False(t, te.OutcomeUnknown, "a redirect is an answer: the write was not taken")
	assert.Zero(t, other.Load(), "the request reached the other host")

	err = c.Do(context.Background(), http.MethodGet, "/same", nil, "ws", nil, nil)
	te = requireToolCode(t, err, "upstream_error")
	assert.Contains(t, te.Message, "redirect")
}

// Review 5, m5-6: the saved sign-in is tied to the server it was checked against.
func TestSavedSignInIsTiedToItsServer(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = io.WriteString(w, `{"data":{}}`)
	}))
	t.Cleanup(srv.Close)
	apiURL := srv.URL + "/api/v1"
	for name, write := range map[string]func(TokenStore) error{
		"session for another server":   func(s TokenStore) error { return s.Save("sess", "https://other.example.com/api/v1") },
		"API token for another server": func(s TokenStore) error { return s.SaveAPIToken(testAPIToken, "https://other.example.com/api/v1") },
		"file without a server": func(s TokenStore) error {
			require.NoError(t, os.MkdirAll(filepath.Dir(s.Path), 0o700))
			return os.WriteFile(s.Path, []byte("sess\n"), 0o600)
		},
	} {
		t.Run(name, func(t *testing.T) {
			store := TokenStore{Path: filepath.Join(t.TempDir(), "texau", "token")}
			require.NoError(t, write(store))
			c := NewClient(Config{APIURL: apiURL, MaxCreditsPerRun: 50}, store, nil)
			err := c.Do(context.Background(), http.MethodGet, "/tables", nil, "ws", nil, nil)
			te := requireToolCode(t, err, "not_logged_in")
			assert.Contains(t, te.Message, "texau-mcp login")
			assert.Zero(t, hits.Load(), "the saved token was sent to another server")
		})
	}

	store := TokenStore{Path: filepath.Join(t.TempDir(), "texau", "token")}
	require.NoError(t, store.Save("sess", apiURL+"/"))
	c := NewClient(Config{APIURL: apiURL, MaxCreditsPerRun: 50}, store, nil)
	require.NoError(t, c.Do(context.Background(), http.MethodGet, "/tables", nil, "ws", nil, nil), "a trailing slash is the same server")
}

func TestTokenFileRecordsTheServer(t *testing.T) {
	store := TokenStore{Path: filepath.Join(t.TempDir(), "texau", "token")}
	require.NoError(t, store.SaveAPIToken(testAPIToken, "https://api.example.com/api/v1"))
	cred, err := store.LoadCredential()
	require.NoError(t, err)
	assert.Equal(t, "https://api.example.com/api/v1", cred.APIURL)
	assert.Equal(t, AuthAPIToken, cred.Kind)
	require.NoError(t, store.Save("sess", "http://localhost:8080/api/v1"))
	cred, err = store.LoadCredential()
	require.NoError(t, err)
	assert.Equal(t, AuthSession, cred.Kind)
	assert.Equal(t, "sess", cred.Token)
	assert.Equal(t, "http://localhost:8080/api/v1", cred.APIURL)
	assert.Error(t, store.Save("sess", "http://a\nb/api/v1"))
	for _, bad := range []string{"url=x\nurl=y\nsess\n", "color=red\nsess\n", "url=x\n", "url=x\nsess\nmore\n"} {
		require.NoError(t, os.WriteFile(store.Path, []byte(bad), 0o600))
		_, err := store.LoadCredential()
		assert.ErrorIs(t, err, ErrDamagedTokenFile, bad)
	}
}

// Review 5, m5-12: signing in with a token over a password sign-in ends that session.
func TestTokenLoginEndsTheSessionItReplaces(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{}, true, "")
	session := h.token
	tok := h.fake.IssueAPIToken("agent", allScopes, time.Now().Add(time.Hour))
	_, err := h.client.LoginWithAPIToken(context.Background(), tok)
	require.NoError(t, err)
	err = h.client.roundTrip(context.Background(), http.MethodGet, "/workspaces", nil, "", nil, session, nil, true)
	_ = requireToolCode(t, err, "token_expired")
	cred, err := h.client.credential()
	require.NoError(t, err)
	assert.Equal(t, AuthAPIToken, cred.Kind)
}
