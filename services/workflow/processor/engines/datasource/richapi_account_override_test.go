package datasource

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	wfdata "github.com/texauhq/texau-v3-workflows/services/workflow/data"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
	"gorm.io/gorm"
)

type dsRichAPIDataManager struct {
	*dsReplayDataManager
	verifiedKeyID string
}

func (m *dsRichAPIDataManager) GetVerifiedRichAPIWorkspaceKeyID(_ context.Context, _ string) (string, error) {
	if m.verifiedKeyID != "" {
		return m.verifiedKeyID, nil
	}
	return "", gorm.ErrRecordNotFound
}

func (m *dsRichAPIDataManager) GetActiveRichAPIWorkspaceKey(_ context.Context, workspaceID string) (*entities.OrganizationApiKey, error) {
	key := m.apiKeys[m.verifiedKeyID]
	if key == nil || key.WorkspaceID == nil || *key.WorkspaceID != workspaceID || !key.IsActive || key.PackageID != "pkg-richapi-connect" {
		return nil, gorm.ErrRecordNotFound
	}
	return key, nil
}

func TestDatasourceEngine_RichAPIOverrideInOSSEdition(t *testing.T) {
	var seenAPIKey string
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		seenAPIKey = r.Header.Get("x-api-key")
		status, body := http.StatusOK, `{"urls":["https://stripe.com/about"]}`
		if seenAPIKey != "mock-richapi-key" {
			status, body = http.StatusUnauthorized, `{"error":"Unauthorized","success":false}`
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
	})

	wsID := "ws-oss-ds"
	pkgID := "pkg-texau-v3"
	actionID := "act-ds-richapi"
	acctID := "acct-verified-richapi"
	secRef := "sec-verified-richapi"
	verified := "verified"

	dm := &dsRichAPIDataManager{
		dsReplayDataManager: &dsReplayDataManager{
			apiKeys: map[string]*entities.OrganizationApiKey{
				acctID: {
					ID:                      acctID,
					IsActive:                true,
					PackageID:               "pkg-richapi-connect",
					OrganizationID:          "org-1",
					WorkspaceID:             &wsID,
					ExternalSecretReference: &secRef,
					VerificationStatus:      &verified,
				},
			},
		},
		verifiedKeyID: acctID,
	}
	sm := &dsReplaySecretsManager{
		secrets: map[string]string{secRef: `{"api_key":"mock-richapi-key"}`},
	}
	rc := &dsReplayRedisClient{}
	cm := &dsReplayCacheManager{
		packages: map[string]*entities.ActionPackage{
			pkgID: {
				ID:              pkgID,
				PackageKey:      "texau-v3-package",
				DisplayName:     "TexAu V3",
				IsTexauProvided: true,
				AuthConfig:      `{"type":"api_key","fields":[{"name":"x-api-key","placement":"header"}]}`,
			},
		},
		registries: map[string]*entities.ActionRegistry{
			actionID: {
				ID:        actionID,
				ActionKey: "texau-find-sitemap-urls",
				PackageID: pkgID,
				IsActive:  true,
				ActionConfig: func() *string {
					s := `{"url":"https://api.richapi.ai/api/v1/find_sitemap_urls","method":"POST","body":{"url":"{{url}}"},"headers":{"Content-Type":"application/json","x-api-key":"{{api_key}}"}}`
					return &s
				}(),
				InputParameterSchema:  `[{"name":"url","type":"string","optional":false}]`,
				OutputParameterSchema: `[{"name":"url","type":"string","optional":false,"outputPath":"$.urls[*]"}]`,
				PricingConfig:         `{"credits":{"basic":3}}`,
			},
		},
	}

	cfg := &entities.Config{
		LogLevel: "error",
		AppEnv:   "qa",
		Features: edition.Defaults(edition.OSS),
	}
	eng := NewEngineWithConfig(dm, cm, rc, sm, clients.NewLogger(cfg), dsReplayRateLimiter{}, cfg)

	eng.httpClient.Transport = transport

	originalNode := &entities.Node{
		ID:   "col-ds",
		Type: "datasource",
		ColumnConfig: &entities.ColumnConfig{
			ActionID:      actionID,
			AccountID:     "", // OSS skipped account auto-assign for IsTexauProvided packages
			InputMapping:  entities.FlexibleStringMap{"url": "https://stripe.com"},
			OutputMapping: entities.FlexibleStringMap{"url": "child-col-1"},
		},
	}

	res, err := eng.Execute(context.Background(), &utils.ExecutionRequest{
		JobID:         "job-1",
		TableID:       "tbl-1",
		WorkspaceID:   wsID,
		IsColumnLevel: true,
		PageSize:      10,
		DataManager:   dm,
		Node:          originalNode,
	})
	require.NoError(t, err)
	require.Equal(t, entities.CellStatusCompleted, res.Status, "err=%v", res.Error)
	assert.Equal(t, "mock-richapi-key", seenAPIKey)
	assert.Empty(t, originalNode.ColumnConfig.AccountID, "original shared node must remain untouched")

	assert.True(t, res.Metadata["own_richapi_account"].(bool))
	assert.Equal(t, 0, res.Metadata["credits_consumed"])

	t.Run("failed aggregate page retains verified ownership", func(t *testing.T) {
		eng.httpClient.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
			require.Equal(t, "mock-richapi-key", r.Header.Get("x-api-key"))
			return &http.Response{StatusCode: http.StatusForbidden, Body: io.NopCloser(strings.NewReader(`{"error":"forbidden"}`))}, nil
		})
		t.Cleanup(func() { eng.httpClient.Transport = transport })
		req := &utils.ExecutionRequest{
			JobID: "job-page", TableID: "tbl-1", WorkspaceID: wsID, IsColumnLevel: true,
			PageSize: 10, DataManager: dm, Node: originalNode, SkipCreditDeduction: true,
			DeferDatasourceOffset: true, CurrentCursor: "page-2",
		}
		result, err := eng.Execute(context.Background(), req)
		require.NoError(t, err)
		require.Equal(t, entities.CellStatusFailed, result.Status)
		require.True(t, req.UsesOwnRichAPIAccount)
		require.Empty(t, rc.messages)
	})
	for _, tc := range []struct {
		name      string
		packageID string
		workspace string
		active    bool
	}{
		{name: "wrong workspace", packageID: "pkg-richapi-connect", workspace: "different-workspace", active: true},
		{name: "wrong package", packageID: pkgID, workspace: wsID, active: true},
		{name: "inactive account", packageID: "pkg-richapi-connect", workspace: wsID},
	} {
		t.Run(tc.name, func(t *testing.T) {
			seenAPIKey = ""
			account := dm.apiKeys[acctID]
			t.Cleanup(func() {
				account.PackageID, account.WorkspaceID, account.IsActive = "pkg-richapi-connect", &wsID, true
			})
			account.PackageID, account.WorkspaceID, account.IsActive = tc.packageID, &tc.workspace, tc.active
			result, err := eng.Execute(context.Background(), &utils.ExecutionRequest{
				JobID: "job-invalid", TableID: "tbl-1", WorkspaceID: wsID,
				IsColumnLevel: true, PageSize: 10, DataManager: dm, Node: originalNode,
			})
			require.NoError(t, err)
			require.ErrorContains(t, result.Error, wfdata.RichAPINotConnectedPrefix)
			assert.Empty(t, seenAPIKey)
		})
	}

	// When workspace has no verified RichAPI key in OSS mode, Execute fails closed.
	dmNoKey := &dsRichAPIDataManager{dsReplayDataManager: &dsReplayDataManager{apiKeys: map[string]*entities.OrganizationApiKey{}}}
	rcNoKey := &dsReplayRedisClient{}
	engNoKey := NewEngineWithConfig(dmNoKey, cm, rcNoKey, sm, clients.NewLogger(cfg), dsReplayRateLimiter{}, cfg)
	engNoKey.httpClient.Transport = transport
	resFail, err := engNoKey.Execute(context.Background(), &utils.ExecutionRequest{
		JobID:         "job-2",
		TableID:       "tbl-1",
		WorkspaceID:   wsID,
		IsColumnLevel: true,
		PageSize:      10,
		DataManager:   dmNoKey,
		Node:          originalNode,
	})
	require.NoError(t, err)
	assert.Equal(t, entities.CellStatusFailed, resFail.Status)
	require.Error(t, resFail.Error)
	assert.Contains(t, resFail.Error.Error(), wfdata.RichAPINotConnectedPrefix)

	// Even if ColumnConfig carries a non-empty placeholder AccountID (e.g. "platform-default-account"),
	// OSS mode must still fail closed when the workspace has no verified RichAPI key.
	t.Run("non_empty_placeholder_account_id_fails_closed_without_verified_key", func(t *testing.T) {
		seenAPIKey = ""
		placeholderNode := &entities.Node{
			ID:   "col-ds-placeholder",
			Type: "datasource",
			ColumnConfig: &entities.ColumnConfig{
				ActionID:      actionID,
				AccountID:     "platform-default-account",
				InputMapping:  entities.FlexibleStringMap{"url": "https://stripe.com"},
				OutputMapping: entities.FlexibleStringMap{"url": "child-col-1"},
			},
		}
		resPlaceholder, err := engNoKey.Execute(context.Background(), &utils.ExecutionRequest{
			JobID:         "job-3",
			TableID:       "tbl-1",
			WorkspaceID:   wsID,
			IsColumnLevel: true,
			PageSize:      10,
			DataManager:   dmNoKey,
			Node:          placeholderNode,
		})
		require.NoError(t, err)
		assert.Equal(t, entities.CellStatusFailed, resPlaceholder.Status)
		require.Error(t, resPlaceholder.Error)
		assert.Contains(t, resPlaceholder.Error.Error(), wfdata.RichAPINotConnectedPrefix)
		assert.Empty(t, seenAPIKey, "http endpoint must not be called when workspace lacks verified RichAPI key")
	})
}
