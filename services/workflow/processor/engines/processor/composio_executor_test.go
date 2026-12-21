package processor

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/composio"
	pkglua "github.com/texauhq/texau-v3-workflows/pkg/lua"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/lru"
	"github.com/texauhq/texau-v3-workflows/services/workflow/mocks"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

// stubComposioClient is a thread-safe mock of composio.Client for unit and race tests.
type stubComposioClient struct {
	mu           sync.Mutex
	toolCalls    int64
	proxyCalls   int64
	lastToolSlug string
	lastToolReq  composio.ExecuteToolRequest
	lastProxyReq composio.ExecuteProxyRequest
	toolFn       func(ctx context.Context, toolSlug string, req composio.ExecuteToolRequest) (*composio.ExecuteToolResponse, error)
	proxyFn      func(ctx context.Context, req composio.ExecuteProxyRequest) (*composio.ExecuteProxyResponse, error)
}

func (s *stubComposioClient) HealthCheck(context.Context) error { return nil }
func (s *stubComposioClient) ManagedAuthConfigID(context.Context, string) (string, error) {
	return "", nil
}

func (s *stubComposioClient) CreateConnectLink(context.Context, composio.ConnectLinkRequest) (*composio.ConnectLinkResponse, error) {
	return nil, nil
}
func (s *stubComposioClient) GetConnectedAccount(context.Context, string) (*composio.ConnectedAccount, error) {
	return nil, nil
}
func (s *stubComposioClient) DeleteConnectedAccount(context.Context, string) error { return nil }

func (s *stubComposioClient) ExecuteTool(ctx context.Context, toolSlug string, req composio.ExecuteToolRequest) (*composio.ExecuteToolResponse, error) {
	atomic.AddInt64(&s.toolCalls, 1)
	s.mu.Lock()
	s.lastToolSlug = toolSlug
	s.lastToolReq = req
	fn := s.toolFn
	s.mu.Unlock()
	if fn != nil {
		return fn(ctx, toolSlug, req)
	}
	return &composio.ExecuteToolResponse{
		Successful: true,
		Data:       map[string]any{"ok": true},
	}, nil
}

func (s *stubComposioClient) ExecuteProxy(ctx context.Context, req composio.ExecuteProxyRequest) (*composio.ExecuteProxyResponse, error) {
	atomic.AddInt64(&s.proxyCalls, 1)
	s.mu.Lock()
	s.lastProxyReq = req
	fn := s.proxyFn
	s.mu.Unlock()
	if fn != nil {
		return fn(ctx, req)
	}
	return &composio.ExecuteProxyResponse{
		Status: 200,
		Data:   map[string]any{"ok": true},
	}, nil
}

// atomicCapLuaStub faithfully reproduces pkg/lua/scripts/composio_cap_check.lua atomicity in memory.
type atomicCapLuaStub struct {
	mu       sync.Mutex
	counters map[string]int64
	ttls     map[string]int64
	lastFile string
	lastKeys []string
	lastArgs []interface{}
	evalErr  error
	calls    int64
}

func newAtomicCapLuaStub() *atomicCapLuaStub {
	return &atomicCapLuaStub{
		counters: make(map[string]int64),
		ttls:     make(map[string]int64),
	}
}

func (s *atomicCapLuaStub) EvalWithAutoReload(_ context.Context, filename string, keys []string, args []interface{}) (interface{}, error) {
	atomic.AddInt64(&s.calls, 1)
	s.mu.Lock()
	defer s.mu.Unlock()

	s.lastFile = filename
	s.lastKeys = append([]string(nil), keys...)
	s.lastArgs = append([]interface{}{nil}[:0], args...)

	if s.evalErr != nil {
		return nil, s.evalErr
	}
	if filename != pkglua.ScriptComposioCapCheck || len(keys) != 1 || len(args) < 3 {
		return nil, errors.New("unexpected script invocation")
	}

	key := keys[0]
	capVal, _ := toInt64(args[0])
	inc, _ := toInt64(args[1])
	ttl, _ := toInt64(args[2])

	current := s.counters[key]
	if inc < 0 {
		if current+inc < 0 {
			inc = -current
		}
		s.counters[key] = current + inc
		return []interface{}{int64(1), s.counters[key]}, nil
	}
	if capVal > 0 && current+inc > capVal {
		return []interface{}{int64(0), current}, nil
	}
	newCount := current + inc
	s.counters[key] = newCount
	if ttl > 0 && s.ttls[key] == 0 {
		s.ttls[key] = ttl
	}
	return []interface{}{int64(1), newCount}, nil
}

func TestComposioHelpers_CacheExclusionAndAuthDetection(t *testing.T) {
	assert.True(t, IsComposioAction("composio"))
	assert.True(t, IsComposioAction("COMPOSIO"))
	assert.True(t, IsComposioAction("  composio  "))
	assert.False(t, IsComposioAction("oauth2"))
	assert.False(t, IsComposioAction("api_key"))
	assert.False(t, IsComposioAction(""))

	// AG5: Composio actions must ALWAYS skip the shared global enrichment cache.
	assert.True(t, ShouldSkipGlobalEnrichmentCache("composio"))
	assert.True(t, ShouldSkipGlobalEnrichmentCache("Composio"))
	assert.False(t, ShouldSkipGlobalEnrichmentCache("oauth2"))
	assert.False(t, ShouldSkipGlobalEnrichmentCache("api_key"))
	assert.False(t, ShouldSkipGlobalEnrichmentCache(""))
}

func TestEngine_GlobalEnrichmentCacheSkipsComposioActions(t *testing.T) {
	eng := &Engine{}
	req := &utils.ExecutionRequest{
		Node: &entities.Node{
			ID:           "node-1",
			ColumnConfig: &entities.ColumnConfig{},
		},
	}
	actionReg := &entities.ActionRegistry{
		ID:        "action-1",
		ActionKey: "test-enrichment",
	}
	inputParams := map[string]interface{}{"email": "alice@example.com"}

	t.Run("skips when auth_type is composio", func(t *testing.T) {
		assert.False(t, eng.isEligibleForGlobalEnrichmentCache(
			context.Background(),
			req,
			actionReg,
			false,
			"composio",
			map[string]interface{}{"provider": "salesforce"},
			inputParams,
		))
	})

	t.Run("skips when actionConfig provider is composio", func(t *testing.T) {
		assert.False(t, eng.isEligibleForGlobalEnrichmentCache(
			context.Background(),
			req,
			actionReg,
			false,
			"oauth2",
			map[string]interface{}{"provider": "composio"},
			inputParams,
		))
		assert.False(t, eng.isEligibleForGlobalEnrichmentCache(
			context.Background(),
			req,
			actionReg,
			false,
			"",
			map[string]interface{}{"provider": "COMPOSIO"},
			inputParams,
		))
	})

	t.Run("allows non-composio platform enrichment action", func(t *testing.T) {
		assert.True(t, eng.isEligibleForGlobalEnrichmentCache(
			context.Background(),
			req,
			actionReg,
			false,
			"api_key",
			map[string]interface{}{"provider": "apollo"},
			inputParams,
		))
	})
}

func TestComposioCapKey_AndEnvParsing(t *testing.T) {
	ts := time.Date(2026, 12, 9, 23, 30, 0, 0, time.UTC)
	assert.Equal(t, "composio:cap:ws-123:2026-12", ComposioCapKey("ws-123", ts))

	t.Setenv(ComposioMonthlyCapEnvVar, "")
	assert.Equal(t, int64(0), ParseComposioMonthlyCapFromEnv())

	t.Setenv(ComposioMonthlyCapEnvVar, "5000")
	assert.Equal(t, int64(5000), ParseComposioMonthlyCapFromEnv())

	t.Setenv(ComposioMonthlyCapEnvVar, "-10")
	assert.Equal(t, int64(0), ParseComposioMonthlyCapFromEnv())

	t.Setenv(ComposioMonthlyCapEnvVar, "not-a-number")
	assert.Equal(t, int64(0), ParseComposioMonthlyCapFromEnv())
}

func TestComposioExecutor_ExecuteAction_SuccessAndCapTracking(t *testing.T) {
	client := &stubComposioClient{}
	luaStub := newAtomicCapLuaStub()
	fixedTime := func() time.Time { return time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC) }

	exec := NewComposioExecutor(client, luaStub, ComposioExecutorConfig{
		MonthlyWorkspaceCap: 10,
		Now:                 fixedTime,
	})

	resp, err := exec.ExecuteComposioAction(
		context.Background(),
		"ws-alpha",
		"ca_sf_1",
		"SALESFORCE_CREATE_LEAD",
		map[string]any{"LastName": "Doe", "Company": "Acme"},
	)

	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.True(t, resp.Successful)
	assert.Equal(t, int64(1), atomic.LoadInt64(&client.toolCalls))
	assert.Equal(t, "SALESFORCE_CREATE_LEAD", client.lastToolSlug)
	assert.Equal(t, "ca_sf_1", client.lastToolReq.ConnectedAccountID)
	assert.Equal(t, map[string]any{"LastName": "Doe", "Company": "Acme"}, client.lastToolReq.Arguments)

	assert.Equal(t, pkglua.ScriptComposioCapCheck, luaStub.lastFile)
	assert.Equal(t, []string{"composio:cap:ws-alpha:2026-12"}, luaStub.lastKeys)
	assert.Equal(t, []interface{}{int64(10), int64(1), DefaultComposioCapTTLSeconds}, luaStub.lastArgs)
}

func TestComposioExecutor_ExecuteAction_UnlimitedSkipsLua(t *testing.T) {
	client := &stubComposioClient{}
	luaStub := newAtomicCapLuaStub()

	exec := NewComposioExecutor(client, luaStub, ComposioExecutorConfig{
		MonthlyWorkspaceCap: 0, // unlimited
	})

	resp, err := exec.ExecuteComposioAction(context.Background(), "ws-alpha", "ca_1", "GOOGLE_DOCS_CREATE", nil)
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Zero(t, atomic.LoadInt64(&luaStub.calls), "unlimited cap should not hit Redis")
	assert.Equal(t, int64(1), atomic.LoadInt64(&client.toolCalls))
}

func TestComposioExecutor_ExecuteAction_CapExceededDoesNotCallClient(t *testing.T) {
	client := &stubComposioClient{}
	luaStub := newAtomicCapLuaStub()
	fixedTime := func() time.Time { return time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC) }

	exec := NewComposioExecutor(client, luaStub, ComposioExecutorConfig{
		MonthlyWorkspaceCap: 2,
		Now:                 fixedTime,
	})

	_, err := exec.ExecuteComposioAction(context.Background(), "ws-cap", "ca_1", "TOOL_A", nil)
	require.NoError(t, err)
	_, err = exec.ExecuteComposioAction(context.Background(), "ws-cap", "ca_1", "TOOL_A", nil)
	require.NoError(t, err)

	// 3rd call must be rejected by the Lua cap check before reaching Composio.
	resp, err := exec.ExecuteComposioAction(context.Background(), "ws-cap", "ca_1", "TOOL_A", nil)
	require.Error(t, err)
	assert.Nil(t, resp)
	assert.True(t, errors.Is(err, ErrComposioCapExceeded))

	var capErr *ComposioCapExceededError
	require.True(t, errors.As(err, &capErr))
	assert.Equal(t, "ws-cap", capErr.WorkspaceID)
	assert.Equal(t, "2026-12", capErr.Month)
	assert.Equal(t, int64(2), capErr.Cap)
	assert.Equal(t, int64(2), capErr.Current)
	assert.Equal(t, int64(2), atomic.LoadInt64(&client.toolCalls), "client must not be called once cap is exceeded")
}

func TestComposioExecutor_ErrorMapping(t *testing.T) {
	tests := []struct {
		name      string
		clientErr error
		toolResp  *composio.ExecuteToolResponse
		wantIs    error
		wantSub   string
	}{
		{
			name:      "429 rate limited",
			clientErr: &composio.APIError{StatusCode: 429, Message: "too many requests", RetryAfter: 5 * time.Second},
			wantIs:    ErrComposioRateLimited,
			wantSub:   "retry after 5s",
		},
		{
			name:      "503 outage",
			clientErr: &composio.APIError{StatusCode: 503, Message: "upstream unavailable"},
			wantIs:    ErrComposioUnavailable,
			wantSub:   "HTTP 503",
		},
		{
			name:      "401 auth failure",
			clientErr: &composio.APIError{StatusCode: 401, Message: "token expired"},
			wantSub:   "reconnect the integration",
		},
		{
			name:      "context deadline exceeded",
			clientErr: context.DeadlineExceeded,
			wantIs:    ErrComposioUnavailable,
			wantSub:   "timed out",
		},
		{
			name:     "tool returned successful=false",
			toolResp: &composio.ExecuteToolResponse{Successful: false, Error: "invalid field LastName"},
			wantSub:  "invalid field LastName",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &stubComposioClient{
				toolFn: func(context.Context, string, composio.ExecuteToolRequest) (*composio.ExecuteToolResponse, error) {
					return tt.toolResp, tt.clientErr
				},
			}
			exec := NewComposioExecutor(client, newAtomicCapLuaStub(), ComposioExecutorConfig{MonthlyWorkspaceCap: 100})
			_, err := exec.ExecuteComposioAction(context.Background(), "ws-1", "ca_1", "SF_TOOL", nil)
			require.Error(t, err)
			if tt.wantIs != nil {
				assert.True(t, errors.Is(err, tt.wantIs), "expected error matching %v, got %v", tt.wantIs, err)
			}
			if tt.wantSub != "" {
				assert.Contains(t, err.Error(), tt.wantSub)
			}
		})
	}
}

func TestComposioExecutor_ExecuteProxy_SuccessCapAndStatusMapping(t *testing.T) {
	client := &stubComposioClient{}
	luaStub := newAtomicCapLuaStub()
	exec := NewComposioExecutor(client, luaStub, ComposioExecutorConfig{MonthlyWorkspaceCap: 2})

	resp, err := exec.ExecuteComposioProxy(context.Background(), "ws-proxy", "ca_sf_99", composio.ExecuteProxyRequest{
		Endpoint: "/services/data/v61.0/composite/sobjects",
		Method:   "POST",
		Body:     map[string]any{"allOrNone": false},
	})
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, 200, resp.Status)
	assert.Equal(t, "ca_sf_99", client.lastProxyReq.ConnectedAccountID)

	// Upstream 429 from proxied API maps cleanly to ErrComposioRateLimited.
	client.proxyFn = func(context.Context, composio.ExecuteProxyRequest) (*composio.ExecuteProxyResponse, error) {
		return &composio.ExecuteProxyResponse{Status: 429}, nil
	}
	resp, err = exec.ExecuteComposioProxy(context.Background(), "ws-proxy", "ca_sf_99", composio.ExecuteProxyRequest{
		Endpoint: "/services/data/v61.0/composite/sobjects",
		Method:   "POST",
	})
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrComposioRateLimited))
	require.NotNil(t, resp)
	assert.Equal(t, 429, resp.Status)

	// The failed (429) call was refunded, so only 1 of 2 slots is used; fill the 2nd.
	client.proxyFn = nil
	_, err = exec.ExecuteComposioProxy(context.Background(), "ws-proxy", "ca_sf_99", composio.ExecuteProxyRequest{
		Endpoint: "/services/data/v61.0/composite/sobjects",
		Method:   "POST",
	})
	require.NoError(t, err)

	// 3rd call hits cap boundary without invoking proxy client.
	_, err = exec.ExecuteComposioProxy(context.Background(), "ws-proxy", "ca_sf_99", composio.ExecuteProxyRequest{
		Endpoint: "/services/data/v61.0/composite/sobjects",
		Method:   "POST",
	})
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrComposioCapExceeded))
	assert.Equal(t, int64(3), atomic.LoadInt64(&client.proxyCalls))
}

func TestComposioExecutor_ConcurrentWorkersExactCapBoundary(t *testing.T) {
	const (
		totalWorkers = 64
		capLimit     = 25
	)

	client := &stubComposioClient{}
	luaStub := newAtomicCapLuaStub()
	exec := NewComposioExecutor(client, luaStub, ComposioExecutorConfig{
		MonthlyWorkspaceCap: capLimit,
		Now:                 func() time.Time { return time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC) },
	})

	var (
		wg          sync.WaitGroup
		succeeded   int64
		capExceeded int64
		otherErrors int64
	)

	start := make(chan struct{})
	for i := 0; i < totalWorkers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			var err error
			if idx%2 == 0 {
				_, err = exec.ExecuteComposioAction(context.Background(), "ws-race", "ca_race", "SALESFORCE_UPDATE_LEAD", map[string]any{"idx": idx})
			} else {
				_, err = exec.ExecuteComposioProxy(context.Background(), "ws-race", "ca_race", composio.ExecuteProxyRequest{
					Endpoint: "/services/data/v61.0/composite/sobjects",
					Method:   "POST",
				})
			}
			switch {
			case err == nil:
				atomic.AddInt64(&succeeded, 1)
			case errors.Is(err, ErrComposioCapExceeded):
				atomic.AddInt64(&capExceeded, 1)
			default:
				atomic.AddInt64(&otherErrors, 1)
			}
		}(i)
	}

	close(start)
	wg.Wait()

	assert.Equal(t, int64(capLimit), succeeded, "exactly capLimit workers must succeed")
	assert.Equal(t, int64(totalWorkers-capLimit), capExceeded, "remaining workers must get ErrComposioCapExceeded")
	assert.Zero(t, otherErrors, "no unexpected errors should occur")
	assert.Equal(t, int64(capLimit), atomic.LoadInt64(&client.toolCalls)+atomic.LoadInt64(&client.proxyCalls), "total Composio API calls must not exceed cap")
}

type stubNetError struct{ msg string }

func (e stubNetError) Error() string   { return e.msg }
func (e stubNetError) Timeout() bool   { return true }
func (e stubNetError) Temporary() bool { return true }

func TestComposioExecutor_ErrorWrappingPreservesUnderlyingErrors(t *testing.T) {
	t.Run("preserves *composio.APIError via errors.As", func(t *testing.T) {
		for _, status := range []int{429, 503, 401, 400} {
			orig := &composio.APIError{StatusCode: status, Message: "upstream detail", RetryAfter: 3 * time.Second}
			wrapped := mapComposioError(orig, "SF_TOOL")
			var gotAPI *composio.APIError
			require.True(t, errors.As(wrapped, &gotAPI), "status %d should preserve *composio.APIError", status)
			assert.Equal(t, status, gotAPI.StatusCode)
			assert.Equal(t, "upstream detail", gotAPI.Message)
		}
	})

	t.Run("preserves context.DeadlineExceeded via errors.Is", func(t *testing.T) {
		wrapped := mapComposioError(context.DeadlineExceeded, "SF_TOOL")
		assert.ErrorIs(t, wrapped, ErrComposioUnavailable)
		assert.ErrorIs(t, wrapped, context.DeadlineExceeded)
	})

	t.Run("preserves net.Error via errors.As", func(t *testing.T) {
		orig := stubNetError{msg: "dial tcp: i/o timeout"}
		wrapped := mapComposioError(orig, "SF_TOOL")
		assert.ErrorIs(t, wrapped, ErrComposioUnavailable)
		var gotNet net.Error
		require.True(t, errors.As(wrapped, &gotNet))
		assert.True(t, gotNet.Timeout())
	})
}

func TestEngine_ExecuteComposioDispatch_ToolProxyAndUnconfigured(t *testing.T) {
	wsID := "ws-composio-1"
	authMeta := `{"auth_type":"composio","composio_connected_account_id":"ca_sf_42","composio_user_id":"user-1","toolkit":"salesforce"}`

	setupEngine := func(t *testing.T, actionCfgJSON string, outputSchema string, composioExec *ComposioExecutor) (*Engine, *mocks.MockDataManager) {
		t.Helper()
		logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
		dataManager := mocks.NewMockDataManager(t)
		dataManager.EXPECT().GetOrganizationApiKeyByID(mock.Anything, "acct-composio-1").Return(&entities.OrganizationApiKey{
			IsActive:       true,
			PackageID:      "pkg-sf",
			ID:             "acct-composio-1",
			OrganizationID: "org-1",
			WorkspaceID:    &wsID,
			AuthConfig:     &authMeta,
		}, nil)

		cache := mocks.NewMockRedisCacheManager(t)
		cache.EXPECT().GetActionRegistry(mock.Anything, "act-sf-lead").Return(&entities.ActionRegistry{
			ID:                    "act-sf-lead",
			PackageID:             "pkg-sf",
			ActionKey:             "SALESFORCE_CREATE_LEAD",
			IsActive:              true,
			ActionConfig:          &actionCfgJSON,
			InputParameterSchema:  `[{"name":"email","type":"text","required":true},{"name":"company","type":"text","required":false}]`,
			OutputParameterSchema: outputSchema,
		}, nil)
		cache.EXPECT().GetActionPackage(mock.Anything, "pkg-sf").Return(&entities.ActionPackage{
			ID:         "pkg-sf",
			PackageKey: "salesforce",
			AuthConfig: `{"type":"composio","toolkit":"salesforce"}`,
		}, nil)

		eng := &Engine{
			dataManager:       dataManager,
			cacheManager:      cache,
			redisClient:       &stubRedisClient{},
			logger:            logger,
			credentialsHelper: engines.NewCredentialsHelper(dataManager, stubSecretsManager{}, logger, nil),
			authHelper:        utils.NewAuthHelper(logger, nil),
			config: &entities.Config{
				LogLevel:         "error",
				MockModeStrategy: "off",
			},
			composioExecutor: composioExec,
		}
		return eng, dataManager
	}

	buildReq := func(logger *clients.Logger) *utils.ExecutionRequest {
		return &utils.ExecutionRequest{
			WorkspaceID:         wsID,
			OrganizationID:      "org-1",
			RowId:               "row-1",
			JobID:               "job-1",
			SkipCreditDeduction: true,
			LRUCacheManager:     lru.NewCacheManager(logger, &entities.Config{LRUCacheJobCapacity: 10, LRUCacheRowCapacity: 10}),
			Node: &entities.Node{
				ID:   "col-sf",
				Type: "processor",
				ColumnConfig: &entities.ColumnConfig{
					ActionID:  "act-sf-lead",
					AccountID: "acct-composio-1",
					InputMapping: entities.FlexibleStringMap{
						"email":   "col-email",
						"company": "col-company",
					},
					OutputMapping: entities.FlexibleStringMap{
						"lead_id": "col-sf",
					},
				},
			},
			CellData: map[string]*entities.CellData{
				"col-email":   {Value: "ada@example.com"},
				"col-company": {Value: "Analytical Engines"},
			},
		}
	}

	t.Run("configured tool action executes and extracts JSONPath output", func(t *testing.T) {
		stubClient := &stubComposioClient{
			toolFn: func(_ context.Context, slug string, req composio.ExecuteToolRequest) (*composio.ExecuteToolResponse, error) {
				assert.Equal(t, "SALESFORCE_CREATE_LEAD", slug)
				assert.Equal(t, "ca_sf_42", req.ConnectedAccountID)
				assert.Equal(t, "ada@example.com", req.Arguments["Email"])
				assert.Equal(t, "Analytical Engines", req.Arguments["Company"])
				return &composio.ExecuteToolResponse{
					Successful: true,
					Data: map[string]any{
						"record": map[string]any{
							"id": "00Q5f000001ABC",
						},
					},
				}, nil
			},
		}
		exec := NewComposioExecutor(stubClient, newAtomicCapLuaStub(), ComposioExecutorConfig{MonthlyWorkspaceCap: 100})
		actionCfg := `{"provider":"composio","tool_slug":"SALESFORCE_CREATE_LEAD","arguments":{"Email":"{{email}}","Company":"{{company}}"}}`
		outputSchema := `[{"name":"lead_id","outputPath":"$.data.record.id"}]`
		eng, dataManager := setupEngine(t, actionCfg, outputSchema, exec)
		var savedCells []entities.CellData
		dataManager.EXPECT().BulkUpsertCells(mock.Anything, mock.Anything).RunAndReturn(func(_ context.Context, cells []entities.CellData) error {
			savedCells = append(savedCells, cells...)
			return nil
		})

		res, err := eng.Execute(context.Background(), buildReq(eng.logger))
		require.NoError(t, err)
		require.NotNil(t, res)
		assert.Equal(t, entities.CellStatusCompleted, res.Status)
		assert.Equal(t, int64(1), atomic.LoadInt64(&stubClient.toolCalls))
		assert.NotNil(t, res.Value)
		assert.Contains(t, res.Metadata["raw_response"], "00Q5f000001ABC")
		require.Len(t, savedCells, 1)
		assert.Equal(t, "00Q5f000001ABC", savedCells[0].Value)
	})

	t.Run("configured proxy action routes to ExecuteComposioProxy", func(t *testing.T) {
		stubClient := &stubComposioClient{
			proxyFn: func(_ context.Context, req composio.ExecuteProxyRequest) (*composio.ExecuteProxyResponse, error) {
				assert.Equal(t, "ca_sf_42", req.ConnectedAccountID)
				assert.Equal(t, "/services/data/v61.0/sobjects/Lead", req.Endpoint)
				assert.Equal(t, "POST", req.Method)
				bodyMap, ok := req.Body.(map[string]interface{})
				require.True(t, ok)
				assert.Equal(t, "ada@example.com", bodyMap["Email"])
				return &composio.ExecuteProxyResponse{
					Status: 200,
					Data:   map[string]any{"id": "00QProxy99", "success": true},
				}, nil
			},
		}
		exec := NewComposioExecutor(stubClient, newAtomicCapLuaStub(), ComposioExecutorConfig{MonthlyWorkspaceCap: 100})
		actionCfg := `{"provider":"composio","mode":"proxy","method":"POST","endpoint":"/services/data/v61.0/sobjects/Lead","body":{"Email":"{{email}}"}}`
		outputSchema := `[{"name":"lead_id","outputPath":"$.id"}]`
		eng, _ := setupEngine(t, actionCfg, outputSchema, exec)

		req := buildReq(eng.logger)
		req.Node.ColumnConfig.OutputMapping = nil // single-column extraction
		res, err := eng.Execute(context.Background(), req)
		require.NoError(t, err)
		require.NotNil(t, res)
		assert.Equal(t, entities.CellStatusCompleted, res.Status)
		assert.Equal(t, int64(1), atomic.LoadInt64(&stubClient.proxyCalls))
		assert.Equal(t, int64(0), atomic.LoadInt64(&stubClient.toolCalls))
	})

	t.Run("unconfigured composio fails cleanly with clear error", func(t *testing.T) {
		actionCfg := `{"provider":"composio","tool_slug":"SALESFORCE_CREATE_LEAD","arguments":{"Email":"{{email}}"}}`
		outputSchema := `[{"name":"lead_id","outputPath":"$.id"}]`
		eng, _ := setupEngine(t, actionCfg, outputSchema, nil)

		res, err := eng.Execute(context.Background(), buildReq(eng.logger))
		require.NoError(t, err)
		require.NotNil(t, res)
		assert.Equal(t, entities.CellStatusFailed, res.Status)
		require.Error(t, res.Error)
		assert.Equal(t, "Composio is not configured (set COMPOSIO_API_KEY)", res.Error.Error())
	})

	t.Run("404 tool and proxy misses classify as not_found", func(t *testing.T) {
		for _, mode := range []string{"tool", "proxy"} {
			t.Run(mode, func(t *testing.T) {
				stubClient := &stubComposioClient{
					toolFn: func(context.Context, string, composio.ExecuteToolRequest) (*composio.ExecuteToolResponse, error) {
						return nil, &composio.APIError{StatusCode: 404, Message: "Record not found"}
					},
					proxyFn: func(context.Context, composio.ExecuteProxyRequest) (*composio.ExecuteProxyResponse, error) {
						return &composio.ExecuteProxyResponse{Status: 404, Data: map[string]any{"error": "not found"}}, nil
					},
				}
				exec := NewComposioExecutor(stubClient, newAtomicCapLuaStub(), ComposioExecutorConfig{MonthlyWorkspaceCap: 100})
				actionCfg := `{"provider":"composio","tool_slug":"SALESFORCE_GET_RECORD","arguments":{"record_id":"{{email}}"}}`
				if mode == "proxy" {
					actionCfg = `{"provider":"composio","mode":"proxy","method":"GET","endpoint":"/services/data/v60.0/sobjects/Contact/{{email}}"}`
				}
				eng, _ := setupEngine(t, actionCfg, `[{"name":"id","outputPath":"$.data.Id"}]`, exec)
				req := buildReq(eng.logger)
				req.Node.ColumnConfig.OutputMapping = nil

				res, err := eng.Execute(context.Background(), req)
				require.NoError(t, err)
				require.NotNil(t, res)
				assert.Equal(t, entities.CellStatusNotFound, res.Status)
			})
		}
	})
}

func TestBuildComposioProxyRequest_EndpointEscapingAndTraversalRejection(t *testing.T) {
	wsID := "ws-proxy-sec"
	authMeta := `{"auth_type":"composio","composio_connected_account_id":"ca_sf_sec","composio_user_id":"user-1","toolkit":"salesforce"}`

	setupProxyEngine := func(t *testing.T, actionCfgJSON string, stubClient *stubComposioClient) *Engine {
		t.Helper()
		logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
		dataManager := mocks.NewMockDataManager(t)
		dataManager.EXPECT().GetOrganizationApiKeyByID(mock.Anything, "acct-composio-sec").Return(&entities.OrganizationApiKey{
			IsActive:       true,
			PackageID:      "pkg-sf",
			ID:             "acct-composio-sec",
			OrganizationID: "org-1",
			WorkspaceID:    &wsID,
			AuthConfig:     &authMeta,
		}, nil)

		cache := mocks.NewMockRedisCacheManager(t)
		cache.EXPECT().GetActionRegistry(mock.Anything, "act-sf-proxy").Return(&entities.ActionRegistry{
			ID:                   "act-sf-proxy",
			PackageID:            "pkg-sf",
			ActionKey:            "SALESFORCE_PROXY",
			IsActive:             true,
			ActionConfig:         &actionCfgJSON,
			InputParameterSchema: `[{"name":"sobject_type","type":"text"},{"name":"record_id","type":"text"}]`,
		}, nil)
		cache.EXPECT().GetActionPackage(mock.Anything, "pkg-sf").Return(&entities.ActionPackage{
			ID:         "pkg-sf",
			PackageKey: "salesforce",
			AuthConfig: `{"type":"composio","toolkit":"salesforce"}`,
		}, nil)

		exec := NewComposioExecutor(stubClient, newAtomicCapLuaStub(), ComposioExecutorConfig{MonthlyWorkspaceCap: 100})
		return &Engine{
			dataManager:       dataManager,
			cacheManager:      cache,
			redisClient:       &stubRedisClient{},
			logger:            logger,
			credentialsHelper: engines.NewCredentialsHelper(dataManager, stubSecretsManager{}, logger, nil),
			authHelper:        utils.NewAuthHelper(logger, nil),
			config: &entities.Config{
				LogLevel:         "error",
				MockModeStrategy: "off",
			},
			composioExecutor: exec,
		}
	}

	makeReq := func(logger *clients.Logger, sobjectVal, recordIDVal string) *utils.ExecutionRequest {
		return &utils.ExecutionRequest{
			WorkspaceID:         wsID,
			OrganizationID:      "org-1",
			RowId:               "row-1",
			JobID:               "job-1",
			SkipCreditDeduction: true,
			LRUCacheManager:     lru.NewCacheManager(logger, &entities.Config{LRUCacheJobCapacity: 10, LRUCacheRowCapacity: 10}),
			Node: &entities.Node{
				ID:   "col-proxy",
				Type: "processor",
				ColumnConfig: &entities.ColumnConfig{
					ActionID:  "act-sf-proxy",
					AccountID: "acct-composio-sec",
					InputMapping: entities.FlexibleStringMap{
						"sobject_type": "col-sobject",
						"record_id":    "col-rec",
					},
				},
			},
			CellData: map[string]*entities.CellData{
				"col-sobject": {Value: sobjectVal},
				"col-rec":     {Value: recordIDVal},
			},
		}
	}

	t.Run("escapes substituted path segments with url.PathEscape", func(t *testing.T) {
		var seenEndpoint string
		stubClient := &stubComposioClient{
			proxyFn: func(_ context.Context, req composio.ExecuteProxyRequest) (*composio.ExecuteProxyResponse, error) {
				seenEndpoint = req.Endpoint
				return &composio.ExecuteProxyResponse{
					Status: 200,
					Data:   map[string]any{"ok": true},
				}, nil
			},
		}
		actionCfg := `{"provider":"composio","mode":"proxy","method":"GET","endpoint":"/services/data/v61.0/sobjects/{{sobject_type}}/{{record_id}}"}`
		eng := setupProxyEngine(t, actionCfg, stubClient)

		res, err := eng.Execute(context.Background(), makeReq(eng.logger, "Lead", "Acme Corp"))
		require.NoError(t, err)
		require.NotNil(t, res)
		assert.Equal(t, entities.CellStatusCompleted, res.Status)
		assert.Equal(t, int64(1), atomic.LoadInt64(&stubClient.proxyCalls))
		assert.Equal(t, "/services/data/v61.0/sobjects/Lead/Acme%20Corp", seenEndpoint)
	})

	maliciousInputs := []struct {
		name     string
		recordID string
	}{
		{name: "dot-dot segment", recordID: ".."},
		{name: "single-dot segment", recordID: "."},
		{name: "path traversal with slash", recordID: "../admin"},
		{name: "embedded slash", recordID: "00Q/extra"},
		{name: "query injection", recordID: "00Q?admin=true"},
		{name: "fragment injection", recordID: "00Q#fragment"},
		{name: "backslash traversal", recordID: `..\admin`},
		{name: "percent-encoded dot-dot", recordID: "%2e%2e"},
		{name: "percent-encoded slash", recordID: "00Q%2fadmin"},
	}

	for _, tc := range maliciousInputs {
		t.Run("rejects "+tc.name, func(t *testing.T) {
			stubClient := &stubComposioClient{}
			actionCfg := `{"provider":"composio","mode":"proxy","method":"GET","endpoint":"/services/data/v61.0/sobjects/{{sobject_type}}/{{record_id}}"}`
			eng := setupProxyEngine(t, actionCfg, stubClient)

			res, err := eng.Execute(context.Background(), makeReq(eng.logger, "Lead", tc.recordID))
			require.NoError(t, err)
			require.NotNil(t, res)
			assert.Equal(t, entities.CellStatusFailed, res.Status)
			require.Error(t, res.Error)
			assert.Contains(t, res.Error.Error(), "invalid endpoint parameter")
			assert.Equal(t, int64(0), atomic.LoadInt64(&stubClient.proxyCalls), "rejected endpoint must never reach ExecuteProxy")
		})
	}
}

func TestEngine_ExecuteComposio_MarshalsDataOnlyEnvelope(t *testing.T) {
	wsID := "ws-envelope"
	authMeta := `{"auth_type":"composio","composio_connected_account_id":"ca_env_1","composio_user_id":"user-1","toolkit":"salesforce"}`

	setupEngine := func(t *testing.T, actionCfgJSON string, outputSchema string, stubClient *stubComposioClient) (*Engine, *mocks.MockDataManager) {
		t.Helper()
		logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
		dataManager := mocks.NewMockDataManager(t)
		dataManager.EXPECT().GetOrganizationApiKeyByID(mock.Anything, "acct-env-1").Return(&entities.OrganizationApiKey{
			IsActive:       true,
			PackageID:      "pkg-sf",
			ID:             "acct-env-1",
			OrganizationID: "org-1",
			WorkspaceID:    &wsID,
			AuthConfig:     &authMeta,
		}, nil)

		cache := mocks.NewMockRedisCacheManager(t)
		cache.EXPECT().GetActionRegistry(mock.Anything, "act-env-1").Return(&entities.ActionRegistry{
			ID:                    "act-env-1",
			PackageID:             "pkg-sf",
			ActionKey:             "SALESFORCE_ENVELOPE_TEST",
			IsActive:              true,
			ActionConfig:          &actionCfgJSON,
			InputParameterSchema:  `[{"name":"email","type":"text","required":true}]`,
			OutputParameterSchema: outputSchema,
		}, nil)
		cache.EXPECT().GetActionPackage(mock.Anything, "pkg-sf").Return(&entities.ActionPackage{
			ID:         "pkg-sf",
			PackageKey: "salesforce",
			AuthConfig: `{"type":"composio","toolkit":"salesforce"}`,
		}, nil)

		exec := NewComposioExecutor(stubClient, newAtomicCapLuaStub(), ComposioExecutorConfig{MonthlyWorkspaceCap: 100})
		return &Engine{
			dataManager:       dataManager,
			cacheManager:      cache,
			redisClient:       &stubRedisClient{},
			logger:            logger,
			credentialsHelper: engines.NewCredentialsHelper(dataManager, stubSecretsManager{}, logger, nil),
			authHelper:        utils.NewAuthHelper(logger, nil),
			config: &entities.Config{
				LogLevel:         "error",
				MockModeStrategy: "off",
			},
			composioExecutor: exec,
		}, dataManager
	}

	makeReq := func(logger *clients.Logger, outputMapping entities.FlexibleStringMap) *utils.ExecutionRequest {
		return &utils.ExecutionRequest{
			WorkspaceID:         wsID,
			OrganizationID:      "org-1",
			RowId:               "row-1",
			JobID:               "job-1",
			SkipCreditDeduction: true,
			LRUCacheManager:     lru.NewCacheManager(logger, &entities.Config{LRUCacheJobCapacity: 10, LRUCacheRowCapacity: 10}),
			Node: &entities.Node{
				ID:   "col-env",
				Type: "processor",
				ColumnConfig: &entities.ColumnConfig{
					ActionID:  "act-env-1",
					AccountID: "acct-env-1",
					InputMapping: entities.FlexibleStringMap{
						"email": "col-email",
					},
					OutputMapping: outputMapping,
				},
			},
			CellData: map[string]*entities.CellData{
				"col-email": {Value: "ada@example.com"},
			},
		}
	}

	t.Run("proxy call strips headers, status, and binary_data while extracting $.data.*", func(t *testing.T) {
		stubClient := &stubComposioClient{
			proxyFn: func(context.Context, composio.ExecuteProxyRequest) (*composio.ExecuteProxyResponse, error) {
				return &composio.ExecuteProxyResponse{
					Status:     200,
					Headers:    map[string]string{"set-cookie": "session=secret-cookie-leak", "x-internal": "secret-hdr"},
					BinaryData: &composio.ProxyBinaryData{ContentType: "application/octet-stream", Size: 12, URL: "https://internal.example/bin"},
					Data: map[string]any{
						"record": map[string]any{"id": "00QProxyEnv"},
					},
				}, nil
			},
		}
		actionCfg := `{"provider":"composio","mode":"proxy","method":"GET","endpoint":"/services/data/v61.0/sobjects/Lead/1"}`
		outputSchema := `[{"name":"lead_id","outputPath":"$.data.record.id"}]`
		eng, dataManager := setupEngine(t, actionCfg, outputSchema, stubClient)
		var savedCells []entities.CellData
		dataManager.EXPECT().BulkUpsertCells(mock.Anything, mock.Anything).RunAndReturn(func(_ context.Context, cells []entities.CellData) error {
			savedCells = append(savedCells, cells...)
			return nil
		})

		res, err := eng.Execute(context.Background(), makeReq(eng.logger, entities.FlexibleStringMap{"lead_id": "col-env"}))
		require.NoError(t, err)
		require.NotNil(t, res)
		assert.Equal(t, entities.CellStatusCompleted, res.Status)
		require.Len(t, savedCells, 1)
		assert.Equal(t, "00QProxyEnv", savedCells[0].Value)

		rawResp, ok := res.Metadata["raw_response"].(string)
		require.True(t, ok)
		var parsed map[string]any
		require.NoError(t, json.Unmarshal([]byte(rawResp), &parsed))
		assert.Equal(t, []string{"data"}, func() []string {
			keys := make([]string, 0, len(parsed))
			for k := range parsed {
				keys = append(keys, k)
			}
			return keys
		}())
		assert.NotContains(t, rawResp, "headers")
		assert.NotContains(t, rawResp, "binary_data")
		assert.NotContains(t, rawResp, "secret-cookie-leak")
		assert.NotContains(t, rawResp, "https://internal.example/bin")
	})

	t.Run("tool call strips successful, log_id, and session_info while extracting $.data.*", func(t *testing.T) {
		stubClient := &stubComposioClient{
			toolFn: func(context.Context, string, composio.ExecuteToolRequest) (*composio.ExecuteToolResponse, error) {
				return &composio.ExecuteToolResponse{
					Successful:  true,
					LogID:       "log_secret_123",
					SessionInfo: map[string]any{"session": "secret-session"},
					Data: map[string]any{
						"record": map[string]any{"id": "00QToolEnv"},
					},
				}, nil
			},
		}
		actionCfg := `{"provider":"composio","tool_slug":"SALESFORCE_CREATE_LEAD","arguments":{"Email":"{{email}}"}}`
		outputSchema := `[{"name":"lead_id","outputPath":"$.data.record.id"}]`
		eng, dataManager := setupEngine(t, actionCfg, outputSchema, stubClient)
		var savedCells []entities.CellData
		dataManager.EXPECT().BulkUpsertCells(mock.Anything, mock.Anything).RunAndReturn(func(_ context.Context, cells []entities.CellData) error {
			savedCells = append(savedCells, cells...)
			return nil
		})

		res, err := eng.Execute(context.Background(), makeReq(eng.logger, entities.FlexibleStringMap{"lead_id": "col-env"}))
		require.NoError(t, err)
		require.NotNil(t, res)
		assert.Equal(t, entities.CellStatusCompleted, res.Status)
		require.Len(t, savedCells, 1)
		assert.Equal(t, "00QToolEnv", savedCells[0].Value)

		rawResp, ok := res.Metadata["raw_response"].(string)
		require.True(t, ok)
		assert.NotContains(t, rawResp, "successful")
		assert.NotContains(t, rawResp, "log_id")
		assert.NotContains(t, rawResp, "session_info")
	})

	t.Run("empty map and nil resp.Data always preserve data key in envelope", func(t *testing.T) {
		for _, tc := range []struct {
			name     string
			mode     string
			dataVal  any
			expected string
		}{
			{name: "proxy empty map", mode: "proxy", dataVal: map[string]any{}, expected: `{"data":{}}`},
			{name: "proxy nil data", mode: "proxy", dataVal: nil, expected: `{"data":null}`},
			{name: "tool empty map", mode: "tool", dataVal: map[string]any{}, expected: `{"data":{}}`},
			{name: "tool nil data", mode: "tool", dataVal: nil, expected: `{"data":null}`},
		} {
			t.Run(tc.name, func(t *testing.T) {
				stubClient := &stubComposioClient{
					proxyFn: func(context.Context, composio.ExecuteProxyRequest) (*composio.ExecuteProxyResponse, error) {
						return &composio.ExecuteProxyResponse{
							Status:  200,
							Headers: map[string]string{"x-secret": "leak"},
							Data:    tc.dataVal,
						}, nil
					},
					toolFn: func(context.Context, string, composio.ExecuteToolRequest) (*composio.ExecuteToolResponse, error) {
						var m map[string]any
						if tc.dataVal != nil {
							m = tc.dataVal.(map[string]any)
						}
						return &composio.ExecuteToolResponse{
							Successful: true,
							LogID:      "log_leak",
							Data:       m,
						}, nil
					},
				}
				actionCfg := `{"provider":"composio","tool_slug":"SALESFORCE_CREATE_LEAD","arguments":{"Email":"{{email}}"}}`
				if tc.mode == "proxy" {
					actionCfg = `{"provider":"composio","mode":"proxy","method":"GET","endpoint":"/services/data/v61.0/sobjects/Lead/1"}`
				}
				eng, _ := setupEngine(t, actionCfg, `[{"name":"lead_id","outputPath":"$.data.id"}]`, stubClient)
				res, err := eng.Execute(context.Background(), makeReq(eng.logger, nil))
				require.NoError(t, err)
				require.NotNil(t, res)
				assert.Equal(t, entities.CellStatusCompleted, res.Status)
				assert.Equal(t, tc.expected, res.Metadata["raw_response"])
			})
		}
	})
}
