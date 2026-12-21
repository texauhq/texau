package services

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

type scheduledJobValidationRepo struct {
	nopRepo
}

func (r *scheduledJobValidationRepo) GetWorkspaceByID(ctx context.Context, workspaceID string) (*models.Workspace, error) {
	return &models.Workspace{ID: workspaceID, OrgID: "org-1"}, nil
}

func (r *scheduledJobValidationRepo) GetTableByID(ctx context.Context, id string, workspaceID string) (*models.TableInstance, error) {
	return &models.TableInstance{
		ID:          id,
		WorkspaceID: workspaceID,
		IsActive:    true,
	}, nil
}

func (r *scheduledJobValidationRepo) GetAllTableColumns(ctx context.Context, tableID string, workspaceID string, filters *data.ColumnFilters) ([]models.TableColumn, error) {
	// Simulate "only static columns": querying runnable types returns no columns.
	return []models.TableColumn{}, nil
}

func (r *scheduledJobValidationRepo) GetColumnsByIDs(_ context.Context, ids []string, _ string) ([]models.TableColumn, error) {
	if slices.Contains(ids, "feed") {
		return []models.TableColumn{{ID: "feed", ColumnType: "datasource"}}, nil
	}
	return nil, nil
}

func (r *scheduledJobValidationRepo) GetScheduledJobByIDAndWorkspace(ctx context.Context, id, workspaceID string) (*models.ScheduledJob, error) {
	table, err := r.GetTableByID(ctx, "table-1", workspaceID)
	return &models.ScheduledJob{ID: id, TableInstanceID: table.ID, TableInstance: table}, err
}

func TestCreateScheduledJob_RejectsTableWithOnlyStaticColumns(t *testing.T) {
	svc := &service{
		repo: &scheduledJobValidationRepo{},
	}

	req := &requests.CreateScheduledJobRequest{
		Name:            "daily-run",
		TableInstanceID: "table-1",
		Mode:            models.ScheduledJobModeInterval,
	}

	_, err := svc.CreateScheduledJob(context.Background(), "ws-1", "user-1", req)
	if err == nil {
		t.Fatalf("expected error for table with only static columns, got nil")
	}

	if !strings.Contains(err.Error(), "only static columns") {
		t.Fatalf("expected static-column validation error, got: %v", err)
	}
}

func TestQA02ScheduledDatasourceRejectsRowScopeOnSave(t *testing.T) {
	svc := &service{repo: &scheduledJobValidationRepo{}}
	ctx := context.Background()
	const validation = "scheduled datasource columns do not support row filters or selected rows"
	for _, filter := range []map[string]any{
		{"columnIds": []string{"feed"}, "rowIds": []string{"a"}},
		{"columnIds": []string{"formula", "feed"}, "advancedFilter": map[string]any{
			"conditions": []any{map[string]any{"columnId": "count", "operator": "greater_than", "value": "100"}},
		}},
	} {
		_, err := svc.CreateScheduledJob(ctx, "ws-1", "user-1", &requests.CreateScheduledJobRequest{
			Name: "scheduled", TableInstanceID: "table-1", Filter: filter,
		})
		require.ErrorContains(t, err, validation)
		_, err = svc.UpdateScheduledJob(ctx, "ws-1", "schedule", "user-1", &requests.UpdateScheduledJobRequest{Filter: filter})
		require.ErrorContains(t, err, validation)
	}

	require.NoError(t, svc.validateScheduledJobFilter(ctx, "table-1", map[string]any{"columnIds": []string{"feed"}, "rowLimit": 20, "startingRow": 2}))
	require.NoError(t, svc.validateScheduledJobFilter(ctx, "table-1", map[string]any{"columnIds": []string{"formula"}, "rowIds": []string{"a"}}))
}
