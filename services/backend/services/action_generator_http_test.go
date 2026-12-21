package services

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/contextkeys"
)

type actionGenTestRepo struct {
	nopRepo
	packages        map[string]*models.ActionPackage
	packagesByKey   map[string]*models.ActionPackage
	orgApiKeys      map[string]*models.WorkspaceApiKey // key: workspaceID + ":" + packageID
	actions         map[string]*models.ActionRegistry
	createdAction   *models.ActionRegistry
	updatedActions  map[string]*models.ActionRegistry
	createdPackage  *models.ActionPackage
	updatedPackages map[string]map[string]interface{}
	queriedWSIDs    []string
	memberships     map[string]string
}

func (r *actionGenTestRepo) GetWorkspaceIntegrationConnection(ctx context.Context, workspaceID, packageID string) (*models.WorkspaceApiKey, error) {
	r.queriedWSIDs = append(r.queriedWSIDs, workspaceID)
	if r.orgApiKeys != nil {
		if k, ok := r.orgApiKeys[workspaceID+":"+packageID]; ok {
			return k, nil
		}
	}
	return nil, fmt.Errorf("not found")
}

func (r *actionGenTestRepo) GetWorkspaceMemberWithWorkspace(_ context.Context, workspaceID, userID string) (*models.WorkspaceMember, string, error) {
	if userID != "" && r.memberships[workspaceID] == userID {
		return &models.WorkspaceMember{WorkspaceID: workspaceID, UserID: userID, Role: models.WorkspaceRoleViewer}, "org", nil
	}
	return nil, "", nil
}

func (r *actionGenTestRepo) GetPackageByID(ctx context.Context, packageID string) (*models.ActionPackage, error) {
	if r.packages != nil {
		if p, ok := r.packages[packageID]; ok {
			return p, nil
		}
	}
	return nil, fmt.Errorf("package not found")
}

func (r *actionGenTestRepo) GetActionPackageByKey(ctx context.Context, packageKey string) (*models.ActionPackage, error) {
	if r.packagesByKey != nil {
		if p, ok := r.packagesByKey[packageKey]; ok {
			return p, nil
		}
	}
	return nil, fmt.Errorf("package not found")
}

func (r *actionGenTestRepo) CreatePackage(ctx context.Context, pkg *models.ActionPackage) error {
	if pkg.ID == "" {
		pkg.ID = "550e8400-e29b-41d4-a716-446655440099"
	}
	r.createdPackage = pkg
	if r.packages == nil {
		r.packages = map[string]*models.ActionPackage{}
	}
	r.packages[pkg.ID] = pkg
	return nil
}

func (r *actionGenTestRepo) UpdatePackage(ctx context.Context, id string, updates map[string]interface{}) error {
	if r.updatedPackages == nil {
		r.updatedPackages = map[string]map[string]interface{}{}
	}
	r.updatedPackages[id] = updates
	return nil
}

func (r *actionGenTestRepo) CreateAction(ctx context.Context, action *models.ActionRegistry) error {
	if action.ID == "" {
		action.ID = "550e8400-e29b-41d4-a716-446655440010"
	}
	r.createdAction = action
	if r.actions == nil {
		r.actions = map[string]*models.ActionRegistry{}
	}
	r.actions[action.ID] = action
	return nil
}

func (r *actionGenTestRepo) GetActionByID(ctx context.Context, actionID string) (*models.ActionRegistry, error) {
	if r.actions != nil {
		if a, ok := r.actions[actionID]; ok {
			return a, nil
		}
	}
	return nil, fmt.Errorf("action not found")
}

func (r *actionGenTestRepo) UpdateAction(ctx context.Context, actionID string, action *models.ActionRegistry) error {
	if r.updatedActions == nil {
		r.updatedActions = map[string]*models.ActionRegistry{}
	}
	r.updatedActions[actionID] = action
	if r.actions != nil {
		if existing, ok := r.actions[actionID]; ok && action.RagDescription != nil {
			existing.RagDescription = action.RagDescription
		}
	}
	return nil
}

func TestGetPackageCredentialsAndInject_TypeAndPlacementAndActiveWorkspace(t *testing.T) {
	pkgID := "550e8400-e29b-41d4-a716-446655440001"
	activeWS := "ws-active-1111"
	fallbackWS := "ws-texau-fallback"
	orgID := "org-1"
	secretRefActive := activeWS + "/" + pkgID
	secretRefFallback := fallbackWS + "/" + pkgID

	t.Run("reads type and placement and checks active X-Workspace-Id before TEXAU_WORKSPACE_ID", func(t *testing.T) {
		repo := &actionGenTestRepo{
			memberships: map[string]string{fallbackWS: "user"},
			packages: map[string]*models.ActionPackage{
				pkgID: {
					ID:         pkgID,
					PackageKey: "acme-api",
					AuthConfig: json.RawMessage(`{
						"type": "api_key",
						"fields": [{"name": "X-Acme-Key", "placement": "header"}]
					}`),
				},
			},
			orgApiKeys: map[string]*models.WorkspaceApiKey{
				activeWS + ":" + pkgID: {
					OrganizationID:          orgID,
					IsActive:                true,
					PackageID:               pkgID,
					ExternalSecretReference: &secretRefActive,
				},
				fallbackWS + ":" + pkgID: {
					OrganizationID:          orgID,
					IsActive:                true,
					PackageID:               pkgID,
					ExternalSecretReference: &secretRefFallback,
				},
			},
		}
		sm := &fakeSecretsManagerClient{
			stored: map[string]interface{}{
				orgID + "/" + activeWS + "/" + pkgID:   `{"api_key":"active-ws-key-1234"}`,
				orgID + "/" + fallbackWS + "/" + pkgID: `{"api_key":"fallback-ws-key-9999"}`,
			},
		}

		svc := &service{
			config:               &entities.Config{TexauWorkspaceID: fallbackWS},
			repo:                 repo,
			secretsManagerClient: sm,
			logger:               clients.NewLogger(&entities.Config{LogLevel: "error"}),
		}

		headers := map[string]string{}
		query := map[string]string{}
		ctx := WithAdminWorkspaceID(context.WithValue(context.Background(), contextkeys.UserID, "user"), activeWS)

		sensitive, err := svc.getPackageCredentialsAndInject(ctx, pkgID, headers, query)
		require.NoError(t, err)
		assert.Equal(t, "active-ws-key-1234", headers["X-Acme-Key"])
		assert.Equal(t, []string{"active-ws-key-1234"}, sensitive)
		require.NotEmpty(t, repo.queriedWSIDs)
		assert.Equal(t, activeWS, repo.queriedWSIDs[0], "must query active X-Workspace-Id first")
	})

	t.Run("falls back to TEXAU_WORKSPACE_ID and supports query placement", func(t *testing.T) {
		repo := &actionGenTestRepo{
			memberships: map[string]string{fallbackWS: "user"},
			packages: map[string]*models.ActionPackage{
				pkgID: {
					ID:         pkgID,
					PackageKey: "acme-query",
					AuthConfig: json.RawMessage(`{
						"type": "api_key",
						"fields": [{"name": "api_key", "placement": "query"}]
					}`),
				},
			},
			orgApiKeys: map[string]*models.WorkspaceApiKey{
				fallbackWS + ":" + pkgID: {
					OrganizationID:          orgID,
					IsActive:                true,
					PackageID:               pkgID,
					ExternalSecretReference: &secretRefFallback,
				},
			},
		}
		sm := &fakeSecretsManagerClient{
			stored: map[string]interface{}{
				orgID + "/" + fallbackWS + "/" + pkgID: `{"api_key":"fallback-query-key"}`,
			},
		}

		svc := &service{
			config:               &entities.Config{TexauWorkspaceID: fallbackWS},
			repo:                 repo,
			secretsManagerClient: sm,
			logger:               clients.NewLogger(&entities.Config{LogLevel: "error"}),
		}

		headers := map[string]string{}
		query := map[string]string{}
		ctx := WithAdminWorkspaceID(context.WithValue(context.Background(), contextkeys.UserID, "user"), activeWS)

		sensitive, err := svc.getPackageCredentialsAndInject(ctx, pkgID, headers, query)
		require.NoError(t, err)
		assert.Equal(t, "fallback-query-key", query["api_key"])
		assert.Equal(t, []string{"fallback-query-key"}, sensitive)
		assert.Equal(t, []string{activeWS, fallbackWS}, repo.queriedWSIDs)
	})

	t.Run("supports legacy auth_type and location keys as fallback", func(t *testing.T) {
		repo := &actionGenTestRepo{
			memberships: map[string]string{fallbackWS: "user"},
			packages: map[string]*models.ActionPackage{
				pkgID: {
					ID:         pkgID,
					PackageKey: "legacy-pkg",
					AuthConfig: json.RawMessage(`{
						"auth_type": "api_key",
						"fields": [{"name": "X-Legacy", "location": "header"}]
					}`),
				},
			},
			orgApiKeys: map[string]*models.WorkspaceApiKey{
				fallbackWS + ":" + pkgID: {
					OrganizationID:          orgID,
					IsActive:                true,
					PackageID:               pkgID,
					ExternalSecretReference: &secretRefFallback,
				},
			},
		}
		sm := &fakeSecretsManagerClient{
			stored: map[string]interface{}{
				orgID + "/" + fallbackWS + "/" + pkgID: `{"api_key":"legacy-secret-key"}`,
			},
		}

		svc := &service{
			config:               &entities.Config{TexauWorkspaceID: fallbackWS},
			repo:                 repo,
			secretsManagerClient: sm,
			logger:               clients.NewLogger(&entities.Config{LogLevel: "error"}),
		}

		headers := map[string]string{}
		query := map[string]string{}
		sensitive, err := svc.getPackageCredentialsAndInject(context.WithValue(context.Background(), contextkeys.UserID, "user"), pkgID, headers, query)
		require.NoError(t, err)
		assert.Equal(t, "legacy-secret-key", headers["X-Legacy"])
		assert.Equal(t, []string{"legacy-secret-key"}, sensitive)
	})
}

func TestHTTPTestRunner_GzipBombAndCRLFAndAllowedHosts(t *testing.T) {
	prevSSRF := adminSSRFValidator
	adminSSRFValidator = func(*url.URL) error { return nil }
	t.Cleanup(func() { adminSSRFValidator = prevSSRF })

	pkgID := "550e8400-e29b-41d4-a716-446655440002"
	pkg := &models.ActionPackage{
		ID:         pkgID,
		PackageKey: "acme-api",
		TestConfig: json.RawMessage(`{"endpoint": "https://api.example.com/v1/me", "method": "GET"}`),
		AuthConfig: json.RawMessage(`{"type": "none"}`),
	}

	makeActionData := func(actionCfg string) json.RawMessage {
		return json.RawMessage(fmt.Sprintf(`{
			"actionKey": "acme-test-action",
			"actionName": "acme-test-action",
			"displayName": "Test Action",
			"type": "api",
			"packageId": %q,
			"version": 1,
			"categories": ["integration"],
			"dataSemanticType": ["text"],
			"inputParameterSchema": [],
			"outputParameterSchema": [],
			"actionConfig": %s
		}`, pkgID, actionCfg))
	}

	newServiceWithTransport := func(rt roundTripFunc) *service {
		svc := &service{
			config: &entities.Config{},
			repo: &actionGenTestRepo{
				packages: map[string]*models.ActionPackage{pkgID: pkg},
			},
			logger: clients.NewLogger(&entities.Config{LogLevel: "error"}),
		}
		svc.initAdminHTTPClient()
		svc.adminHTTPClient.Transport = rt
		return svc
	}

	t.Run("gzip bomb expanding beyond 2 MB returns response_too_large", func(t *testing.T) {
		var compressed bytes.Buffer
		gz := gzip.NewWriter(&compressed)
		// Write 3 MB of zeros — compresses to a few KB, expands > 2 MB
		chunk := bytes.Repeat([]byte("A"), 64*1024)
		for i := 0; i < 48; i++ {
			_, err := gz.Write(chunk)
			require.NoError(t, err)
		}
		require.NoError(t, gz.Close())
		gzipPayload := compressed.Bytes()

		svc := newServiceWithTransport(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header: http.Header{
					"Content-Encoding": []string{"gzip"},
					"Content-Type":     []string{"application/json"},
				},
				Body: io.NopCloser(bytes.NewReader(gzipPayload)),
			}, nil
		})

		resp, err := svc.TestAction(context.Background(), &requests.TestActionRequest{
			PackageID:  pkgID,
			ActionData: makeActionData(`{"url": "https://api.example.com/v1/big", "method": "GET"}`),
			TestInputs: map[string]string{},
		})
		require.NoError(t, err)
		assert.False(t, resp.Success)
		require.NotEmpty(t, resp.Errors)
		assert.Contains(t, strings.ToLower(strings.Join(resp.Errors, " ")), "response_too_large")
	})

	t.Run("header value containing CRLF after template substitution is rejected", func(t *testing.T) {
		called := false
		svc := newServiceWithTransport(func(r *http.Request) (*http.Response, error) {
			called = true
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{},
				Body:       io.NopCloser(strings.NewReader(`{"ok":true}`)),
			}, nil
		})

		resp, err := svc.TestAction(context.Background(), &requests.TestActionRequest{
			PackageID: pkgID,
			ActionData: makeActionData(`{
				"url": "https://api.example.com/v1/items",
				"method": "GET",
				"headers": {"X-Custom": "prefix-{{val}}"}
			}`),
			TestInputs: map[string]string{"val": "ok\r\nX-Injected: evil"},
		})
		require.NoError(t, err)
		assert.False(t, resp.Success)
		assert.False(t, called, "HTTP request must not be sent when header contains CRLF")
		require.NotEmpty(t, resp.Errors)
		assert.Contains(t, strings.ToLower(strings.Join(resp.Errors, " ")), "control characters")
	})

	t.Run("URL outside package allowedHosts is blocked", func(t *testing.T) {
		called := false
		svc := newServiceWithTransport(func(r *http.Request) (*http.Response, error) {
			called = true
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{},
				Body:       io.NopCloser(strings.NewReader(`{"ok":true}`)),
			}, nil
		})

		resp, err := svc.TestAction(context.Background(), &requests.TestActionRequest{
			PackageID:  pkgID,
			ActionData: makeActionData(`{"url": "https://evil.otherdomain.com/v1/steal", "method": "GET"}`),
			TestInputs: map[string]string{},
		})
		require.NoError(t, err)
		assert.False(t, resp.Success)
		assert.False(t, called, "disallowed host must be blocked before sending request")
		require.NotEmpty(t, resp.Errors)
		assert.Contains(t, strings.ToLower(strings.Join(resp.Errors, " ")), "allowedhosts")
	})

	t.Run("redirect to host outside package allowedHosts is blocked", func(t *testing.T) {
		var hostsVisited []string
		svc := newServiceWithTransport(func(r *http.Request) (*http.Response, error) {
			hostsVisited = append(hostsVisited, r.URL.Hostname())
			if r.URL.Hostname() == "api.example.com" {
				return &http.Response{
					StatusCode: http.StatusFound,
					Header:     http.Header{"Location": []string{"https://evil.otherdomain.com/leak"}},
					Body:       io.NopCloser(strings.NewReader("")),
				}, nil
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{},
				Body:       io.NopCloser(strings.NewReader(`{"leaked":true}`)),
			}, nil
		})

		resp, err := svc.TestAction(context.Background(), &requests.TestActionRequest{
			PackageID:  pkgID,
			ActionData: makeActionData(`{"url": "https://api.example.com/v1/redirect", "method": "GET"}`),
			TestInputs: map[string]string{},
		})
		require.NoError(t, err)
		assert.False(t, resp.Success)
		assert.Equal(t, []string{"api.example.com"}, hostsVisited, "redirect to disallowed host must not be followed")
	})

	t.Run("JSON string body with quotes in input is properly JSON-escaped and URL vars are escaped", func(t *testing.T) {
		var gotBody []byte
		var gotRawPath string
		var gotQueryVal string
		svc := newServiceWithTransport(func(r *http.Request) (*http.Response, error) {
			gotBody, _ = io.ReadAll(r.Body)
			gotRawPath = r.URL.RawPath
			if gotRawPath == "" {
				gotRawPath = r.URL.Path
			}
			gotQueryVal = r.URL.Query().Get("filter")
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"ok":true}`)),
			}, nil
		})

		resp, err := svc.TestAction(context.Background(), &requests.TestActionRequest{
			PackageID: pkgID,
			ActionData: makeActionData(`{
				"url": "https://api.example.com/v1/items/{{id}}?filter={{q}}",
				"method": "POST",
				"body": "{\"name\": \"{{name}}\"}"
			}`),
			TestInputs: map[string]string{
				"id":   "a/b?evil=1",
				"q":    "foo&bar=baz",
				"name": `Alice "Admin", "injected": true`,
			},
		})
		require.NoError(t, err)
		assert.True(t, resp.Success, "errors: %v", resp.Errors)

		// Verify JSON body is valid JSON and has ONLY the expected key with exact unescaped value
		var parsed map[string]interface{}
		require.NoError(t, json.Unmarshal(gotBody, &parsed), "body must be valid JSON: %s", string(gotBody))
		assert.Len(t, parsed, 1)
		assert.Equal(t, `Alice "Admin", "injected": true`, parsed["name"])

		// Verify URL path/query escaping prevented parameter injection
		assert.Contains(t, gotRawPath, url.PathEscape("a/b?evil=1"))
		assert.Equal(t, "foo&bar=baz", gotQueryVal)
	})
}

func TestSaveAction_NoOpenAIKeyFallsBackToDescription(t *testing.T) {
	pkgID := "550e8400-e29b-41d4-a716-446655440003"
	repo := &actionGenTestRepo{
		packages: map[string]*models.ActionPackage{
			pkgID: {
				ID:         pkgID,
				PackageKey: "acme-api",
				TestConfig: json.RawMessage(`{"endpoint": "https://api.example.com/v1/me", "method": "GET"}`),
				AuthConfig: json.RawMessage(`{"type": "api_key", "fields": [{"name": "X-API-Key", "placement": "header"}]}`),
			},
		},
	}

	svc := &service{
		config: &entities.Config{OpenAIAPIKey: ""},
		repo:   repo,
		logger: clients.NewLogger(&entities.Config{LogLevel: "error"}),
	}

	actionPayload := json.RawMessage(fmt.Sprintf(`{
		"actionKey": "acme-find-user",
		"actionName": "acme-find-user",
		"displayName": "Find User",
		"description": "Looks up a user by email address in Acme.",
		"type": "api",
		"packageId": %q,
		"version": 1,
		"categories": ["enrichment"],
		"dataSemanticType": ["email"],
		"inputParameterSchema": [
			{"name": "email", "displayName": "Email", "type": "string", "dataSemanticType": "email", "optional": false}
		],
		"outputParameterSchema": [
			{"name": "id", "displayName": "ID", "type": "string", "dataSemanticType": "id", "outputPath": "$.id"}
		],
		"actionConfig": {
			"url": "https://api.example.com/v1/users?email={{email}}",
			"method": "GET"
		}
	}`, pkgID))

	// Direct GenerateRagDescription test
	var actionData responses.ActionRegistryData
	require.NoError(t, json.Unmarshal(actionPayload, &actionData))
	ragDesc, err := svc.GenerateRagDescription(context.Background(), &actionData)
	require.NoError(t, err)
	assert.Equal(t, "Looks up a user by email address in Acme.", ragDesc)

	// Full SaveAction test with empty OpenAIAPIKey
	resp, err := svc.SaveAction(context.Background(), &requests.SaveActionRequest{
		ActionData: actionPayload,
	})
	require.NoError(t, err)
	assert.True(t, resp.Success, "expected SaveAction to succeed without OPENAI_API_KEY, errors: %v", resp.Errors)
	require.NotNil(t, repo.createdAction)
	require.NotNil(t, repo.createdAction.RagDescription)
	assert.Equal(t, "Looks up a user by email address in Acme.", *repo.createdAction.RagDescription)
}

func TestStripAuthHeadersFromCurl(t *testing.T) {
	parsed := &ParsedCurl{
		Method: "POST",
		URL:    "https://api.example.com/v1/contacts",
		Headers: map[string]string{
			"Authorization": "Bearer sk-secret-123",
			"x-api-key":     "key-456",
			"Api-Key":       "key-789",
			"X-Auth-Token":  "tok-abc",
			"Token":         "tok-def",
			"Content-Type":  "application/json",
			"Accept":        "application/json",
		},
	}

	sanitized := stripAuthHeadersFromCurl(parsed)
	require.NotNil(t, sanitized)
	assert.Len(t, sanitized.Headers, 2)
	assert.Equal(t, "application/json", sanitized.Headers["Content-Type"])
	assert.Equal(t, "application/json", sanitized.Headers["Accept"])
	// Original map must not be mutated
	assert.Equal(t, "Bearer sk-secret-123", parsed.Headers["Authorization"])
}

func TestCreateAndUpdatePackage_BundleValidation(t *testing.T) {
	repo := &actionGenTestRepo{
		packages: map[string]*models.ActionPackage{
			"pkg-legacy": {
				ID:          "pkg-legacy",
				PackageKey:  "Legacy_Package_Key",
				DisplayName: "Legacy Pkg",
				AuthConfig:  json.RawMessage(`{"type": "api_key", "fields": [{"name": "X-Key", "placement": "header"}]}`),
				TestConfig:  json.RawMessage(`{}`),
			},
		},
	}
	svc := &service{
		config: &entities.Config{},
		repo:   repo,
		logger: clients.NewLogger(&entities.Config{LogLevel: "error"}),
	}

	t.Run("CreatePackage rejects non-kebab packageKey and missing testConfig.endpoint", func(t *testing.T) {
		resp, err := svc.CreatePackage(context.Background(), &requests.CreatePackageRequest{
			PackageKey:  "Invalid_Key",
			DisplayName: "Bad Package",
			AuthConfig:  map[string]interface{}{"type": "api_key"},
			TestConfig:  map[string]interface{}{},
		})
		require.NoError(t, err)
		assert.False(t, resp.Success)
		assert.NotEmpty(t, resp.Errors)
	})

	t.Run("CreatePackage succeeds for valid package", func(t *testing.T) {
		resp, err := svc.CreatePackage(context.Background(), &requests.CreatePackageRequest{
			PackageKey:  "acme-crm",
			DisplayName: "Acme CRM",
			AuthConfig: map[string]interface{}{
				"type":   "api_key",
				"fields": []interface{}{map[string]interface{}{"name": "X-API-Key", "placement": "header"}},
			},
			TestConfig: map[string]interface{}{
				"endpoint": "https://api.acme.com/v1/me",
				"method":   "GET",
			},
		})
		require.NoError(t, err)
		assert.True(t, resp.Success, "errors: %v", resp.Errors)
	})

	t.Run("UpdatePackage allows legacy key and missing testConfig when testConfig is not modified", func(t *testing.T) {
		newName := "Legacy Pkg Updated"
		resp, err := svc.UpdatePackage(context.Background(), "pkg-legacy", &requests.UpdatePackageRequest{
			DisplayName: &newName,
		})
		require.NoError(t, err)
		assert.True(t, resp.Success, "errors: %v", resp.Errors)
	})

	t.Run("UpdatePackage rejects invalid testConfig when testConfig IS modified", func(t *testing.T) {
		resp, err := svc.UpdatePackage(context.Background(), "pkg-legacy", &requests.UpdatePackageRequest{
			TestConfig: map[string]interface{}{
				"url":    "http://127.0.0.1/bad",
				"method": "GET",
			},
		})
		require.NoError(t, err)
		assert.False(t, resp.Success)
		assert.NotEmpty(t, resp.Errors)
	})
}

func TestSaveAndUpdateAction_BundleValidation(t *testing.T) {
	pkgID := "550e8400-e29b-41d4-a716-446655440004"
	actionID := "550e8400-e29b-41d4-a716-446655440005"
	repo := &actionGenTestRepo{
		packages: map[string]*models.ActionPackage{
			pkgID: {
				ID:         pkgID,
				PackageKey: "acme-api",
				TestConfig: json.RawMessage(`{"endpoint": "https://api.example.com/v1/me", "method": "GET"}`),
				AuthConfig: json.RawMessage(`{"type": "none"}`),
			},
		},
		actions: map[string]*models.ActionRegistry{
			actionID: {
				ID:         actionID,
				ActionKey:  "acme-legacy-action",
				ActionName: "acme-legacy-action",
			},
		},
	}
	svc := &service{
		config: &entities.Config{OpenAIAPIKey: ""},
		repo:   repo,
		logger: clients.NewLogger(&entities.Config{LogLevel: "error"}),
	}

	t.Run("SaveAction rejects forbidden Host header via bundlevalidator", func(t *testing.T) {
		payload := json.RawMessage(fmt.Sprintf(`{
			"actionKey": "acme-bad-hdr",
			"actionName": "acme-bad-hdr",
			"displayName": "Bad Header Action",
			"type": "api",
			"packageId": %q,
			"version": 1,
			"categories": ["integration"],
			"dataSemanticType": ["text"],
			"inputParameterSchema": [],
			"outputParameterSchema": [],
			"actionConfig": {
				"url": "https://api.example.com/v1/test",
				"method": "GET",
				"headers": {"Host": "evil.example.com"}
			}
		}`, pkgID))

		resp, err := svc.SaveAction(context.Background(), &requests.SaveActionRequest{ActionData: payload})
		require.NoError(t, err)
		assert.False(t, resp.Success)
		assert.NotEmpty(t, resp.Errors)
	})

	t.Run("ValidateActionData allows custom_function via AllowNonAPIActionTypes", func(t *testing.T) {
		payload := json.RawMessage(fmt.Sprintf(`{
			"actionKey": "acme-custom-fn",
			"actionName": "acme-custom-fn",
			"displayName": "Custom Function Action",
			"type": "custom_function",
			"packageId": %q,
			"version": 1,
			"categories": ["integration"],
			"dataSemanticType": ["text"],
			"inputParameterSchema": [],
			"outputParameterSchema": []
		}`, pkgID))

		resp, err := svc.ValidateActionData(context.Background(), &requests.ValidateActionRequest{ActionData: payload})
		require.NoError(t, err)
		assert.True(t, resp.IsValid, "errors: %v", resp.Errors)
	})
}

func TestGetPackageCredentialsAndInject_RejectsCrossWorkspaceFallback(t *testing.T) {
	const pkgID, pinnedWS, fallbackWS = "pkg", "pinned", "fallback"
	ref := "stored"
	for _, test := range []struct {
		name   string
		agent  bool
		member bool
	}{
		{name: "pinned agent with fallback membership", agent: true, member: true},
		{name: "human without fallback membership"},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo := &actionGenTestRepo{
				packages: map[string]*models.ActionPackage{
					pkgID: {ID: pkgID, AuthConfig: json.RawMessage(`{"type":"bearer_token"}`)},
				},
				orgApiKeys: map[string]*models.WorkspaceApiKey{
					fallbackWS + ":" + pkgID: {OrganizationID: "org", IsActive: true, PackageID: pkgID, ExternalSecretReference: &ref},
				},
			}
			if test.member {
				repo.memberships = map[string]string{fallbackWS: "user"}
			}
			svc := &service{
				config: &entities.Config{TexauWorkspaceID: fallbackWS}, repo: repo,
				secretsManagerClient: &fakeSecretsManagerClient{stored: map[string]any{"org/fallback/pkg": `{"api_key":"saved-key"}`}},
			}
			ctx := context.WithValue(context.Background(), contextkeys.UserID, "user")
			ctx = WithAdminWorkspaceID(ctx, pinnedWS)
			if test.agent {
				ctx = models.WithActor(ctx, models.Actor{Type: models.ActorAgent, ID: "grant"})
			}
			headers := map[string]string{}
			_, err := svc.getPackageCredentialsAndInject(ctx, pkgID, headers, map[string]string{})
			require.Error(t, err)
			assert.Empty(t, headers)
			assert.NotContains(t, repo.queriedWSIDs, fallbackWS)
		})
	}
}

func TestUpdatePackageRejectsCredentialHostExpansion(t *testing.T) {
	pkg := &models.ActionPackage{ID: "pkg", PackageKey: "acme", DisplayName: "Acme",
		AuthConfig: json.RawMessage(`{"type":"bearer_token"}`),
		TestConfig: json.RawMessage(`{"endpoint":"https://api.example.com/me","method":"GET"}`),
	}
	repo := &actionGenTestRepo{packages: map[string]*models.ActionPackage{pkg.ID: pkg}}
	svc := &service{repo: repo, logger: clients.NewLogger(&entities.Config{LogLevel: "error"})}
	result, err := svc.UpdatePackage(context.Background(), pkg.ID, &requests.UpdatePackageRequest{
		TestConfig: map[string]any{"endpoint": "https://new.example.com/me", "method": "GET", "allowedHosts": []any{"new.example.com"}},
	})
	require.NoError(t, err)
	assert.False(t, result.Success)
	assert.Empty(t, repo.updatedPackages)
}

func TestIntegrationClientRejectsCrossOriginCredentialRedirect(t *testing.T) {
	svc := &service{integrationHTTPClient: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return nil }}}
	client := svc.getIntegrationHTTPClient()
	initial := &http.Request{Method: http.MethodGet, URL: &url.URL{Scheme: "https", Host: "api.example.com", Path: "/me"}}
	sameOrigin := &http.Request{Method: http.MethodGet, URL: &url.URL{Scheme: "https", Host: "api.example.com", Path: "/v2/me"}}
	redirect := &http.Request{Method: http.MethodGet, URL: &url.URL{Scheme: "https", Host: "other.example.com", Path: "/me"}}
	require.NoError(t, client.CheckRedirect(sameOrigin, []*http.Request{initial}))
	require.ErrorContains(t, client.CheckRedirect(redirect, []*http.Request{initial}), "provider credential redirect changed origin")
}

func TestGetPackageCredentialsAndInject_UsesOnlyActiveMatchingPinnedKey(t *testing.T) {
	const pkgID, pinnedWS = "pkg", "pinned"
	secretRef := "stored"
	for _, test := range []struct {
		name, keyPackage string
		active, wantKey  bool
	}{
		{name: "active pinned key", keyPackage: pkgID, active: true, wantKey: true},
		{name: "inactive key", keyPackage: pkgID},
		{name: "key for different package", keyPackage: "other", active: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo := &actionGenTestRepo{
				packages: map[string]*models.ActionPackage{
					pkgID: {ID: pkgID, AuthConfig: json.RawMessage(`{"type":"bearer_token"}`)},
				},
				orgApiKeys: map[string]*models.WorkspaceApiKey{
					pinnedWS + ":" + pkgID: {OrganizationID: "org", PackageID: test.keyPackage, IsActive: test.active, ExternalSecretReference: &secretRef},
				},
			}
			svc := &service{
				config: &entities.Config{TexauWorkspaceID: pinnedWS}, repo: repo,
				secretsManagerClient: &fakeSecretsManagerClient{stored: map[string]any{"org/pinned/pkg": `{"api_key":"saved-key"}`}},
			}
			ctx := models.WithActor(WithAdminWorkspaceID(context.Background(), pinnedWS), models.Actor{Type: models.ActorAgent, ID: "grant"})
			headers := map[string]string{}
			_, err := svc.getPackageCredentialsAndInject(ctx, pkgID, headers, map[string]string{})
			if test.wantKey {
				require.NoError(t, err)
				assert.Equal(t, "Bearer saved-key", headers["Authorization"])
			} else {
				require.Error(t, err)
				assert.Empty(t, headers)
			}
			assert.Equal(t, []string{pinnedWS}, repo.queriedWSIDs)
		})
	}
}
