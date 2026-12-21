package workflow

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// newJobCompletionTestExecutor builds a minimal WorkflowExecutor for job_completion tests.
// rabbitMQ is always nil so publishCellUpdatedEvent takes the fast-exit path without
// requiring a real broker.
func newJobCompletionTestExecutor() *WorkflowExecutor {
	cfg := &entities.Config{LogLevel: "error"}
	return &WorkflowExecutor{
		logger:   clients.NewLogger(cfg),
		rabbitMQ: nil,
	}
}

// ---------------------------------------------------------------------------
// publishCellUpdatedEvent – nil guard tests
// ---------------------------------------------------------------------------

// TestPublishCellUpdatedEvent_NilRabbitMQ verifies the function is a safe no-op
// when the RabbitMQ client has not been wired in.
func TestPublishCellUpdatedEvent_NilRabbitMQ(t *testing.T) {
	we := newJobCompletionTestExecutor()
	cell := &entities.CellData{
		RowID:            "row-1",
		ColumnID:         "col-1",
		ProcessingStatus: entities.CellStatusProcessing,
	}
	// Must not panic.
	we.publishCellUpdatedEvent(context.Background(), "table-1", cell)
}

// TestPublishCellUpdatedEvent_NilCell verifies the function is a safe no-op
// when a nil CellData pointer is supplied.
func TestPublishCellUpdatedEvent_NilCell(t *testing.T) {
	we := newJobCompletionTestExecutor()
	// Must not panic.
	we.publishCellUpdatedEvent(context.Background(), "table-1", nil)
}

// ---------------------------------------------------------------------------
// publishCellUpdatedEvent – payload shape
// ---------------------------------------------------------------------------

// TestCellUpdatedPayload_EventType verifies that the rowUpdatedPayload built for a
// cell_updated event carries the correct eventType discriminator so the backend
// consumer and frontend can distinguish it from row_updated events.
func TestCellUpdatedPayload_EventType(t *testing.T) {
	tableID := "table-abc"
	rowID := "row-xyz"
	colID := "col-123"
	textVal := "enriched-value"

	cell := &entities.CellData{
		RowID:            rowID,
		ColumnID:         colID,
		ProcessingStatus: entities.CellStatusCompleted,
		ValueText:        &textVal,
	}

	payload := buildCellUpdatedPayload(tableID, cell)

	body, err := json.Marshal(payload)
	assert.NoError(t, err)

	var decoded map[string]interface{}
	assert.NoError(t, json.Unmarshal(body, &decoded))

	assert.Equal(t, "cell_updated", decoded["eventType"])
	assert.Equal(t, tableID, decoded["tableId"])

	rowIDs, ok := decoded["rowIds"].([]interface{})
	assert.True(t, ok)
	assert.Len(t, rowIDs, 1)
	assert.Equal(t, rowID, rowIDs[0])
}

// TestCellUpdatedPayload_CellFields verifies that value, status, userErrorMessage and
// waterfallSuccessfulProviderId are all present in the correct nested position.
func TestCellUpdatedPayload_CellFields(t *testing.T) {
	rowID := "row-1"
	colID := "col-1"
	textVal := "acme corp"
	errMsg := "soft error"
	providerID := "provider-uuid"

	cell := &entities.CellData{
		RowID:                         rowID,
		ColumnID:                      colID,
		ProcessingStatus:              entities.CellStatusCompleted,
		ValueText:                     &textVal,
		UserErrorMessage:              &errMsg,
		WaterfallSuccessfulProviderID: &providerID,
	}

	payload := buildCellUpdatedPayload("table-1", cell)
	body, err := json.Marshal(payload)
	assert.NoError(t, err)

	var decoded map[string]interface{}
	assert.NoError(t, json.Unmarshal(body, &decoded))

	rows := decoded["rows"].(map[string]interface{})
	rowData := rows[rowID].(map[string]interface{})
	colData := rowData[colID].(map[string]interface{})

	assert.Equal(t, textVal, colData["value"])
	assert.Equal(t, entities.CellStatusCompleted, colData["status"])
	assert.Equal(t, errMsg, colData["userErrorMessage"])
	assert.Equal(t, providerID, colData["waterfallSuccessfulProviderId"])
}

// TestCellUpdatedPayload_ProcessingStatus verifies that the processing status ("working"
// indicator) is correctly relayed even when there is no value yet.
func TestCellUpdatedPayload_ProcessingStatus(t *testing.T) {
	rowID := "row-2"
	colID := "col-2"

	cell := &entities.CellData{
		RowID:            rowID,
		ColumnID:         colID,
		ProcessingStatus: entities.CellStatusProcessing,
	}

	payload := buildCellUpdatedPayload("table-1", cell)
	body, err := json.Marshal(payload)
	assert.NoError(t, err)

	var decoded map[string]interface{}
	assert.NoError(t, json.Unmarshal(body, &decoded))

	rows := decoded["rows"].(map[string]interface{})
	colData := rows[rowID].(map[string]interface{})[colID].(map[string]interface{})

	assert.Equal(t, entities.CellStatusProcessing, colData["status"])
	assert.Nil(t, colData["value"])
}

// ---------------------------------------------------------------------------
// publishCellUpdatedEvent – value type extraction
// ---------------------------------------------------------------------------

// TestCellUpdatedPayload_ValuePriority tests that the typed-value extraction follows
// the same priority order as publishRowUpdatedEvent: Text > Boolean > Date > Number > JSON.
func TestCellUpdatedPayload_ValuePriority(t *testing.T) {
	boolVal := true
	textVal := "text wins"
	numVal := 42.0

	t.Run("text_wins_over_boolean", func(t *testing.T) {
		cell := &entities.CellData{
			RowID: "r", ColumnID: "c", ProcessingStatus: entities.CellStatusCompleted,
			ValueText:    &textVal,
			ValueBoolean: &boolVal,
		}
		payload := buildCellUpdatedPayload("t", cell)
		body, _ := json.Marshal(payload)
		var dec map[string]interface{}
		_ = json.Unmarshal(body, &dec)
		colData := dec["rows"].(map[string]interface{})["r"].(map[string]interface{})["c"].(map[string]interface{})
		assert.Equal(t, textVal, colData["value"])
	})

	t.Run("boolean_wins_over_number", func(t *testing.T) {
		cell := &entities.CellData{
			RowID: "r", ColumnID: "c", ProcessingStatus: entities.CellStatusCompleted,
			ValueBoolean: &boolVal,
			ValueNumber:  &numVal,
		}
		payload := buildCellUpdatedPayload("t", cell)
		body, _ := json.Marshal(payload)
		var dec map[string]interface{}
		_ = json.Unmarshal(body, &dec)
		colData := dec["rows"].(map[string]interface{})["r"].(map[string]interface{})["c"].(map[string]interface{})
		assert.Equal(t, boolVal, colData["value"])
	})

	t.Run("json_value_parsed", func(t *testing.T) {
		raw := `{"k":"v"}`
		cell := &entities.CellData{
			RowID: "r", ColumnID: "c", ProcessingStatus: entities.CellStatusCompleted,
			ValueJson: &raw,
		}
		payload := buildCellUpdatedPayload("t", cell)
		body, _ := json.Marshal(payload)
		var dec map[string]interface{}
		_ = json.Unmarshal(body, &dec)
		colData := dec["rows"].(map[string]interface{})["r"].(map[string]interface{})["c"].(map[string]interface{})
		jsonVal, ok := colData["value"].(map[string]interface{})
		assert.True(t, ok, "expected json value to be a parsed map")
		assert.Equal(t, "v", jsonVal["k"])
	})

	t.Run("invalid_json_falls_back_to_raw_string", func(t *testing.T) {
		raw := `not-json`
		cell := &entities.CellData{
			RowID: "r", ColumnID: "c", ProcessingStatus: entities.CellStatusCompleted,
			ValueJson: &raw,
		}
		payload := buildCellUpdatedPayload("t", cell)
		body, _ := json.Marshal(payload)
		var dec map[string]interface{}
		_ = json.Unmarshal(body, &dec)
		colData := dec["rows"].(map[string]interface{})["r"].(map[string]interface{})["c"].(map[string]interface{})
		assert.Equal(t, raw, colData["value"])
	})
}

// ---------------------------------------------------------------------------
// saveCellAndNotify
// ---------------------------------------------------------------------------

// TestSaveCellAndNotify_SavesAndReturnsCell verifies that saveCellAndNotify delegates
// to saveCell (which calls SaveCellResultVersioned) and returns the populated CellData.
func TestSaveCellAndNotify_SavesAndReturnsCell(t *testing.T) {
	mockData := new(MockDataManager)
	mockData.mock.On("SaveCellResultVersioned", mock.Anything, mock.Anything).Return(7, nil)

	executor := createTestExecutor(mockData)

	ctx := context.Background()
	tableID := "table-1"
	rowID := "row-1"
	colID := "col-1"
	jobID := "job-1"

	cell := executor.saveCellAndNotify(ctx, tableID, rowID, colID, jobID, entities.CellStatusProcessing, nil, "", nil)

	assert.NotNil(t, cell)
	assert.Equal(t, rowID, cell.RowID)
	assert.Equal(t, colID, cell.ColumnID)
	assert.Equal(t, jobID, cell.JobID)
	assert.Equal(t, entities.CellStatusProcessing, cell.ProcessingStatus)

	mockData.mock.AssertCalled(t, "SaveCellResultVersioned", mock.Anything, mock.MatchedBy(func(c entities.CellData) bool {
		return c.RowID == rowID && c.ColumnID == colID && c.ProcessingStatus == entities.CellStatusProcessing
	}))
}

// TestSaveCellAndNotify_WithTextValue verifies that a text value is stored in the
// returned cell and that saveCellAndNotify does not panic when rabbitMQ is nil.
func TestSaveCellAndNotify_WithTextValue(t *testing.T) {
	mockData := new(MockDataManager)
	mockData.mock.On("SaveCellResultVersioned", mock.Anything, mock.Anything).Return(7, nil)

	executor := createTestExecutor(mockData)

	ctx := context.Background()
	cell := executor.saveCellAndNotify(ctx, "table-1", "row-1", "col-1", "job-1", entities.CellStatusCompleted, "hello world", "", nil)

	assert.NotNil(t, cell)
	assert.Equal(t, entities.CellStatusCompleted, cell.ProcessingStatus)
	assert.NotNil(t, cell.ValueText)
	assert.Equal(t, "hello world", *cell.ValueText)
}

// TestSaveCellAndNotify_WithErrorMsg verifies that the error message is propagated
// to the CellData returned by saveCellAndNotify.
func TestSaveCellAndNotify_WithErrorMsg(t *testing.T) {
	mockData := new(MockDataManager)
	mockData.mock.On("SaveCellResultVersioned", mock.Anything, mock.Anything).Return(7, nil)

	executor := createTestExecutor(mockData)

	ctx := context.Background()
	cell := executor.saveCellAndNotify(ctx, "table-1", "row-1", "col-1", "job-1", entities.CellStatusFailed, nil, "API timeout", nil)

	assert.NotNil(t, cell)
	assert.Equal(t, entities.CellStatusFailed, cell.ProcessingStatus)
	assert.NotNil(t, cell.ErrorMessage)
	assert.Equal(t, "API timeout", *cell.ErrorMessage)
}

// TestCellUpdatedPayload_CarriesRowVersionAndWorkflowActor verifies the browser can order the
// event by row version and attribute it to the job that wrote the cell.
func TestCellUpdatedPayload_CarriesRowVersionAndWorkflowActor(t *testing.T) {
	textVal := "acme corp"
	cell := &entities.CellData{
		RowID:            "row-1",
		ColumnID:         "col-1",
		JobID:            "job-9",
		RowVersion:       7,
		ProcessingStatus: entities.CellStatusCompleted,
		ValueText:        &textVal,
	}

	body, err := json.Marshal(buildCellUpdatedPayload("table-1", cell))
	assert.NoError(t, err)

	var decoded struct {
		Cells []struct {
			RowID      string `json:"rowId"`
			ColumnID   string `json:"columnId"`
			RowVersion int    `json:"rowVersion"`
			Value      any    `json:"value"`
			Actor      struct {
				Type string `json:"type"`
				ID   string `json:"id"`
			} `json:"actor"`
		} `json:"cells"`
		Rows map[string]map[string]map[string]any `json:"rows"`
	}
	assert.NoError(t, json.Unmarshal(body, &decoded))

	if assert.Len(t, decoded.Cells, 1) {
		c := decoded.Cells[0]
		assert.Equal(t, "row-1", c.RowID)
		assert.Equal(t, "col-1", c.ColumnID)
		assert.Equal(t, 7, c.RowVersion)
		assert.Equal(t, textVal, c.Value)
		assert.Equal(t, "workflow", c.Actor.Type)
		assert.Equal(t, "job-9", c.Actor.ID)
	}
	assert.EqualValues(t, 7, decoded.Rows["row-1"]["col-1"]["rowVersion"])
}
