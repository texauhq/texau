package middleware

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	datamocks "github.com/texauhq/texau-v3-workflows/services/backend/data/mocks"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// effectiveRows returns the row limit of a workspace that pays paidRows and has a plan with
// pendingRows pending.
func effectiveRows(t *testing.T, paidRows, pendingRows int) int {
	t.Helper()
	paid, pending := "plan-paid", "plan-pending"
	repo := &datamocks.RepositoryManager{}
	repo.On("GetSubscriptionByWorkspaceID", mock.Anything, "ws-1").Return(&models.Subscription{PlanId: &paid, PendingPlanId: &pending}, nil)
	repo.On("GetPlanWorkspaceEntitlement", mock.Anything, pending).Return(&models.PlanWorkspaceEntitlement{RowsPerTable: pendingRows}, nil)
	repo.On("GetWorkspaceEntitlement", mock.Anything, "ws-1").Return(&models.WorkspaceEntitlement{RowsPerTable: paidRows}, nil)
	ent, err := NewWorkspaceEntitlement(repo, clients.NewLogger(&entities.Config{LogLevel: "panic"}), nil).getEffectiveEntitlement(context.Background(), "ws-1")
	require.NoError(t, err)
	if plan, ok := ent.(*models.PlanWorkspaceEntitlement); ok {
		return plan.RowsPerTable
	}
	return ent.(*models.WorkspaceEntitlement).RowsPerTable
}

func TestEffectiveEntitlement_PendingDowngradeKeepsPaidPlan(t *testing.T) {
	assert.Equal(t, 50_000, effectiveRows(t, 50_000, 1_000))
}

func TestEffectiveEntitlement_PendingUpgradeWaitsForPayment(t *testing.T) {
	assert.Equal(t, 1_000, effectiveRows(t, 1_000, 50_000))
}
