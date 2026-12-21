package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

type duplicateTableHandlerMock struct {
	services.Service

	gotTableID     string
	gotWorkspaceID string
	gotUserID      string
}

func (m *duplicateTableHandlerMock) DuplicateTable(_ context.Context, tableID string, workspaceID string, userID string) (*models.TableInstance, error) {
	m.gotTableID = tableID
	m.gotWorkspaceID = workspaceID
	m.gotUserID = userID
	wbID := "wb-1"
	return &models.TableInstance{
		ID:            "tbl-copy-1",
		WorkspaceID:   workspaceID,
		WorkbookID:    &wbID,
		WorkbookOrder: 2,
		Workbook: &models.Workbook{
			ID:   wbID,
			Name: "Outbound",
		},
		Name:   "Leads (Copy)",
		Status: models.TableInstanceStatusDraft,
		Columns: []models.TableColumn{
			{
				ID:          "col-new-1",
				ColumnName:  "domain",
				DisplayName: "Domain",
				ColumnType:  "static",
				DataType:    "text",
				ColumnOrder: 0,
				IsVisible:   true,
			},
		},
	}, nil
}

func TestDuplicateTable_BindsWorkspaceAndReturnsTableResponse(t *testing.T) {
	mock := &duplicateTableHandlerMock{}
	h := &handler{
		service: mock,
		config:  &entities.Config{},
	}

	c, rec := boundContext(t, http.MethodPost, "/tables/"+boundTableID+"/duplicate", "")
	c.Params = gin.Params{{Key: "tableId", Value: boundTableID}}

	h.DuplicateTable(c)

	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	assert.Equal(t, boundTableID, mock.gotTableID)
	assert.Equal(t, boundWS, mock.gotWorkspaceID)
	assert.Equal(t, "user-1", mock.gotUserID)

	var body struct {
		Message string                 `json:"message"`
		Data    map[string]interface{} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "tbl-copy-1", body.Data["id"])
	assert.Equal(t, "Leads (Copy)", body.Data["name"])
	assert.Equal(t, float64(2), body.Data["workbookOrder"])
	assert.Equal(t, "Outbound", body.Data["workbookName"])
}
