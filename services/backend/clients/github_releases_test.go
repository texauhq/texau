package clients

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListReleases_Handles403And429AsError(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusTooManyRequests} {
		var calls int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			atomic.AddInt32(&calls, 1)
			w.WriteHeader(status)
		}))
		g := &GitHubReleases{baseURL: srv.URL, client: srv.Client()}

		got, err := g.ListReleases(context.Background(), "owner/repo")
		srv.Close()

		require.Error(t, err, "status %d", status)
		assert.Nil(t, got)
		assert.EqualValues(t, 1, atomic.LoadInt32(&calls), "no retry loop for status %d", status)
	}
}

func TestListReleases_SendsNoAuthAndFixedUserAgent(t *testing.T) {
	var gotReq *http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotReq = r.Clone(r.Context())
		_, _ = w.Write([]byte(`[{"tag_name":"v0.2.1","name":"v0.2.1 [security]","html_url":"https://github.com/o/r/releases/tag/v0.2.1","prerelease":false,"draft":false,"published_at":"2026-12-01T10:00:00Z"}]`))
	}))
	defer srv.Close()
	g := &GitHubReleases{baseURL: srv.URL, client: srv.Client()}

	got, err := g.ListReleases(context.Background(), "owner/repo")

	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "v0.2.1", got[0].Tag)
	assert.Equal(t, "v0.2.1 [security]", got[0].Name)
	assert.Equal(t, "/repos/owner/repo/releases", gotReq.URL.Path)
	assert.Equal(t, "per_page=30", gotReq.URL.RawQuery)
	assert.Equal(t, "texau-update-check", gotReq.Header.Get("User-Agent"))
	assert.Empty(t, gotReq.Header.Get("Authorization"))
	assert.Empty(t, gotReq.Header.Get("Cookie"))
}

func TestListReleases_RejectsMalformedRepo(t *testing.T) {
	g := NewGitHubReleases()
	for _, repo := range []string{"", "owner", "../x/y", "a/b/c", "a/b?x=1"} {
		_, err := g.ListReleases(context.Background(), repo)
		assert.Error(t, err, repo)
	}
}
