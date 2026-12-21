package processor

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/mocks"
	"github.com/texauhq/texau-v3-workflows/services/workflow/provider_cache"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

type nopNotFoundCacheRepo struct{}

func (n *nopNotFoundCacheRepo) Get(_ context.Context, _, _, _ string) (*entities.EnrichmentCache, error) {
	return nil, nil
}
func (n *nopNotFoundCacheRepo) Set(_ context.Context, _ *entities.EnrichmentCache) error { return nil }
func (n *nopNotFoundCacheRepo) SetRevalidating(_ context.Context, _ string, _ bool) error {
	return nil
}
func (n *nopNotFoundCacheRepo) IncrementHitCount(_ context.Context, _ string) error { return nil }
func (n *nopNotFoundCacheRepo) DeleteExpired(_ context.Context) (int64, error)      { return 0, nil }
func (n *nopNotFoundCacheRepo) GetByProviderActionType(_ context.Context, _, _ string) ([]*entities.EnrichmentCache, error) {
	return nil, nil
}
func (n *nopNotFoundCacheRepo) DeleteByProviderActionType(_ context.Context, _, _ string) (int64, error) {
	return 0, nil
}
func (n *nopNotFoundCacheRepo) GetStaleRevalidatingEntries(_ context.Context, _ int) ([]*entities.EnrichmentCache, error) {
	return nil, nil
}

type memNotFoundRedis struct {
	stubRedisClient
	mu      sync.Mutex
	data    map[string]string
	xevents []map[string]interface{}
}

func newMemNotFoundRedis() *memNotFoundRedis {
	return &memNotFoundRedis{data: make(map[string]string)}
}

func (r *memNotFoundRedis) XAdd(_ context.Context, _ string, values map[string]interface{}) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.xevents = append(r.xevents, values)
	return "1-0", nil
}

func (r *memNotFoundRedis) Get(_ context.Context, key string, dest *string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	v, ok := r.data[key]
	if !ok {
		return assert.AnError
	}
	if dest != nil {
		*dest = v
	}
	return nil
}

func (r *memNotFoundRedis) Set(_ context.Context, key string, value string, _ time.Duration) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.data[key] = value
	return nil
}

func (r *memNotFoundRedis) Delete(_ context.Context, keys ...string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, k := range keys {
		delete(r.data, k)
	}
	return nil
}

func (r *memNotFoundRedis) Keys(_ context.Context, _ string) ([]string, error) {
	return nil, nil
}

func TestIsCacheNotFoundEnabled(t *testing.T) {
	assert.False(t, isCacheNotFoundEnabled(nil))
	assert.False(t, isCacheNotFoundEnabled(&utils.ExecutionRequest{}))
	assert.False(t, isCacheNotFoundEnabled(&utils.ExecutionRequest{
		Node: &entities.Node{ColumnConfig: &entities.ColumnConfig{}},
	}))
	assert.True(t, isCacheNotFoundEnabled(&utils.ExecutionRequest{
		Node: &entities.Node{ColumnConfig: &entities.ColumnConfig{CacheNotFound: true}},
	}))
	assert.False(t, isCacheNotFoundEnabled(&utils.ExecutionRequest{
		Node: &entities.Node{ColumnConfig: &entities.ColumnConfig{CacheNotFound: false}},
	}))
}

func TestExecute_NotFoundCache_404StoresAndHitCancelsCredits(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	actionID := "action-nf-cache"
	actionConfig := `{"url":"https://example.com/enrich","method":"GET","retryConfig":{"maxRetries":0,"retryDelay":0}}`

	cache := mocks.NewMockRedisCacheManager(t)
	cache.EXPECT().GetActionRegistry(mock.Anything, actionID).Return(&entities.ActionRegistry{
		ID:                   actionID,
		PackageID:            "pkg-nf",
		ActionKey:            "enrich_person",
		Categories:           []string{"enrichment"},
		IsActive:             true,
		ActionConfig:         &actionConfig,
		InputParameterSchema: `[{"name":"email","type":"text"}]`,
		PricingConfig:        `{"credits":{"basic":2.0}}`,
	}, nil)
	cache.EXPECT().GetActionPackage(mock.Anything, "pkg-nf").Return(&entities.ActionPackage{
		ID:         "pkg-nf",
		PackageKey: "apollo",
		AuthConfig: "",
	}, nil)

	httpCalls := 0
	httpClient := &http.Client{Transport: creditTestTransport(func(req *http.Request) (*http.Response, error) {
		httpCalls++
		return &http.Response{
			StatusCode: http.StatusNotFound,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"error":"not found"}`)),
			Request:    req,
		}, nil
	})}

	redisStore := newMemNotFoundRedis()
	ecm := provider_cache.NewEnrichmentCacheManager(&nopNotFoundCacheRepo{}, redisStore, logger)

	engine := &Engine{
		cacheManager:           cache,
		redisClient:            redisStore,
		enrichmentCacheManager: ecm,
		logger:                 logger,
		httpClient:             httpClient,
		authHelper:             utils.NewAuthHelper(logger, httpClient),
		config:                 &entities.Config{LogLevel: "error"},
	}

	mkReq := func(rowID string, acc *int64) *utils.ExecutionRequest {
		return &utils.ExecutionRequest{
			JobID:             "job-nf",
			RowId:             rowID,
			OrganizationID:    "org-1",
			WorkspaceID:       "ws-nf",
			UserID:            "user-1",
			TableID:           "table-1",
			CreditAccumulator: acc,
			Node: &entities.Node{
				ID: "col-nf",
				ColumnConfig: &entities.ColumnConfig{
					ActionID:      actionID,
					CacheNotFound: true,
					InputMapping:  entities.FlexibleStringMap{"email": "col-email"},
				},
			},
			CellData: map[string]*entities.CellData{
				"col-email": {Value: "missing@acme.com"},
			},
		}
	}

	// 1. Live 404 stores the 48h not_found cache entry and cancels credits.
	var acc1 int64
	res1, err := engine.Execute(context.Background(), mkReq("row-1", &acc1))
	require.NoError(t, err)
	require.NotNil(t, res1)
	assert.Equal(t, entities.CellStatusNotFound, res1.Status)
	assert.Equal(t, 1, httpCalls)
	assert.Equal(t, int64(0), acc1)

	// Wait briefly for the async SetNotFound goroutine to populate Redis L1.
	require.Eventually(t, func() bool {
		redisStore.mu.Lock()
		defer redisStore.mu.Unlock()
		return len(redisStore.data) > 0
	}, time.Second, 10*time.Millisecond)

	// 2. Second request hits the 48h not_found cache without calling HTTP, and cancels reserved credits.
	var acc2 int64
	res2, err := engine.Execute(context.Background(), mkReq("row-2", &acc2))
	require.NoError(t, err)
	require.NotNil(t, res2)
	assert.Equal(t, entities.CellStatusNotFound, res2.Status)
	assert.Equal(t, 1, httpCalls)
	assert.Equal(t, int64(0), acc2)
	assert.Equal(t, true, res2.Metadata["cached_not_found"])
}
