package middleware

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/gateway/interfaces"
)

// countingQuotaChecker allows `limit` hits per key, then denies with resetSec.
// An err, when set, is returned before any count.
type countingQuotaChecker struct {
	mu       sync.Mutex
	counts   map[string]int
	resetSec int
	err      error
	lastType interfaces.QuotaType
}

func (f *countingQuotaChecker) CheckQuota(ctx context.Context, key string, limit, nowSec, windowSec int, quotaType interfaces.QuotaType) (*interfaces.QuotaCheckResult, error) {
	if f.err != nil {
		return nil, f.err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.counts == nil {
		f.counts = map[string]int{}
	}
	f.counts[key]++
	f.lastType = quotaType
	used := f.counts[key]
	// HARD is the only quota type the Lua script denies. Anything else stays allowed.
	allowed := quotaType != interfaces.QuotaTypeHard || used <= limit
	return &interfaces.QuotaCheckResult{
		Allowed:   allowed,
		QuotaUsed: interfaces.QuotaUsage{Used: used},
		ResetSec:  f.resetSec,
	}, nil
}

func newWorkspaceLimitRouter(checker QuotaChecker, limit int, window time.Duration) *gin.Engine {
	gin.SetMode(gin.TestMode)
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	router := gin.New()
	router.Use(func(c *gin.Context) {
		if ws := c.GetHeader("X-Test-Workspace"); ws != "" {
			c.Set("workspace_id", ws)
		}
		c.Next()
	})
	router.Use(WorkspaceRateLimit(checker, logger, "run", limit, window))
	router.POST("/run", func(c *gin.Context) {
		c.String(http.StatusOK, "ok")
	})
	return router
}

func postRun(router *gin.Engine, workspaceID string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/run", nil)
	if workspaceID != "" {
		req.Header.Set("X-Test-Workspace", workspaceID)
	}
	router.ServeHTTP(w, req)
	return w
}

func TestWorkspaceRateLimit_BlocksOverLimit(t *testing.T) {
	window := 45 * time.Second
	checker := &countingQuotaChecker{resetSec: 12}
	router := newWorkspaceLimitRouter(checker, 2, window)

	for i := 1; i <= 2; i++ {
		w := postRun(router, "ws-1")
		assert.Equal(t, http.StatusOK, w.Code, "request %d", i)
	}

	w := postRun(router, "ws-1")
	assert.Equal(t, http.StatusTooManyRequests, w.Code)
	retry, err := strconv.Atoi(w.Header().Get("Retry-After"))
	require.NoError(t, err)
	assert.GreaterOrEqual(t, retry, 1)
	assert.LessOrEqual(t, retry, int(window.Seconds()))
}

func TestWorkspaceRateLimit_KeyedByWorkspace(t *testing.T) {
	checker := &countingQuotaChecker{resetSec: 10}
	router := newWorkspaceLimitRouter(checker, 1, time.Minute)

	assert.Equal(t, http.StatusOK, postRun(router, "ws-a").Code)
	assert.Equal(t, http.StatusTooManyRequests, postRun(router, "ws-a").Code)
	assert.Equal(t, http.StatusOK, postRun(router, "ws-b").Code)

	checker.mu.Lock()
	defer checker.mu.Unlock()
	assert.Equal(t, 2, checker.counts["rl:ws:ws-a:run"])
	assert.Equal(t, 1, checker.counts["rl:ws:ws-b:run"])
}

func TestWorkspaceRateLimit_FailsOpenOnError(t *testing.T) {
	checker := &countingQuotaChecker{err: io.EOF}
	router := newWorkspaceLimitRouter(checker, 1, time.Minute)

	w := postRun(router, "ws-1")
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "ok", w.Body.String())
}

func TestWorkspaceRateLimit_EmptyWorkspacePasses(t *testing.T) {
	checker := &countingQuotaChecker{resetSec: 10}
	router := newWorkspaceLimitRouter(checker, 1, time.Minute)

	w := postRun(router, "")
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "ok", w.Body.String())
	checker.mu.Lock()
	defer checker.mu.Unlock()
	assert.Empty(t, checker.counts)
}

func TestWorkspaceRateLimit_ZeroLimitDisables(t *testing.T) {
	checker := &countingQuotaChecker{resetSec: 10}
	router := newWorkspaceLimitRouter(checker, 0, time.Minute)

	assert.Equal(t, http.StatusOK, postRun(router, "ws-1").Code)
	checker.mu.Lock()
	defer checker.mu.Unlock()
	assert.Empty(t, checker.counts)
}
