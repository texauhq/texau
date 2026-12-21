package router

import (
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

const goldenRoutesPath = "testdata/routes.golden"

// zeroUUID stands in for every path parameter in the no-token sweep.
const zeroUUID = "00000000-0000-0000-0000-000000000000"

var (
	namedParam    = regexp.MustCompile(`:[A-Za-z_][A-Za-z0-9_]*`)
	wildcardParam = regexp.MustCompile(`\*[A-Za-z_][A-Za-z0-9_]*`)
	validClasses  = map[string]bool{"public": true, "user": true, "member": true, "admin": true, "platform": true, "internal": true}
)

type goldenEntry struct {
	Method, Path, Class string
}

// inventoryEngines builds the two editions with every optional feature switched on, so the
// union of their routes is the full surface: Clerk auth plus billing, copilot and asynqmon
// (hosted), the local-auth routes (oss), and the personal access token routes (agent access).
func inventoryEngines(t *testing.T) map[string]*gin.Engine {
	t.Helper()
	engines := make(map[string]*gin.Engine)
	for name, ed := range map[string]edition.Edition{"hosted": edition.Hosted, "oss": edition.OSS} {
		features := edition.Defaults(ed)
		features.BillingEnabled = true
		features.CopilotEnabled = true
		engines[name] = newAsynqmonTestRouter(t, &entities.Config{
			AppEnv:             "local",
			RedisHost:          "localhost",
			RedisPort:          "6379",
			EnableAsynqmon:     true,
			AgentAccessEnabled: true,
			Features:           features,
		})
	}
	return engines
}

// routeLines returns the sorted, de-duplicated "METHOD path" lines of all engines.
func routeLines(t *testing.T, engines map[string]*gin.Engine) []string {
	t.Helper()
	set := make(map[string]bool)
	for _, engine := range engines {
		for _, r := range engine.Routes() {
			set[r.Method+" "+r.Path] = true
		}
	}
	lines := make([]string, 0, len(set))
	for line := range set {
		lines = append(lines, line)
	}
	sort.Strings(lines)
	return lines
}

func goldenEntries(t *testing.T) []goldenEntry {
	t.Helper()
	raw, err := os.ReadFile(goldenRoutesPath)
	require.NoError(t, err, "routes.golden is missing")
	var entries []goldenEntry
	for i, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		fields := strings.Fields(line)
		require.Lenf(t, fields, 3, "routes.golden line %d must be 'METHOD path class': %q", i+1, line)
		require.Truef(t, validClasses[fields[2]], "routes.golden line %d: unknown class %q", i+1, fields[2])
		entries = append(entries, goldenEntry{Method: fields[0], Path: fields[1], Class: fields[2]})
	}
	return entries
}

func goldenRoutes(t *testing.T) []string {
	t.Helper()
	var lines []string
	for _, e := range goldenEntries(t) {
		lines = append(lines, e.Method+" "+e.Path)
	}
	sort.Strings(lines)
	return lines
}

func fillParams(path string) string {
	path = namedParam.ReplaceAllString(path, zeroUUID)
	return wildcardParam.ReplaceAllString(path, "x")
}

func perform(engine *gin.Engine, method, path, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}

func TestRouteInventoryMatchesGolden(t *testing.T) {
	got := routeLines(t, inventoryEngines(t))
	want := goldenRoutes(t)
	assert.Equal(t, want, got, "router changed: update testdata/routes.golden (with the class of each new route)")
}

func TestNonPublicRoutesRejectMissingToken(t *testing.T) {
	classes := make(map[string]string)
	for _, e := range goldenEntries(t) {
		classes[e.Method+" "+e.Path] = e.Class
	}

	checked := 0
	for name, engine := range inventoryEngines(t) {
		for _, r := range engine.Routes() {
			class, ok := classes[r.Method+" "+r.Path]
			if !ok || class == "public" || class == "internal" {
				continue
			}
			checked++
			t.Run(name+"/"+r.Method+" "+r.Path, func(t *testing.T) {
				// No Authorization header at all.
				rec := perform(engine, r.Method, fillParams(r.Path), "")
				assert.Equal(t, http.StatusUnauthorized, rec.Code, "class %s without a token: %s", class, rec.Body.String())
			})
		}
	}
	assert.Greater(t, checked, 150, "the sweep covered too few routes; is the golden file or class column broken?")
}

// The P11 usage breakdowns are hosted only: with billing off they are not registered.
func TestUsageBreakdownRoutesNeedBilling(t *testing.T) {
	features := edition.Defaults(edition.OSS)
	features.BillingEnabled = false
	engine := newAsynqmonTestRouter(t, &entities.Config{AppEnv: "local", RedisHost: "localhost", RedisPort: "6379", Features: features})
	for _, r := range engine.Routes() {
		assert.NotContains(t, []string{"/api/v1/billing/usage/by-column/:workspaceId", "/api/v1/billing/usage/by-run/:workspaceId"}, r.Path)
	}
}
