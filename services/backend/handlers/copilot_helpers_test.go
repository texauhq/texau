package handlers

import (
	"context"
	"github.com/sirupsen/logrus"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/gateway/interfaces"
)

// fakeQuotaService is a hand-rolled fake for interfaces.QuotaService.
// Each test sets the relevant func; unset funcs panic to catch unexpected calls.
type fakeQuotaService struct {
	initiateFn func(ctx context.Context, orgID, workspaceID, metricKey, token string, delta int, fingerprint string, totalCells int) (*interfaces.ReserveDecision, error)
	finalizeFn func(ctx context.Context, orgID, workspaceID, metricKey, token string, actualUsed int) (*interfaces.FinalizeDecision, error)
}

func (f *fakeQuotaService) GetUsage(ctx context.Context, key string) (*interfaces.QuotaUsage, error) {
	panic("GetUsage not implemented in fake")
}

func (f *fakeQuotaService) TrackQuotaInitiate(ctx context.Context, orgID, workspaceID, metricKey, idempotencyToken string, delta int, fingerprint string, totalCells int) (*interfaces.ReserveDecision, error) {
	return f.initiateFn(ctx, orgID, workspaceID, metricKey, idempotencyToken, delta, fingerprint, totalCells)
}

func (f *fakeQuotaService) TrackQuotaSuccess(ctx context.Context, orgID, workspaceID, metricKey, idempotencyToken string, delta int, cellID string) (*interfaces.CommitDecision, error) {
	panic("TrackQuotaSuccess not implemented in fake")
}

func (f *fakeQuotaService) TrackQuotaFail(ctx context.Context, orgID, workspaceID, metricKey, idempotencyToken string, delta int, cellID string) (*interfaces.CancelDecision, error) {
	panic("TrackQuotaFail not implemented in fake")
}

func (f *fakeQuotaService) TrackQuotaJobFailed(ctx context.Context, orgID, workspaceID, metricKey, idempotencyToken string) (*interfaces.CancelDecision, error) {
	panic("TrackQuotaJobFailed not implemented in fake")
}

func (f *fakeQuotaService) TrackQuotaJobCompleted(ctx context.Context, orgID, workspaceID, metricKey, idempotencyToken string) (*interfaces.CommitDecision, error) {
	panic("TrackQuotaJobCompleted not implemented in fake")
}

func (f *fakeQuotaService) TrackQuotaJobCompletedForce(ctx context.Context, orgID, workspaceID, metricKey, idempotencyToken string) (*interfaces.CommitDecision, error) {
	panic("TrackQuotaJobCompletedForce not implemented in fake")
}

func (f *fakeQuotaService) TrackQuotaFinalize(ctx context.Context, orgID, workspaceID, metricKey, idempotencyToken string, actualUsed int) (*interfaces.FinalizeDecision, error) {
	return f.finalizeFn(ctx, orgID, workspaceID, metricKey, idempotencyToken, actualUsed)
}

func (f *fakeQuotaService) CheckQuota(ctx context.Context, key string, limit, windowSec int, quotaType interfaces.QuotaType) (*interfaces.QuotaCheckResult, error) {
	panic("CheckQuota not implemented in fake")
}

func (f *fakeQuotaService) GetRemainingCredits(ctx context.Context, orgID, workspaceID, metricKey string) (int, error) {
	panic("GetRemainingCredits not implemented in fake")
}

// newHandlerWithQuota builds a CopilotGRPCHandler wired with only a quota service and a
// silent logger. The other dependencies (service, repo, formula, storage) stay nil because
// the Credits RPCs we test don't touch them.
func newHandlerWithQuota(quota interfaces.QuotaService) *CopilotGRPCHandler {
	lr := logrus.New()
	lr.SetOutput(discardWriter{})
	return &CopilotGRPCHandler{
		quota: quota,
		repo: &fakeCopilotRepo{
			ws:      &models.Workspace{ID: "ws-1", OrgID: "org-1", IsActive: true},
			members: map[string]models.WorkspaceRole{"editor": models.WorkspaceRoleEditor},
		},
		logger: &clients.Logger{Logger: lr},
	}
}
