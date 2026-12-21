package workflow

import (
	"context"
	"encoding/json"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// rowUpdatedPayload is the typed SSE event payload for row_updated events.
type rowUpdatedPayload struct {
	EventType string                            `json:"eventType"`
	TableID   string                            `json:"tableId"`
	RowIDs    []string                          `json:"rowIds"`
	Timestamp string                            `json:"timestamp"`
	Rows      map[string]map[string]interface{} `json:"rows,omitempty"`
	// Cells carries the per-cell change with its row version and actor, in the shape of the
	// backend events.CellChange. Defined here because services never import each other.
	Cells []cellChangePayload `json:"cells,omitempty"`
}

// cellActorPayload mirrors the backend models.Actor.
type cellActorPayload struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

// cellChangePayload mirrors the backend events.CellChange.
type cellChangePayload struct {
	RowID      string           `json:"rowId"`
	ColumnID   string           `json:"columnId"`
	RowVersion int              `json:"rowVersion"`
	Value      any              `json:"value"`
	Actor      cellActorPayload `json:"actor"`
}

// jobStatusPayload is the typed SSE event payload for job_status_updated events.
type jobStatusPayload struct {
	EventType    string `json:"eventType"`
	TableID      string `json:"tableId"`
	JobID        string `json:"jobId"`
	Status       string `json:"status"`
	Timestamp    string `json:"timestamp"`
	ErrorMessage string `json:"errorMessage,omitempty"`
}

// extractCellValue returns the typed value from a CellData using the same
// priority order as the GET /tables/:tableId/data API: Text > Boolean > Date > Number > JSON.
// JSON strings are unmarshalled so the frontend receives a structured object, not an escaped string.
func extractCellValue(cell *entities.CellData) any {
	if cell.ValueText != nil {
		return *cell.ValueText
	}
	if cell.ValueBoolean != nil {
		return *cell.ValueBoolean
	}
	if cell.ValueDate != nil {
		return *cell.ValueDate
	}
	if cell.ValueNumber != nil {
		return *cell.ValueNumber
	}
	if cell.ValueJson != nil && *cell.ValueJson != "" {
		var parsed any
		if err := json.Unmarshal([]byte(*cell.ValueJson), &parsed); err == nil {
			return parsed
		}
		return *cell.ValueJson
	}
	return nil
}

// publishTableDataEvent is the shared helper behind publishRowUpdatedEvent and
// publishRowAddedEvent. It fetches cell data for each row and publishes a single
// payload to the texau.table.data fanout exchange. Keeping both callers in sync
// here prevents payload-format drift between event types.
// Called asynchronously — non-blocking, best-effort.
func (we *WorkflowExecutor) publishTableDataEvent(ctx context.Context, tableID string, rowIDs []string, eventType string) {
	if we.rabbitMQ == nil {
		return
	}

	// Build rows map: rowId → { columnId → cellData } matching GET /data API format
	rows := make(map[string]map[string]interface{}, len(rowIDs))
	for _, rowID := range rowIDs {
		cellsByColumn, err := we.dataManager.GetCellsByRow(ctx, rowID, []string{
			"columnId", "processingStatus",
			"valueText", "valueNumber", "valueBoolean", "valueDate", "valueJson",
			"userErrorMessage", "validationError", "waterfallSuccessfulProviderId",
			"isManualOverride", "isStale",
		})
		if err != nil {
			we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"row_id":     rowID,
				"event_type": eventType,
			}).Warn("Failed to fetch cells for SSE payload; sending without cell data")
			continue
		}

		columnData := make(map[string]interface{}, len(cellsByColumn))
		for columnID, cell := range cellsByColumn {
			value := extractCellValue(cell)
			columnData[columnID] = map[string]interface{}{
				"value":                         value,
				"status":                        cell.ProcessingStatus,
				"userErrorMessage":              cell.UserErrorMessage,
				"validationError":               cell.ValidationError,
				"waterfallSuccessfulProviderId": cell.WaterfallSuccessfulProviderID,
				"isManualOverride":              cell.IsManualOverride,
				"isStale":                       cell.IsStale,
			}
		}
		rows[rowID] = columnData
	}

	payload := rowUpdatedPayload{
		EventType: eventType,
		TableID:   tableID,
		RowIDs:    rowIDs,
		Timestamp: time.Now().Format(time.RFC3339Nano),
	}
	if len(rows) > 0 {
		payload.Rows = rows
	}

	body, err := json.Marshal(payload)
	if err != nil {
		we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"event_type": eventType,
		}).Warn("Failed to marshal SSE payload")
		return
	}

	if err := we.rabbitMQ.PublishToExchange(ctx, "texau.table.data", body); err != nil {
		we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"table_id":   tableID,
			"row_ids":    rowIDs,
			"event_type": eventType,
		}).Warn("Failed to publish SSE event")
	}
}

// publishRowUpdatedEvent publishes a row_updated event to the texau.table.data fanout
// exchange so the backend SSE manager broadcasts it to subscribed frontend clients.
// Cell data is fetched and embedded using the same field names as GET /tables/:tableId/data
// so the frontend can update the UI without an additional data fetch.
// Called asynchronously after each row completes — non-blocking, best-effort.
func (we *WorkflowExecutor) publishRowUpdatedEvent(ctx context.Context, tableID string, rowIDs []string) {
	we.publishTableDataEvent(ctx, tableID, rowIDs, "row_updated")
}

// publishRowAddedEvent publishes a row_added event for rows that were dynamically
// created (e.g. enrichment multi-output expansion). The frontend uses row_added to
// append the rows to its local data array and bump its totalRows counter, whereas
// row_updated only merges into already-known rows. Cell data is embedded so the
// frontend can render without an additional GET /data call.
// Called asynchronously — non-blocking, best-effort.
func (we *WorkflowExecutor) publishRowAddedEvent(ctx context.Context, tableID string, rowIDs []string) {
	we.publishTableDataEvent(ctx, tableID, rowIDs, "row_added")
}

// publishJobStatusEvent publishes a job_status_updated event to the texau.table.data
// fanout exchange. Status is one of: "completed", "failed", "cancelled".
// Called asynchronously at job termination — non-blocking, best-effort.
func (we *WorkflowExecutor) publishJobStatusEvent(ctx context.Context, tableID, jobID, status string, errorMsg *string) {
	if we.rabbitMQ == nil {
		return
	}

	payload := jobStatusPayload{
		EventType: "job_status_updated",
		TableID:   tableID,
		JobID:     jobID,
		Status:    status,
		Timestamp: time.Now().Format(time.RFC3339Nano),
	}
	if errorMsg != nil && *errorMsg != "" {
		payload.ErrorMessage = *errorMsg
	}

	body, err := json.Marshal(payload)
	if err != nil {
		we.logger.WithError(ctx, err).Warn("Failed to marshal job_status_updated SSE payload")
		return
	}

	if err := we.rabbitMQ.PublishToExchange(ctx, "texau.table.data", body); err != nil {
		we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"table_id": tableID,
			"job_id":   jobID,
			"status":   status,
		}).Warn("Failed to publish job_status_updated SSE event")
	}
}

// buildCellUpdatedPayload constructs the rowUpdatedPayload for a single cell_updated
// SSE event. Extracted so that tests can call it directly and verify payload shape
// without needing a live RabbitMQ connection.
func buildCellUpdatedPayload(tableID string, cell *entities.CellData) rowUpdatedPayload {
	value := extractCellValue(cell)

	var userErrorMsg interface{}
	if cell.UserErrorMessage != nil {
		userErrorMsg = *cell.UserErrorMessage
	}
	var validationErr interface{}
	if cell.ValidationError != nil {
		validationErr = *cell.ValidationError
	}
	var providerID interface{}
	if cell.WaterfallSuccessfulProviderID != nil {
		providerID = *cell.WaterfallSuccessfulProviderID
	}

	return rowUpdatedPayload{
		EventType: "cell_updated",
		TableID:   tableID,
		RowIDs:    []string{cell.RowID},
		Timestamp: time.Now().Format(time.RFC3339Nano),
		Rows: map[string]map[string]interface{}{
			cell.RowID: {
				cell.ColumnID: map[string]interface{}{
					"value":                         value,
					"status":                        cell.ProcessingStatus,
					"userErrorMessage":              userErrorMsg,
					"validationError":               validationErr,
					"waterfallSuccessfulProviderId": providerID,
					"rowVersion":                    cell.RowVersion,
					"isManualOverride":              cell.IsManualOverride,
					"isStale":                       cell.IsStale,
				},
			},
		},
		Cells: []cellChangePayload{{
			RowID:      cell.RowID,
			ColumnID:   cell.ColumnID,
			RowVersion: cell.RowVersion,
			Value:      value,
			Actor:      cellActorPayload{Type: "workflow", ID: cell.JobID},
		}},
	}
}

// publishCellUpdatedEvent publishes a cell_updated event to the texau.table.data fanout
// exchange immediately when a single cell's status changes. This gives the frontend
// real-time cell-level visibility during long-running row executions without waiting
// for the entire row to complete.
// Called asynchronously — non-blocking, best-effort.
func (we *WorkflowExecutor) publishCellUpdatedEvent(ctx context.Context, tableID string, cell *entities.CellData) {
	if we.rabbitMQ == nil || cell == nil {
		return
	}

	payload := buildCellUpdatedPayload(tableID, cell)

	body, err := json.Marshal(payload)
	if err != nil {
		we.logger.WithError(ctx, err).Warn("Failed to marshal cell_updated SSE payload")
		return
	}

	if err := we.rabbitMQ.PublishToExchange(ctx, "texau.table.data", body); err != nil {
		we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"table_id":  tableID,
			"row_id":    cell.RowID,
			"column_id": cell.ColumnID,
			"status":    cell.ProcessingStatus,
		}).Warn("Failed to publish cell_updated SSE event")
	}
}

// tableCompletionPayload mirrors the backend events.TableRunCompletionPayload.
// Defined here to avoid cross-service imports — services communicate only via RabbitMQ.
type tableCompletionPayload struct {
	JobID           string  `json:"job_id"`
	TableInstanceID string  `json:"table_instance_id"`
	TableName       string  `json:"table_name"`
	OrganizationID  string  `json:"organization_id"`
	WorkspaceID     string  `json:"workspace_id"`
	UserID          string  `json:"user_id"`
	ScheduledJobID  *string `json:"scheduled_job_id,omitempty"`
	Status          string  `json:"status"`
	TotalRows       int     `json:"total_rows"`
	CompletedRows   int     `json:"completed_rows"`
	FailedRows      int     `json:"failed_rows"`
	ErrorMessage    string  `json:"error_message,omitempty"`
	Timestamp       string  `json:"timestamp"`
	AgentGrantID    string  `json:"agent_grant_id,omitempty"`
}

// publishTableCompletionEvent publishes the job outcome to the "texau.events" exchange
// with routing key "table.completion" so the backend TableCompletionConsumer can
// create the appropriate AuditLog rows (and therefore in-app notifications).
// Called asynchronously — non-blocking, best-effort.
func (we *WorkflowExecutor) publishTableCompletionEvent(
	ctx context.Context,
	jobID, tableInstanceID, tableName, orgID, workspaceID, userID, agentGrantID string,
	scheduledJobID *string,
	status string,
	totalRows, completedRows, failedRows int,
	errorMsg string,
) {
	if we.rabbitMQ == nil && we.tableCompletionPublishHook == nil {
		return
	}

	payload := tableCompletionPayload{
		AgentGrantID:    agentGrantID,
		JobID:           jobID,
		TableInstanceID: tableInstanceID,
		TableName:       tableName,
		OrganizationID:  orgID,
		WorkspaceID:     workspaceID,
		UserID:          userID,
		ScheduledJobID:  scheduledJobID,
		Status:          status,
		TotalRows:       totalRows,
		CompletedRows:   completedRows,
		FailedRows:      failedRows,
		ErrorMessage:    errorMsg,
		Timestamp:       time.Now().Format(time.RFC3339),
	}

	if we.tableCompletionPublishHook != nil {
		we.tableCompletionPublishHook(payload)
	}
	if we.rabbitMQ == nil {
		return
	}

	body, err := json.Marshal(payload)
	if err != nil {
		we.logger.WithError(ctx, err).Warn("Failed to marshal table completion payload")
		return
	}

	if err := we.rabbitMQ.PublishWithRoutingKey(ctx, "texau.events", "table.completion", body); err != nil {
		we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"job_id": jobID,
			"status": status,
			"failed": failedRows,
			"total":  totalRows,
		}).Warn("Failed to publish table completion event")
	} else {
		we.logger.WithFields(ctx, map[string]interface{}{
			"job_id": jobID,
			"status": status,
			"failed": failedRows,
			"total":  totalRows,
		}).Info("Published table completion event")
	}
}

func (we *WorkflowExecutor) sendScheduledJobNotification(ctx context.Context, schedulerID, recipientID, jobID, status string) {
	if err := we.publisher.PublishNotification(ctx, schedulerID, recipientID, jobID, status); err != nil {
		we.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"job_id":       jobID,
			"scheduler_id": schedulerID,
			"status":       status,
		}).Error("Failed to publish notification")
	}
}
