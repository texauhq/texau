package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

const (
	defaultEnrichWaitTimeoutMs = 15000
	minEnrichWaitTimeoutMs     = 100
	maxEnrichWaitTimeoutMs     = 60000
	maxSyncEnrichRows          = 100
	enrichSyncPollInterval     = 25 * time.Millisecond
)

// EnrichTableSyncRequest defines the payload for POST /api/v1/tables/:tableId/enrich.
type EnrichTableSyncRequest struct {
	Rows           []map[string]interface{} `json:"rows"`
	RowIDs         []string                 `json:"rowIds"`
	ColumnIDs      []string                 `json:"columnIds"`
	WaitTimeoutMs  int                      `json:"waitTimeoutMs"`
	Ephemeral      bool                     `json:"ephemeral"`
	OrganizationID string                   `json:"-"`
	IdempotencyKey string                   `json:"-"`
}

// EnrichTableSyncRow represents one enriched row returned by synchronous /enrich.
type EnrichTableSyncRow struct {
	RowID string                 `json:"rowId,omitempty"`
	Cells map[string]interface{} `json:"cells"`
}

// EnrichTableSyncResponse is the bounded-latency response for POST /api/v1/tables/:tableId/enrich.
type EnrichTableSyncResponse struct {
	Status           string               `json:"status"`
	TimedOut         bool                 `json:"timedOut"`
	EphemeralCleaned bool                 `json:"ephemeralCleaned"`
	WaitTimeoutMs    int                  `json:"waitTimeoutMs"`
	JobIDs           []string             `json:"jobIds,omitempty"`
	Rows             []EnrichTableSyncRow `json:"rows"`
}

func boundWaitTimeoutMs(requested int) int {
	if requested <= 0 {
		return defaultEnrichWaitTimeoutMs
	}
	if requested < minEnrichWaitTimeoutMs {
		return minEnrichWaitTimeoutMs
	}
	if requested > maxEnrichWaitTimeoutMs {
		return maxEnrichWaitTimeoutMs
	}
	return requested
}

// EnrichTableSync executes a bounded-latency synchronous enrichment run.
// When Ephemeral is true, any created rows/cells are cleaned up before returning,
// including on timeout or failure.
func (s *service) EnrichTableSync(ctx context.Context, tableID, userID, workspaceID string, req *EnrichTableSyncRequest) (*EnrichTableSyncResponse, error) {
	if req == nil {
		return nil, backenderr.NewValidationError("request body is required", nil)
	}
	return s.withEnrichIdempotency(ctx, workspaceID, tableID, req.IdempotencyKey, func() (*EnrichTableSyncResponse, error) {
		return s.enrichTableSync(ctx, tableID, userID, workspaceID, req)
	})
}

func (s *service) withEnrichIdempotency(
	ctx context.Context,
	workspaceID, tableID, key string,
	fn func() (*EnrichTableSyncResponse, error),
) (*EnrichTableSyncResponse, error) {
	trimmed := strings.TrimSpace(key)
	if trimmed == "" || s.redisClient == nil {
		return fn()
	}
	redisKey := fmt.Sprintf("enrich:idem:%s:%s:%s", workspaceID, tableID, trimmed)
	acquired, err := s.redisClient.SetNX(ctx, redisKey, runIdemInflightValue, runIdempotencyTTL)
	if err != nil {
		return fn()
	}
	if acquired {
		resp, runErr := fn()
		if runErr != nil {
			cleanCtx, cancel := cleanupContext(ctx)
			_ = s.redisClient.Del(cleanCtx, redisKey)
			cancel()
			return nil, runErr
		}
		if encoded, mErr := json.Marshal(resp); mErr == nil {
			cleanCtx, cancel := cleanupContext(ctx)
			_ = s.redisClient.Set(cleanCtx, redisKey, string(encoded), runIdempotencyTTL)
			cancel()
		}
		return resp, nil
	}
	raw, gErr := s.redisClient.Get(ctx, redisKey)
	if gErr == nil && raw != "" && raw != runIdemInflightValue {
		var cached EnrichTableSyncResponse
		if uErr := json.Unmarshal([]byte(raw), &cached); uErr == nil {
			return &cached, nil
		}
	}
	return nil, backenderr.NewDomainError("IDEMPOTENCY_IN_FLIGHT", "An enrich request with this Idempotency-Key is already in progress", http.StatusConflict, nil)
}

func (s *service) enrichTableSync(ctx context.Context, tableID, userID, workspaceID string, req *EnrichTableSyncRequest) (*EnrichTableSyncResponse, error) {
	table, err := s.repo.GetTableByIDWithColumns(ctx, tableID, workspaceID)
	if err != nil || table == nil {
		return nil, backenderr.NewNotFoundError("Table not found")
	}
	if len(req.Rows) == 0 && len(req.RowIDs) == 0 {
		return nil, backenderr.NewValidationError("either rows or rowIds must be provided", nil)
	}
	if req.Ephemeral && len(req.RowIDs) > 0 {
		return nil, backenderr.NewValidationError("ephemeral sync enrich cannot target existing rowIds; omit rowIds or set ephemeral=false", nil)
	}
	if len(req.Rows) > maxSyncEnrichRows || len(req.RowIDs) > maxSyncEnrichRows {
		return nil, backenderr.NewValidationError(fmt.Sprintf("synchronous enrich supports at most %d rows per request", maxSyncEnrichRows), nil)
	}

	waitMs := boundWaitTimeoutMs(req.WaitTimeoutMs)

	// Map column names/IDs for inline row insertion, column validation, and result formatting.
	colByID := make(map[string]models.TableColumn, len(table.Columns))
	colByName := make(map[string]models.TableColumn, len(table.Columns))
	allColIDs := make([]string, 0, len(table.Columns))
	for _, col := range table.Columns {
		colByID[col.ID] = col
		colByName[strings.ToLower(strings.TrimSpace(col.ColumnName))] = col
		allColIDs = append(allColIDs, col.ID)
	}

	for _, colID := range req.ColumnIDs {
		if _, ok := colByID[colID]; !ok {
			return nil, backenderr.NewValidationError(fmt.Sprintf("column %q does not belong to table", colID), nil)
		}
	}

	if len(req.Rows) > 0 {
		if err := s.CheckRowLimit(ctx, workspaceID, tableID, len(req.Rows), 0); err != nil {
			return nil, err
		}
	}

	targetRowIDs := append([]string(nil), req.RowIDs...)
	var createdRowIDs []string
	ephemeralCleaned := false

	if len(req.Rows) > 0 {
		created, err := s.repo.CreateTableRows(ctx, tableID, userID, len(req.Rows))
		if err != nil {
			return nil, fmt.Errorf("failed to create rows for enrich: %w", err)
		}
		var cells []*models.CellData
		for idx, row := range created {
			createdRowIDs = append(createdRowIDs, row.ID)
			targetRowIDs = append(targetRowIDs, row.ID)
			for key, val := range req.Rows[idx] {
				col, ok := colByID[key]
				if !ok {
					col, ok = colByName[strings.ToLower(strings.TrimSpace(key))]
				}
				if !ok {
					continue
				}
				cell := &models.CellData{
					RowID:            row.ID,
					ColumnID:         col.ID,
					ProcessingStatus: "completed",
				}
				assignTypedCellValue(cell, val)
				cells = append(cells, cell)
			}
		}
		if len(cells) > 0 {
			if err := s.repo.BulkUpsertCellData(ctx, cells); err != nil {
				s.cleanupEphemeralRows(ctx, createdRowIDs)
				return nil, fmt.Errorf("failed to seed input cells for enrich: %w", err)
			}
		}
	}

	if req.Ephemeral && len(createdRowIDs) > 0 {
		defer func() {
			if !ephemeralCleaned {
				s.cleanupEphemeralRows(ctx, createdRowIDs)
			}
		}()
	}

	targetType := requests.JobTargetTypeRow
	if len(req.ColumnIDs) > 0 {
		targetType = requests.JobTargetTypeColumn
	}
	runReq := &requests.RunTableRequest{
		TargetType:     targetType,
		RowIDs:         targetRowIDs,
		ColumnIDs:      req.ColumnIDs,
		OrganizationID: req.OrganizationID,
		IdempotencyKey: "",
	}

	runner := s.RunTable
	if s.runTableFn != nil {
		runner = s.runTableFn
	}
	batches, err := runner(ctx, tableID, userID, workspaceID, runReq)
	if err != nil {
		if len(createdRowIDs) > 0 {
			s.cleanupEphemeralRows(ctx, createdRowIDs)
			ephemeralCleaned = true
		}
		return nil, err
	}

	jobIDs := extractBatchJobIDs(batches)
	waitCtx, cancel := context.WithTimeout(ctx, time.Duration(waitMs)*time.Millisecond)
	defer cancel()

	timedOut, err := s.waitForEnrichJobs(waitCtx, jobIDs)
	if err != nil {
		if ctx.Err() != nil || errors.Is(err, context.Canceled) {
			cleanCtx, cleanCancel := cleanupContext(ctx)
			for _, jobID := range jobIDs {
				_, _ = s.CancelTableJobs(cleanCtx, tableID, workspaceID, jobID)
			}
			cleanCancel()
		}
		return nil, err
	}
	if timedOut && req.Ephemeral {
		cleanCtx, cleanCancel := cleanupContext(ctx)
		for _, jobID := range jobIDs {
			_, _ = s.CancelTableJobs(cleanCtx, tableID, workspaceID, jobID)
		}
		cleanCancel()
	}

	queryCols := req.ColumnIDs
	if len(queryCols) == 0 {
		queryCols = allColIDs
	}
	cells, err := s.repo.GetCellsByColumnIDsAndRowIDs(ctx, tableID, workspaceID, queryCols, targetRowIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to read enriched cells: %w", err)
	}

	rowMap := make(map[string]map[string]interface{}, len(targetRowIDs))
	for _, rID := range targetRowIDs {
		rowMap[rID] = make(map[string]interface{})
	}
	for i := range cells {
		cell := &cells[i]
		colName := cell.ColumnID
		if col, ok := colByID[cell.ColumnID]; ok && col.ColumnName != "" {
			colName = col.ColumnName
		}
		if _, exists := rowMap[cell.RowID]; !exists {
			rowMap[cell.RowID] = make(map[string]interface{})
		}
		rowMap[cell.RowID][colName] = extractCellValue(cell)
	}

	outRows := make([]EnrichTableSyncRow, 0, len(targetRowIDs))
	for _, rID := range targetRowIDs {
		rowOut := EnrichTableSyncRow{
			Cells: rowMap[rID],
		}
		if !req.Ephemeral {
			rowOut.RowID = rID
		}
		outRows = append(outRows, rowOut)
	}

	if req.Ephemeral && len(createdRowIDs) > 0 {
		s.cleanupEphemeralRows(ctx, createdRowIDs)
		ephemeralCleaned = true
	}

	status := "completed"
	if timedOut {
		status = "timeout"
	}

	return &EnrichTableSyncResponse{
		Status:           status,
		TimedOut:         timedOut,
		EphemeralCleaned: ephemeralCleaned,
		WaitTimeoutMs:    waitMs,
		JobIDs:           jobIDs,
		Rows:             outRows,
	}, nil
}

func assignTypedCellValue(cell *models.CellData, val interface{}) {
	switch v := val.(type) {
	case string:
		cell.ValueText = &v
	case bool:
		cell.ValueBoolean = &v
	case int, int32, int64, float32, float64:
		cell.ValueNumber = v
	default:
		cell.ValueJson = v
	}
}

func (s *service) cleanupEphemeralRows(ctx context.Context, rowIDs []string) {
	if len(rowIDs) == 0 {
		return
	}
	cleanCtx, cancel := cleanupContext(ctx)
	defer cancel()
	// HardDeleteTableRow requires deletedAt IS NOT NULL, so soft-delete first.
	if _, err := s.repo.DeleteTableRows(cleanCtx, rowIDs); err != nil && s.logger != nil {
		s.logger.WithError(cleanCtx, err).Warn("Failed to soft-delete ephemeral rows")
	}
	for _, id := range rowIDs {
		if err := s.repo.HardDeleteTableRow(cleanCtx, id); err != nil && s.logger != nil {
			s.logger.WithError(cleanCtx, err).WithFields(map[string]interface{}{
				"row_id": id,
			}).Warn("Failed to hard-delete ephemeral row")
		}
	}
}

func extractBatchJobIDs(batches []map[string]interface{}) []string {
	var jobIDs []string
	for _, b := range batches {
		if id, ok := b["jobId"].(string); ok && id != "" {
			jobIDs = append(jobIDs, id)
		} else if id, ok := b["id"].(string); ok && id != "" {
			jobIDs = append(jobIDs, id)
		}
	}
	return jobIDs
}

func (s *service) waitForEnrichJobs(ctx context.Context, jobIDs []string) (bool, error) {
	if len(jobIDs) == 0 {
		return false, nil
	}
	for {
		allDone := true
		for _, jobID := range jobIDs {
			job, err := s.repo.GetJobByID(ctx, jobID)
			if err != nil {
				allDone = false
				break
			}
			switch models.JobStatus(job.Status) {
			case models.JobStatusCompleted, models.JobStatusFailed, models.JobStatusCancelled:
			default:
				allDone = false
			}
		}
		if allDone {
			return false, nil
		}
		select {
		case <-ctx.Done():
			if errors.Is(ctx.Err(), context.Canceled) {
				return false, ctx.Err()
			}
			return true, nil
		case <-time.After(enrichSyncPollInterval):
		}
	}
}
