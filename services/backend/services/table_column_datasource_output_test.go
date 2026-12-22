package services

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/data/mocks"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

func TestHandleOutputMappingChanges_DatasourcePreservesExistingUUIDs(t *testing.T) {
	mockRepo := mocks.NewRepositoryManager(t)
	svc := &service{
		repo:   mockRepo,
		logger: newTestLogger(),
	}

	childID := "019df74c-0000-7000-8000-000000000001"
	column := &models.TableColumn{
		ID:         "col-ds-1",
		ColumnType: "datasource",
		DatasourceConfig: map[string]interface{}{
			"action_id":      "019df74c-bcc3-71f0-af88-76b0b0d96ddb",
			"input_mapping":  map[string]interface{}{"limit": "25"},
			"output_mapping": map[string]interface{}{"linkedin_url": childID},
		},
	}
	req := &requests.UpdateColumnRequest{
		DatasourceConfig: map[string]interface{}{
			"action_id":     "019df74c-bcc3-71f0-af88-76b0b0d96ddb",
			"input_mapping": map[string]interface{}{"limit": "50"},
			"output_mapping": map[string]interface{}{
				"linkedin_url": childID,
			},
		},
	}

	mockRepo.On("GetColumnsByParentColumnID", mock.Anything, "table-1", "col-ds-1").
		Return([]models.TableColumn{{ID: childID}}, nil)
	mockRepo.On("GetActionByID", mock.Anything, "019df74c-bcc3-71f0-af88-76b0b0d96ddb").
		Return(&models.ActionRegistry{
			ID:                    "019df74c-bcc3-71f0-af88-76b0b0d96ddb",
			OutputParameterSchema: models.JSONBRaw(`[{"name":"linkedin_url","type":"string","optional":false}]`),
		}, nil)

	newChildren, finalMapping, err := svc.handleOutputMappingChanges(
		context.Background(), "table-1", "ws-1", "col-ds-1", "019df74c-bcc3-71f0-af88-76b0b0d96ddb", column, req,
	)
	require.NoError(t, err)
	assert.Empty(t, newChildren)
	assert.Equal(t, map[string]interface{}{"linkedin_url": childID}, finalMapping)
}
