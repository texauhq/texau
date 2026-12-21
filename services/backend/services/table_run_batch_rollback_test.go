package services

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/gateway"
	"github.com/texauhq/texau-v3-workflows/services/backend/gateway/interfaces"
)

// denySecondQuota reserves the first batch, then reports the credits as gone.
type denySecondQuota struct {
	releasedHolds
	initiated []string
}

func (q *denySecondQuota) TrackQuotaInitiate(_ context.Context, _, _, _, token string, _ int, _ string, _ int) (*interfaces.ReserveDecision, error) {
	q.initiated = append(q.initiated, token)
	return &interfaces.ReserveDecision{Allowed: len(q.initiated) == 1}, nil
}

// A denial on batch 2 must give batch 1's credit hold back and fail its queue row.
func TestCreateJobBatches_LaterBatchFailureReleasesEarlierReservations(t *testing.T) {
	t.Setenv(maxRowsPerBatchEnvKey, "1")
	repo := &statusRepo{statuses: map[string]string{}}
	quota := &denySecondQuota{}
	svc := &service{
		config:  &entities.Config{},
		repo:    repo,
		logger:  clients.NewLogger(&entities.Config{LogLevel: "error"}),
		gateway: &gateway.Gateway{QuotaService: quota},
	}
	table := &models.TableInstance{ID: "t1", WorkspaceID: "ws1", Columns: []models.TableColumn{{ID: "c1", ColumnType: "processor"}}}
	req := &requests.RunTableRequest{OrganizationID: "org-1", TargetType: requests.JobTargetTypeColumn, ColumnIDs: []string{"c1"}, JobType: "run"}

	batches, err := svc.createJobBatches(context.Background(), table, "u1", "ws1", "plan", req, []string{"r1", "r2"}, []string{"c1"}, nil)

	require.Error(t, err)
	require.Empty(t, batches)
	require.Len(t, quota.initiated, 2)
	require.Equal(t, quota.initiated[:1], quota.jobIDs, "the first batch's hold must be released")
	require.Equal(t, "failed", repo.statuses[quota.initiated[0]])
}
