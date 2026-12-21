package processor

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/aws/secretsmanager"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/mocks"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

type multiSecretStub struct {
	secrets map[string]interface{} // secretName + ":" + keyName
}

func (s *multiSecretStub) Get(_ context.Context, secretName, keyName string) (interface{}, error) {
	if v, ok := s.secrets[secretName+":"+keyName]; ok {
		return v, nil
	}
	return nil, fmt.Errorf("not found: %s:%s", secretName, keyName)
}
func (s *multiSecretStub) Update(context.Context, string, string, interface{}) error { return nil }
func (s *multiSecretStub) DeleteKey(context.Context, string, string) error           { return nil }
func (s *multiSecretStub) DeleteWorkspaceKeys(context.Context, string, string) error { return nil }
func (s *multiSecretStub) DeleteSecret(context.Context, string, int64) error         { return nil }
func (s *multiSecretStub) List(context.Context, ...string) ([]secretsmanager.SecretMetadata, error) {
	return nil, nil
}

func TestExecuteAIColumn_PrefersWorkspaceBYOKKeyOverSystemKey(t *testing.T) {
	var capturedAuth string
	originalTransport := http.DefaultTransport
	http.DefaultTransport = creditTestTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != "https://openrouter.ai/api/v1/chat/completions" {
			return nil, fmt.Errorf("unexpected URL: %s", req.URL.String())
		}
		capturedAuth = req.Header.Get("Authorization")
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"choices":[{"message":{"role":"assistant","content":"byok-ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":5,"completion_tokens":2,"total_tokens":7}}`)),
		}, nil
	})
	t.Cleanup(func() { http.DefaultTransport = originalTransport })

	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	redisClient := &stubRedisClient{}
	mockCacheManager := mocks.NewMockRedisCacheManager(t)
	mockDataManager := mocks.NewMockDataManager(t)

	model := &entities.AIModel{
		ID:                 "model-or-1",
		Name:               "GPT-4o Mini (OpenRouter)",
		Provider:           "openrouter",
		ModelKey:           "openai/gpt-4o-mini",
		CreditCostEstimate: 1000,
		MaxInputCharacter:  1000,
		MaxOutputTokens:    200,
		IsActive:           true,
	}
	mockCacheManager.EXPECT().GetAIModel(mock.Anything, "model-or-1").Return(model, nil)

	userOrgID := "user-org-1"
	userWSID := "user-ws-1"
	pkgID := "pkg-openrouter"
	secretRef := userWSID + "/" + pkgID
	mockDataManager.EXPECT().
		GetVerifiedWorkspaceAPIKeyByPackageKey(mock.Anything, userWSID, "openrouter").
		Return(&entities.OrganizationApiKey{
			ID:                      "key-1",
			OrganizationID:          userOrgID,
			PackageID:               pkgID,
			WorkspaceID:             &userWSID,
			ExternalSecretReference: &secretRef,
			IsActive:                true,
		}, nil)

	secrets := &multiSecretStub{
		secrets: map[string]interface{}{
			userOrgID + ":" + secretRef: map[string]interface{}{"api_key": "test-or-workspace-byok"},
			"sys-org:sys-ws/openrouter": "sys-or-key",
		},
	}

	engine := &Engine{
		dataManager:          mockDataManager,
		cacheManager:         mockCacheManager,
		redisClient:          redisClient,
		secretsManagerClient: secrets,
		logger:               logger,
		config: &entities.Config{
			MockModeStrategy:    "off",
			TexauOrganizationID: "sys-org",
			TexauWorkspaceID:    "sys-ws",
		},
		mockDataGenerator: NewMockDataGenerator(),
	}

	req := &utils.ExecutionRequest{
		JobID:          "job-1",
		RowId:          "row-1",
		OrganizationID: userOrgID,
		WorkspaceID:    userWSID,
		UserID:         "user-1",
		TableID:        "table-1",
		Node: &entities.Node{
			ID: "col-1",
			ColumnConfig: &entities.ColumnConfig{
				PromptID: "prompt-1",
				PromptConfig: &entities.PromptConfig{
					ModelID:         "model-or-1",
					UserPrompt:      "Hello",
					Temperature:     "0.2",
					MaxOutputTokens: 50,
					OutputType:      "text",
				},
			},
		},
	}

	result, err := engine.executeAIColumn(context.Background(), req, "prompt-1")
	require.NoError(t, err)
	require.Equal(t, entities.CellStatusCompleted, result.Status)
	assert.Equal(t, "byok-ok", result.Value)
	assert.Equal(t, "Bearer "+"test-or-workspace-byok", capturedAuth)

	engine.config.Features = edition.Defaults(edition.Hosted)
	result, err = engine.executeAIColumn(context.Background(), req, "prompt-1")
	require.NoError(t, err)
	require.Equal(t, entities.CellStatusCompleted, result.Status)
	assert.Equal(t, "Bearer sys-or-key", capturedAuth)
}

func TestExecuteAIColumn_FallsBackToSystemKeyWhenNoBYOKKey(t *testing.T) {
	var capturedAuth string
	originalTransport := http.DefaultTransport
	http.DefaultTransport = creditTestTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != "https://openrouter.ai/api/v1/chat/completions" {
			return nil, fmt.Errorf("unexpected URL: %s", req.URL.String())
		}
		capturedAuth = req.Header.Get("Authorization")
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"choices":[{"message":{"role":"assistant","content":"sys-ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":5,"completion_tokens":2,"total_tokens":7}}`)),
		}, nil
	})
	t.Cleanup(func() { http.DefaultTransport = originalTransport })

	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	redisClient := &stubRedisClient{}
	mockCacheManager := mocks.NewMockRedisCacheManager(t)
	mockDataManager := mocks.NewMockDataManager(t)

	model := &entities.AIModel{
		ID:                 "model-or-2",
		Name:               "GPT-4o Mini (OpenRouter)",
		Provider:           "openrouter",
		ModelKey:           "openai/gpt-4o-mini",
		CreditCostEstimate: 1000,
		MaxInputCharacter:  1000,
		MaxOutputTokens:    200,
		IsActive:           true,
	}
	mockCacheManager.EXPECT().GetAIModel(mock.Anything, "model-or-2").Return(model, nil)
	mockDataManager.EXPECT().
		GetVerifiedWorkspaceAPIKeyByPackageKey(mock.Anything, "ws-1", "openrouter").
		Return(nil, fmt.Errorf("not found"))

	engine := &Engine{
		dataManager:          mockDataManager,
		cacheManager:         mockCacheManager,
		redisClient:          redisClient,
		secretsManagerClient: &multiSecretStub{secrets: map[string]interface{}{"sys-org:sys-ws/openrouter": "sk-or-sys"}},
		logger:               logger,
		config: &entities.Config{
			MockModeStrategy:    "off",
			TexauOrganizationID: "sys-org",
			TexauWorkspaceID:    "sys-ws",
		},
		mockDataGenerator: NewMockDataGenerator(),
	}

	req := &utils.ExecutionRequest{
		JobID:          "job-sys",
		RowId:          "row-sys",
		OrganizationID: "org-1",
		WorkspaceID:    "ws-1",
		UserID:         "user-1",
		TableID:        "table-1",
		Node: &entities.Node{
			ID: "col-1",
			ColumnConfig: &entities.ColumnConfig{
				PromptID: "prompt-1",
				PromptConfig: &entities.PromptConfig{
					ModelID:         "model-or-2",
					UserPrompt:      "Summarize this",
					Temperature:     "0.2",
					MaxOutputTokens: 50,
					OutputType:      "text",
				},
			},
		},
	}

	result, err := engine.executeAIColumn(context.Background(), req, "prompt-1")
	require.NoError(t, err)
	require.Equal(t, entities.CellStatusCompleted, result.Status)
	assert.Equal(t, "sys-ok", result.Value)
	assert.Equal(t, "Bearer sk-or-sys", capturedAuth)
}

func TestOpenRouterMockResponseParsing(t *testing.T) {
	gen := NewMockDataGenerator()
	mockResp, err := gen.GenerateAIResponse("openai/gpt-4o-mini", "openrouter", map[string]interface{}{
		"prompt": "Summarize this company",
	})
	require.NoError(t, err)
	parsed := parseMockAIProviderResponse("openrouter", mockResp)
	assert.NotEmpty(t, parsed.Content)
	assert.Greater(t, parsed.TokensUsed, 0)
}

func TestExecuteAIColumn_BYOKChargesZeroCredits_IncludingWebSearch(t *testing.T) {
	originalTransport := http.DefaultTransport
	http.DefaultTransport = creditTestTransport(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"choices":[{"message":{"role":"assistant","content":"byok-search-ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":5,"completion_tokens":2,"total_tokens":7}}`)),
		}, nil
	})
	t.Cleanup(func() { http.DefaultTransport = originalTransport })

	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	redisClient := &stubRedisClient{}
	mockCacheManager := mocks.NewMockRedisCacheManager(t)
	mockDataManager := mocks.NewMockDataManager(t)

	model := &entities.AIModel{
		ID:                 "model-or-byok-ws",
		Name:               "GPT-4o Mini (OpenRouter)",
		Provider:           "openrouter",
		ModelKey:           "openai/gpt-4o-mini",
		CreditCostEstimate: 1000,
		MaxInputCharacter:  1000,
		MaxOutputTokens:    200,
		IsActive:           true,
	}
	mockCacheManager.EXPECT().GetAIModel(mock.Anything, "model-or-byok-ws").Return(model, nil)

	userOrgID := "user-org-byok"
	userWSID := "user-ws-byok"
	pkgID := "pkg-openrouter"
	secretRef := userWSID + "/" + pkgID
	mockDataManager.EXPECT().
		GetVerifiedWorkspaceAPIKeyByPackageKey(mock.Anything, userWSID, "openrouter").
		Return(&entities.OrganizationApiKey{
			ID:                      "key-byok-1",
			OrganizationID:          userOrgID,
			PackageID:               pkgID,
			WorkspaceID:             &userWSID,
			ExternalSecretReference: &secretRef,
			IsActive:                true,
		}, nil)

	secrets := &multiSecretStub{
		secrets: map[string]interface{}{
			userOrgID + ":" + secretRef: map[string]interface{}{"api_key": "sk-or-byok-ws"},
		},
	}

	engine := &Engine{
		dataManager:          mockDataManager,
		cacheManager:         mockCacheManager,
		redisClient:          redisClient,
		secretsManagerClient: secrets,
		logger:               logger,
		config: &entities.Config{
			MockModeStrategy:    "off",
			TexauOrganizationID: "sys-org",
			TexauWorkspaceID:    "sys-ws",
		},
		mockDataGenerator: NewMockDataGenerator(),
	}

	var creditAcc int64
	creditsPerAction := map[string]int64{}
	var mu sync.Mutex
	req := &utils.ExecutionRequest{
		JobID:              "job-byok-1",
		RowId:              "row-byok-1",
		OrganizationID:     userOrgID,
		WorkspaceID:        userWSID,
		UserID:             "user-1",
		TableID:            "table-1",
		CreditAccumulator:  &creditAcc,
		CreditsPerAction:   creditsPerAction,
		CreditsPerActionMu: &mu,
		Node: &entities.Node{
			ID: "col-1",
			ColumnConfig: &entities.ColumnConfig{
				PromptID: "prompt-byok-1",
				PromptConfig: &entities.PromptConfig{
					ModelID:         "model-or-byok-ws",
					UserPrompt:      "Search and summarize",
					Temperature:     "0.2",
					MaxOutputTokens: 50,
					OutputType:      "text",
					UseWebSearch:    true,
				},
			},
		},
	}

	result, err := engine.executeAIColumn(context.Background(), req, "prompt-byok-1")
	require.NoError(t, err)
	require.Equal(t, entities.CellStatusCompleted, result.Status)
	assert.Equal(t, 0, result.Metadata["credits_consumed"])
	assert.Equal(t, int64(0), creditAcc)
	assert.Equal(t, int64(0), creditsPerAction["prompt-byok-1"])
}

func TestExecuteAIColumn_SystemKeyChargesModelAndWebSearchCredits(t *testing.T) {
	originalTransport := http.DefaultTransport
	http.DefaultTransport = creditTestTransport(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"choices":[{"message":{"role":"assistant","content":"sys-search-ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":5,"completion_tokens":2,"total_tokens":7}}`)),
		}, nil
	})
	t.Cleanup(func() { http.DefaultTransport = originalTransport })

	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	redisClient := &stubRedisClient{}
	mockCacheManager := mocks.NewMockRedisCacheManager(t)
	mockDataManager := mocks.NewMockDataManager(t)

	model := &entities.AIModel{
		ID:                 "model-or-sys-ws",
		Name:               "GPT-4o Mini (OpenRouter)",
		Provider:           "openrouter",
		ModelKey:           "openai/gpt-4o-mini",
		CreditCostEstimate: 1000,
		MaxInputCharacter:  1000,
		MaxOutputTokens:    200,
		IsActive:           true,
	}
	mockCacheManager.EXPECT().GetAIModel(mock.Anything, "model-or-sys-ws").Return(model, nil)
	mockDataManager.EXPECT().
		GetVerifiedWorkspaceAPIKeyByPackageKey(mock.Anything, "ws-no-byok", "openrouter").
		Return(nil, fmt.Errorf("not found"))

	engine := &Engine{
		dataManager:          mockDataManager,
		cacheManager:         mockCacheManager,
		redisClient:          redisClient,
		secretsManagerClient: &multiSecretStub{secrets: map[string]interface{}{"sys-org:sys-ws/openrouter": "sk-or-sys"}},
		logger:               logger,
		config: &entities.Config{
			MockModeStrategy:    "off",
			TexauOrganizationID: "sys-org",
			TexauWorkspaceID:    "sys-ws",
		},
		mockDataGenerator: NewMockDataGenerator(),
	}

	var creditAcc int64
	creditsPerAction := map[string]int64{}
	var mu sync.Mutex
	req := &utils.ExecutionRequest{
		JobID:              "job-sys-1",
		RowId:              "row-sys-1",
		OrganizationID:     "org-1",
		WorkspaceID:        "ws-no-byok",
		UserID:             "user-1",
		TableID:            "table-1",
		CreditAccumulator:  &creditAcc,
		CreditsPerAction:   creditsPerAction,
		CreditsPerActionMu: &mu,
		Node: &entities.Node{
			ID: "col-1",
			ColumnConfig: &entities.ColumnConfig{
				PromptID: "prompt-sys-1",
				PromptConfig: &entities.PromptConfig{
					ModelID:         "model-or-sys-ws",
					UserPrompt:      "Search and summarize",
					Temperature:     "0.2",
					MaxOutputTokens: 50,
					OutputType:      "text",
					UseWebSearch:    true,
				},
			},
		},
	}

	result, err := engine.executeAIColumn(context.Background(), req, "prompt-sys-1")
	require.NoError(t, err)
	require.Equal(t, entities.CellStatusCompleted, result.Status)
	expected := 1000 + engines.MilicreditsPerCredit
	assert.Equal(t, expected, result.Metadata["credits_consumed"])
	assert.Equal(t, int64(expected), creditAcc)
	assert.Equal(t, int64(expected), creditsPerAction["prompt-sys-1"])
}

func TestExecuteAIColumn_VerifiedBYOKUnavailable_FailsClosedWithoutSystemFallbackOrCharge(t *testing.T) {
	cases := []struct {
		name    string
		secrets map[string]interface{}
	}{
		{
			name: "secrets manager missing verified BYOK key",
			secrets: map[string]interface{}{
				"sys-org:sys-ws/openrouter": "sk-or-sys",
			},
		},
		{
			name: "secrets manager returns empty BYOK key",
			secrets: map[string]interface{}{
				"user-org-byok:user-ws-byok/pkg-openrouter": "",
				"sys-org:sys-ws/openrouter":                 "sk-or-sys",
			},
		},
		{
			name: "secrets manager returns malformed BYOK key payload",
			secrets: map[string]interface{}{
				"user-org-byok:user-ws-byok/pkg-openrouter": map[string]interface{}{"wrong_field": "x"},
				"sys-org:sys-ws/openrouter":                 "sk-or-sys",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			httpCalls := 0
			originalTransport := http.DefaultTransport
			http.DefaultTransport = creditTestTransport(func(req *http.Request) (*http.Response, error) {
				httpCalls++
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader(`{"choices":[{"message":{"role":"assistant","content":"should-not-run"}}]}`)),
				}, nil
			})
			t.Cleanup(func() { http.DefaultTransport = originalTransport })

			logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
			redisClient := &stubRedisClient{}
			mockCacheManager := mocks.NewMockRedisCacheManager(t)
			mockDataManager := mocks.NewMockDataManager(t)

			model := &entities.AIModel{
				ID:                 "model-or-byok-fail",
				Name:               "GPT-4o Mini (OpenRouter)",
				Provider:           "openrouter",
				ModelKey:           "openai/gpt-4o-mini",
				CreditCostEstimate: 1000,
				MaxInputCharacter:  1000,
				MaxOutputTokens:    200,
				IsActive:           true,
			}
			mockCacheManager.EXPECT().GetAIModel(mock.Anything, "model-or-byok-fail").Return(model, nil)

			userOrgID := "user-org-byok"
			userWSID := "user-ws-byok"
			pkgID := "pkg-openrouter"
			secretRef := userWSID + "/" + pkgID
			mockDataManager.EXPECT().
				GetVerifiedWorkspaceAPIKeyByPackageKey(mock.Anything, userWSID, "openrouter").
				Return(&entities.OrganizationApiKey{
					ID:                      "key-byok-fail",
					OrganizationID:          userOrgID,
					PackageID:               pkgID,
					WorkspaceID:             &userWSID,
					ExternalSecretReference: &secretRef,
					IsActive:                true,
				}, nil)

			engine := &Engine{
				dataManager:          mockDataManager,
				cacheManager:         mockCacheManager,
				redisClient:          redisClient,
				secretsManagerClient: &multiSecretStub{secrets: tc.secrets},
				logger:               logger,
				config: &entities.Config{
					MockModeStrategy:    "off",
					TexauOrganizationID: "sys-org",
					TexauWorkspaceID:    "sys-ws",
				},
				mockDataGenerator: NewMockDataGenerator(),
			}

			var creditAcc int64
			creditsPerAction := map[string]int64{}
			var mu sync.Mutex
			req := &utils.ExecutionRequest{
				JobID:              "job-byok-fail",
				RowId:              "row-byok-fail",
				OrganizationID:     userOrgID,
				WorkspaceID:        userWSID,
				UserID:             "user-1",
				TableID:            "table-1",
				CreditAccumulator:  &creditAcc,
				CreditsPerAction:   creditsPerAction,
				CreditsPerActionMu: &mu,
				Node: &entities.Node{
					ID: "col-1",
					ColumnConfig: &entities.ColumnConfig{
						PromptID: "prompt-byok-fail",
						PromptConfig: &entities.PromptConfig{
							ModelID:         "model-or-byok-fail",
							UserPrompt:      "Hello",
							Temperature:     "0.2",
							MaxOutputTokens: 50,
							OutputType:      "text",
							UseWebSearch:    true,
						},
					},
				},
			}

			result, err := engine.executeAIColumn(context.Background(), req, "prompt-byok-fail")
			require.NoError(t, err)
			require.NotNil(t, result)
			assert.Equal(t, entities.CellStatusFailed, result.Status)
			require.Error(t, result.Error)
			assert.Contains(t, result.Error.Error(), "BYOK key unavailable")
			assert.Equal(t, 0, httpCalls, "must not fall back to platform key or call provider")
			assert.Equal(t, int64(0), creditAcc, "must not charge credits when BYOK key is unavailable")
			assert.Empty(t, creditsPerAction)
		})
	}
}
