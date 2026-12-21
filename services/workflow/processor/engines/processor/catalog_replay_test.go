package processor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"gorm.io/gorm"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ohler55/ojg/jp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/aws/secretsmanager"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/composio"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/data"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/lru"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines"
	"github.com/texauhq/texau-v3-workflows/services/workflow/ratelimit"
	"github.com/texauhq/texau-v3-workflows/services/workflow/redis"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

const replayInternalSecret = "qa-replay-internal-secret"

var replayShardNames = []string{
	"richapi-core",
	"richapi-social-web-aiark",
	"crm-native",
	"sequencers",
	"ops-collab-utility",
	"composio-ai-waterfalls",
}

type replayCatalogSnapshot struct {
	Packages []replaySnapshotPackage `json:"packages"`
	Actions  []replaySnapshotAction  `json:"actions"`
}

type replaySnapshotPackage struct {
	ID              string         `json:"id"`
	PackageKey      string         `json:"packageKey"`
	AuthConfig      map[string]any `json:"authConfig"`
	TestConfig      map[string]any `json:"testConfig"`
	IsActive        bool           `json:"isActive"`
	IsSystemPackage bool           `json:"isSystemPackage"`
}

type replaySnapshotAction struct {
	ID                     string           `json:"id"`
	ActionKey              string           `json:"actionKey"`
	PackageID              string           `json:"packageId"`
	PackageKey             string           `json:"packageKey"`
	Type                   string           `json:"type"`
	Categories             []string         `json:"categories"`
	IsActive               bool             `json:"isActive"`
	IsPublic               bool             `json:"isPublic"`
	IsAsync                bool             `json:"isAsync"`
	OutputsMultipleResults bool             `json:"outputsMultipleResults"`
	ActionConfig           map[string]any   `json:"actionConfig"`
	InputParameterSchema   []map[string]any `json:"inputParameterSchema"`
	OutputParameterSchema  []map[string]any `json:"outputParameterSchema"`
	PollingConfig          any              `json:"pollingConfig"`
	PricingConfig          map[string]any   `json:"pricingConfig"`
}

type replayShardDoc struct {
	Shard      string                            `json:"shard"`
	Packages   map[string]replayPackageFixture   `json:"packages"`
	Actions    map[string]replayActionFixture    `json:"actions"`
	Waterfalls map[string]replayWaterfallFixture `json:"waterfalls"`
}

type replayPackageFixture struct {
	TestAuthHeaders map[string]string `json:"testAuthHeaders"`
	TestAuthQuery   map[string]string `json:"testAuthQuery"`
}

type replayActionFixture struct {
	PackageKey             string             `json:"packageKey"`
	ValidInputs            map[string]any     `json:"validInputs"`
	NotFoundInputs         map[string]any     `json:"notFoundInputs"`
	ExpectedRequest        replayExpectedReq  `json:"expectedRequest"`
	MockHitResponse        replayMockResponse `json:"mockHitResponse"`
	MockMissResponse       replayMockResponse `json:"mockMissResponse"`
	ExpectedNonNullOutputs []string           `json:"expectedNonNullOutputs"`
	ExpectedSecondValues   map[string]any     `json:"expectedSecondValues"`
}

type replayExpectedReq struct {
	Method      string `json:"method"`
	Host        string `json:"host"`
	PathPattern string `json:"pathPattern"`
	SamplePath  string `json:"samplePath"`
}

type replayMockResponse struct {
	Status int `json:"status"`
	Body   any `json:"body"`
}

type replayWaterfallFixture struct {
	TemplateKey             string                       `json:"templateKey"`
	TemplateName            string                       `json:"templateName"`
	DisplayName             string                       `json:"displayName"`
	Category                string                       `json:"category"`
	StopOnFirstSuccess      bool                         `json:"stopOnFirstSuccess"`
	ActionSequence          []string                     `json:"actionSequence"`
	ActionOutputFields      map[string]string            `json:"actionOutputFields"`
	AggregatedInputMapping  map[string]map[string]string `json:"aggregatedInputMapping"`
	AggregatedOutputMapping map[string]string            `json:"aggregatedOutputMapping"`
	Scenario                replayWaterfallScenario      `json:"scenario"`
}

type replayWaterfallScenario struct {
	Type            string         `json:"type"`
	Inputs          map[string]any `json:"inputs"`
	ExpectedOutcome struct {
		Status                      string  `json:"status"`
		SuccessfulProviderActionKey *string `json:"successfulProviderActionKey"`
		ExpectedProviderCalls       int     `json:"expectedProviderCalls"`
		ExpectedCreditsCharged      int     `json:"expectedCreditsCharged"`
		ExpectedValue               any     `json:"expectedValue"`
	} `json:"expectedOutcome"`
}

type replayBundle struct {
	Packages          map[string]*entities.ActionPackage
	PackagesByKey     map[string]*entities.ActionPackage
	Actions           []replaySnapshotAction
	ActionsByKey      map[string]replaySnapshotAction
	RegistriesByID    map[string]*entities.ActionRegistry
	PkgFixtures       map[string]replayPackageFixture
	ActFixtures       map[string]replayActionFixture
	WaterfallFixtures []replayWaterfallFixture
}

var (
	replayCatalogOnce sync.Once
	replayCatalogData *replayBundle
	replayCatalogErr  error
)

func findReplayRepoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	require.NoError(t, err)
	for {
		if _, err := os.Stat(filepath.Join(dir, "db", "seeds")); err == nil {
			if _, err := os.Stat(filepath.Join(dir, "services", "workflow", "go.mod")); err == nil {
				if _, fixErr := os.Stat(filepath.Join(dir, "scripts", "qa", "fixtures")); fixErr != nil {
					if os.Getenv("QA_REQUIRE_FIXTURES") == "1" {
						t.Fatalf("QA_REQUIRE_FIXTURES=1 but scripts/qa/fixtures is missing at %s", dir)
					}
					if os.IsNotExist(fixErr) {
						t.Skip("scripts/qa/fixtures not present (exported OSS tree); skipping private fixture replay")
					}
					t.Fatalf("stat scripts/qa/fixtures at %s: %v", dir, fixErr)
				}
				return dir
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("could not locate repository root above working directory")
		}
		dir = parent
	}
}

func loadReplayBundle(t *testing.T) *replayBundle {
	t.Helper()
	repoRoot := findReplayRepoRoot(t)

	replayCatalogOnce.Do(func() {
		tmpDir, err := os.MkdirTemp("", "workflow-catalog-snap-*")
		if err != nil {
			replayCatalogErr = err
			return
		}
		defer func() { _ = os.RemoveAll(tmpDir) }()

		snapPath := filepath.Join(tmpDir, "effective_catalog.json")
		cmd := exec.Command("go", "-C", filepath.Join(repoRoot, "services", "backend"), "test", "-count=1", "-run", "^TestActionCatalog_ExportEffectiveSnapshot$", "./data/")
		cmd.Env = append(os.Environ(), "EXPORT_EFFECTIVE_CATALOG_JSON="+snapPath)
		if out, err := cmd.CombinedOutput(); err != nil {
			replayCatalogErr = fmt.Errorf("export effective catalog failed: %w\n%s", err, string(out))
			return
		}

		rawSnap, err := os.ReadFile(snapPath)
		if err != nil {
			replayCatalogErr = fmt.Errorf("read exported snapshot: %w", err)
			return
		}

		var snap replayCatalogSnapshot
		if err := json.Unmarshal(rawSnap, &snap); err != nil {
			replayCatalogErr = fmt.Errorf("parse exported snapshot: %w", err)
			return
		}

		bundle := &replayBundle{
			Packages:       make(map[string]*entities.ActionPackage, len(snap.Packages)),
			PackagesByKey:  make(map[string]*entities.ActionPackage, len(snap.Packages)),
			Actions:        snap.Actions,
			ActionsByKey:   make(map[string]replaySnapshotAction, len(snap.Actions)),
			RegistriesByID: make(map[string]*entities.ActionRegistry, len(snap.Actions)),
			PkgFixtures:    make(map[string]replayPackageFixture),
			ActFixtures:    make(map[string]replayActionFixture),
		}

		for _, pkg := range snap.Packages {
			authRaw, _ := json.Marshal(pkg.AuthConfig)
			testRaw, _ := json.Marshal(pkg.TestConfig)
			entPkg := &entities.ActionPackage{
				ID:              pkg.ID,
				PackageKey:      pkg.PackageKey,
				AuthConfig:      string(authRaw),
				TestConfig:      string(testRaw),
				IsActive:        pkg.IsActive,
				IsSystemPackage: pkg.IsSystemPackage,
			}
			if pkg.AuthConfig == nil {
				entPkg.AuthConfig = ""
			}
			if pkg.TestConfig == nil {
				entPkg.TestConfig = ""
			}
			bundle.Packages[pkg.ID] = entPkg
			bundle.PackagesByKey[pkg.PackageKey] = entPkg
		}

		for _, act := range snap.Actions {
			bundle.ActionsByKey[act.ActionKey] = act
			acBytes, _ := json.Marshal(act.ActionConfig)
			acStr := string(acBytes)
			var acPtr *string
			if act.ActionConfig != nil {
				acPtr = &acStr
			}
			inBytes, _ := json.Marshal(act.InputParameterSchema)
			outBytes, _ := json.Marshal(act.OutputParameterSchema)
			priceBytes, _ := json.Marshal(act.PricingConfig)

			var pollPtr *string
			if act.PollingConfig != nil {
				pBytes, _ := json.Marshal(act.PollingConfig)
				pStr := string(pBytes)
				pollPtr = &pStr
			}

			bundle.RegistriesByID[act.ID] = &entities.ActionRegistry{
				ID:                    act.ID,
				ActionKey:             act.ActionKey,
				ActionName:            act.ActionKey,
				PackageID:             act.PackageID,
				Type:                  act.Type,
				IsActive:              act.IsActive,
				IsPublic:              act.IsPublic,
				IsAsync:               act.IsAsync,
				ActionConfig:          acPtr,
				InputParameterSchema:  string(inBytes),
				OutputParameterSchema: string(outBytes),
				PollingConfig:         pollPtr,
				PricingConfig:         string(priceBytes),
			}
		}

		for _, shard := range replayShardNames {
			path := filepath.Join(repoRoot, "scripts", "qa", "fixtures", shard+".json")
			raw, err := os.ReadFile(path)
			if err != nil {
				replayCatalogErr = fmt.Errorf("read fixture shard %s: %w", shard, err)
				return
			}
			var doc replayShardDoc
			if err := json.Unmarshal(raw, &doc); err != nil {
				replayCatalogErr = fmt.Errorf("parse fixture shard %s: %w", shard, err)
				return
			}
			for k, v := range doc.Packages {
				bundle.PkgFixtures[k] = v
			}
			for k, v := range doc.Actions {
				if _, dup := bundle.ActFixtures[k]; dup {
					replayCatalogErr = fmt.Errorf("duplicate action fixture %q", k)
					return
				}
				bundle.ActFixtures[k] = v
			}
			if len(doc.Waterfalls) > 0 {
				keys := make([]string, 0, len(doc.Waterfalls))
				for k := range doc.Waterfalls {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				for _, k := range keys {
					bundle.WaterfallFixtures = append(bundle.WaterfallFixtures, doc.Waterfalls[k])
				}
			}
		}

		replayCatalogData = bundle
	})

	require.NoError(t, replayCatalogErr)
	require.NotNil(t, replayCatalogData)
	require.Len(t, replayCatalogData.Packages, 21, "expected 21 active packages in effective catalog")
	require.Len(t, replayCatalogData.Actions, 204, "expected 204 active actions in effective catalog")
	require.Len(t, replayCatalogData.ActFixtures, 204, "expected 204 action fixtures matching active catalog")
	return replayCatalogData
}

type replayDataManager struct {
	data.Manager
	mu                      sync.Mutex
	apiKeys                 map[string]*entities.OrganizationApiKey
	savedCells              []entities.CellData
	richAPIVerifiedKey      string
	richAPIConnectPackageID string
}

func (m *replayDataManager) GetOrganizationApiKeyByID(_ context.Context, id string) (*entities.OrganizationApiKey, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if k, ok := m.apiKeys[id]; ok {
		return k, nil
	}
	return nil, fmt.Errorf("api key %q not found", id)
}

func (m *replayDataManager) GetOrganizationApiKeyFromDB(_ context.Context, organizationID, workspaceID, packageID string) (*entities.OrganizationApiKey, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, key := range m.apiKeys {
		if key.OrganizationID == organizationID && key.WorkspaceID != nil && *key.WorkspaceID == workspaceID && key.PackageID == packageID {
			return key, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

const replayPlatformWorkspace = "ws-platform-replay"

func (m *replayDataManager) bindPlatformKeys(bundle *replayBundle) {
	platformWorkspace := replayPlatformWorkspace
	for _, pkg := range bundle.Packages {
		if key := m.apiKeys["acct-"+pkg.PackageKey]; key != nil && (pkg.IsTexauProvided || pkg.PackageKey == engines.RichAPIPackageKey) {
			key.WorkspaceID = &platformWorkspace
			key.IsTexauProvider = true
		}
	}
}

func (m *replayDataManager) BulkUpsertCells(_ context.Context, cells []entities.CellData) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.savedCells = append(m.savedCells, cells...)
	return nil
}

func (m *replayDataManager) GetVerifiedRichAPIWorkspaceKeyID(_ context.Context, _ string) (string, error) {
	if m.richAPIVerifiedKey != "" {
		return m.richAPIVerifiedKey, nil
	}
	return "", errors.New("record not found")
}

func (m *replayDataManager) GetActiveRichAPIWorkspaceKey(_ context.Context, workspaceID string) (*entities.OrganizationApiKey, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, key := range m.apiKeys {
		if key.PackageID == m.richAPIConnectPackageID &&
			key.WorkspaceID != nil && *key.WorkspaceID == workspaceID && key.IsActive {
			return key, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func (m *replayDataManager) GetCell(_ context.Context, _ string, _ string) (*entities.CellData, error) {
	return nil, errors.New("not found")
}

func (m *replayDataManager) resetSavedCells() []entities.CellData {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := m.savedCells
	m.savedCells = nil
	return out
}

type replayCacheManager struct {
	redis.CacheManager
	packages   map[string]*entities.ActionPackage
	registries map[string]*entities.ActionRegistry
	waterfalls map[string]*entities.WaterfallTemplate
}

func (c *replayCacheManager) GetActionRegistry(_ context.Context, actionID string) (*entities.ActionRegistry, error) {
	if r, ok := c.registries[actionID]; ok {
		return r, nil
	}
	return nil, fmt.Errorf("action registry %q not found", actionID)
}

func (c *replayCacheManager) GetActionPackage(_ context.Context, packageID string) (*entities.ActionPackage, error) {
	if p, ok := c.packages[packageID]; ok {
		return p, nil
	}
	return nil, fmt.Errorf("action package %q not found", packageID)
}

func (c *replayCacheManager) GetWaterfallTemplate(_ context.Context, waterfallID string) (*entities.WaterfallTemplate, error) {
	if w, ok := c.waterfalls[waterfallID]; ok {
		return w, nil
	}
	return nil, fmt.Errorf("waterfall template %q not found", waterfallID)
}

type replaySecretsManager struct {
	mu      sync.Mutex
	secrets map[string]string
}

func (s *replaySecretsManager) Get(_ context.Context, _, keyName string) (interface{}, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.secrets[keyName]
	if !ok {
		return nil, fmt.Errorf("secret %q not found", keyName)
	}
	return v, nil
}

func (s *replaySecretsManager) Update(_ context.Context, _, keyName string, value interface{}) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if str, ok := value.(string); ok {
		s.secrets[keyName] = str
		return nil
	}
	b, err := json.Marshal(value)
	if err != nil {
		return err
	}
	s.secrets[keyName] = string(b)
	return nil
}

func (s *replaySecretsManager) DeleteKey(context.Context, string, string) error { return nil }
func (s *replaySecretsManager) DeleteWorkspaceKeys(context.Context, string, string) error {
	return nil
}
func (s *replaySecretsManager) DeleteSecret(context.Context, string, int64) error { return nil }
func (s *replaySecretsManager) List(context.Context, ...string) ([]secretsmanager.SecretMetadata, error) {
	return nil, nil
}

type replayRecordedHTTP struct {
	Method   string
	Host     string
	Path     string
	RawURL   string
	Query    string
	Headers  http.Header
	Body     string
	Internal bool
}

type replayHandlerSpec struct {
	Package            replaySnapshotPackage
	Action             replaySnapshotAction
	PkgFixture         replayPackageFixture
	ActFixture         replayActionFixture
	Response           replayMockResponse
	CheckBodySanitized func(t *testing.T, body string)
}

type replayRouter struct {
	mu         sync.Mutex
	current    *replayHandlerSpec
	requests   []replayRecordedHTTP
	tokenCalls []string
}

func (r *replayRouter) setSpec(spec *replayHandlerSpec) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.current = spec
	r.requests = nil
}

func (r *replayRouter) lastRequests() []replayRecordedHTTP {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]replayRecordedHTTP, len(r.requests))
	copy(out, r.requests)
	return out
}

func (r *replayRouter) handleHTTP(req *http.Request, isInternal bool) (*http.Response, error) {
	var bodyBytes []byte
	if req.Body != nil {
		var err error
		bodyBytes, err = io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
	}

	r.mu.Lock()
	spec := r.current
	rec := replayRecordedHTTP{
		Method:   req.Method,
		Host:     req.URL.Host,
		Path:     req.URL.EscapedPath(),
		RawURL:   req.URL.String(),
		Query:    req.URL.RawQuery,
		Headers:  req.Header.Clone(),
		Body:     string(bodyBytes),
		Internal: isInternal,
	}
	r.requests = append(r.requests, rec)
	r.mu.Unlock()

	if spec == nil {
		return nil, errors.New("replayRouter has no active action spec")
	}

	respBytes, err := json.Marshal(spec.Response.Body)
	if err != nil {
		return nil, err
	}
	if spec.Response.Status == http.StatusNoContent {
		respBytes = nil // 204 has no body; the engine fills in {"status": "success", "success": true}
	}
	return &http.Response{
		StatusCode: spec.Response.Status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(bytes.NewReader(respBytes)),
		Request:    req,
	}, nil
}

func (r *replayRouter) handleOAuthToken(req *http.Request) (*http.Response, error) {
	var bodyBytes []byte
	if req.Body != nil {
		bodyBytes, _ = io.ReadAll(req.Body)
	}
	r.mu.Lock()
	spec := r.current
	r.tokenCalls = append(r.tokenCalls, req.URL.String())
	r.mu.Unlock()

	if req.Method != http.MethodPost {
		return nil, fmt.Errorf("expected POST to oauth token endpoint, got %s", req.Method)
	}
	if !strings.Contains(string(bodyBytes), "grant_type=refresh_token") {
		return nil, fmt.Errorf("expected grant_type=refresh_token in body, got %s", string(bodyBytes))
	}

	token := "mock-oauth-token"
	if spec != nil {
		if authHdr := spec.PkgFixture.TestAuthHeaders["authorization"]; authHdr != "" {
			fields := strings.Fields(authHdr)
			if len(fields) == 2 {
				token = fields[1]
			}
		}
	}

	payload, _ := json.Marshal(map[string]any{
		"access_token":  token,
		"refresh_token": "mock-rotated-refresh-token",
		"expires_in":    3600,
	})
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(bytes.NewReader(payload)),
		Request:    req,
	}, nil
}

func buildReplaySecretsAndKeys(bundle *replayBundle, workspaceID string) (*replayDataManager, *replaySecretsManager) {
	ws := workspaceID
	dm := &replayDataManager{
		apiKeys:                 make(map[string]*entities.OrganizationApiKey),
		richAPIConnectPackageID: bundle.PackagesByKey["richapi"].ID,
	}
	sm := &replaySecretsManager{secrets: make(map[string]string)}

	for _, pkg := range bundle.Packages {
		acctID := "acct-" + pkg.PackageKey
		secretRef := "sec-" + pkg.PackageKey
		pf := bundle.PkgFixtures[pkg.PackageKey]
		authType, _ := parseAuthType(pkg.AuthConfig)

		switch authType {
		case "composio":
			toolkit := ""
			var ac map[string]any
			_ = json.Unmarshal([]byte(pkg.AuthConfig), &ac)
			if tk, ok := ac["toolkit"].(string); ok {
				toolkit = tk
			}
			meta, _ := json.Marshal(map[string]any{
				"auth_type":                     "composio",
				"composio_connected_account_id": "ca_mock_" + pkg.PackageKey,
				"composio_user_id":              "user-replay-1",
				"toolkit":                       toolkit,
			})
			metaStr := string(meta)
			dm.apiKeys[acctID] = &entities.OrganizationApiKey{
				ID:             acctID,
				IsActive:       true,
				PackageID:      pkg.ID,
				OrganizationID: "org-replay",
				WorkspaceID:    &ws,
				AuthConfig:     &metaStr,
			}
		case "oauth2":
			var metaPtr *string
			if pkg.PackageKey == "GoHighLeve1Package" {
				meta := `{"location_id":"loc_mock_123"}`
				metaPtr = &meta
			}
			dm.apiKeys[acctID] = &entities.OrganizationApiKey{
				ID:                      acctID,
				IsActive:                true,
				PackageID:               pkg.ID,
				OrganizationID:          "org-replay",
				WorkspaceID:             &ws,
				ExternalSecretReference: &secretRef,
				AuthConfig:              metaPtr,
			}
			credBytes, _ := json.Marshal(map[string]any{
				"client_id":     "mock-client-id-" + pkg.PackageKey,
				"client_secret": "mock-client-secret-" + pkg.PackageKey,
				"refresh_token": "mock-refresh-token-" + pkg.PackageKey,
			})
			sm.secrets[secretRef] = string(credBytes)
		case "bearer_token":
			dm.apiKeys[acctID] = &entities.OrganizationApiKey{
				ID:                      acctID,
				IsActive:                true,
				PackageID:               pkg.ID,
				OrganizationID:          "org-replay",
				WorkspaceID:             &ws,
				ExternalSecretReference: &secretRef,
			}
			token := strings.TrimPrefix(pf.TestAuthHeaders["authorization"], "Bearer ")
			if token == "" {
				token = "mock-bearer-" + pkg.PackageKey
			}
			credBytes, _ := json.Marshal(map[string]any{"api_key": token})
			sm.secrets[secretRef] = string(credBytes)
		case "api_key":
			dm.apiKeys[acctID] = &entities.OrganizationApiKey{
				ID:                      acctID,
				IsActive:                true,
				PackageID:               pkg.ID,
				OrganizationID:          "org-replay",
				WorkspaceID:             &ws,
				ExternalSecretReference: &secretRef,
			}
			if pkg.PackageKey == "richapi" {
				verified := "verified"
				dm.apiKeys[acctID].VerificationStatus = &verified
			}
			token := firstFixtureAPIKeyValue(pkg.AuthConfig, pf, pkg.PackageKey)
			credBytes, _ := json.Marshal(map[string]any{"api_key": token})
			sm.secrets[secretRef] = string(credBytes)
		}
	}
	return dm, sm
}

func parseAuthType(raw string) (string, map[string]any) {
	if raw == "" {
		return "none", nil
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return "none", nil
	}
	t, _ := m["type"].(string)
	return t, m
}

func firstFixtureAPIKeyValue(authRaw string, pf replayPackageFixture, pkgKey string) string {
	var ac map[string]any
	_ = json.Unmarshal([]byte(authRaw), &ac)
	if fields, ok := ac["fields"].([]any); ok && len(fields) > 0 {
		if fld, ok := fields[0].(map[string]any); ok {
			name, _ := fld["name"].(string)
			placement, _ := fld["placement"].(string)
			if placement == "header" {
				for hk, hv := range pf.TestAuthHeaders {
					if strings.EqualFold(hk, name) {
						return hv
					}
				}
			}
			if placement == "query" {
				if qv, ok := pf.TestAuthQuery[name]; ok && qv != "" {
					return qv
				}
			}
		}
	}
	for _, v := range pf.TestAuthHeaders {
		if v != "" {
			return v
		}
	}
	for _, v := range pf.TestAuthQuery {
		if v != "" {
			return v
		}
	}
	return "mock-key-" + pkgKey
}

type replayHarness struct {
	bundle       *replayBundle
	engine       *Engine
	router       *replayRouter
	redisClient  *stubRedisClient
	dataManager  *replayDataManager
	cacheManager *replayCacheManager
	secrets      *replaySecretsManager
	composioSrv  *httptest.Server
	workspaceID  string
}

func newReplayHarness(t *testing.T) *replayHarness {
	t.Helper()
	bundle := loadReplayBundle(t)
	wsID := "ws-replay-1"
	dm, sm := buildReplaySecretsAndKeys(bundle, wsID)
	dm.bindPlatformKeys(bundle)
	rc := &stubRedisClient{}

	wfMap := make(map[string]*entities.WaterfallTemplate, len(bundle.WaterfallFixtures))
	for _, wf := range bundle.WaterfallFixtures {
		seq := make([]string, 0, len(wf.ActionSequence))
		outFields := make(map[string]string, len(wf.ActionOutputFields))
		for _, ak := range wf.ActionSequence {
			act, ok := bundle.ActionsByKey[ak]
			require.True(t, ok, "waterfall actionKey %q missing", ak)
			seq = append(seq, act.ID)
			if f, exists := wf.ActionOutputFields[ak]; exists {
				outFields[act.ID] = f
			}
		}
		outFieldsBytes, _ := json.Marshal(outFields)
		cost := wf.Scenario.ExpectedOutcome.ExpectedCreditsCharged
		if cost == 0 {
			cost = 1
		}
		catVal := wf.Category
		wfMap[wf.TemplateKey] = &entities.WaterfallTemplate{
			ID:                 wf.TemplateKey,
			TemplateKey:        wf.TemplateKey,
			TemplateName:       wf.TemplateName,
			Category:           &catVal,
			StopOnFirstSuccess: wf.StopOnFirstSuccess,
			ActionSequence:     seq,
			ActionOutputFields: string(outFieldsBytes),
			CreditCostEstimate: &cost,
		}
	}

	cm := &replayCacheManager{
		packages:   bundle.Packages,
		registries: bundle.RegistriesByID,
		waterfalls: wfMap,
	}

	router := &replayRouter{}

	composioSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bodyBytes, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		router.mu.Lock()
		spec := router.current
		router.requests = append(router.requests, replayRecordedHTTP{
			Method:  r.Method,
			Host:    "composio",
			Path:    r.URL.Path,
			RawURL:  r.URL.String(),
			Query:   r.URL.RawQuery,
			Headers: r.Header.Clone(),
			Body:    string(bodyBytes),
		})
		router.mu.Unlock()

		if spec == nil {
			http.Error(w, "no active spec", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(spec.Response.Status)
		_ = json.NewEncoder(w).Encode(spec.Response.Body)
	}))
	t.Cleanup(composioSrv.Close)

	cfg := &entities.Config{
		LogLevel:            "error",
		MockModeStrategy:    "off",
		Features:            edition.Defaults(edition.Hosted),
		TexauWorkspaceID:    replayPlatformWorkspace,
		TexauOrganizationID: "org-replay",
		GRPCSharedSecret:    replayInternalSecret,
		BackendGRPCAddress:  "backend:5050",
	}
	logger := clients.NewLogger(cfg)

	extClient := &http.Client{Transport: creditTestTransport(func(req *http.Request) (*http.Response, error) {
		return router.handleHTTP(req, false)
	})}
	intClient := &http.Client{
		Transport: creditTestTransport(func(req *http.Request) (*http.Response, error) {
			return router.handleHTTP(req, true)
		}),
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	oauthClient := &http.Client{Transport: creditTestTransport(func(req *http.Request) (*http.Response, error) {
		return router.handleOAuthToken(req)
	})}

	authHelper := utils.NewAuthHelper(logger, oauthClient)
	credHelper := engines.NewCredentialsHelper(dm, sm, logger, cfg)
	authHelper.SetCredentialsUpdater(credHelper)

	httpHelper := utils.NewHTTPHelper(logger, authHelper)
	httpHelper.ConfigureInternalBackend(cfg.GRPCSharedSecret, cfg.BackendGRPCAddress)

	compClient := composio.NewClient(composio.Config{
		BaseURL:    composioSrv.URL,
		APIKey:     "mock-composio-key",
		HTTPClient: composioSrv.Client(),
		MaxRetries: -1,
	})
	compExec := NewComposioExecutor(compClient, newAtomicCapLuaStub(), ComposioExecutorConfig{})

	eng := &Engine{
		dataManager:          dm,
		cacheManager:         cm,
		redisClient:          rc,
		secretsManagerClient: sm,
		logger:               logger,
		credentialsHelper:    credHelper,
		authHelper:           authHelper,
		httpHelper:           httpHelper,
		pollingHelper:        engines.NewPollingHelper(logger, extClient, authHelper),
		webhookHelper:        engines.NewWebhookHelper(rc, logger),
		config:               cfg,
		mockDataGenerator:    NewMockDataGenerator(),
		httpClient:           extClient,
		internalHTTPClient:   intClient,
		rateLimiter:          stubRateLimiter{},
		composioExecutor:     compExec,
	}

	return &replayHarness{
		bundle:       bundle,
		engine:       eng,
		router:       router,
		redisClient:  rc,
		dataManager:  dm,
		cacheManager: cm,
		secrets:      sm,
		composioSrv:  composioSrv,
		workspaceID:  wsID,
	}
}

func (h *replayHarness) buildExecutionRequest(
	t *testing.T,
	act replaySnapshotAction,
	inputs map[string]any,
	outputMapping map[string]string,
	withPagination bool,
) *utils.ExecutionRequest {
	t.Helper()
	reg := h.bundle.RegistriesByID[act.ID]
	directFields := utils.DirectInputFields(reg.InputParameterSchema)

	inputMapping := make(entities.FlexibleStringMap, len(inputs))
	cellData := make(map[string]*entities.CellData, len(inputs))

	for k, v := range inputs {
		if directFields[k] {
			inputMapping[k] = formatInputAsDirectString(v)
		} else {
			colID := "col-in-" + k
			inputMapping[k] = colID
			cellData[colID] = &entities.CellData{Value: v}
		}
	}

	var pagCfg *entities.PaginationConfig
	pageSize := 0
	if withPagination {
		var err error
		pagCfg, err = entities.ParsePaginationConfig(reg.ActionConfig)
		require.NoError(t, err)
		if pagCfg != nil {
			pageSize = pagCfg.PageSize
			if pageSize <= 0 {
				pageSize = 25
			}
			// Keep limit consistent with schema pattern if validInputs provides one.
			if rawLim, ok := inputs["limit"]; ok {
				if n, ok := toReplayInt(rawLim); ok && n > 0 && pagCfg.PageSize == 0 {
					pageSize = n
				}
			}
		}
	}

	acctID := "acct-" + act.PackageKey
	if act.PackageKey == "CustomFunctionsPackage" {
		acctID = ""
	}

	return &utils.ExecutionRequest{
		JobID:          "job-replay-" + act.ActionKey,
		RowId:          "row-replay-1",
		OrganizationID: "org-replay",
		WorkspaceID:    h.workspaceID,
		UserID:         "user-replay",
		TableID:        "table-replay",
		LRUCacheManager: lru.NewCacheManager(h.engine.logger, &entities.Config{
			LRUCacheJobCapacity: 100,
			LRUCacheRowCapacity: 100,
		}),
		DataManager:      h.dataManager,
		PaginationConfig: pagCfg,
		PageSize:         pageSize,
		Node: &entities.Node{
			ID:   "col-" + act.ActionKey,
			Type: "processor",
			ColumnConfig: &entities.ColumnConfig{
				ActionID:      act.ID,
				AccountID:     acctID,
				InputMapping:  inputMapping,
				OutputMapping: entities.FlexibleStringMap(outputMapping),
			},
		},
		CellData: cellData,
	}
}

func formatInputAsDirectString(v any) string {
	if v == nil {
		return ""
	}
	switch val := v.(type) {
	case string:
		return val
	case bool:
		return strconv.FormatBool(val)
	case float64:
		if val == float64(int64(val)) {
			return strconv.FormatInt(int64(val), 10)
		}
		return strconv.FormatFloat(val, 'f', -1, 64)
	case int:
		return strconv.Itoa(val)
	default:
		b, err := json.Marshal(val)
		if err != nil {
			return fmt.Sprintf("%v", val)
		}
		return string(b)
	}
}

func toReplayInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	default:
		return 0, false
	}
}

var (
	uninjectedBracePlaceholderRe = regexp.MustCompile(`\{[a-zA-Z0-9_]+\}`)
	doubleBracePlaceholderRe     = regexp.MustCompile(`\{\{[^}]*\}\}`)
)

func assertJSONStringsNoDoubleBraces(t *testing.T, label string, node any) {
	t.Helper()
	switch v := node.(type) {
	case string:
		assert.NotContains(t, v, "{{", "%s: body string contains '{{': %q", label, v)
		assert.NotContains(t, v, "}}", "%s: body string contains '}}': %q", label, v)
	case []any:
		for _, item := range v {
			assertJSONStringsNoDoubleBraces(t, label, item)
		}
	case map[string]any:
		for _, item := range v {
			assertJSONStringsNoDoubleBraces(t, label, item)
		}
	}
}

func assertNoUnresolvedPlaceholders(t *testing.T, label string, rec replayRecordedHTTP) {
	t.Helper()
	lowerURL := strings.ToLower(rec.RawURL)
	assert.NotContains(t, rec.RawURL, "{{", "%s: raw URL contains '{{': %s", label, rec.RawURL)
	assert.NotContains(t, rec.RawURL, "}}", "%s: raw URL contains '}}': %s", label, rec.RawURL)
	assert.False(t, doubleBracePlaceholderRe.MatchString(rec.RawURL), "%s: raw URL contains unresolved '{{...}}': %s", label, rec.RawURL)
	assert.NotContains(t, lowerURL, "%7b%7b", "%s: raw URL contains encoded '{{': %s", label, rec.RawURL)
	assert.NotContains(t, lowerURL, "%7d%7d", "%s: raw URL contains encoded '}}': %s", label, rec.RawURL)
	assert.NotContains(t, rec.Body, "{{", "%s: request body contains '{{': %s", label, rec.Body)
	assert.False(t, doubleBracePlaceholderRe.MatchString(rec.Body), "%s: request body contains unresolved '{{...}}': %s", label, rec.Body)
	if strings.TrimSpace(rec.Body) != "" {
		var decoded any
		if err := json.Unmarshal([]byte(rec.Body), &decoded); err == nil {
			assertJSONStringsNoDoubleBraces(t, label, decoded)
		} else {
			assert.NotContains(t, rec.Body, "}}", "%s: non-JSON request body contains '}}': %s", label, rec.Body)
		}
	}

	for _, uninjected := range []string{"{api_key}", "{access_token}", "{Authorization}"} {
		assert.NotContains(t, rec.RawURL, uninjected, "%s: URL contains uninjected %s", label, uninjected)
		assert.NotContains(t, rec.Body, uninjected, "%s: body contains uninjected %s", label, uninjected)
	}
	for k, vals := range rec.Headers {
		for _, v := range vals {
			assert.NotContains(t, v, "{{", "%s: header %s contains '{{': %q", label, k, v)
			assert.NotContains(t, v, "}}", "%s: header %s contains '}}': %q", label, k, v)
			assert.False(t, doubleBracePlaceholderRe.MatchString(v), "%s: header %s contains unresolved '{{...}}': %q", label, k, v)
			assert.False(t, uninjectedBracePlaceholderRe.MatchString(v), "%s: header %s contains uninjected single-brace placeholder: %q", label, k, v)
		}
	}
}

func assertAuthAndEndpointContract(
	t *testing.T,
	act replaySnapshotAction,
	pkg *entities.ActionPackage,
	pf replayPackageFixture,
	fix replayActionFixture,
	rec replayRecordedHTTP,
) {
	t.Helper()

	assertNoUnresolvedPlaceholders(t, act.ActionKey, rec)

	if fix.ExpectedRequest.Host == "composio" {
		assert.Equal(t, "composio", rec.Host, "%s: expected composio host", act.ActionKey)
		assert.Equal(t, http.MethodPost, rec.Method, "%s: Composio REST wrapper uses POST", act.ActionKey)
		assert.Equal(t, "mock-composio-key", rec.Headers.Get("x-api-key"), "%s: missing Composio x-api-key header", act.ActionKey)
	} else {
		assert.Equal(t, fix.ExpectedRequest.Method, rec.Method, "%s: HTTP method mismatch", act.ActionKey)
		assert.Equal(t, fix.ExpectedRequest.Host, rec.Host, "%s: HTTP host mismatch", act.ActionKey)
	}

	pathRe, err := regexp.Compile(fix.ExpectedRequest.PathPattern)
	require.NoError(t, err, "%s: invalid pathPattern %q", act.ActionKey, fix.ExpectedRequest.PathPattern)
	assert.True(t, pathRe.MatchString(rec.Path), "%s: path %q did not match %q", act.ActionKey, rec.Path, fix.ExpectedRequest.PathPattern)

	// Verify internal vs external transport routing & X-TexAu-Internal-Secret isolation.
	if act.PackageKey == "CustomFunctionsPackage" {
		assert.True(t, rec.Internal, "%s: CustomFunctionsPackage must execute through internalHTTPClient", act.ActionKey)
		assert.Equal(t, replayInternalSecret, rec.Headers.Get(utils.InternalSecretHeader), "%s: missing internal secret header", act.ActionKey)
	} else {
		assert.False(t, rec.Internal, "%s: non-custom-function must execute through SSRF-guarded external httpClient", act.ActionKey)
		assert.Empty(t, rec.Headers.Get(utils.InternalSecretHeader), "%s: third-party request must never receive internal secret header", act.ActionKey)
	}

	// Verify package AuthConfig placement against outbound headers/query.
	authType, authMap := parseAuthType(pkg.AuthConfig)
	switch authType {
	case "none":
		assert.Empty(t, rec.Headers.Get("Authorization"))
	case "composio":
		assert.Equal(t, "mock-composio-key", rec.Headers.Get("x-api-key"))
	case "oauth2":
		want := pf.TestAuthHeaders["authorization"]
		assert.NotEmpty(t, want, "%s: fixture package missing testAuthHeaders.authorization", act.PackageKey)
		assert.Equal(t, want, rec.Headers.Get("Authorization"), "%s: OAuth2 Authorization header mismatch", act.ActionKey)
	case "bearer_token":
		want := pf.TestAuthHeaders["authorization"]
		assert.NotEmpty(t, want, "%s: fixture package missing testAuthHeaders.authorization", act.PackageKey)
		assert.Equal(t, want, rec.Headers.Get("Authorization"), "%s: Bearer Authorization header mismatch", act.ActionKey)
	case "api_key":
		fields, _ := authMap["fields"].([]any)
		for _, rawFld := range fields {
			fld, ok := rawFld.(map[string]any)
			if !ok {
				continue
			}
			name, _ := fld["name"].(string)
			placement, _ := fld["placement"].(string)
			switch placement {
			case "header":
				want := firstFixtureAPIKeyValue(pkg.AuthConfig, pf, pkg.PackageKey)
				assert.Equal(t, want, rec.Headers.Get(name), "%s: api_key header %s mismatch", act.ActionKey, name)
			case "query":
				parsedURL, parseErr := http.NewRequest(http.MethodGet, rec.RawURL, nil)
				require.NoError(t, parseErr)
				assert.NotEmpty(t, parsedURL.URL.Query().Get(name), "%s: api_key query param %s missing", act.ActionKey, name)
			}
		}
	}
}

func assertExtractedOutputsNonNil(t *testing.T, act replaySnapshotAction, fix replayActionFixture, bodyJSON any) {
	t.Helper()
	outputsByName := make(map[string]map[string]any, len(act.OutputParameterSchema))
	for _, outParam := range act.OutputParameterSchema {
		if name, _ := outParam["name"].(string); name != "" {
			outputsByName[name] = outParam
		}
	}
	for _, expectedOut := range fix.ExpectedNonNullOutputs {
		schemaField, ok := outputsByName[expectedOut]
		require.True(t, ok, "%s: expectedNonNullOutputs %q missing in outputParameterSchema", act.ActionKey, expectedOut)
		jsonPath, _ := schemaField["outputPath"].(string)
		require.NotEmpty(t, jsonPath, "%s: output %q has empty outputPath", act.ActionKey, expectedOut)

		parsed, err := jp.ParseString(jsonPath)
		require.NoError(t, err, "%s: output %q invalid JSONPath %q", act.ActionKey, expectedOut, jsonPath)

		results := parsed.Get(bodyJSON)
		hasNonNil := false
		for _, val := range results {
			if val == nil {
				continue
			}
			if s, ok := val.(string); ok && strings.TrimSpace(s) == "" {
				continue
			}
			hasNonNil = true
			break
		}
		assert.True(t, hasNonNil, "%s: JSONPath %q for output %q yielded no non-nil values", act.ActionKey, jsonPath, expectedOut)
	}
}

func findTemplateKeyPath(node any, placeholder string) ([]string, bool) {
	m, ok := node.(map[string]any)
	if !ok {
		return nil, false
	}
	for k, v := range m {
		if str, ok := v.(string); ok && strings.TrimSpace(str) == placeholder {
			return []string{k}, true
		}
		if sub, found := findTemplateKeyPath(v, placeholder); found {
			return append([]string{k}, sub...), true
		}
	}
	return nil, false
}

func lookupKeyPath(node any, path []string) (any, bool) {
	cur := node
	for _, seg := range path {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		v, exists := m[seg]
		if !exists {
			return nil, false
		}
		cur = v
	}
	return cur, true
}

func assertStructuredInputsPreserved(t *testing.T, act replaySnapshotAction, fix replayActionFixture, rec replayRecordedHTTP) {
	t.Helper()

	structured := make(map[string]string)
	for _, param := range act.InputParameterSchema {
		name, _ := param["name"].(string)
		typ, _ := param["type"].(string)
		if name != "" && (typ == "object" || typ == "array") {
			if _, ok := fix.ValidInputs[name]; ok && fix.ValidInputs[name] != nil {
				structured[name] = typ
			}
		}
	}
	if len(structured) == 0 {
		return
	}

	var decodedBody map[string]any
	require.NoError(t, json.Unmarshal([]byte(rec.Body), &decodedBody), "%s: outbound body is not valid JSON object: %s", act.ActionKey, rec.Body)

	tplRoot := act.ActionConfig["body"]
	outRoot := any(decodedBody)
	if prov, _ := act.ActionConfig["provider"].(string); strings.EqualFold(prov, "composio") {
		mode, _ := act.ActionConfig["mode"].(string)
		if strings.EqualFold(mode, "proxy") {
			outRoot = decodedBody["body"]
		} else {
			tplRoot = act.ActionConfig["arguments"]
			outRoot = decodedBody["arguments"]
		}
	}

	for paramName, typ := range structured {
		keyPath, found := findTemplateKeyPath(tplRoot, "{{"+paramName+"}}")
		if !found && tplRoot == nil {
			keyPath, found = []string{paramName}, true
		}
		require.True(t, found, "%s: structured %s input %q placeholder not found in actionConfig template", act.ActionKey, typ, paramName)

		gotVal, exists := lookupKeyPath(outRoot, keyPath)
		require.True(t, exists, "%s: structured %s input %q missing at path %v in outbound body %s", act.ActionKey, typ, paramName, keyPath, rec.Body)

		if typ == "object" {
			_, isObj := gotVal.(map[string]any)
			assert.True(t, isObj, "%s: %q must serialize as JSON object, got %T (%v)", act.ActionKey, paramName, gotVal, gotVal)
		} else {
			_, isArr := gotVal.([]any)
			assert.True(t, isArr, "%s: %q must serialize as JSON array, got %T (%v)", act.ActionKey, paramName, gotVal, gotVal)
		}

		// Normalize expected value through JSON so integer/slice types match decoded JSON numbers/slices.
		expBytes, err := json.Marshal(fix.ValidInputs[paramName])
		require.NoError(t, err)
		var normalizedExp any
		require.NoError(t, json.Unmarshal(expBytes, &normalizedExp))
		assert.Equal(t, normalizedExp, gotVal, "%s: structured %s input %q value altered in outbound body", act.ActionKey, typ, paramName)
	}
}

func TestQA21EnrichProfileShowsProviderRemedy(t *testing.T) {
	bundle := loadReplayBundle(t)
	ws := "ws-richapi-byok"
	dm, secrets := buildReplaySecretsAndKeys(bundle, ws)
	account := dm.apiKeys["acct-richapi"]
	secrets.secrets[*account.ExternalSecretReference] = `{"api_key":"user-own-richapi-secret"}`
	cache := &replayCacheManager{packages: bundle.Packages, registries: bundle.RegistriesByID}
	router := &replayRouter{}
	config := &entities.Config{Features: edition.Defaults(edition.OSS), LogLevel: "error", MockModeStrategy: "off"}
	logger := clients.NewLogger(config)
	var logs bytes.Buffer
	logger.SetOutput(&logs)
	engine := NewEngine(dm, cache, &stubRedisClient{}, secrets, logger, config, nil, nil, nil, nil)
	engine.httpClient = &http.Client{Transport: creditTestTransport(func(req *http.Request) (*http.Response, error) {
		return router.handleHTTP(req, false)
	})}
	h := &replayHarness{bundle: bundle, engine: engine, router: router, dataManager: dm, workspaceID: ws}

	profile := h.bundle.ActionsByKey["texau-enrich-profile"]
	profileFixture := h.bundle.ActFixtures["texau-enrich-profile"]
	pkg := h.bundle.Packages[profile.PackageID]
	pf := h.bundle.PkgFixtures[profile.PackageKey]
	for _, tc := range []struct {
		status  int
		prefix  string
		message string
	}{
		{http.StatusForbidden, data.RichAPIActionForbiddenPrefix, "RichAPI denied this action for your connected key. Check your plan and permissions in RichAPI."},
		{http.StatusUnauthorized, data.RichAPIInvalidKeyPrefix, "RichAPI rejected your key. Update or reconnect it in Integrations."},
	} {
		h.router.setSpec(&replayHandlerSpec{
			Package: h.toSnapshotPkg(pkg), Action: profile, PkgFixture: pf, ActFixture: profileFixture,
			Response: replayMockResponse{Status: tc.status, Body: map[string]string{"error": "Provider echoed synthetic secret: user-own-richapi-secret"}},
		})
		deniedReq := h.buildExecutionRequest(t, profile, profileFixture.ValidInputs, nil, false)
		denied, err := h.engine.Execute(context.Background(), deniedReq)
		require.NoError(t, err)
		assert.Equal(t, entities.CellStatusFailed, denied.Status)
		require.ErrorContains(t, denied.Error, tc.prefix)
		assert.Equal(t, tc.message, data.ConvertErrorToUserFriendly(denied.Error.Error()))
		reqs := h.router.lastRequests()
		require.Len(t, reqs, 1, "an action denial must not retry on another key")
		assert.Equal(t, "user-own-richapi-secret", reqs[0].Headers.Get("x-api-key"))
		assert.NotContains(t, logs.String(), "user-own-richapi-secret")

		pageReq := h.buildExecutionRequest(t, profile, profileFixture.ValidInputs, nil, false)
		pageReq.SkipCreditDeduction = true
		pageReq.CurrentCursor = "page-2"
		page, err := h.engine.Execute(context.Background(), pageReq)
		require.NoError(t, err)
		require.Equal(t, entities.CellStatusFailed, page.Status)
		require.True(t, pageReq.UsesOwnRichAPIAccount)
	}
}

func TestQA24GoogleMapsSearchURLPayload(t *testing.T) {
	h := newReplayHarness(t)
	const key = "texau-google-maps-places-scraper-sync-using-url"
	act, ok := h.bundle.ActionsByKey[key]
	require.True(t, ok)
	fix := h.bundle.ActFixtures[key]
	pkg := h.bundle.Packages[act.PackageID]
	for _, suffix := range []string{"", "/@40.71,-74.00,0z", "/@40.71,-74.00,1z", "/@40.71,-74.00,14z", "/@40.71,-74.00,21z", "/@40.71,-74.00,22z"} {
		t.Run("search"+suffix, func(t *testing.T) {
			searchURL := "https://www.google.com/maps/search/coffee" + suffix
			h.router.setSpec(&replayHandlerSpec{
				Package: h.toSnapshotPkg(pkg), Action: act,
				PkgFixture: h.bundle.PkgFixtures[act.PackageKey], ActFixture: fix, Response: fix.MockHitResponse,
			})
			req := h.buildExecutionRequest(t, act, map[string]any{"url": searchURL, "max_crawled_place_per_search": 5}, nil, false)
			_, err := h.engine.Execute(context.Background(), req)
			require.NoError(t, err)
			requests := h.router.lastRequests()
			require.Len(t, requests, 1)
			assertAuthAndEndpointContract(t, act, pkg, h.bundle.PkgFixtures[act.PackageKey], fix, requests[0])
			var payload map[string]any
			require.NoError(t, json.Unmarshal([]byte(requests[0].Body), &payload))
			assert.Equal(t, searchURL, payload["google_map_search_url"])
			assert.EqualValues(t, 5, payload["limit"])
		})
	}
}

func TestCatalogReplay_AllProcessorActions(t *testing.T) {
	h := newReplayHarness(t)

	for _, act := range h.bundle.Actions {
		act := act
		fix := h.bundle.ActFixtures[act.ActionKey]
		pkg := h.bundle.Packages[act.PackageID]
		pf := h.bundle.PkgFixtures[act.PackageKey]

		t.Run(act.ActionKey, func(t *testing.T) {
			t.Run("hit", func(t *testing.T) {
				h.redisClient.messages = nil
				h.dataManager.resetSavedCells()
				h.router.setSpec(&replayHandlerSpec{
					Package:    h.toSnapshotPkg(pkg),
					Action:     act,
					PkgFixture: pf,
					ActFixture: fix,
					Response:   fix.MockHitResponse,
				})

				req := h.buildExecutionRequest(t, act, fix.ValidInputs, nil, act.ActionConfig["pagination"] != nil)
				res, err := h.engine.Execute(context.Background(), req)
				require.NoError(t, err)
				require.NotNil(t, res)
				require.Equal(t, entities.CellStatusCompleted, res.Status, "%s: hit failed with error=%v", act.ActionKey, res.Error)

				reqs := h.router.lastRequests()
				require.Len(t, reqs, 1, "%s: expected exactly 1 outbound HTTP/Composio call on hit", act.ActionKey)
				assertAuthAndEndpointContract(t, act, pkg, pf, fix, reqs[0])
				assertStructuredInputsPreserved(t, act, fix, reqs[0])

				// Also verify parent->child extraction through real processAPIResponse for Composio and standard processor actions.
				if len(fix.ExpectedNonNullOutputs) > 0 {
					firstOut := fix.ExpectedNonNullOutputs[0]
					childReq := h.buildExecutionRequest(t, act, fix.ValidInputs, map[string]string{
						firstOut: "col-out-" + firstOut,
					}, act.ActionConfig["pagination"] != nil)
					h.dataManager.resetSavedCells()
					h.router.setSpec(&replayHandlerSpec{
						Package:    h.toSnapshotPkg(pkg),
						Action:     act,
						PkgFixture: pf,
						ActFixture: fix,
						Response:   fix.MockHitResponse,
					})
					childRes, err := h.engine.Execute(context.Background(), childReq)
					require.NoError(t, err)
					require.Equal(t, entities.CellStatusCompleted, childRes.Status, "%s: child output extraction run failed: %v", act.ActionKey, childRes.Error)
					saved := h.dataManager.resetSavedCells()
					require.Len(t, saved, 1, "%s: expected BulkUpsertCells to persist extracted output %q", act.ActionKey, firstOut)
					assert.NotNil(t, saved[0].Value, "%s: extracted output %q must not be nil", act.ActionKey, firstOut)
				}
			})

			secondCase := "not_found_miss"
			if len(fix.ExpectedSecondValues) != 0 {
				secondCase = "builtin_second_input"
			}
			t.Run(secondCase, func(t *testing.T) {
				h.redisClient.messages = nil
				h.dataManager.resetSavedCells()
				h.router.setSpec(&replayHandlerSpec{
					Package:    h.toSnapshotPkg(pkg),
					Action:     act,
					PkgFixture: pf,
					ActFixture: fix,
					Response:   fix.MockMissResponse,
				})

				missInputs := fix.NotFoundInputs
				if len(missInputs) == 0 {
					missInputs = fix.ValidInputs
				}
				outputMapping := make(map[string]string, len(fix.ExpectedSecondValues))
				for field := range fix.ExpectedSecondValues {
					outputMapping[field] = "col-out-" + field
				}
				req := h.buildExecutionRequest(t, act, missInputs, outputMapping, act.ActionConfig["pagination"] != nil)
				res, err := h.engine.Execute(context.Background(), req)
				require.NoError(t, err)
				require.NotNil(t, res)
				if len(fix.ExpectedSecondValues) != 0 {
					require.Equal(t, entities.CellStatusCompleted, res.Status, "%s: second input failed: %v", act.ActionKey, res.Error)
					reqs := h.router.lastRequests()
					require.Len(t, reqs, 1)
					assertAuthAndEndpointContract(t, act, pkg, pf, fix, reqs[0])
					saved := h.dataManager.resetSavedCells()
					require.Len(t, saved, len(fix.ExpectedSecondValues))
					for _, cell := range saved {
						field := strings.TrimPrefix(cell.ColumnID, "col-out-")
						assert.Contains(t, fix.ExpectedSecondValues, field)
						assert.EqualValues(t, fix.ExpectedSecondValues[field], cell.Value, "%s: output %q", act.ActionKey, field)
					}
					return
				}
				assert.Equal(t, entities.CellStatusNotFound, res.Status, "%s: expected not_found on miss response, got %s (err=%v)", act.ActionKey, res.Status, res.Error)

				// Zero credits must be committed on not_found; fail cancellation event must be sent when Basic > 0.
				for _, msg := range h.redisClient.messages {
					assert.Equal(t, "fail", msg["event"], "%s: not_found miss must never emit a 'success' credit charge", act.ActionKey)
				}
			})
		})
	}

	t.Run("zero_input_list_actions", func(t *testing.T) {
		zeroInputKeys := []string{
			"pipedrive-list-users",
			"reply-get-all-campaigns",
			"smartlead-list-campaigns",
			"zoho-get-campaigns",
		}
		for _, key := range zeroInputKeys {
			act, ok := h.bundle.ActionsByKey[key]
			require.True(t, ok, "missing zero-input action %s", key)
			require.Empty(t, act.InputParameterSchema, "%s expected empty InputParameterSchema", key)

			fix := h.bundle.ActFixtures[key]
			pkg := h.bundle.Packages[act.PackageID]
			pf := h.bundle.PkgFixtures[act.PackageKey]
			h.router.setSpec(&replayHandlerSpec{
				Package:    h.toSnapshotPkg(pkg),
				Action:     act,
				PkgFixture: pf,
				ActFixture: fix,
				Response:   fix.MockHitResponse,
			})

			req := h.buildExecutionRequest(t, act, map[string]any{}, nil, act.ActionConfig["pagination"] != nil)
			res, err := h.engine.Execute(context.Background(), req)
			require.NoError(t, err)
			require.Equal(t, entities.CellStatusCompleted, res.Status, "%s failed with empty inputs: %v", key, res.Error)
		}
	})

	t.Run("custom_functions_internal_client_and_secret", func(t *testing.T) {
		customKeys := []string{
			"custom-clean-domain",
			"custom-predict-gender",
			"encode-uri-components-texau",
			"extract-urls-emails-texau",
		}
		for _, key := range customKeys {
			act := h.bundle.ActionsByKey[key]
			fix := h.bundle.ActFixtures[key]
			pkg := h.bundle.Packages[act.PackageID]
			pf := h.bundle.PkgFixtures[act.PackageKey]
			h.router.setSpec(&replayHandlerSpec{
				Package:    h.toSnapshotPkg(pkg),
				Action:     act,
				PkgFixture: pf,
				ActFixture: fix,
				Response:   fix.MockHitResponse,
			})
			req := h.buildExecutionRequest(t, act, fix.ValidInputs, nil, false)
			res, err := h.engine.Execute(context.Background(), req)
			require.NoError(t, err)
			require.Equal(t, entities.CellStatusCompleted, res.Status)

			reqs := h.router.lastRequests()
			require.Len(t, reqs, 1)
			assert.True(t, reqs[0].Internal, "%s must use internalHTTPClient", key)
			assert.Equal(t, replayInternalSecret, reqs[0].Headers.Get(utils.InternalSecretHeader))
		}
	})

	t.Run("google_sheets_sanitization_and_adapter", func(t *testing.T) {
		for _, tc := range []struct {
			name      string
			actionKey string
			option    string
			wantFirst string
		}{
			{name: "append_user_entered_neutralizes_formula", actionKey: "google-sheets-append-rows", option: "USER_ENTERED", wantFirst: "'=HYPERLINK(\"https://evil.example\")"},
			{name: "append_raw_preserves_literal", actionKey: "google-sheets-append-rows", option: "RAW", wantFirst: "=HYPERLINK(\"https://evil.example\")"},
			{name: "update_range_user_entered_neutralizes_formula", actionKey: "google-sheets-update-range", option: "USER_ENTERED", wantFirst: "'=HYPERLINK(\"https://evil.example\")"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				act := h.bundle.ActionsByKey[tc.actionKey]
				fix := h.bundle.ActFixtures[tc.actionKey]
				pkg := h.bundle.Packages[act.PackageID]
				pf := h.bundle.PkgFixtures[act.PackageKey]
				h.router.setSpec(&replayHandlerSpec{
					Package:    h.toSnapshotPkg(pkg),
					Action:     act,
					PkgFixture: pf,
					ActFixture: fix,
					Response:   fix.MockHitResponse,
				})

				inputs := map[string]any{
					"spreadsheet_id":     "1MockSpreadsheetId123",
					"range":              "Sheet1!A:Z",
					"values":             [][]any{{`=HYPERLINK("https://evil.example")`, "Jane"}},
					"value_input_option": tc.option,
					"major_dimension":    "ROWS",
				}
				if tc.actionKey == "google-sheets-append-rows" {
					inputs["insert_data_option"] = "INSERT_ROWS"
				}
				req := h.buildExecutionRequest(t, act, inputs, nil, false)
				res, err := h.engine.Execute(context.Background(), req)
				require.NoError(t, err)
				require.Equal(t, entities.CellStatusCompleted, res.Status, "sheets execute failed: %v", res.Error)

				reqs := h.router.lastRequests()
				require.Len(t, reqs, 1)
				var payload struct {
					Values [][]any `json:"values"`
				}
				require.NoError(t, json.Unmarshal([]byte(reqs[0].Body), &payload))
				require.Len(t, payload.Values, 1)
				assert.Equal(t, tc.wantFirst, payload.Values[0][0])
			})
		}

		grid := RowsToSheetsValues([]string{"name", "formula"}, []map[string]any{
			{"name": "Jane", "formula": "=1+1"},
		}, SheetsValueInputUserEntered, true)
		require.Len(t, grid, 2)
		assert.Equal(t, "'=1+1", grid[1][1])
		roundTrip := SheetsValuesToRows(grid)
		require.Len(t, roundTrip, 1)
		assert.Equal(t, "Jane", roundTrip[0]["name"])
	})

	t.Run("QA21_self_hosted_richapi_verified_own_account_charges_zero_credits", func(t *testing.T) {
		h.engine.config.Features.PlatformProvidersEnabled = false
		t.Cleanup(func() { h.engine.config.Features.PlatformProvidersEnabled = true })
		ownAcctID := "acct-user-own-richapi"
		ownWS := "ws-richapi-byok"
		ownSec := "sec-user-own-richapi"
		verified := "verified"
		h.dataManager.mu.Lock()
		h.dataManager.apiKeys[ownAcctID] = &entities.OrganizationApiKey{
			ID:                      ownAcctID,
			IsActive:                true,
			PackageID:               h.bundle.PackagesByKey["richapi"].ID,
			VerificationStatus:      &verified,
			OrganizationID:          "org-replay",
			WorkspaceID:             &ownWS,
			ExternalSecretReference: &ownSec,
		}
		h.dataManager.mu.Unlock()
		h.secrets.mu.Lock()
		h.secrets.secrets[ownSec] = `{"api_key":"user-own-richapi-secret"}`
		h.secrets.mu.Unlock()
		// The cached status may lag the verified row, including during Redis recovery.
		_ = h.redisClient.Set(context.Background(), "richapi:verified:"+ownWS, "false", 0)

		act := h.bundle.ActionsByKey["texau-email-finder-linkedin"]
		fix := h.bundle.ActFixtures["texau-email-finder-linkedin"]
		pkg := h.bundle.Packages[act.PackageID]
		pf := h.bundle.PkgFixtures[act.PackageKey]
		h.router.setSpec(&replayHandlerSpec{
			Package:    h.toSnapshotPkg(pkg),
			Action:     act,
			PkgFixture: pf,
			ActFixture: fix,
			Response:   fix.MockHitResponse,
		})

		req := h.buildExecutionRequest(t, act, fix.ValidInputs, nil, false)
		req.WorkspaceID = ownWS
		h.redisClient.messages = nil
		res, err := h.engine.Execute(context.Background(), req)
		require.NoError(t, err)
		require.Equal(t, entities.CellStatusCompleted, res.Status)

		reqs := h.router.lastRequests()
		require.Len(t, reqs, 1)
		assert.Equal(t, "user-own-richapi-secret", reqs[0].Headers.Get("x-api-key"))
		assert.Equal(t, 0, res.Metadata["credits_consumed"])

	})

	t.Run("canonical_waterfalls", func(t *testing.T) {
		workspaceKey := h.dataManager.apiKeys["acct-richapi"]
		platformKey := h.dataManager.apiKeys["acct-"+engines.RichAPIPackageKey]
		h.secrets.secrets[*workspaceKey.ExternalSecretReference] = `{"api_key":"mock-workspace-richapi"}`
		h.secrets.secrets[*platformKey.ExternalSecretReference] = `{"api_key":"mock-platform-richapi"}`

		for _, mode := range []struct {
			name              string
			ownKey            bool
			wantHeader        string
			wantSuccessEvents int
		}{
			{name: "hosted_platform", wantHeader: "mock-platform-richapi", wantSuccessEvents: 1},
			{name: "verified_workspace_key", ownKey: true, wantHeader: "mock-workspace-richapi", wantSuccessEvents: 0},
		} {
			t.Run(mode.name, func(t *testing.T) {
				h.engine.config.Features.PlatformProvidersEnabled = !mode.ownKey
				t.Cleanup(func() { h.engine.config.Features.PlatformProvidersEnabled = true })
				for _, wf := range h.bundle.WaterfallFixtures {
					wf := wf
					t.Run(wf.TemplateKey, func(t *testing.T) {
						h.redisClient.messages = nil
						providerCells := make(map[string]*entities.CellData, len(wf.ActionSequence))
						providerColMap := make(map[string]string, len(wf.ActionSequence))
						providerCalls := 0

						for idx, ak := range wf.ActionSequence {
							act := h.bundle.ActionsByKey[ak]
							fix := h.bundle.ActFixtures[ak]
							pkg := h.bundle.Packages[act.PackageID]
							pf := h.bundle.PkgFixtures[act.PackageKey]

							isHit := wf.Scenario.ExpectedOutcome.SuccessfulProviderActionKey != nil &&
								*wf.Scenario.ExpectedOutcome.SuccessfulProviderActionKey == ak

							resp := fix.MockMissResponse
							if isHit {
								resp = fix.MockHitResponse
							}
							h.router.setSpec(&replayHandlerSpec{
								Package:    h.toSnapshotPkg(pkg),
								Action:     act,
								PkgFixture: pf,
								ActFixture: fix,
								Response:   resp,
							})

							// Build provider inputs from aggregatedInputMapping + scenario.inputs.
							provInputs := make(map[string]any)
							for actionParam, scenarioKey := range wf.AggregatedInputMapping[ak] {
								if val, ok := wf.Scenario.Inputs[scenarioKey]; ok {
									provInputs[actionParam] = val
								}
							}

							req := h.buildExecutionRequest(t, act, provInputs, nil, false)
							req.Node.ID = fmt.Sprintf("prov-col-%d", idx)
							req.Node.ColumnConfig.WaterfallTemplateID = wf.TemplateKey
							res, err := h.engine.Execute(context.Background(), req)
							require.NoError(t, err)
							providerCalls++
							requests := h.router.lastRequests()
							require.Len(t, requests, 1)
							assert.Equal(t, mode.wantHeader, requests[0].Headers.Get("x-api-key"))

							colID := req.Node.ID
							providerColMap[ak] = colID
							providerCells[colID] = &entities.CellData{
								ColumnID:         colID,
								ProcessingStatus: res.Status,
								Value:            res.Value,
							}

							if isHit {
								require.Equal(t, entities.CellStatusCompleted, res.Status)
								break
							}
							assert.Equal(t, entities.CellStatusNotFound, res.Status)
						}

						assert.Equal(t, wf.Scenario.ExpectedOutcome.ExpectedProviderCalls, providerCalls)

						// Execute waterfall parent OR aggregation.
						parentReq := &utils.ExecutionRequest{
							JobID:          "job-wf-" + wf.TemplateKey,
							RowId:          "row-wf-1",
							WorkspaceID:    h.workspaceID,
							OrganizationID: "org-replay",
							Node: &entities.Node{
								ID:   "wf-parent",
								Type: "processor",
								ColumnConfig: &entities.ColumnConfig{
									WaterfallTemplateID: wf.TemplateKey,
									OutputMapping:       entities.FlexibleStringMap(providerColMap),
								},
							},
							CellData: providerCells,
						}
						parentRes, err := h.engine.Execute(context.Background(), parentReq)
						require.NoError(t, err)

						switch wf.Scenario.Type {
						case "first_hop_hit", "failover_hit":
							require.Equal(t, entities.CellStatusCompleted, parentRes.Status)
							assert.Equal(t, wf.Scenario.ExpectedOutcome.ExpectedValue, parentRes.Value)
							if mode.ownKey {
								require.Empty(t, h.redisClient.messages, "a verified workspace key must not commit or cancel platform credits")
							}
						case "all_miss":
							assert.NotEqual(t, entities.CellStatusCompleted, parentRes.Status)
							for _, m := range h.redisClient.messages {
								assert.Equal(t, "fail", m["event"], "all_miss must never commit success credits")
							}
						}
					})
				}
			})
		}
	})
}

func TestCatalogReplay_NoUnresolvedPlaceholders(t *testing.T) {
	h := newReplayHarness(t)

	for _, act := range h.bundle.Actions {
		act := act
		fix := h.bundle.ActFixtures[act.ActionKey]
		pkg := h.bundle.Packages[act.PackageID]
		pf := h.bundle.PkgFixtures[act.PackageKey]

		t.Run(act.ActionKey, func(t *testing.T) {
			h.router.setSpec(&replayHandlerSpec{
				Package:    h.toSnapshotPkg(pkg),
				Action:     act,
				PkgFixture: pf,
				ActFixture: fix,
				Response:   fix.MockHitResponse,
			})
			req := h.buildExecutionRequest(t, act, fix.ValidInputs, nil, act.ActionConfig["pagination"] != nil)
			res, err := h.engine.Execute(context.Background(), req)
			require.NoError(t, err)
			require.Equal(t, entities.CellStatusCompleted, res.Status, "%s failed: %v", act.ActionKey, res.Error)

			reqs := h.router.lastRequests()
			require.Len(t, reqs, 1)
			assertNoUnresolvedPlaceholders(t, act.ActionKey, reqs[0])
		})
	}
}

func TestCatalogReplay_ExtractsNonNilRequiredOutputs(t *testing.T) {
	h := newReplayHarness(t)

	for _, act := range h.bundle.Actions {
		act := act
		fix := h.bundle.ActFixtures[act.ActionKey]
		pkg := h.bundle.Packages[act.PackageID]
		pf := h.bundle.PkgFixtures[act.PackageKey]

		t.Run(act.ActionKey, func(t *testing.T) {
			h.router.setSpec(&replayHandlerSpec{
				Package:    h.toSnapshotPkg(pkg),
				Action:     act,
				PkgFixture: pf,
				ActFixture: fix,
				Response:   fix.MockHitResponse,
			})
			req := h.buildExecutionRequest(t, act, fix.ValidInputs, nil, act.ActionConfig["pagination"] != nil)
			res, err := h.engine.Execute(context.Background(), req)
			require.NoError(t, err)
			require.Equal(t, entities.CellStatusCompleted, res.Status, "%s failed: %v", act.ActionKey, res.Error)

			rawResp, ok := res.Metadata["raw_response"].(string)
			require.True(t, ok && rawResp != "", "%s missing raw_response metadata", act.ActionKey)

			var decoded any
			require.NoError(t, json.Unmarshal([]byte(rawResp), &decoded), "%s raw_response not JSON", act.ActionKey)
			assertExtractedOutputsNonNil(t, act, fix, decoded)
		})
	}
}

func (h *replayHarness) toSnapshotPkg(pkg *entities.ActionPackage) replaySnapshotPackage {
	_, authCfg := parseAuthType(pkg.AuthConfig)
	return replaySnapshotPackage{
		ID:              pkg.ID,
		PackageKey:      pkg.PackageKey,
		AuthConfig:      authCfg,
		IsActive:        pkg.IsActive,
		IsSystemPackage: pkg.IsSystemPackage,
	}
}

func TestQA28SlackChannelMembers(t *testing.T) {
	bundle := loadReplayBundle(t)
	act, found := bundle.ActionsByKey["slack-list-channel-members"]
	require.True(t, found, "native Slack membership must be a separate action")
	require.Equal(t, "slack-package", act.PackageKey)
	legacy := bundle.ActionsByKey["texau-slack-channel-members"]
	require.NotEqual(t, legacy.ID, act.ID)

	ws := "ws-slack-members"
	dm, secrets := buildReplaySecretsAndKeys(bundle, ws)
	dm.bindPlatformKeys(bundle)
	cache := &replayCacheManager{packages: bundle.Packages, registries: bundle.RegistriesByID}
	router := &replayRouter{}
	config := &entities.Config{Features: edition.Defaults(edition.Hosted), TexauWorkspaceID: replayPlatformWorkspace, TexauOrganizationID: "org-replay", LogLevel: "error", MockModeStrategy: "off"}
	engine := NewEngine(dm, cache, &stubRedisClient{}, secrets, clients.NewLogger(config), config, nil, nil, nil, nil)
	engine.httpClient = &http.Client{Transport: creditTestTransport(func(req *http.Request) (*http.Response, error) {
		return router.handleHTTP(req, false)
	})}
	h := &replayHarness{bundle: bundle, engine: engine, router: router, dataManager: dm, workspaceID: ws}

	for _, key := range []string{act.ActionKey, legacy.ActionKey} {
		a := bundle.ActionsByKey[key]
		fix := bundle.ActFixtures[key]
		require.NotEmpty(t, fix.ValidInputs, key)
		pkg := h.toSnapshotPkg(bundle.Packages[a.PackageID])
		router.setSpec(&replayHandlerSpec{Package: pkg, Action: a, PkgFixture: bundle.PkgFixtures[a.PackageKey], ActFixture: fix, Response: fix.MockHitResponse})
		req := h.buildExecutionRequest(t, a, fix.ValidInputs, nil, true)
		result, err := engine.Execute(context.Background(), req)
		require.NoError(t, err)
		require.Equal(t, entities.CellStatusCompleted, result.Status, "%v", result.Error)
		if a.ID == act.ID {
			require.Equal(t, "members-page-2", result.Metadata["next_cursor"])
			req.CurrentCursor = result.Metadata["next_cursor"].(string)
			router.setSpec(&replayHandlerSpec{Package: pkg, Action: a, PkgFixture: bundle.PkgFixtures[a.PackageKey], ActFixture: fix, Response: replayMockResponse{Status: 200, Body: map[string]any{
				"ok": true, "members": []string{"U012UVWXYZ"}, "response_metadata": map[string]string{"next_cursor": ""},
			}}})
			last, err := engine.Execute(context.Background(), req)
			require.NoError(t, err)
			require.Equal(t, entities.CellStatusCompleted, last.Status)
			require.NotContains(t, last.Metadata, "next_cursor")
			query, err := url.ParseQuery(router.lastRequests()[0].Query)
			require.NoError(t, err)
			require.Equal(t, "members-page-2", query.Get("cursor"))
		}
	}

	fix := bundle.ActFixtures[act.ActionKey]
	for _, code := range []string{"missing_scope", "channel_not_found", "empty"} {
		t.Run(code, func(t *testing.T) {
			body := map[string]any{"ok": false, "error": code}
			if code == "empty" {
				body = map[string]any{"ok": true, "members": []string{}}
			}
			router.setSpec(&replayHandlerSpec{Package: h.toSnapshotPkg(bundle.Packages[act.PackageID]), Action: act, PkgFixture: bundle.PkgFixtures[act.PackageKey], ActFixture: fix, Response: replayMockResponse{Status: 200, Body: body}})
			result, err := engine.Execute(context.Background(), h.buildExecutionRequest(t, act, fix.ValidInputs, nil, true))
			require.NoError(t, err)
			if code == "empty" {
				require.Equal(t, entities.CellStatusNotFound, result.Status)
			} else {
				require.Equal(t, entities.CellStatusFailed, result.Status)
				require.ErrorContains(t, result.Error, code)
			}
		})
	}
	req := h.buildExecutionRequest(t, act, nil, nil, true)
	result, err := engine.Execute(context.Background(), req)
	require.NoError(t, err)
	require.ErrorContains(t, result.Error, "channel")
}

func TestQA08SalesforceReportsIncompleteQuery(t *testing.T) {
	bundle := loadReplayBundle(t)
	act := bundle.ActionsByKey["salesforce-soql-query"]
	registry := bundle.RegistriesByID[act.ID]
	engine := &Engine{logger: clients.NewLogger(&entities.Config{LogLevel: "error"})}
	request := &utils.ExecutionRequest{
		Node:                &entities.Node{ColumnConfig: &entities.ColumnConfig{ActionID: act.ID}},
		SkipCreditDeduction: true,
	}
	response := []byte(`{"data":{"done":false,"records":[{"Id":"first"}],"nextRecordsUrl":"/services/data/v60.0/query/mock"}}`)
	result, err := engine.processAPIResponse(context.Background(), request, response, false, registry, nil)
	require.NoError(t, err)
	require.Equal(t, entities.CellStatusCompleted, result.Status)
	require.ErrorContains(t, result.Error, "Salesforce")
	require.Contains(t, result.Metadata["raw_response"], `"Id":"first"`)
}

func TestQA08ProcessorPageCreditEventsAreDeferred(t *testing.T) {
	bundle := loadReplayBundle(t)
	act := bundle.ActionsByKey["slack-list-channel-members"]
	reg := *bundle.RegistriesByID[act.ID]
	reg.PricingConfig = `{"credits":{"basic":2,"success_only":true}}`
	var fastConfig map[string]any
	require.NoError(t, json.Unmarshal([]byte(*reg.ActionConfig), &fastConfig))
	fastConfig["retryConfig"] = map[string]int{"maxRetries": 0}
	encodedConfig, err := json.Marshal(fastConfig)
	require.NoError(t, err)
	configJSON := string(encodedConfig)
	reg.ActionConfig = &configJSON
	cache := &replayCacheManager{packages: bundle.Packages, registries: map[string]*entities.ActionRegistry{act.ID: &reg}}
	dm, secrets := buildReplaySecretsAndKeys(bundle, "ws-page-credits")
	router := &replayRouter{}
	rc := &stubRedisClient{}
	config := &entities.Config{Features: edition.Defaults(edition.Hosted), LogLevel: "error", MockModeStrategy: "off"}
	engine := NewEngine(dm, cache, rc, secrets, clients.NewLogger(config), config, nil, nil, nil, nil)
	engine.httpClient = &http.Client{Transport: creditTestTransport(func(req *http.Request) (*http.Response, error) {
		return router.handleHTTP(req, false)
	})}
	h := &replayHarness{bundle: bundle, engine: engine, router: router, dataManager: dm, workspaceID: "ws-page-credits"}
	fixture := bundle.ActFixtures[act.ActionKey]
	for _, response := range []replayMockResponse{
		{Status: 403, Body: map[string]any{"error": "forbidden"}},
		{Status: 500, Body: map[string]any{"error": "unavailable"}},
		{Status: 200, Body: map[string]any{"ok": false, "error": "missing_scope"}},
	} {
		t.Run(fmt.Sprint(response.Status), func(t *testing.T) {
			rc.messages = nil
			for i, page := range []replayMockResponse{fixture.MockHitResponse, response} {
				router.setSpec(&replayHandlerSpec{Package: h.toSnapshotPkg(bundle.Packages[act.PackageID]), Action: act, PkgFixture: bundle.PkgFixtures[act.PackageKey], ActFixture: fixture, Response: page})
				request := h.buildExecutionRequest(t, act, fixture.ValidInputs, nil, true)
				request.SkipCreditDeduction = true
				if i == 1 {
					request.CurrentCursor = "members-page-2"
				}
				result, err := engine.Execute(context.Background(), request)
				require.NoError(t, err)
				status := entities.CellStatusCompleted
				if i == 1 {
					status = entities.CellStatusFailed
				}
				require.Equal(t, status, result.Status, "%v", result.Error)
			}
			require.Empty(t, rc.messages, "a page must not settle the import's reservation")
			req := h.buildExecutionRequest(t, act, fixture.ValidInputs, nil, false)
			result, err := engine.Execute(context.Background(), req)
			require.NoError(t, err)
			require.Equal(t, entities.CellStatusFailed, result.Status)
		})
	}
	t.Run("early rate limit parks only the first page", func(t *testing.T) {
		rc.messages = nil
		scheduler := &listReplayDripScheduler{}
		engine.SetDripScheduler(scheduler)
		for _, later := range []bool{false, true} {
			router.setSpec(&replayHandlerSpec{
				Package: h.toSnapshotPkg(bundle.Packages[act.PackageID]), Action: act,
				PkgFixture: bundle.PkgFixtures[act.PackageKey], ActFixture: fixture,
				Response: replayMockResponse{Status: 429, Body: map[string]string{"error": "rate_limited"}},
			})
			request := h.buildExecutionRequest(t, act, fixture.ValidInputs, nil, true)
			request.SkipCreditDeduction = true
			request.DisableDripRetry = later
			if later {
				request.CurrentCursor = "members-page-2"
			}
			result, err := engine.Execute(context.Background(), request)
			if later {
				require.NoError(t, err)
				require.Equal(t, entities.CellStatusFailed, result.Status)
			} else {
				require.ErrorIs(t, err, ratelimit.ErrScheduledRetry)
			}
		}
		require.Equal(t, 1, scheduler.calls)
		require.Empty(t, rc.messages)
	})

}

type listReplayDripScheduler struct{ calls int }

func (s *listReplayDripScheduler) ScheduleDripResume(context.Context, ratelimit.DripResumePayload, time.Duration) error {
	s.calls++
	return nil
}

func TestHeyReachRawResponsePreservesProviderValues(t *testing.T) {
	action := loadReplayBundle(t).ActionsByKey["heyreach-add-leads-to-campaign"]
	require.Len(t, action.OutputParameterSchema, 1)
	output := action.OutputParameterSchema[0]
	require.Equal(t, "raw_response", output["name"])
	path, err := jp.ParseString(output["outputPath"].(string))
	require.NoError(t, err)
	engine := &Engine{}
	for _, body := range []any{float64(0), float64(1), float64(10), map[string]any{"addedLeadsCount": float64(10)}} {
		got := path.Get(body)
		require.Len(t, got, 1)
		require.Equal(t, body, engine.applyParameterTransforms(got[0], output))
	}
}
