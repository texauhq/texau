package services

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

type fillRateRepo struct {
	nopRepo
	calls       int
	workspaceID string
	minAttempts int
	since       time.Time
}

func (r *fillRateRepo) GetActionFillRates(_ context.Context, workspaceID string, since time.Time, minAttempts int) ([]models.ActionFillRate, error) {
	r.calls++
	r.workspaceID, r.since, r.minAttempts = workspaceID, since, minAttempts
	return []models.ActionFillRate{{ActionID: "a1", Attempts: 40, Found: 30, NotFound: 10, FillRate: 0.75}}, nil
}

func newFillRateService(repo *fillRateRepo) *service {
	return &service{
		repo:        repo,
		logger:      clients.NewLogger(&entities.Config{LogLevel: "error"}),
		redisClient: &memRedisClient{data: map[string]string{}},
	}
}

func TestGetActionFillRates_WorkspaceScopeIsNotCached(t *testing.T) {
	repo := &fillRateRepo{}
	svc := newFillRateService(repo)

	for range 2 {
		got, err := svc.GetActionFillRates(context.Background(), "ws-1", "workspace")
		require.NoError(t, err)
		require.Len(t, got, 1)
	}
	require.Equal(t, 2, repo.calls)
	require.Equal(t, "ws-1", repo.workspaceID)
	require.Equal(t, 1, repo.minAttempts)
	require.WithinDuration(t, time.Now().Add(-FillRateWindow), repo.since, time.Minute)
}

func TestGetActionFillRates_GlobalScopeIsCachedAndUnscoped(t *testing.T) {
	repo := &fillRateRepo{}
	svc := newFillRateService(repo)

	for range 2 {
		got, err := svc.GetActionFillRates(context.Background(), "ws-1", "global")
		require.NoError(t, err)
		require.Equal(t, 0.75, got[0].FillRate)
	}
	require.Equal(t, 1, repo.calls, "second call is served from Redis")
	require.Equal(t, "", repo.workspaceID, "global scope reads every workspace")
	require.Equal(t, globalFillRateMinAttempts, repo.minAttempts)
}

func TestGetActionFillRates_RejectsUnknownScope(t *testing.T) {
	_, err := newFillRateService(&fillRateRepo{}).GetActionFillRates(context.Background(), "ws-1", "galaxy")
	require.Error(t, err)
}
