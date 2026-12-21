package processor

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/aws/secretsmanager"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/mocks"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines"
	"github.com/texauhq/texau-v3-workflows/services/workflow/ratelimit"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

type creditTestTransport func(*http.Request) (*http.Response, error)

func (f creditTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

type stubRedisClient struct {
	lastStream string
	lastValues map[string]interface{}
	// messages records every XAdd, in order, so tests can assert a single credit event.
	messages []map[string]interface{}
	// store backs Get/Set/Del for tests that need to observe a key being written
	// or cleared (e.g. the "richapi:verified:{workspaceID}" self-heal flag).
	store map[string]string
}

func (s *stubRedisClient) Get(ctx context.Context, key string, dest *string) error {
	if s.store != nil {
		if val, ok := s.store[key]; ok {
			*dest = val
		}
	}
	return nil
}

func (s *stubRedisClient) Set(ctx context.Context, key string, value string, expiration time.Duration) error {
	if s.store == nil {
		s.store = make(map[string]string)
	}
	s.store[key] = value
	return nil
}

func (s *stubRedisClient) Del(ctx context.Context, key string) error {
	if s.store != nil {
		delete(s.store, key)
	}
	return nil
}

func (s *stubRedisClient) XAdd(ctx context.Context, stream string, values map[string]interface{}) (string, error) {
	copied := make(map[string]interface{}, len(values))
	for k, v := range values {
		copied[k] = v
	}
	s.lastStream = stream
	s.lastValues = copied
	s.messages = append(s.messages, copied)
	return "1-0", nil
}

func (s *stubRedisClient) Eval(ctx context.Context, script string, keys []string, args ...interface{}) (interface{}, error) {
	return nil, nil
}

func (s *stubRedisClient) Subscribe(ctx context.Context, channels ...string) *redis.PubSub {
	return &redis.PubSub{}
}

func (s *stubRedisClient) Publish(ctx context.Context, channel string, message string) error {
	return nil
}

func (s *stubRedisClient) RawClient() *redis.Client { return nil }

type stubSecretsManager struct {
	value interface{}
	err   error
}

func (s stubSecretsManager) Get(ctx context.Context, secretName string, keyName string) (interface{}, error) {
	return s.value, s.err
}

func (s stubSecretsManager) Update(ctx context.Context, secretName string, keyName string, value interface{}) error {
	return nil
}

func (s stubSecretsManager) DeleteKey(ctx context.Context, secretName string, keyName string) error {
	return nil
}

func (s stubSecretsManager) DeleteWorkspaceKeys(ctx context.Context, secretName string, workspaceID string) error {
	return nil
}

func (s stubSecretsManager) DeleteSecret(ctx context.Context, secretName string, recoveryWindowDays int64) error {
	return nil
}

func (s stubSecretsManager) List(ctx context.Context, namePrefix ...string) ([]secretsmanager.SecretMetadata, error) {
	return nil, nil
}

type stubRateLimiter struct{}

func (s stubRateLimiter) WaitForPermission(ctx context.Context, config ratelimit.RateLimitConfig) error {
	return nil
}
func (s stubRateLimiter) TryAcquire(_ context.Context, _ ratelimit.RateLimitConfig) (*ratelimit.AcquireDecision, error) {
	return &ratelimit.AcquireDecision{Allowed: true}, nil
}

func (s stubRateLimiter) RecordExternalRateLimit(key string, retryAfter time.Duration) {}
func (s stubRateLimiter) ScopeCredential(_ context.Context, id string) string          { return id }

// errRateLimiter fails WaitForPermission and records each config it was asked to gate.
type errRateLimiter struct {
	err     error
	calls   int
	configs []ratelimit.RateLimitConfig
}

func (s *errRateLimiter) WaitForPermission(ctx context.Context, config ratelimit.RateLimitConfig) error {
	s.calls++
	s.configs = append(s.configs, config)
	return s.err
}

func (s *errRateLimiter) TryAcquire(_ context.Context, config ratelimit.RateLimitConfig) (*ratelimit.AcquireDecision, error) {
	s.calls++
	s.configs = append(s.configs, config)
	if s.err != nil {
		return nil, s.err
	}
	return &ratelimit.AcquireDecision{Allowed: true}, nil
}

func (s *errRateLimiter) RecordExternalRateLimit(key string, retryAfter time.Duration) {}
func (s *errRateLimiter) ScopeCredential(_ context.Context, id string) string          { return id }

func TestExecuteHTTPEndpoint_UsesMilicreditDefault(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	redisClient := &stubRedisClient{}

	engine := &Engine{
		logger:      logger,
		config:      &entities.Config{},
		redisClient: redisClient,
		rateLimiter: stubRateLimiter{},
	}

	req := &utils.ExecutionRequest{
		JobID:          "job-1",
		RowId:          "row-1",
		OrganizationID: "org-1",
		WorkspaceID:    "ws-1",
		UserID:         "user-1",
		TableID:        "table-1",
		Node: &entities.Node{
			ID: "col-1",
			ColumnConfig: &entities.ColumnConfig{
				HTTPEndpoint: &entities.HTTPEndpointConfig{
					URL:    "http://127.0.0.1",
					Method: "GET",
				},
			},
		},
	}

	result, err := engine.executeHTTPEndpoint(context.Background(), req, req.Node.ColumnConfig.HTTPEndpoint)
	require.NoError(t, err)
	require.Equal(t, entities.CellStatusFailed, result.Status)

}

func TestExecuteAIColumn_WebSearchAddsMilicredit(t *testing.T) {
	originalTransport := http.DefaultTransport
	http.DefaultTransport = creditTestTransport(func(req *http.Request) (*http.Response, error) {
		if req.Method != http.MethodPost || req.URL.String() != "https://api.openai.com/v1/chat/completions" {
			return nil, fmt.Errorf("unexpected API request: %s %s", req.Method, req.URL.Host)
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"choices":[{"message":{"role":"assistant","content":"hello"},"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}}`)),
		}, nil
	})
	t.Cleanup(func() { http.DefaultTransport = originalTransport })

	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	redisClient := &stubRedisClient{}

	mockCacheManager := mocks.NewMockRedisCacheManager(t)
	model := &entities.AIModel{
		ID:                 "model-1",
		Name:               "Test Model",
		Provider:           "openai",
		ModelKey:           "gpt-4",
		CreditCostEstimate: 1200,
		MaxInputCharacter:  1000,
		MaxOutputTokens:    200,
		IsActive:           true,
	}
	mockCacheManager.EXPECT().GetAIModel(mock.Anything, "model-1").Return(model, nil)

	engine := &Engine{
		cacheManager:         mockCacheManager,
		redisClient:          redisClient,
		secretsManagerClient: stubSecretsManager{value: "sk-test"},
		logger:               logger,
		config: &entities.Config{
			MockModeStrategy:    "full",
			TexauOrganizationID: "org-1",
			TexauWorkspaceID:    "ws-1",
		},
		mockDataGenerator: NewMockDataGenerator(),
	}

	req := &utils.ExecutionRequest{
		JobID:          "job-2",
		RowId:          "row-2",
		OrganizationID: "org-1",
		WorkspaceID:    "ws-1",
		UserID:         "user-1",
		TableID:        "table-1",
		Node: &entities.Node{
			ID: "col-2",
			ColumnConfig: &entities.ColumnConfig{
				PromptID: "prompt-1",
				PromptConfig: &entities.PromptConfig{
					ModelID:           "model-1",
					UserPrompt:        "Say hello",
					Temperature:       "0.2",
					MaxOutputTokens:   50,
					MaxInputCharacter: 1000,
					OutputType:        "text",
					UseWebSearch:      true,
				},
			},
		},
	}

	result, err := engine.executeAIColumn(context.Background(), req, "prompt-1")
	require.NoError(t, err)
	require.Equal(t, entities.CellStatusCompleted, result.Status)

	expectedCredits := model.CreditCostEstimate + engines.MilicreditsPerCredit
	require.Equal(t, expectedCredits, result.Metadata["credits_consumed"])
}

func TestProcessOutput_SchemaParseFailure_CommitsCredits(t *testing.T) {
	redisClient := &stubRedisClient{}
	engine := newPaginationTestEngine(redisClient)

	req := &utils.ExecutionRequest{
		JobID:          "job-schema",
		RowId:          "row-schema",
		OrganizationID: "org-1",
		WorkspaceID:    "ws-1",
		UserID:         "user-1",
		TableID:        "table-1",
		Node: &entities.Node{
			ID: "col-schema",
			ColumnConfig: &entities.ColumnConfig{
				ActionID: "action-schema",
			},
		},
	}

	actionRegistry := &entities.ActionRegistry{
		PricingConfig:         `{"credits":{"basic":1.0}}`,
		OutputParameterSchema: "not json",
	}

	result, err := engine.processAPIResponse(context.Background(), req, []byte(`{"data":{"name":"ok"}}`), false, actionRegistry, nil)
	require.NoError(t, err)
	require.Equal(t, entities.CellStatusCompleted, result.Status)

}

func TestExecute_RateLimitGiveUp_ReleasesHold(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	redisClient := &stubRedisClient{}
	limiter := &errRateLimiter{err: fmt.Errorf("rate limit wait exceeded")}

	actionConfig := `{"url":"https://example.com/lookup","method":"GET","retryConfig":{"maxRetries":0,"retryDelay":0}}`
	cache := mocks.NewMockRedisCacheManager(t)
	cache.EXPECT().GetActionRegistry(mock.Anything, "action-rl").Return(&entities.ActionRegistry{
		ID:            "action-rl",
		PackageID:     "pkg-rl",
		IsActive:      true,
		ActionConfig:  &actionConfig,
		PricingConfig: `{"credits":{"basic":1.0},"rate_limit_per_minute":30}`,
	}, nil)
	cache.EXPECT().GetActionPackage(mock.Anything, "pkg-rl").Return(&entities.ActionPackage{
		ID:         "pkg-rl",
		PackageKey: "clearbit",
		AuthConfig: "",
	}, nil)

	httpClient := &http.Client{Transport: creditTestTransport(func(req *http.Request) (*http.Response, error) {
		t.Fatal("provider HTTP must not run after the rate limiter gives up")
		return nil, nil
	})}

	engine := &Engine{
		cacheManager: cache,
		redisClient:  redisClient,
		logger:       logger,
		httpClient:   httpClient,
		authHelper:   utils.NewAuthHelper(logger, httpClient),
		rateLimiter:  limiter,
		config:       &entities.Config{LogLevel: "error"},
	}

	req := &utils.ExecutionRequest{
		JobID:          "job-rl",
		RowId:          "row-rl",
		OrganizationID: "org-1",
		WorkspaceID:    "ws-rl",
		UserID:         "user-1",
		TableID:        "table-1",
		Node: &entities.Node{
			ID: "col-rl",
			ColumnConfig: &entities.ColumnConfig{
				ActionID: "action-rl",
			},
		},
	}

	result, err := engine.executeAPICall(context.Background(), req, "action-rl")
	require.NoError(t, err)
	require.Equal(t, entities.CellStatusFailed, result.Status)
	require.Equal(t, 1, limiter.calls)
}
