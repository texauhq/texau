package services

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

type keyTestRepo struct {
	nopRepo
	pkgs map[string]*models.ActionPackage
}

func (r *keyTestRepo) GetActionPackageByKey(ctx context.Context, key string) (*models.ActionPackage, error) {
	if p, ok := r.pkgs[key]; ok {
		return p, nil
	}
	return nil, errors.New("package not found")
}

func (r *keyTestRepo) GetPackageByID(ctx context.Context, id string) (*models.ActionPackage, error) {
	for _, p := range r.pkgs {
		if p.ID == id {
			return p, nil
		}
	}
	return nil, errors.New("package not found")
}

func TestTestProviderKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "good" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"balance": 0}`))
	}))
	defer srv.Close()

	cfg, _ := json.Marshal(map[string]interface{}{"endpoint": srv.URL, "headers": map[string]string{"x-api-key": "{api_key}"}})
	repo := &keyTestRepo{pkgs: map[string]*models.ActionPackage{
		"richapi": {ID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", PackageKey: "richapi", TestConfig: cfg},
		"hunter":  {ID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", PackageKey: "hunter", TestConfig: cfg},
	}}
	s := &service{repo: repo, integrationHTTPClient: &http.Client{}, logger: clients.NewLogger(&entities.Config{LogLevel: "error"})}
	ctx := context.Background()

	// RichAPI by key: zero balance is a real result.
	res, err := s.TestProviderKey(ctx, "richapi", map[string]string{"api_key": "good"})
	if err != nil || !res.Ok || res.Balance == nil || *res.Balance != 0 || res.Charged {
		t.Fatalf("richapi good key: %+v %v", res, err)
	}
	// Other providers by package ID: no balance.
	res, err = s.TestProviderKey(ctx, "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", map[string]string{"api_key": "good"})
	if err != nil || !res.Ok || res.Balance != nil {
		t.Fatalf("hunter good key: %+v %v", res, err)
	}
	// Rejected key is ok:false, not an error.
	res, err = s.TestProviderKey(ctx, "richapi", map[string]string{"api_key": "bad"})
	if err != nil || res.Ok || res.Success || res.Balance != nil {
		t.Fatalf("bad key: %+v %v", res, err)
	}
	if _, err := s.TestProviderKey(ctx, "nope", map[string]string{"api_key": "good"}); !isNotFound(err) {
		t.Fatalf("unknown package: %v", err)
	}
}

func TestTestKey_NoTestConfig_SaysNotTested(t *testing.T) {
	s := &service{logger: clients.NewLogger(&entities.Config{LogLevel: "error"})}
	pkg := &models.ActionPackage{
		ID:         "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
		PackageKey: "notested",
		TestConfig: json.RawMessage(`{}`),
	}
	res := s.testKey(context.Background(), pkg, map[string]string{"api_key": "k"})
	if res == nil || !res.Ok || !res.Success || res.Message != "Saved. This provider has no key test." {
		t.Fatalf("empty test config: %+v", res)
	}
	if res.Message == "Key is valid" {
		t.Fatal(`empty test config reported "Key is valid"`)
	}
}

func TestTestKey_NonAPIKeyProviderNoTestConfig_ReturnsUnavailable(t *testing.T) {
	s := &service{logger: clients.NewLogger(&entities.Config{LogLevel: "error"})}
	pkg := &models.ActionPackage{
		ID:         "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaab",
		PackageKey: "custom-auth-provider",
		TestConfig: json.RawMessage(`{}`),
	}
	res := s.testKey(context.Background(), pkg, map[string]string{"client_id": "cid", "client_secret": "csec"})
	if res == nil || !res.Ok || !res.Success || res.Message != "Saved. This provider has no key test." {
		t.Fatalf("non-api_key provider without testConfig should return unavailable/ok, got: %+v", res)
	}
}

func TestTestKey_SuccessPath_SlackOK(t *testing.T) {
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	cfg, _ := json.Marshal(map[string]interface{}{
		"method":      "POST",
		"endpoint":    srv.URL + "/api/auth.test",
		"headers":     map[string]string{"Authorization": "Bearer {api_key}"},
		"successPath": "ok",
	})
	pkg := &models.ActionPackage{
		ID:         "019e0019-0000-7000-8000-000000000003",
		PackageKey: "slack-package",
		TestConfig: cfg,
	}
	s := &service{integrationHTTPClient: srv.Client(), logger: clients.NewLogger(&entities.Config{LogLevel: "error"})}

	body = `{"ok":false,"error":"invalid_auth"}`
	if res := s.testKey(context.Background(), pkg, map[string]string{"api_key": "slack-bot-bad"}); res.Ok || res.Success {
		t.Fatalf("expected HTTP 200 {\"ok\":false} to fail probe, got: %+v", res)
	}

	body = `{"ok":true,"team":"Acme"}`
	if res := s.testKey(context.Background(), pkg, map[string]string{"api_key": "slack-bot-good"}); !res.Ok || !res.Success {
		t.Fatalf("expected HTTP 200 {\"ok\":true} to pass probe, got: %+v", res)
	}
}

func TestRichAPIBalance(t *testing.T) {
	for body, want := range map[string]float64{
		`{"credits": 40}`:             40,
		`{"data": {"balance": 12.5}}`: 12.5,
		`{"success": true, "allowance": {"remaining": 9500, "limit": 10000}}`:                   9500,
		`{"success": true, "allowance": {"remaining": 0, "limit": 10000}}`:                      0,
		`{"plan": null, "wallet": {"balance": 883.95, "unit": "credits"}, "spend_limit": null}`: 883.95,
		`{"plan": null, "wallet": {"balance": 0, "unit": "credits"}, "spend_limit": null}`:      0,
		`{"plan": {"remaining": 500}, "wallet": null, "spend_limit": null}`:                     500,
		`{"plan": {"remaining": 500}, "wallet": {"balance": 883.95, "unit": "credits"}}`:        1383.95,
	} {
		if got := richAPIBalance([]byte(body)); got == nil || *got != want {
			t.Fatalf("%s: got %v, want %v", body, got, want)
		}
	}
	if richAPIBalance([]byte(`{"name":"x"}`)) != nil || richAPIBalance([]byte(`not json`)) != nil {
		t.Fatal("no numeric balance must be nil")
	}
	if richAPIBalance([]byte(`{"plan": null, "wallet": null, "spend_limit": null}`)) != nil {
		t.Fatal("null plan and wallet must be nil")
	}
}

type keyDepsRepo struct {
	nopRepo
	depsCalled bool
}

func (r *keyDepsRepo) GetWorkspaceApiKeyByIDAndWorkspace(ctx context.Context, id, workspaceID string) (*models.WorkspaceApiKey, error) {
	if id == "cccccccc-cccc-4ccc-8ccc-cccccccccccc" && workspaceID == "ws-1" {
		return &models.WorkspaceApiKey{ID: id}, nil
	}
	return nil, errors.New("API key not found in workspace")
}

func (r *keyDepsRepo) GetKeyDependents(ctx context.Context, workspaceID, keyID string) ([]string, []string, error) {
	r.depsCalled = true
	return []string{"Work email"}, []string{}, nil
}

func TestGetKeyDependents(t *testing.T) {
	repo := &keyDepsRepo{}
	s := &service{repo: repo, integrationHTTPClient: &http.Client{}, logger: clients.NewLogger(&entities.Config{LogLevel: "error"})}
	ctx := context.Background()

	if _, err := s.GetKeyDependents(ctx, "ws-2", "cccccccc-cccc-4ccc-8ccc-cccccccccccc"); !isNotFound(err) || repo.depsCalled {
		t.Fatalf("key from another workspace must 404 without listing: %v", err)
	}
	if _, err := s.GetKeyDependents(ctx, "ws-1", "not-a-uuid"); !isNotFound(err) {
		t.Fatalf("bad id: %v", err)
	}
	res, err := s.GetKeyDependents(ctx, "ws-1", "cccccccc-cccc-4ccc-8ccc-cccccccccccc")
	if err != nil || len(res.Columns) != 1 || res.Columns[0] != "Work email" || res.Schedules == nil {
		t.Fatalf("got %+v %v", res, err)
	}
}

type savedKeyRepo struct {
	keyTestRepo
	updates   []map[string]interface{}
	secretRef *string
}

func (r *savedKeyRepo) UpdateWorkspaceApiKey(ctx context.Context, id string, updates map[string]interface{}) error {
	r.updates = append(r.updates, updates)
	return nil
}

func (r *savedKeyRepo) GetWorkspaceMemberWithWorkspace(ctx context.Context, workspaceID, userID string) (*models.WorkspaceMember, string, error) {
	if workspaceID == "ws-1" && userID == "member" {
		return &models.WorkspaceMember{Role: models.WorkspaceRoleViewer}, "org-1", nil
	}
	return nil, "", errors.New("not a member")
}

func (r *savedKeyRepo) GetWorkspaceApiKeyByIDAndWorkspace(ctx context.Context, id, workspaceID string) (*models.WorkspaceApiKey, error) {
	if id == "cccccccc-cccc-4ccc-8ccc-cccccccccccc" && workspaceID == "ws-1" {
		return &models.WorkspaceApiKey{ID: id, OrganizationID: "org-1", PackageID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", IsActive: true, ExternalSecretReference: r.secretRef}, nil
	}
	return nil, errors.New("API key not found in workspace")
}

func (r *savedKeyRepo) GetVerifiedRichAPIWorkspaceKeyID(_ context.Context, workspaceID string) (string, error) {
	if workspaceID == "ws-1" {
		return "cccccccc-cccc-4ccc-8ccc-cccccccccccc", nil
	}
	return "", errors.New("no verified connection")
}

type savedKeySecrets struct {
	fakeSecretsManagerClient
	stored    string
	reference string
}

func (f *savedKeySecrets) Get(ctx context.Context, secretName, keyName string) (interface{}, error) {
	reference := f.reference
	if reference == "" {
		reference = "ws-1/aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	}
	if secretName == "org-1" && keyName == reference {
		return `{"api_key":"` + f.stored + `"}`, nil
	}
	return nil, errors.New("no secret")
}

func TestTestSavedKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "good" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"credits": 7}`))
	}))
	defer srv.Close()
	cfg, _ := json.Marshal(map[string]interface{}{"endpoint": srv.URL, "headers": map[string]string{"x-api-key": "{api_key}"}})
	repo := &savedKeyRepo{keyTestRepo: keyTestRepo{pkgs: map[string]*models.ActionPackage{
		"richapi": {ID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", PackageKey: "richapi", TestConfig: cfg},
	}}}
	secrets := &savedKeySecrets{stored: "good"}
	s := &service{repo: repo, secretsManagerClient: secrets, integrationHTTPClient: &http.Client{}, logger: clients.NewLogger(&entities.Config{LogLevel: "error"})}
	ctx := context.Background()
	const conn = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"

	// Any member (viewer here) tests the saved key and gets the balance.
	res, err := s.TestSavedKey(ctx, "member", "ws-1", conn)
	if err != nil || !res.Ok || res.Balance == nil || *res.Balance != 7 || res.Charged {
		t.Fatalf("member: %+v %v", res, err)
	}
	if len(repo.updates) != 1 || repo.updates[0]["verificationStatus"] != models.VerificationStatusVerified || repo.updates[0]["lastVerifiedAt"] == nil {
		t.Fatalf("ok test must persist verified status and lastVerifiedAt: %+v", repo.updates)
	}
	// Non-member, another workspace's connection, and a bad id all 404.
	for _, c := range [][3]string{{"stranger", "ws-1", conn}, {"member", "ws-2", conn}, {"member", "ws-1", "dddddddd-dddd-4ddd-8ddd-dddddddddddd"}, {"member", "ws-1", "nope"}} {
		if _, err := s.TestSavedKey(ctx, c[0], c[1], c[2]); !isNotFound(err) {
			t.Fatalf("%v: want 404, got %v", c, err)
		}
	}
	// A revoked key is ok:false, not an error.
	secrets.stored = "bad"
	if res, err = s.TestSavedKey(ctx, "member", "ws-1", conn); err != nil || res.Ok {
		t.Fatalf("bad saved key: %+v %v", res, err)
	}
	if len(repo.updates) != 2 || repo.updates[1]["verificationStatus"] != models.VerificationStatusError {
		t.Fatalf("failed test must persist error status: %+v", repo.updates)
	}
	failed, ok := repo.updates[1]["lastVerifiedAt"].(time.Time)
	if !ok || !failed.After(repo.updates[0]["lastVerifiedAt"].(time.Time)) {
		t.Fatal("rejected key did not advance last checked")
	}
	secrets.stored = "good"
	if res, err = s.TestSavedKey(ctx, "member", "ws-1", conn); err != nil || !res.Ok || len(repo.updates) != 3 || !repo.updates[2]["lastVerifiedAt"].(time.Time).After(failed) {
		t.Fatal("recovered key did not advance last checked")
	}
}

func TestRawAPIKey(t *testing.T) {
	lemlist := &models.ActionPackage{ID: lemlistPackageID}
	stored, _ := storedAPIKey(lemlist, map[string]string{"api_key": "k1"})
	if got := rawAPIKey(lemlist, stored); got != "k1" {
		t.Fatalf("lemlist round trip: %q", got)
	}
	gong := &models.ActionPackage{ID: gongPackageID}
	gongStored, _ := storedAPIKey(gong, map[string]string{"api_key": "ak:sk"})
	if got := rawAPIKey(gong, gongStored); got != "ak:sk" {
		t.Fatalf("gong round trip: %q", got)
	}
	if got := rawAPIKey(&models.ActionPackage{ID: "x"}, "k2"); got != "k2" {
		t.Fatalf("plain: %q", got)
	}
}

type gongSavedKeyRepo struct {
	savedKeyRepo
	connID string
	pkgID  string
}

func (r *gongSavedKeyRepo) GetWorkspaceApiKeyByIDAndWorkspace(ctx context.Context, id, workspaceID string) (*models.WorkspaceApiKey, error) {
	if id == r.connID && workspaceID == "ws-1" {
		return &models.WorkspaceApiKey{ID: id, OrganizationID: "org-1", PackageID: r.pkgID}, nil
	}
	return nil, errors.New("API key not found in workspace")
}

type gongSavedKeySecrets struct {
	fakeSecretsManagerClient
	pkgID  string
	stored string
}

func (f *gongSavedKeySecrets) Get(ctx context.Context, secretName, keyName string) (interface{}, error) {
	if secretName == "org-1" && keyName == "ws-1/"+f.pkgID {
		return `{"api_key":"` + f.stored + `"}`, nil
	}
	return nil, errors.New("no secret")
}

func TestGongTestProviderKeyAndTestSavedKey(t *testing.T) {
	const expectedAuth = "Basic YWNjZXNzX2tleTphY2Nlc3Nfa2V5X3NlY3JldA=="
	var gotAuths []string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuths = append(gotAuths, r.Header.Get("Authorization"))
		if r.Header.Get("Authorization") != expectedAuth {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"users":[]}`))
	}))
	defer srv.Close()

	cfg, _ := json.Marshal(map[string]interface{}{
		"method":   "GET",
		"endpoint": srv.URL + "/v2/users",
		"headers":  map[string]string{"Authorization": "{api_key}", "Accept": "application/json"},
	})
	gongPkg := &models.ActionPackage{
		ID:         gongPackageID,
		PackageKey: "gong-package",
		TestConfig: cfg,
	}

	const connID = "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee"
	repo := &gongSavedKeyRepo{
		savedKeyRepo: savedKeyRepo{keyTestRepo: keyTestRepo{pkgs: map[string]*models.ActionPackage{
			"gong-package": gongPkg,
		}}},
		connID: connID,
		pkgID:  gongPackageID,
	}
	secrets := &gongSavedKeySecrets{
		pkgID:  gongPackageID,
		stored: expectedAuth,
	}
	s := &service{
		repo:                  repo,
		secretsManagerClient:  secrets,
		integrationHTTPClient: srv.Client(),
		logger:                clients.NewLogger(&entities.Config{LogLevel: "error"}),
	}

	// 1. TestProviderKey with raw access_key:access_key_secret sends Basic <base64>.
	res, err := s.TestProviderKey(context.Background(), "gong-package", map[string]string{"api_key": "access_key:access_key_secret"})
	if err != nil || !res.Ok {
		t.Fatalf("TestProviderKey(gong) failed: %+v %v", res, err)
	}

	// 2. TestProviderKey with lowercase "basic <base64>" normalizes to "Basic <base64>" without double-prefixing.
	const lowerBasic = "basic YWNjZXNzX2tleTphY2Nlc3Nfa2V5X3NlY3JldA=="
	if got, err := storedAPIKey(gongPkg, map[string]string{"api_key": lowerBasic}); err != nil || got != expectedAuth {
		t.Fatalf("storedAPIKey(gong lowercase basic) = (%q, %v), want (%q, nil)", got, err, expectedAuth)
	}
	if got := rawAPIKey(gongPkg, lowerBasic); got != "access_key:access_key_secret" {
		t.Fatalf("rawAPIKey(gong lowercase basic) = %q, want %q", got, "access_key:access_key_secret")
	}
	res, err = s.TestProviderKey(context.Background(), "gong-package", map[string]string{"api_key": lowerBasic})
	if err != nil || !res.Ok {
		t.Fatalf("TestProviderKey(gong lowercase basic) failed: %+v %v", res, err)
	}

	// 3. TestSavedKey decodes stored Basic <base64> via rawAPIKey and re-encodes via testKey -> Basic <base64>.
	res, err = s.TestSavedKey(context.Background(), "member", "ws-1", connID)
	if err != nil || !res.Ok {
		t.Fatalf("TestSavedKey(gong) failed: %+v %v", res, err)
	}

	if len(gotAuths) != 3 {
		t.Fatalf("expected 3 requests (TestProviderKey raw + lowercase basic + TestSavedKey), got %d", len(gotAuths))
	}
	for i, got := range gotAuths {
		if got != expectedAuth {
			t.Errorf("request #%d Authorization = %q, want %q", i+1, got, expectedAuth)
		}
	}
}

func TestLemlistTestProviderKeyAndTestSavedKey_NoDoubleEncoding(t *testing.T) {
	const rawKey = "lem_secret_key_123"
	expectedAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte(":"+rawKey))
	var gotAuths []string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuths = append(gotAuths, r.Header.Get("Authorization"))
		if r.Header.Get("Authorization") != expectedAuth {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"_id":"team_1"}`))
	}))
	defer srv.Close()

	cfg, _ := json.Marshal(map[string]interface{}{
		"method":   "GET",
		"endpoint": srv.URL + "/api/team",
		"headers":  map[string]string{"Authorization": "{api_key}"},
	})
	lemlistPkg := &models.ActionPackage{
		ID:         lemlistPackageID,
		PackageKey: "lemlist-package",
		TestConfig: cfg,
	}

	const connID = "ffffffff-ffff-4fff-8fff-ffffffffffff"
	repo := &gongSavedKeyRepo{
		savedKeyRepo: savedKeyRepo{keyTestRepo: keyTestRepo{pkgs: map[string]*models.ActionPackage{
			"lemlist-package": lemlistPkg,
		}}},
		connID: connID,
		pkgID:  lemlistPackageID,
	}
	secrets := &gongSavedKeySecrets{
		pkgID:  lemlistPackageID,
		stored: expectedAuth,
	}
	s := &service{
		repo:                  repo,
		secretsManagerClient:  secrets,
		integrationHTTPClient: srv.Client(),
		logger:                clients.NewLogger(&entities.Config{LogLevel: "error"}),
	}

	// 1. TestProviderKey with raw Lemlist key sends exact single-encoded Basic <base64(:key)>.
	res, err := s.TestProviderKey(context.Background(), "lemlist-package", map[string]string{"api_key": rawKey})
	if err != nil || !res.Ok {
		t.Fatalf("TestProviderKey(lemlist) failed: %+v %v", res, err)
	}

	// 2. TestSavedKey decodes stored Basic <base64(:key)> via rawAPIKey and re-encodes once via testKey.
	res, err = s.TestSavedKey(context.Background(), "member", "ws-1", connID)
	if err != nil || !res.Ok {
		t.Fatalf("TestSavedKey(lemlist) failed: %+v %v", res, err)
	}

	// 3. Missing credentials fail before probing the provider endpoint.
	res, err = s.TestProviderKey(context.Background(), "lemlist-package", map[string]string{})
	if err != nil || res.Ok || res.Success {
		t.Fatalf("TestProviderKey(lemlist empty creds) = (%+v, %v), want Ok=false", res, err)
	}

	if len(gotAuths) != 2 {
		t.Fatalf("expected 2 requests (TestProviderKey + TestSavedKey; empty creds must not probe), got %d", len(gotAuths))
	}
	for i, got := range gotAuths {
		if got != expectedAuth {
			t.Errorf("request #%d Authorization = %q, want %q", i+1, got, expectedAuth)
		}
	}
}

func TestCheckedAPIKey_InvalidKeyIs422(t *testing.T) {
	cases := []struct {
		name        string
		status      int
		body        string
		successPath string
		rejected    bool
	}{
		{"401", http.StatusUnauthorized, "", "", true},
		{"403", http.StatusForbidden, "", "", true},
		{"400 unauthorized body", http.StatusBadRequest, `{"error":"unauthorized"}`, "", true},
		{"200 slack ok false", http.StatusOK, `{"ok":false,"error":"invalid_auth"}`, "ok", true},
		{"502 authentication failed body", http.StatusBadGateway, "authentication failed", "", false},
		{"429 invalid token body", http.StatusTooManyRequests, "invalid token", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			c := map[string]interface{}{"endpoint": srv.URL, "headers": map[string]string{"x-api-key": "{api_key}"}}
			if tc.successPath != "" {
				c["successPath"] = tc.successPath
			}
			cfg, _ := json.Marshal(c)
			s := &service{integrationHTTPClient: &http.Client{}, logger: clients.NewLogger(&entities.Config{LogLevel: "error"})}
			pkg := &models.ActionPackage{ID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", TestConfig: cfg}

			_, err := s.checkedAPIKey(context.Background(), pkg, map[string]string{"api_key": "bad"})
			if err == nil {
				t.Fatal("want error")
			}
			if got := backenderr.Transform(err).StatusCode; got == http.StatusUnauthorized {
				t.Fatalf("Transform gave 401 for %v", err)
			}
			var de *backenderr.DomainError
			isRejected := errors.As(err, &de) && de.Code == backenderr.CodeInvalidAPIKey && de.StatusCode == http.StatusUnprocessableEntity
			if isRejected != tc.rejected {
				t.Fatalf("rejected=%v want %v, err=%v", isRejected, tc.rejected, err)
			}
		})
	}
}

// A failed test that is not a provider rejection must not touch a working key.
func TestTestSavedKey_OnlyRejectionWritesStatus(t *testing.T) {
	status := http.StatusBadGateway
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status) }))
	defer srv.Close()
	cfg, _ := json.Marshal(map[string]interface{}{"endpoint": srv.URL, "headers": map[string]string{"x-api-key": "{api_key}"}})
	const conn = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	newSvc := func(testCfg []byte, secrets *savedKeySecrets) (*service, *savedKeyRepo) {
		repo := &savedKeyRepo{keyTestRepo: keyTestRepo{pkgs: map[string]*models.ActionPackage{
			"richapi": {ID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", PackageKey: "richapi", TestConfig: testCfg},
		}}}
		return &service{repo: repo, secretsManagerClient: secrets, integrationHTTPClient: &http.Client{}, logger: clients.NewLogger(&entities.Config{LogLevel: "error"})}, repo
	}
	ctx := context.Background()

	s, repo := newSvc(cfg, &savedKeySecrets{stored: "good"})
	if res, err := s.TestSavedKey(ctx, "member", "ws-1", conn); err != nil || res.Ok || len(repo.updates) != 0 {
		t.Fatalf("502: %+v %v updates=%v", res, err, repo.updates)
	}
	status = http.StatusUnauthorized
	if res, err := s.TestSavedKey(ctx, "member", "ws-1", conn); err != nil || res.Ok || len(repo.updates) != 1 || repo.updates[0]["verificationStatus"] != models.VerificationStatusError {
		t.Fatalf("401: %+v %v updates=%v", res, err, repo.updates)
	}
	s, repo = newSvc(nil, &savedKeySecrets{stored: "good"})
	if _, err := s.TestSavedKey(ctx, "member", "ws-1", conn); err != nil || len(repo.updates) != 0 {
		t.Fatalf("no test config: %v updates=%v", err, repo.updates)
	}
	s, repo = newSvc(cfg, &savedKeySecrets{stored: "good", fakeSecretsManagerClient: fakeSecretsManagerClient{}})
	s.secretsManagerClient = &failingSecrets{}
	if res, err := s.TestSavedKey(ctx, "member", "ws-1", conn); err != nil || res.Ok || len(repo.updates) != 0 {
		t.Fatalf("secrets failure: %+v %v updates=%v", res, err, repo.updates)
	}
}

type failingSecrets struct{ fakeSecretsManagerClient }

func (f *failingSecrets) Get(ctx context.Context, secretName, keyName string) (interface{}, error) {
	return nil, errors.New("secrets down")
}

func TestQA21SavedRichAPIAliasAndProbeOutcomes(t *testing.T) {
	cfg := []byte(`{"endpoint":"https://api.richapi.ai/api/v1/usage/allowance","headers":{"x-api-key":"{api_key}"}}`)
	for _, tc := range []struct {
		name    string
		status  int
		body    string
		err     error
		message string
		writes  int
	}{
		{name: "zero", status: 200, body: `{"allowance":{"remaining":0}}`, message: "Key is valid", writes: 1},
		{name: "missing", status: 200, body: `{}`, message: "Key is valid", writes: 1},
		{name: "timeout", err: context.DeadlineExceeded, message: "RichAPI took too long to respond. Try again."},
		{name: "quota", status: 402, message: "RichAPI credits are exhausted. Top up your balance on RichAPI."},
		{name: "rate limit", status: 429, message: "RichAPI rate limit reached. Wait before trying again."},
		{name: "invalid key", status: 401, message: "RichAPI rejected the saved key. Update it in Integrations.", writes: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &savedKeyRepo{keyTestRepo: keyTestRepo{pkgs: map[string]*models.ActionPackage{
				"richapi": {ID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", PackageKey: "richapi", TestConfig: cfg},
			}}}
			reference := "fixture-secret-reference"
			repo.secretRef = &reference
			calls := 0
			svc := &service{
				repo: repo, secretsManagerClient: &savedKeySecrets{stored: "good", reference: reference},
				logger: clients.NewLogger(&entities.Config{LogLevel: "error"}),
				integrationHTTPClient: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					calls++
					if r.Header.Get("x-api-key") != "good" {
						t.Errorf("probe did not use the verified fixture credential")
					}
					if tc.err != nil {
						return nil, tc.err
					}
					return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
				})},
			}
			if _, err := svc.TestSavedKey(context.Background(), "stranger", "ws-1", "richapi"); !isNotFound(err) || calls != 0 {
				t.Fatalf("non-member may not resolve the alias: calls=%d err=%v", calls, err)
			}
			result, err := svc.TestSavedKey(context.Background(), "member", "ws-1", "richapi")
			if err != nil || result.Message != tc.message || calls != 1 || len(repo.updates) != tc.writes {
				t.Fatalf("result=%+v err=%v calls=%d writes=%d", result, err, calls, len(repo.updates))
			}
			if tc.name == "zero" && (result.Balance == nil || *result.Balance != 0) {
				t.Fatalf("zero balance missing: %+v", result)
			}
			if tc.name != "zero" && result.Balance != nil {
				t.Fatalf("unexpected balance: %+v", result)
			}
		})
	}
}
