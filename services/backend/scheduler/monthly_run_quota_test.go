package scheduler

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

type quotaRepoFake struct {
	data.RepositoryManager
	entitlements map[string]*models.WorkspaceEntitlement
}

func (r *quotaRepoFake) GetWorkspaceEntitlement(_ context.Context, wsID string) (*models.WorkspaceEntitlement, error) {
	return r.entitlements[wsID], nil
}

type quotaRedisFake struct {
	mu       sync.Mutex
	counters map[string]int64
	seenKeys map[string]bool
	incrErr  error
}

func newQuotaRedisFake() *quotaRedisFake {
	return &quotaRedisFake{
		counters: make(map[string]int64),
		seenKeys: make(map[string]bool),
	}
}

func (r *quotaRedisFake) Get(_ context.Context, _ string) (string, error)           { return "", redis.Nil }
func (r *quotaRedisFake) Set(_ context.Context, _, _ string, _ time.Duration) error { return nil }
func (r *quotaRedisFake) Del(_ context.Context, _ ...string) error                  { return nil }
func (r *quotaRedisFake) GetDel(_ context.Context, _ string) (string, error)        { return "", nil }
func (r *quotaRedisFake) Exists(_ context.Context, _ ...string) (int64, error)      { return 0, nil }
func (r *quotaRedisFake) Publish(_ context.Context, _, _ string) error              { return nil }
func (r *quotaRedisFake) Close() error                                              { return nil }
func (r *quotaRedisFake) GetRawClient() *redis.Client                               { return nil }
func (r *quotaRedisFake) DeleteByPattern(_ context.Context, _ string) error         { return nil }
func (r *quotaRedisFake) SetNX(_ context.Context, key, _ string, _ time.Duration) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.seenKeys[key] {
		return false, nil
	}
	r.seenKeys[key] = true
	return true, nil
}
func (r *quotaRedisFake) IncrExpire(_ context.Context, key string, _ time.Duration) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.incrErr != nil {
		return 0, r.incrErr
	}
	r.counters[key]++
	return r.counters[key], nil
}

func TestCheckMonthlyScheduledRunQuota(t *testing.T) {
	ctx := context.Background()
	limit := 2
	repo := &quotaRepoFake{
		entitlements: map[string]*models.WorkspaceEntitlement{
			"ws-plat": {
				WorkspaceID:           "ws-plat",
				PlanKey:               "platform_plan",
				ScheduledRunsPerMonth: &limit,
			},
			"ws-self": {
				WorkspaceID:           "ws-self",
				PlanKey:               "self_host_plan",
				ScheduledRunsPerMonth: &limit, // must still be ignored
			},
			"ws-nil": {
				WorkspaceID: "ws-nil",
				PlanKey:     "enterprise_plan",
			},
		},
	}
	rds := newQuotaRedisFake()
	w := &Worker{
		repo:   repo,
		redis:  rds,
		logger: clients.NewLogger(&entities.Config{LogLevel: "error"}),
	}

	exceeded, reason := w.checkMonthlyScheduledRunQuota(ctx, "ws-plat")
	assert.False(t, exceeded)
	assert.Empty(t, reason)

	exceeded, _ = w.checkMonthlyScheduledRunQuota(ctx, "ws-plat")
	assert.False(t, exceeded)

	exceeded, reason = w.checkMonthlyScheduledRunQuota(ctx, "ws-plat")
	assert.True(t, exceeded)
	assert.Contains(t, reason, "2")

	// Self-host and nil-limit bypass
	exceeded, _ = w.checkMonthlyScheduledRunQuota(ctx, "ws-self")
	assert.False(t, exceeded)
	exceeded, _ = w.checkMonthlyScheduledRunQuota(ctx, "ws-nil")
	assert.False(t, exceeded)

	// Redis failure fails open
	rds.incrErr = errors.New("redis down")
	exceeded, _ = w.checkMonthlyScheduledRunQuota(ctx, "ws-plat")
	assert.False(t, exceeded)
}
