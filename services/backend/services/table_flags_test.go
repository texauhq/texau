package services

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

type tableFlagsMockRepo struct {
	nopRepo

	t                *testing.T
	failOnFlagLookup bool
	tablesByID       map[string]*models.TableInstance
	schedulerStatus  map[string]bool
	webhookStatus    map[string]bool
	schedulerErr     error
	webhookErr       error
	schedulerCalls   [][]string
	webhookCalls     [][]string
}

func (r *tableFlagsMockRepo) GetTableByIDWithColumns(_ context.Context, id, _ string) (*models.TableInstance, error) {
	if t, ok := r.tablesByID[id]; ok {
		cloned := *t
		return &cloned, nil
	}
	return nil, errors.New("table not found")
}

func (r *tableFlagsMockRepo) UpdateTable(_ context.Context, _, _ string, _ map[string]interface{}) error {
	return nil
}

func (r *tableFlagsMockRepo) GetSchedulerStatusByTableIDs(_ context.Context, tableIDs []string) (map[string]bool, error) {
	if r.failOnFlagLookup && r.t != nil {
		r.t.Errorf("unexpected call to GetSchedulerStatusByTableIDs(%v)", tableIDs)
	}
	r.schedulerCalls = append(r.schedulerCalls, append([]string(nil), tableIDs...))
	if r.schedulerErr != nil {
		return nil, r.schedulerErr
	}
	return r.schedulerStatus, nil
}

func (r *tableFlagsMockRepo) GetWebhookStatusByTableIDs(_ context.Context, tableIDs []string) (map[string]bool, error) {
	if r.failOnFlagLookup && r.t != nil {
		r.t.Errorf("unexpected call to GetWebhookStatusByTableIDs(%v)", tableIDs)
	}
	r.webhookCalls = append(r.webhookCalls, append([]string(nil), tableIDs...))
	if r.webhookErr != nil {
		return nil, r.webhookErr
	}
	return r.webhookStatus, nil
}

func newTableFlagsTestService(repo *tableFlagsMockRepo) *service {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	return &service{
		repo:   repo,
		logger: logger,
		config: &entities.Config{},
	}
}

func TestGetTableByID_DoesNotLookupSchedulerOrWebhookFlags(t *testing.T) {
	const (
		tableID = "11111111-1111-4111-8111-111111111111"
		wsID    = "22222222-2222-4222-8222-222222222222"
	)

	repo := &tableFlagsMockRepo{
		t:                t,
		failOnFlagLookup: true,
		tablesByID: map[string]*models.TableInstance{
			tableID: {ID: tableID, WorkspaceID: wsID, Name: "Leads"},
		},
		schedulerStatus: map[string]bool{tableID: true},
		webhookStatus:   map[string]bool{tableID: true},
	}
	svc := newTableFlagsTestService(repo)

	table, err := svc.GetTableByID(context.Background(), tableID, wsID)
	require.NoError(t, err)
	assert.False(t, table.HasScheduler)
	assert.False(t, table.HasWebhook)
	assert.Empty(t, repo.schedulerCalls)
	assert.Empty(t, repo.webhookCalls)
}

func TestGetTableByIDWithFlags_PopulatesHasSchedulerAndHasWebhook(t *testing.T) {
	const (
		tableID = "11111111-1111-4111-8111-111111111111"
		wsID    = "22222222-2222-4222-8222-222222222222"
	)

	cases := []struct {
		name         string
		hasScheduler bool
		hasWebhook   bool
	}{
		{name: "both true", hasScheduler: true, hasWebhook: true},
		{name: "only scheduler", hasScheduler: true, hasWebhook: false},
		{name: "only webhook", hasScheduler: false, hasWebhook: true},
		{name: "neither", hasScheduler: false, hasWebhook: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &tableFlagsMockRepo{
				tablesByID: map[string]*models.TableInstance{
					tableID: {ID: tableID, WorkspaceID: wsID, Name: "Leads"},
				},
				schedulerStatus: map[string]bool{tableID: tc.hasScheduler},
				webhookStatus:   map[string]bool{tableID: tc.hasWebhook},
			}
			svc := newTableFlagsTestService(repo)

			table, err := svc.GetTableByIDWithFlags(context.Background(), tableID, wsID)
			require.NoError(t, err)

			resp := responses.ToTableResponse(table, "")
			assert.Equal(t, tc.hasScheduler, resp.HasScheduler)
			assert.Equal(t, tc.hasWebhook, resp.HasWebhook)
			assert.Equal(t, [][]string{{tableID}}, repo.schedulerCalls)
			assert.Equal(t, [][]string{{tableID}}, repo.webhookCalls)
		})
	}
}

func TestGetTableByIDWithFlags_FlagLookupFailuresAreNonFatal(t *testing.T) {
	const (
		tableID = "11111111-1111-4111-8111-111111111111"
		wsID    = "22222222-2222-4222-8222-222222222222"
	)

	t.Run("both fail default false", func(t *testing.T) {
		repo := &tableFlagsMockRepo{
			tablesByID: map[string]*models.TableInstance{
				tableID: {ID: tableID, WorkspaceID: wsID, Name: "Leads"},
			},
			schedulerErr: errors.New("scheduler db timeout"),
			webhookErr:   errors.New("webhook db timeout"),
		}
		svc := newTableFlagsTestService(repo)

		table, err := svc.GetTableByIDWithFlags(context.Background(), tableID, wsID)
		require.NoError(t, err)

		resp := responses.ToTableResponse(table, "")
		assert.False(t, resp.HasScheduler)
		assert.False(t, resp.HasWebhook)
	})

	t.Run("partial failure preserves succeeding flag", func(t *testing.T) {
		repo := &tableFlagsMockRepo{
			tablesByID: map[string]*models.TableInstance{
				tableID: {ID: tableID, WorkspaceID: wsID, Name: "Leads"},
			},
			schedulerErr:  errors.New("scheduler db timeout"),
			webhookStatus: map[string]bool{tableID: true},
		}
		svc := newTableFlagsTestService(repo)

		table, err := svc.GetTableByIDWithFlags(context.Background(), tableID, wsID)
		require.NoError(t, err)

		resp := responses.ToTableResponse(table, "")
		assert.False(t, resp.HasScheduler)
		assert.True(t, resp.HasWebhook)
	})
}

func TestUpdateTable_PopulatesHasSchedulerAndHasWebhook(t *testing.T) {
	const (
		tableID = "11111111-1111-4111-8111-111111111111"
		wsID    = "22222222-2222-4222-8222-222222222222"
	)

	repo := &tableFlagsMockRepo{
		tablesByID: map[string]*models.TableInstance{
			tableID: {ID: tableID, WorkspaceID: wsID, Name: "Updated Leads"},
		},
		schedulerStatus: map[string]bool{tableID: true},
		webhookStatus:   map[string]bool{tableID: true},
	}
	svc := newTableFlagsTestService(repo)

	table, err := svc.UpdateTable(context.Background(), tableID, wsID, map[string]interface{}{"name": "Updated Leads"})
	require.NoError(t, err)

	resp := responses.ToTableResponse(table, "")
	assert.True(t, resp.HasScheduler)
	assert.True(t, resp.HasWebhook)
	assert.Equal(t, [][]string{{tableID}}, repo.schedulerCalls)
	assert.Equal(t, [][]string{{tableID}}, repo.webhookCalls)
}

func TestCopyColumnsFromTable_ExistingTargetPopulatesFlags(t *testing.T) {
	wbID := "wb-1"
	repo := &tableFlagsMockRepo{
		tablesByID: map[string]*models.TableInstance{
			"source": {
				ID:          "source",
				WorkspaceID: "ws-1",
				WorkbookID:  &wbID,
				Columns: []models.TableColumn{
					{ID: "col-1", ColumnName: "email", DisplayName: "Email", ColumnType: "static", DataType: "email"},
				},
			},
			"target": {
				ID:          "target",
				WorkspaceID: "ws-1",
				WorkbookID:  &wbID,
			},
		},
		schedulerStatus: map[string]bool{"target": true},
		webhookStatus:   map[string]bool{"target": true},
	}
	svc := newTableFlagsTestService(repo)

	copyData := false
	resp, err := svc.CopyColumnsFromTable(context.Background(), "target", &requests.CopyColumnsFromTableRequest{
		WorkspaceID:   "ws-1",
		SourceTableID: "source",
		ColumnIDs:     []string{"col-1"},
		CopyData:      &copyData,
	}, "user-1")
	require.NoError(t, err)

	assert.True(t, resp.HasScheduler)
	assert.True(t, resp.HasWebhook)
	assert.Equal(t, [][]string{{"target"}}, repo.schedulerCalls)
	assert.Equal(t, [][]string{{"target"}}, repo.webhookCalls)
}
