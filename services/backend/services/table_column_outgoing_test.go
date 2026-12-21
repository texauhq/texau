package services

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

type outgoingActionRepo struct {
	tableFlagsMockRepo
	actions map[string]*models.ActionRegistry
}

func (r *outgoingActionRepo) GetActionByID(_ context.Context, id string) (*models.ActionRegistry, error) {
	return r.actions[id], nil
}

func TestGetTableByID_MarksOutgoingActionColumns(t *testing.T) {
	const tableID, wsID = "t1", "w1"
	slack, ai := "slack-action", "ai-action"
	repo := &outgoingActionRepo{
		tableFlagsMockRepo: tableFlagsMockRepo{tablesByID: map[string]*models.TableInstance{
			tableID: {ID: tableID, Columns: []models.TableColumn{
				{ID: "c-slack", ColumnType: "processor", ActionID: &slack},
				{ID: "c-ai", ColumnType: "processor", ActionID: &ai},
			}},
		}},
		actions: map[string]*models.ActionRegistry{
			slack: {ID: slack, ActionLabels: models.JSONBRaw(`{"type":"Send Notification","direction":"outgoing"}`)},
			ai:    {ID: ai, ActionLabels: models.JSONBRaw(`{"direction":"incoming"}`)},
		},
	}
	svc := newTableFlagsTestService(&repo.tableFlagsMockRepo)
	svc.repo = repo

	table, err := svc.GetTableByID(context.Background(), tableID, wsID)
	require.NoError(t, err)
	require.NotNil(t, table.Columns[0].IsOutgoing)
	assert.True(t, *table.Columns[0].IsOutgoing)
	assert.Nil(t, table.Columns[1].IsOutgoing)
}
