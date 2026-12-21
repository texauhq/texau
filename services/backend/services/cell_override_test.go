package services

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

type cellOverrideRepoMock struct {
	updateCellRepoMock
}

func (r *cellOverrideRepoMock) BulkUpsertCellsVersioned(ctx context.Context, cells []*models.CellData) (map[string]int, map[string]*models.CellData, error) {
	args := r.Called(ctx, cells)
	versions, _ := args.Get(0).(map[string]int)
	olds, _ := args.Get(1).(map[string]*models.CellData)
	return versions, olds, args.Error(2)
}

func (r *cellOverrideRepoMock) SetCellManualOverride(ctx context.Context, rowID, columnID string, isManualOverride bool) (int, error) {
	args := r.Called(ctx, rowID, columnID, isManualOverride)
	return args.Int(0), args.Error(1)
}

func TestUpdateCell_SetsIsManualOverrideOnComputedColumn(t *testing.T) {
	repo := &cellOverrideRepoMock{}
	svc := &service{
		repo:   repo,
		logger: newTestLogger(),
	}

	now := time.Now()
	rowID := "11111111-1111-1111-1111-111111111111"
	colID := "22222222-2222-2222-2222-222222222222"
	tableID := "33333333-3333-3333-3333-333333333333"
	wsID := "44444444-4444-4444-4444-444444444444"

	repo.On("GetRowMetadataByIDs", mock.Anything, tableID, wsID, []string{rowID}).Return([]models.TableRow{
		{ID: rowID, CreatedAt: now, UpdatedAt: now, Version: 1},
	}, nil).Once()
	repo.On("GetColumnByTableIDAndColumnID", mock.Anything, tableID, colID).Return(&models.TableColumn{
		ID:              colID,
		TableInstanceID: tableID,
		ColumnType:      "derived",
	}, nil).Once()
	repo.On("GetAllTableColumns", mock.Anything, tableID, wsID, mock.Anything).Return([]models.TableColumn{}, nil).Maybe()

	var captured *models.CellData
	repo.On("UpsertCellVersioned", mock.Anything, mock.AnythingOfType("*models.CellData")).
		Run(func(args mock.Arguments) {
			captured = args.Get(1).(*models.CellData)
		}).
		Return(2, nil, nil).Once()

	res, err := svc.UpdateCell(context.Background(), tableID, wsID, "user-1", "org-1", rowID, colID, "manual-override", true)
	require.NoError(t, err)
	require.NotNil(t, captured)
	assert.True(t, captured.IsManualOverride, "manual edit on derived column must set isManualOverride=true")
	assert.False(t, captured.IsStale, "manual edit must clear isStale")

	cellMap, ok := res[colID].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, true, cellMap["isManualOverride"])
	assert.Equal(t, false, cellMap["isStale"])
}

func TestUpdateCell_ClearingCellClearsManualOverride(t *testing.T) {
	repo := &cellOverrideRepoMock{}
	svc := &service{
		repo:   repo,
		logger: newTestLogger(),
	}

	now := time.Now()
	rowID := "11111111-1111-1111-1111-111111111111"
	colID := "22222222-2222-2222-2222-222222222222"
	tableID := "33333333-3333-3333-3333-333333333333"
	wsID := "44444444-4444-4444-4444-444444444444"

	repo.On("GetRowMetadataByIDs", mock.Anything, tableID, wsID, []string{rowID}).Return([]models.TableRow{
		{ID: rowID, CreatedAt: now, UpdatedAt: now, Version: 2},
	}, nil).Once()
	repo.On("GetColumnByTableIDAndColumnID", mock.Anything, tableID, colID).Return(&models.TableColumn{
		ID:              colID,
		TableInstanceID: tableID,
		ColumnType:      "processor",
	}, nil).Once()

	var captured *models.CellData
	repo.On("UpsertCellVersioned", mock.Anything, mock.AnythingOfType("*models.CellData")).
		Run(func(args mock.Arguments) {
			captured = args.Get(1).(*models.CellData)
		}).
		Return(3, nil, nil).Once()

	_, err := svc.UpdateCell(context.Background(), tableID, wsID, "user-1", "org-1", rowID, colID, nil, true)
	require.NoError(t, err)
	require.NotNil(t, captured)
	assert.False(t, captured.IsManualOverride, "clearing a cell must unlock isManualOverride")
	assert.False(t, captured.IsStale)
}

func TestBulkUpdateCells_SetsIsManualOverrideOnComputedColumn(t *testing.T) {
	repo := &cellOverrideRepoMock{}
	svc := &service{
		repo:   repo,
		logger: newTestLogger(),
	}

	now := time.Now()
	rowID := "11111111-1111-1111-1111-111111111111"
	colID := "22222222-2222-2222-2222-222222222222"
	tableID := "33333333-3333-3333-3333-333333333333"
	wsID := "44444444-4444-4444-4444-444444444444"

	repo.On("GetRowMetadataByIDs", mock.Anything, tableID, wsID, []string{rowID}).Return([]models.TableRow{
		{ID: rowID, CreatedAt: now, UpdatedAt: now, Version: 1},
	}, nil).Once()
	repo.On("GetAllTableColumns", mock.Anything, tableID, wsID, mock.Anything).Return([]models.TableColumn{
		{ID: colID, TableInstanceID: tableID, ColumnType: "processor"},
	}, nil).Maybe()

	var captured []*models.CellData
	repo.On("BulkUpsertCellsVersioned", mock.Anything, mock.AnythingOfType("[]*models.CellData")).
		Run(func(args mock.Arguments) {
			captured = args.Get(1).([]*models.CellData)
		}).
		Return(map[string]int{rowID: 2}, map[string]*models.CellData{}, nil).Once()

	_, err := svc.BulkUpdateCells(context.Background(), tableID, wsID, "user-1", "org-1", &requests.BulkUpdateCellsRequest{
		Edits: []requests.BulkCellEdit{
			{RowID: rowID, ColumnID: colID, Value: "manual-bulk"},
		},
	})
	require.NoError(t, err)
	require.Len(t, captured, 1)
	assert.True(t, captured[0].IsManualOverride, "bulk manual edit on processor column must set isManualOverride=true")
	assert.False(t, captured[0].IsStale)
}

func TestUpdateCellWithOverride_ExplicitLockUnlock(t *testing.T) {
	repo := &cellOverrideRepoMock{}
	svc := &service{
		repo:   repo,
		logger: newTestLogger(),
	}

	now := time.Now()
	rowID := "11111111-1111-1111-1111-111111111111"
	colID := "22222222-2222-2222-2222-222222222222"
	tableID := "33333333-3333-3333-3333-333333333333"
	wsID := "44444444-4444-4444-4444-444444444444"

	repo.On("GetRowMetadataByIDs", mock.Anything, tableID, wsID, []string{rowID}).Return([]models.TableRow{
		{ID: rowID, CreatedAt: now, UpdatedAt: now, Version: 1},
	}, nil).Once()
	repo.On("GetColumnByTableIDAndColumnID", mock.Anything, tableID, colID).Return(&models.TableColumn{
		ID:              colID,
		TableInstanceID: tableID,
		ColumnType:      "derived",
	}, nil).Once()
	repo.On("GetAllTableColumns", mock.Anything, tableID, wsID, mock.Anything).Return([]models.TableColumn{}, nil).Maybe()

	var captured *models.CellData
	repo.On("UpsertCellVersioned", mock.Anything, mock.AnythingOfType("*models.CellData")).
		Run(func(args mock.Arguments) {
			captured = args.Get(1).(*models.CellData)
		}).
		Return(2, nil, nil).Once()

	unlock := false
	res, err := svc.UpdateCellWithOverride(context.Background(), tableID, wsID, "user-1", "org-1", rowID, colID, "unlocked-val", true, &unlock)
	require.NoError(t, err)
	require.NotNil(t, captured)
	assert.False(t, captured.IsManualOverride, "explicit isManualOverride=false must unlock cell")

	cellMap := res[colID].(map[string]interface{})
	assert.Equal(t, false, cellMap["isManualOverride"])
}

func TestWorkflowPayload_ForwardsForceRerun(t *testing.T) {
	svc := &service{}
	table := &models.TableInstance{ID: "tbl-1"}
	req := &requests.RunTableRequest{
		OrganizationID: "org-1",
		TargetType:     requests.JobTargetTypeColumn,
		ColumnIDs:      []string{"col-1"},
		ForceRerun:     true,
	}
	payload := svc.workflowPayload("job-1", "user-1", "ws-1", "solo_plan", table, req, []string{"col-1"}, []string{"row-1"})
	assert.True(t, payload.ForceRerun, "workflowPayload must forward ForceRerun from RunTableRequest")
}

func TestWorkflowPayload_ForwardsRecomputeFormulas(t *testing.T) {
	svc := &service{}
	table := &models.TableInstance{ID: "tbl-1"}
	req := &requests.RunTableRequest{
		OrganizationID:    "org-1",
		TargetType:        requests.JobTargetTypeColumn,
		ColumnIDs:         []string{"col-1"},
		RecomputeFormulas: true,
	}
	payload := svc.workflowPayload("job-1", "user-1", "ws-1", "solo_plan", table, req, []string{"col-1"}, []string{"row-1"})
	assert.True(t, payload.RecomputeFormulas, "workflowPayload must forward RecomputeFormulas")
	assert.False(t, payload.ForceRerun)
}

func TestSetCellManualOverride_DoesNotResetStatusOrTriggerDownstream(t *testing.T) {
	repo := &cellOverrideRepoMock{}
	svc := &service{
		repo:   repo,
		logger: newTestLogger(),
	}

	now := time.Now()
	rowID := "11111111-1111-1111-1111-111111111111"
	colID := "22222222-2222-2222-2222-222222222222"
	tableID := "33333333-3333-3333-3333-333333333333"
	wsID := "44444444-4444-4444-4444-444444444444"

	repo.On("GetRowMetadataByIDs", mock.Anything, tableID, wsID, []string{rowID}).Return([]models.TableRow{
		{ID: rowID, CreatedAt: now, UpdatedAt: now, Version: 4},
	}, nil).Once()
	repo.On("GetColumnByTableIDAndColumnID", mock.Anything, tableID, colID).Return(&models.TableColumn{
		ID:              colID,
		TableInstanceID: tableID,
		ColumnType:      "processor",
	}, nil).Once()
	repo.On("SetCellManualOverride", mock.Anything, rowID, colID, true).Return(5, nil).Once()

	res, err := svc.SetCellManualOverride(context.Background(), tableID, wsID, "user-1", rowID, colID, true, true)
	require.NoError(t, err)
	assert.Equal(t, 5, res["rowVersion"])
	cellMap, ok := res[colID].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, true, cellMap["isManualOverride"])

	// Must NOT call UpsertCellVersioned or GetAllTableColumns (downstream auto-trigger).
	repo.AssertNotCalled(t, "UpsertCellVersioned", mock.Anything, mock.Anything)
	repo.AssertNotCalled(t, "GetAllTableColumns", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	repo.AssertExpectations(t)
}
