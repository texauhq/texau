package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
	"github.com/texauhq/texau-v3-workflows/services/backend/sse"
)

const historyTestRowID = "7c9e6679-7425-40de-944b-e07fc1f90ae7"

// historyServiceMock records what the history handler passes to the service.
type historyServiceMock struct {
	services.Service
	tableID, workspaceID, rowID string
	page, limit                 int
	err                         error
}

func (m *historyServiceMock) GetRowHistory(_ context.Context, tableID, workspaceID, rowID string, page, limit int) (*responses.RowHistoryResponse, error) {
	m.tableID, m.workspaceID, m.rowID, m.page, m.limit = tableID, workspaceID, rowID, page, limit
	if m.err != nil {
		return nil, m.err
	}
	return &responses.RowHistoryResponse{
		Items: []responses.RowHistoryItem{{
			ID: "h1", ColumnID: "c1", RowVersion: 7,
			NewValue:  json.RawMessage(`"x"`),
			Actor:     models.Actor{Type: models.ActorAgent, ID: "g1", Label: "Claude"},
			Source:    "api",
			CreatedAt: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
		}},
		Page: page, Limit: limit, Total: 1,
	}, nil
}

func newHistoryTestContext(t *testing.T, query string) (*gin.Context, *historyServiceMock, func() (int, string)) {
	t.Helper()
	mock := &historyServiceMock{}
	path := "/api/v1/tables/" + runTestTableID + "/rows/" + historyTestRowID + "/history" + query
	c, rec := newTemplateTenancyContext(t, http.MethodGet, path, nil)
	c.Params = gin.Params{{Key: "tableId", Value: runTestTableID}, {Key: "rowId", Value: historyTestRowID}}
	return c, mock, func() (int, string) { return rec.Code, rec.Body.String() }
}

func TestGetRowHistory_ReturnsShapeForValidatedWorkspace(t *testing.T) {
	c, mock, result := newHistoryTestContext(t, "?page=2&limit=25")

	newTemplateTenancyHandler(mock).GetRowHistory(c)

	code, body := result()
	require.Equal(t, http.StatusOK, code, body)
	assert.Equal(t, runTestTableID, mock.tableID)
	assert.Equal(t, historyTestRowID, mock.rowID)
	assert.Equal(t, "ws-attacker", mock.workspaceID, "the workspace the membership middleware validated")
	assert.Equal(t, 2, mock.page)
	assert.Equal(t, 25, mock.limit)

	assert.JSONEq(t, `{
		"items": [{
			"id": "h1", "columnId": "c1", "rowVersion": 7, "oldValue": null, "newValue": "x",
			"actor": {"type": "agent", "id": "g1", "label": "Claude"},
			"source": "api", "createdAt": "2026-12-01T10:00:00Z"
		}],
		"page": 2, "limit": 25, "total": 1
	}`, body)
}

func TestGetRowHistory_DefaultsAndClampsLimit(t *testing.T) {
	c, mock, result := newHistoryTestContext(t, "?limit=500")
	newTemplateTenancyHandler(mock).GetRowHistory(c)
	code, body := result()
	require.Equal(t, http.StatusOK, code, body)
	assert.Equal(t, 100, mock.limit, "limit=500 is clamped to 100")
	assert.Equal(t, 1, mock.page)

	c, mock, result = newHistoryTestContext(t, "")
	newTemplateTenancyHandler(mock).GetRowHistory(c)
	code, body = result()
	require.Equal(t, http.StatusOK, code, body)
	assert.Equal(t, 50, mock.limit)
	assert.Equal(t, 1, mock.page)
}

func TestGetRowHistory_TableNotInWorkspaceIs404(t *testing.T) {
	c, mock, result := newHistoryTestContext(t, "")
	mock.err = backendErrors.NewNotFoundError("row not found for this table")

	newTemplateTenancyHandler(mock).GetRowHistory(c)

	code, body := result()
	assert.Equal(t, http.StatusNotFound, code, body)
}

func TestGetRowHistory_RejectsMalformedIDsAndPaging(t *testing.T) {
	c, mock, result := newHistoryTestContext(t, "?page=0")
	// page=0 is treated as "not given" by the binder (omitempty) and defaults to 1.
	newTemplateTenancyHandler(mock).GetRowHistory(c)
	code, _ := result()
	assert.Equal(t, http.StatusOK, code)
	assert.Equal(t, 1, mock.page)

	c, mock, result = newHistoryTestContext(t, "?page=10001")
	newTemplateTenancyHandler(mock).GetRowHistory(c)
	code, _ = result()
	assert.Equal(t, http.StatusBadRequest, code, "a page past 10000 would overflow the OFFSET")
	assert.Zero(t, mock.limit)

	c, mock, result = newHistoryTestContext(t, "?limit=abc")
	newTemplateTenancyHandler(mock).GetRowHistory(c)
	code, _ = result()
	assert.Equal(t, http.StatusBadRequest, code)
	assert.Zero(t, mock.limit, "the service is not called")

	c, mock, result = newHistoryTestContext(t, "")
	c.Params = gin.Params{{Key: "tableId", Value: runTestTableID}, {Key: "rowId", Value: "not-a-uuid"}}
	newTemplateTenancyHandler(mock).GetRowHistory(c)
	code, _ = result()
	assert.Equal(t, http.StatusBadRequest, code)
	assert.Zero(t, mock.limit)
}

type bulkServiceMock struct {
	services.Service
}

func (bulkServiceMock) BulkUpdateCells(_ context.Context, _, _, _, _ string, req *requests.BulkUpdateCellsRequest) (*responses.BulkUpdateCellsResponse, error) {
	return &responses.BulkUpdateCellsResponse{
		RequestID:   req.ClientRequestID,
		UpdatedRows: []responses.BulkUpdatedRow{{ID: historyTestRowID}},
		RowVersions: map[string]int{historyTestRowID: 4},
	}, nil
}

// The service publishes the cell_updated event through RabbitMQ now, so the handler must not also
// broadcast to its local SSE clients: that would deliver every bulk edit twice on one instance.
func TestUpdateCellsBulk_HandlerDoesNotBroadcastLocally(t *testing.T) {
	h := newTemplateTenancyHandler(bulkServiceMock{})
	manager := sse.NewSSEManager(h.logger)
	client := &sse.SSEClient{ID: "c", TableID: runTestTableID, Channel: make(chan []byte, 4), Done: make(chan bool)}
	require.NoError(t, manager.AddClient(runTestTableID, client))
	defer close(client.Done)
	h.sseManager = manager

	c, rec := newRunTestContext(t, http.MethodPatch, "/api/v1/tables/"+runTestTableID+"/cells/bulk", map[string]interface{}{
		"clientRequestId": "7c9e6679-7425-40de-944b-e07fc1f90ae8",
		"source":          "paste",
		"edits":           []map[string]interface{}{{"rowId": historyTestRowID, "columnId": historyTestRowID, "value": "x"}},
	})
	h.UpdateCellsBulk(c)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), `"rowVersions":{"`+historyTestRowID+`":4}`)
	assert.Empty(t, client.Channel, "no local SSE broadcast")
}
