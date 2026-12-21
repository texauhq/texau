package services

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

type stubEventProducer struct {
	mu                       sync.Mutex
	publishTableExecutionErr error
	publishTableExecutionCnt int
	lastPayload              *events.TableExecutionPayload
}

func (s *stubEventProducer) PublishEvent(_ context.Context, _ string, _ interface{}) error {
	return nil
}

func (s *stubEventProducer) PublishTableExecution(_ context.Context, payload *events.TableExecutionPayload) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.publishTableExecutionCnt++
	s.lastPayload = payload
	return s.publishTableExecutionErr
}

func (s *stubEventProducer) PublishTableExecutionCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.publishTableExecutionCnt
}

func (s *stubEventProducer) LastPayload() *events.TableExecutionPayload {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastPayload
}

func (s *stubEventProducer) PublishCSVImport(_ context.Context, _ *events.CSVImportPayload) error {
	return nil
}

func (s *stubEventProducer) PublishCSVExport(_ context.Context, _ *events.ExportJobEvent) error {
	return nil
}

func (s *stubEventProducer) PublishNotification(_ context.Context, _ *events.NotificationPayload) error {
	return nil
}

func (s *stubEventProducer) PublishTTLDelete(_ context.Context, _ *events.TTLDeletePayload) error {
	return nil
}

func (s *stubEventProducer) PublishWebhookEvent(_ context.Context, _ string, _ *events.WebhookEventPayload) error {
	return nil
}

func (s *stubEventProducer) PublishSendEmail(_ context.Context, _ *events.SendEmailPayload) error {
	return nil
}

func (s *stubEventProducer) PublishTableData(_ context.Context, _ *events.TableDataEventPayload) error {
	return nil
}

type updateCellRepoMock struct {
	nopRepo
	mock.Mock
}

func (r *updateCellRepoMock) GetRowMetadataByIDs(ctx context.Context, tableID string, workspaceID string, rowIDs []string) ([]models.TableRow, error) {
	args := r.Called(ctx, tableID, workspaceID, rowIDs)
	if rows, ok := args.Get(0).([]models.TableRow); ok {
		return rows, args.Error(1)
	}
	return nil, args.Error(1)
}

func (r *updateCellRepoMock) GetColumnByTableIDAndColumnID(ctx context.Context, tableID string, columnID string) (*models.TableColumn, error) {
	args := r.Called(ctx, tableID, columnID)
	if col, ok := args.Get(0).(*models.TableColumn); ok {
		return col, args.Error(1)
	}
	return nil, args.Error(1)
}

func (r *updateCellRepoMock) UpsertCellVersioned(ctx context.Context, cell *models.CellData) (int, *models.CellData, error) {
	args := r.Called(ctx, cell)
	old, _ := args.Get(1).(*models.CellData)
	return args.Int(0), old, args.Error(2)
}

func (r *updateCellRepoMock) GetAllTableColumns(ctx context.Context, tableID string, workspaceID string, filters *data.ColumnFilters) ([]models.TableColumn, error) {
	args := r.Called(ctx, tableID, workspaceID, filters)
	if cols, ok := args.Get(0).([]models.TableColumn); ok {
		return cols, args.Error(1)
	}
	return nil, args.Error(1)
}

func (r *updateCellRepoMock) GetTableColumnNameMetadata(ctx context.Context, tableID string, workspaceID string) ([]models.TableColumn, error) {
	return r.GetAllTableColumns(ctx, tableID, workspaceID, nil)
}

func (r *updateCellRepoMock) GetTableByIDWithColumns(ctx context.Context, id string, workspaceID string) (*models.TableInstance, error) {
	args := r.Called(ctx, id, workspaceID)
	if table, ok := args.Get(0).(*models.TableInstance); ok {
		return table, args.Error(1)
	}
	return nil, args.Error(1)
}

func (r *updateCellRepoMock) GetRowsByIDs(ctx context.Context, tableID string, workspaceID string, rowIDs []string) ([]models.TableRow, error) {
	args := r.Called(ctx, tableID, workspaceID, rowIDs)
	if rows, ok := args.Get(0).([]models.TableRow); ok {
		return rows, args.Error(1)
	}
	return nil, args.Error(1)
}

func (r *updateCellRepoMock) GetSubscriptionByWorkspaceID(ctx context.Context, workspaceID string) (*models.Subscription, error) {
	args := r.Called(ctx, workspaceID)
	if sub, ok := args.Get(0).(*models.Subscription); ok {
		return sub, args.Error(1)
	}
	return nil, args.Error(1)
}

func (r *updateCellRepoMock) CreateJobQueue(ctx context.Context, job *models.JobQueue) error {
	args := r.Called(ctx, job)
	return args.Error(0)
}

func (r *updateCellRepoMock) GetWorkspaceByID(ctx context.Context, workspaceID string) (*models.Workspace, error) {
	args := r.Called(ctx, workspaceID)
	if ws, ok := args.Get(0).(*models.Workspace); ok {
		return ws, args.Error(1)
	}
	return nil, args.Error(1)
}

func (r *updateCellRepoMock) GetUserByID(ctx context.Context, id string) (*models.User, error) {
	args := r.Called(ctx, id)
	if user, ok := args.Get(0).(*models.User); ok {
		return user, args.Error(1)
	}
	return nil, args.Error(1)
}

func (r *updateCellRepoMock) CreateAuditLog(ctx context.Context, log models.AuditLog) error {
	args := r.Called(ctx, log)
	return args.Error(0)
}

func newUpdateCellTestService(repo *updateCellRepoMock, producer *stubEventProducer) *service {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	features := edition.Defaults(edition.Hosted)
	features.BillingEnabled = false
	return &service{
		config:        &entities.Config{Features: features},
		repo:          repo,
		logger:        logger,
		eventProducer: producer,
	}
}

func TestUpdateCell_AutoTriggerFalse_DoesNotRunTable(t *testing.T) {
	ctx := context.Background()
	repo := &updateCellRepoMock{}
	producer := &stubEventProducer{}
	svc := newUpdateCellTestService(repo, producer)

	tableID := "table-1"
	workspaceID := "workspace-1"
	rowID := "row-1"
	columnID := "col-1"
	now := time.Now()

	repo.On("GetRowMetadataByIDs", mock.Anything, tableID, workspaceID, []string{rowID}).
		Return([]models.TableRow{{ID: rowID, CreatedAt: now, UpdatedAt: now}}, nil).Once()
	repo.On("GetColumnByTableIDAndColumnID", mock.Anything, tableID, columnID).
		Return(&models.TableColumn{ID: columnID, TableInstanceID: tableID}, nil).Once()
	repo.On("UpsertCellVersioned", mock.Anything, mock.AnythingOfType("*models.CellData")).Return(2, nil, nil).Once()
	repo.On("GetAllTableColumns", mock.Anything, tableID, workspaceID, mock.MatchedBy(func(filters *data.ColumnFilters) bool {
		return filters != nil &&
			len(filters.ColumnTypes) == 3 &&
			filters.ColumnTypes[0] == "processor" &&
			filters.ColumnTypes[1] == "derived" &&
			filters.ColumnTypes[2] == "out"
	})).Return([]models.TableColumn{}, nil).Once()

	resp, err := svc.UpdateCell(ctx, tableID, workspaceID, "user-1", "org-1", rowID, columnID, " value ", true)
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, rowID, resp["id"])
	assert.Equal(t, 0, producer.PublishTableExecutionCount())

	repo.AssertExpectations(t)
}

func TestUpdateCell_EmptyValue_SkipsRunEligibilityCheck(t *testing.T) {
	ctx := context.Background()
	repo := &updateCellRepoMock{}
	producer := &stubEventProducer{}
	svc := newUpdateCellTestService(repo, producer)

	tableID := "table-empty"
	workspaceID := "workspace-empty"
	rowID := "row-empty"
	columnID := "col-empty"
	now := time.Now()

	repo.On("GetRowMetadataByIDs", mock.Anything, tableID, workspaceID, []string{rowID}).
		Return([]models.TableRow{{ID: rowID, CreatedAt: now, UpdatedAt: now}}, nil).Once()
	repo.On("GetColumnByTableIDAndColumnID", mock.Anything, tableID, columnID).
		Return(&models.TableColumn{ID: columnID, TableInstanceID: tableID}, nil).Once()
	repo.On("UpsertCellVersioned", mock.Anything, mock.AnythingOfType("*models.CellData")).Return(2, nil, nil).Once()

	resp, err := svc.UpdateCell(ctx, tableID, workspaceID, "user-empty", "org-empty", rowID, columnID, "   ", true)
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, 0, producer.PublishTableExecutionCount())

	repo.AssertExpectations(t)
}

func TestUpdateCell_AutoTriggerTrue_RunsDownstreamForSameRow(t *testing.T) {
	ctx := context.Background()
	repo := &updateCellRepoMock{}
	producer := &stubEventProducer{}
	svc := newUpdateCellTestService(repo, producer)

	tableID := "table-2"
	workspaceID := "workspace-2"
	userID := "user-2"
	orgID := "org-2"
	rowID := "row-2"
	columnID := "col-2"
	now := time.Now()

	repo.On("GetRowMetadataByIDs", mock.Anything, tableID, workspaceID, []string{rowID}).
		Return([]models.TableRow{{ID: rowID, CreatedAt: now, UpdatedAt: now}}, nil).Once()
	repo.On("GetColumnByTableIDAndColumnID", mock.Anything, tableID, columnID).
		Return(&models.TableColumn{
			ID:              columnID,
			TableInstanceID: tableID,
			ColumnType:      "static",
		}, nil).Once()
	repo.On("UpsertCellVersioned", mock.Anything, mock.AnythingOfType("*models.CellData")).Return(2, nil, nil).Once()
	dependentColumnID := "processor-col-2"
	repo.On("GetAllTableColumns", mock.Anything, tableID, workspaceID, mock.MatchedBy(func(filters *data.ColumnFilters) bool {
		return filters != nil &&
			len(filters.ColumnTypes) == 3 &&
			filters.ColumnTypes[0] == "processor" &&
			filters.ColumnTypes[1] == "derived" &&
			filters.ColumnTypes[2] == "out"
	})).Return([]models.TableColumn{
		{
			ID:         dependentColumnID,
			ColumnType: "processor",
			ProcessorConfig: map[string]interface{}{
				"run_settings": map[string]interface{}{
					"auto_trigger": true,
					"depends_on":   []interface{}{columnID},
				},
			},
		},
	}, nil).Once()

	repo.On("GetTableByIDWithColumns", mock.Anything, tableID, workspaceID).
		Return(&models.TableInstance{
			ID:                 tableID,
			WorkspaceID:        workspaceID,
			Name:               "Test Table",
			IsActive:           true,
			CreditCostEstimate: 1,
			Columns: []models.TableColumn{
				{ID: dependentColumnID, ColumnType: "processor"},
			},
		}, nil).Once()
	repo.On("GetRowsByIDs", mock.Anything, tableID, workspaceID, []string{rowID}).
		Return([]models.TableRow{{ID: rowID}}, nil).Once()
	repo.On("GetSubscriptionByWorkspaceID", mock.Anything, workspaceID).Return((*models.Subscription)(nil), errors.New("no subscription")).Once()
	repo.On("GetWorkspaceByID", mock.Anything, workspaceID).Return((*models.Workspace)(nil), nil).Maybe()
	repo.On("CreateJobQueue", mock.Anything, mock.AnythingOfType("*models.JobQueue")).Return(nil).Once()

	resp, err := svc.UpdateCell(ctx, tableID, workspaceID, userID, orgID, rowID, columnID, "hello", true)
	require.NoError(t, err)
	require.NotNil(t, resp)
	require.Eventually(t, func() bool {
		return producer.PublishTableExecutionCount() == 1
	}, time.Second, 10*time.Millisecond)
	lastPayload := producer.LastPayload()
	require.NotNil(t, lastPayload)
	assert.Equal(t, tableID, lastPayload.TableInstanceID)
	assert.Equal(t, userID, lastPayload.UserID)
	assert.Equal(t, orgID, lastPayload.OrganizationID)
	assert.Equal(t, workspaceID, lastPayload.WorkspaceID)
	assert.Equal(t, []string{rowID}, lastPayload.RowIDs)
	assert.True(t, lastPayload.RunDownstream)
	if assert.NotNil(t, lastPayload.ColumnID) {
		assert.Equal(t, dependentColumnID, *lastPayload.ColumnID)
	}

	repo.AssertExpectations(t)
}

func TestUpdateCell_AutoTriggerFailure_IsBestEffort(t *testing.T) {
	ctx := context.Background()
	repo := &updateCellRepoMock{}
	producer := &stubEventProducer{publishTableExecutionErr: errors.New("publish failed")}
	svc := newUpdateCellTestService(repo, producer)

	tableID := "table-3"
	workspaceID := "workspace-3"
	userID := "user-3"
	orgID := "org-3"
	rowID := "row-3"
	columnID := "col-3"
	now := time.Now()

	repo.On("GetRowMetadataByIDs", mock.Anything, tableID, workspaceID, []string{rowID}).
		Return([]models.TableRow{{ID: rowID, CreatedAt: now, UpdatedAt: now}}, nil).Once()
	repo.On("GetColumnByTableIDAndColumnID", mock.Anything, tableID, columnID).
		Return(&models.TableColumn{
			ID:              columnID,
			TableInstanceID: tableID,
			ColumnType:      "static",
		}, nil).Once()
	repo.On("UpsertCellVersioned", mock.Anything, mock.AnythingOfType("*models.CellData")).Return(2, nil, nil).Once()
	dependentColumnID := "processor-col-3"
	repo.On("GetAllTableColumns", mock.Anything, tableID, workspaceID, mock.MatchedBy(func(filters *data.ColumnFilters) bool {
		return filters != nil &&
			len(filters.ColumnTypes) == 3 &&
			filters.ColumnTypes[0] == "processor" &&
			filters.ColumnTypes[1] == "derived" &&
			filters.ColumnTypes[2] == "out"
	})).Return([]models.TableColumn{
		{
			ID:         dependentColumnID,
			ColumnType: "processor",
			ProcessorConfig: map[string]interface{}{
				"run_settings": map[string]interface{}{
					"auto_trigger": true,
					"depends_on":   []interface{}{columnID},
				},
			},
		},
	}, nil).Once()

	repo.On("GetTableByIDWithColumns", mock.Anything, tableID, workspaceID).
		Return(&models.TableInstance{
			ID:                 tableID,
			WorkspaceID:        workspaceID,
			Name:               "Test Table",
			IsActive:           true,
			CreditCostEstimate: 1,
			Columns: []models.TableColumn{
				{ID: dependentColumnID, ColumnType: "processor"},
			},
		}, nil).Once()
	repo.On("GetRowsByIDs", mock.Anything, tableID, workspaceID, []string{rowID}).
		Return([]models.TableRow{{ID: rowID}}, nil).Once()
	repo.On("GetSubscriptionByWorkspaceID", mock.Anything, workspaceID).Return((*models.Subscription)(nil), errors.New("no subscription")).Once()
	repo.On("GetWorkspaceByID", mock.Anything, workspaceID).Return((*models.Workspace)(nil), nil).Maybe()
	repo.On("CreateJobQueue", mock.Anything, mock.AnythingOfType("*models.JobQueue")).Return(nil).Once()

	resp, err := svc.UpdateCell(ctx, tableID, workspaceID, userID, orgID, rowID, columnID, "hello", true)
	require.NoError(t, err)
	require.NotNil(t, resp)
	require.Eventually(t, func() bool {
		return producer.PublishTableExecutionCount() == 1
	}, time.Second, 10*time.Millisecond)

	repo.AssertExpectations(t)
}

func TestFindFirstAutoTriggerTargetColumnID_ReadsAllConfigBuckets(t *testing.T) {
	svc := &service{}
	repo := &updateCellRepoMock{}
	svc.repo = repo
	ctx := context.Background()

	tableID := "table-config-buckets"
	workspaceID := "workspace-config-buckets"
	editedColumnID := "edited-col"

	repo.On("GetAllTableColumns", mock.Anything, tableID, workspaceID, mock.MatchedBy(func(filters *data.ColumnFilters) bool {
		return filters != nil &&
			len(filters.ColumnTypes) == 3 &&
			filters.ColumnTypes[0] == "processor" &&
			filters.ColumnTypes[1] == "derived" &&
			filters.ColumnTypes[2] == "out"
	})).Return([]models.TableColumn{
		{
			ID:          "processor-target",
			ColumnOrder: 4,
			ColumnType:  "processor",
			ProcessorConfig: map[string]interface{}{
				"run_settings": map[string]interface{}{
					"auto_trigger": true,
					"depends_on":   []interface{}{editedColumnID},
				},
			},
		},
		{
			ID:          "datasource-target",
			ColumnOrder: 1,
			ColumnType:  "datasource",
			DatasourceConfig: map[string]interface{}{
				"run_settings": map[string]interface{}{
					"auto_trigger":    true,
					"trigger_columns": []interface{}{editedColumnID},
				},
			},
		},
		{
			ID:          "derived-non-target",
			ColumnOrder: 2,
			ColumnType:  "derived",
			DerivedConfig: map[string]interface{}{
				"run_settings": map[string]interface{}{
					"auto_trigger": true,
					"depends_on":   []interface{}{"another-col"},
				},
			},
		},
		{
			ID:          "out-target",
			ColumnOrder: 3,
			ColumnType:  "out",
			OutConfig: map[string]interface{}{
				"run_settings": map[string]interface{}{
					"auto_trigger": true,
					"depends_on":   []interface{}{editedColumnID},
				},
			},
		},
	}, nil).Once()

	target, err := svc.findFirstAutoTriggerTargetColumnID(ctx, tableID, workspaceID, editedColumnID)
	require.NoError(t, err)
	require.NotNil(t, target)
	assert.Equal(t, "datasource-target", *target)
	repo.AssertExpectations(t)
}

func TestExtractRunSettingsFromColumn_UnwrapsPointerWrappedBytes(t *testing.T) {
	cfg := map[string]interface{}{
		"run_settings": map[string]interface{}{
			"auto_trigger": true,
			"depends_on":   []interface{}{"col-a"},
		},
	}
	b, err := json.Marshal(cfg)
	require.NoError(t, err)

	bPtr := &b                 // *[]byte
	inner := interface{}(bPtr) // interface{} holding *[]byte
	outer := &inner            // *interface{}

	runSettings := extractRunSettingsFromColumn(models.TableColumn{ColumnType: "processor", ProcessorConfig: outer})
	require.NotNil(t, runSettings)
	auto, ok := runSettings["auto_trigger"].(bool)
	require.True(t, ok)
	assert.True(t, auto)
	assert.Equal(t, []string{"col-a"}, toStringSlice(runSettings["depends_on"]))
}
