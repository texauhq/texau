package processor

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
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/mocks"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

func TestEngineValidate(t *testing.T) {
	e := &Engine{}

	tests := []struct {
		name    string
		node    *entities.Node
		wantErr bool
	}{
		{
			name:    "nil column config fails",
			node:    &entities.Node{ID: "col-1"},
			wantErr: true,
		},
		{
			name: "empty column config fails",
			node: &entities.Node{
				ID:           "col-1",
				ColumnConfig: &entities.ColumnConfig{},
			},
			wantErr: true,
		},
		{
			name: "action_id passes",
			node: &entities.Node{
				ID:           "col-1",
				ColumnConfig: &entities.ColumnConfig{ActionID: "action-1"},
			},
			wantErr: false,
		},
		{
			name: "waterfall_template_id passes",
			node: &entities.Node{
				ID:           "col-1",
				ColumnConfig: &entities.ColumnConfig{WaterfallTemplateID: "wf-1"},
			},
			wantErr: false,
		},
		{
			name: "prompt_id passes",
			node: &entities.Node{
				ID:           "col-1",
				ColumnConfig: &entities.ColumnConfig{PromptID: "prompt-1"},
			},
			wantErr: false,
		},
		{
			name: "http_endpoint passes",
			node: &entities.Node{
				ID: "col-1",
				ColumnConfig: &entities.ColumnConfig{
					HTTPEndpoint: &entities.HTTPEndpointConfig{
						URL:    "https://api.example.com/enrich",
						Method: "POST",
					},
				},
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := e.Validate(tt.node)
			if tt.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestBuildHTTPRequest_SplitOnCommaInProcessorBody(t *testing.T) {
	engine := newPaginationTestEngine(&stubRedisClient{})
	req := &utils.ExecutionRequest{
		Node: &entities.Node{
			ID: "processor-col",
			ColumnConfig: &entities.ColumnConfig{
				InputMapping: entities.FlexibleStringMap{
					"title":          "col-title",
					"seniority":      "col-seniority",
					"company_domain": "col-domain",
					"note":           "col-note",
				},
			},
		},
		CellData: map[string]*entities.CellData{
			"col-title":     {Value: "CTO, VP Engineering"},
			"col-seniority": {Value: "vp, director"},
			"col-domain":    {Value: "stripe.com, openai.com"},
			"col-note":      {Value: "Acme, Inc."},
		},
	}

	actionConfig := map[string]interface{}{
		"url":    "https://api.ai-ark.com/api/developer-portal/v1/people",
		"method": "POST",
		"body": map[string]interface{}{
			"contact": map[string]interface{}{
				"experience": map[string]interface{}{
					"current": map[string]interface{}{
						"title": map[string]interface{}{
							"mode":    "SMART",
							"content": []interface{}{"{{title}}"},
						},
					},
				},
				"seniority": []interface{}{"{{seniority}}"},
				"location": map[string]interface{}{
					"mode":    "SMART",
					"content": []interface{}{"{{location}}"},
				},
			},
			"account": map[string]interface{}{
				"domain": map[string]interface{}{
					"any": map[string]interface{}{
						"include": []interface{}{"{{company_domain}}"},
					},
				},
			},
			"notes": []interface{}{"{{note}}"},
		},
	}

	actionRegistry := &entities.ActionRegistry{
		ID: "texau-lead-search",
		InputParameterSchema: `[
			{"name":"title","type":"string","optional":false,"splitOnComma":true},
			{"name":"seniority","type":"string","optional":true,"splitOnComma":true},
			{"name":"location","type":"string","optional":true,"splitOnComma":true},
			{"name":"company_domain","type":"string","optional":true,"splitOnComma":true},
			{"name":"note","type":"string","optional":true}
		]`,
	}

	httpReq, err := engine.buildHTTPRequest(context.Background(), req, actionConfig, nil, nil, actionRegistry, 0, "", 1)
	require.NoError(t, err)

	bodyBytes, err := io.ReadAll(httpReq.Body)
	require.NoError(t, err)
	require.JSONEq(t, `{
		"contact": {
			"experience": {
				"current": {
					"title": {
						"mode": "SMART",
						"content": ["CTO", "VP Engineering"]
					}
				}
			},
			"seniority": ["vp", "director"]
		},
		"account": {
			"domain": {
				"any": {
					"include": ["stripe.com", "openai.com"]
				}
			}
		},
		"notes": ["Acme, Inc."]
	}`, string(bodyBytes))
}

type staticStatusTransport struct {
	statusCode int
	body       string
}

func (s *staticStatusTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: s.statusCode,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(s.body)),
	}, nil
}

func TestExecuteAPICall_RichAPI402_OSSvsHosted(t *testing.T) {
	actionCfg := `{"url":"https://richapi.example.com/v1/enrich","method":"POST","body":{}}`

	tests := []struct {
		name       string
		features   edition.Features
		wantPrefix string
		wantMsg    string
	}{
		{
			name:       "hosted mode reports the provider failure",
			features:   edition.Defaults(edition.Hosted),
			wantPrefix: "API returned status 402:",
			wantMsg:    `API returned status 402: {"error":"Insufficient credits"}`,
		},
		{
			name:       "oss mode emits BYOK top-up hint",
			features:   edition.Defaults(edition.OSS),
			wantPrefix: "richapi_insufficient_credits_byok:",
			wantMsg:    "richapi_insufficient_credits_byok: Your RichAPI key has no credits remaining. Top up your RichAPI balance or update your RichAPI key in Integrations.",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
			redisClient := &stubRedisClient{}
			_ = redisClient.Set(context.Background(), "richapi:verified:"+richAPIGateWorkspaceID, "user-own-account-id", 0)

			dataManager := mocks.NewMockDataManager(t)
			platformWorkspace := "platform-ws"
			config := &entities.Config{Features: tt.features, LogLevel: "error", MockModeStrategy: "off",
				TexauOrganizationID: "platform-org", TexauWorkspaceID: platformWorkspace}
			if tt.features.PlatformProvidersEnabled {
				dataManager.EXPECT().GetOrganizationApiKeyFromDB(context.Background(), "platform-org", platformWorkspace, "pkg-1").
					Return(&entities.OrganizationApiKey{ID: "platform-key", PackageID: "pkg-1", IsActive: true,
						IsTexauProvider: true, WorkspaceID: &platformWorkspace}, nil)
			} else {
				dataManager.EXPECT().GetActiveRichAPIWorkspaceKey(context.Background(), richAPIGateWorkspaceID).
					Return(&entities.OrganizationApiKey{ID: "user-own-account-id", PackageID: "pkg-richapi-connect", VerificationStatus: &verifiedRichAPIStatus}, nil)
			}
			cache := mocks.NewMockRedisCacheManager(t)
			cache.EXPECT().GetActionRegistry(context.Background(), "action-1").Return(&entities.ActionRegistry{
				ID:           "action-1",
				PackageID:    "pkg-1",
				IsActive:     true,
				ActionConfig: &actionCfg,
			}, nil)
			cache.EXPECT().GetActionPackage(context.Background(), "pkg-1").Return(&entities.ActionPackage{
				ID:         "pkg-1",
				PackageKey: richAPIPackageKey,
				AuthConfig: `{"type":"none"}`,
			}, nil)

			httpClient := &http.Client{
				Transport: &staticStatusTransport{
					statusCode: http.StatusPaymentRequired,
					body:       `{"error":"Insufficient credits"}`,
				},
			}
			engine := &Engine{
				dataManager:       dataManager,
				cacheManager:      cache,
				redisClient:       redisClient,
				logger:            logger,
				httpClient:        httpClient,
				credentialsHelper: engines.NewCredentialsHelper(dataManager, stubSecretsManager{}, logger, config),
				authHelper:        utils.NewAuthHelper(logger, httpClient),
				config:            config,
			}

			result, err := engine.executeAPICall(context.Background(), richAPIGateRequest(), "action-1")
			require.NoError(t, err)
			require.NotNil(t, result)
			require.Equal(t, entities.CellStatusFailed, result.Status)
			require.Error(t, result.Error)
			assert.True(t, strings.HasPrefix(result.Error.Error(), tt.wantPrefix))
			assert.Equal(t, tt.wantMsg, result.Error.Error())
		})
	}
}

// An async action on the workspace's own RichAPI key gets the same 402 marker as a sync one.
func TestExecuteAsyncAPICall_OwnRichAPIKey402(t *testing.T) {
	pollingCfg := `{"enabled":true,"idPath":"$.job_id","pollingUrl":"https://richapi.example.com/v1/jobs/{{id}}","pollingMethod":"GET",` +
		`"successCondition":{"statusPath":"$.status","successValue":"completed"},"failureCondition":{"statusPath":"$.status","failureValues":["failed"]}}`
	actionConfig := map[string]interface{}{"url": "https://richapi.example.com/v1/enrich", "method": "POST", "body": map[string]interface{}{}}

	for own, wantPrefix := range map[bool]string{
		true:  "richapi_insufficient_credits_byok:",
		false: "initial API returned status 402:",
	} {
		engine := &Engine{
			redisClient: &stubRedisClient{},
			logger:      clients.NewLogger(&entities.Config{LogLevel: "error"}),
			httpClient: &http.Client{Transport: &staticStatusTransport{
				statusCode: http.StatusPaymentRequired,
				body:       `{"error":"Insufficient credits"}`,
			}},
			config: &entities.Config{LogLevel: "error"},
		}
		req := richAPIGateRequest()
		req.UsesOwnRichAPIAccount = own

		result, err := engine.executeAsyncAPICall(context.Background(), req, "action-1",
			&entities.ActionRegistry{ID: "action-1", PackageID: "pkg-1", PollingConfig: &pollingCfg}, actionConfig, nil, nil)
		require.NoError(t, err)
		require.NotNil(t, result)
		require.Error(t, result.Error)
		assert.True(t, strings.HasPrefix(result.Error.Error(), wantPrefix), "own key %v: %q", own, result.Error.Error())
	}
}

func TestExtractRequestDataForCache_DirectModeColumnUUID(t *testing.T) {
	const (
		channelColUUID       = "0195a1b2-c3d4-7000-8000-000000000001"
		emptyColUUID         = "0195a1b2-c3d4-7000-8000-000000000002"
		externalCampaignUUID = "0195a1b2-c3d4-7000-8000-000000000099"
	)

	e := &Engine{}
	actionRegistry := &entities.ActionRegistry{
		ID: "action-cache-direct",
		InputParameterSchema: `[
			{"name":"channel","type":"string","input_type":"direct"},
			{"name":"optional_direct","type":"string","input_type":"direct"},
			{"name":"mode","type":"select"},
			{"name":"campaign_id","type":"string","input_type":"direct"}
		]`,
	}

	req := &utils.ExecutionRequest{
		Node: &entities.Node{
			ID: "proc-col",
			ColumnConfig: &entities.ColumnConfig{
				InputMapping: entities.FlexibleStringMap{
					"channel":         channelColUUID,
					"optional_direct": emptyColUUID,
					"mode":            "fast",
					"campaign_id":     externalCampaignUUID,
				},
			},
		},
		CellData: map[string]*entities.CellData{
			channelColUUID: {Value: "C0123456789"},
			emptyColUUID:   {Value: nil},
		},
	}

	got := e.extractRequestDataForCache(context.Background(), req, actionRegistry)
	assert.Equal(t, map[string]interface{}{
		"channel":     "C0123456789",
		"mode":        "fast",
		"campaign_id": externalCampaignUUID,
	}, got)
	_, hasEmpty := got["optional_direct"]
	assert.False(t, hasEmpty, "direct column UUID with nil cell value must not fall back to hashing the column UUID")
}
