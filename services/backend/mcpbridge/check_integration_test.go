package mcpbridge

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The workspace RichAPI key lives in its own connect-only package, so passing it for a
// RichAPI action must say to leave integration_id out, not blame the provider.
func TestCheckIntegrationRichAPIKeySaysLeaveItOut(t *testing.T) {
	const richID = "c7000000-0000-4000-8000-0000000000aa"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"` + richID + `","packageId":"p-richapi","packageKey":"richapi","providerName":"RichAPI"}]}`))
	}))
	t.Cleanup(srv.Close)
	store := TokenStore{Path: filepath.Join(t.TempDir(), "token")}
	require.NoError(t, store.Save("tok", srv.URL+"/api/v1"))
	c := NewClient(Config{APIURL: srv.URL + "/api/v1", WorkspaceID: "ws"}, store, nil)

	actionPackage := "p-texau-v3"
	err := checkIntegration(t.Context(), Config{}, c, "ws", richID, &actionPackage)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "leave integration_id out")
}
