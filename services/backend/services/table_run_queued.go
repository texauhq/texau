package services

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

// cellStatusQueued marks a cell that a run enqueued and the workflow has not picked up yet.
const cellStatusQueued = "queued"

// maxQueuedCells caps the cells one run marks queued; bigger runs skip the queued state.
// 50,000 cells marked synchronously before publish (the workflow's writes must land
// last); move marking into the workflow if big runs need the queued state.
const maxQueuedCells = 50_000

// inFlightCheckRowChunk is the number of rows dropActiveRunCells checks per query.
const inFlightCheckRowChunk = 5000

// markRunCellsQueued shows the cells of each batch as queued before the workflow picks them up,
// and broadcasts them to SSE clients. Best effort: a failure never blocks the run.
func (s *service) markRunCellsQueued(ctx context.Context, table *models.TableInstance, workspaceID string, targetColumns []string, batches []JobBatch) {
	columns := queuedColumns(table, targetColumns)
	if len(columns) == 0 {
		return
	}
	rowCount := 0
	for _, batch := range batches {
		rowCount += len(batch.Payload.RowIDs)
	}
	if rowCount*len(columns) > maxQueuedCells {
		s.logger.WithFields(ctx, map[string]interface{}{
			"table_id": table.ID, "rows": rowCount, "columns": len(columns), "max_cells": maxQueuedCells,
		}).Info("Run too large to mark cells queued; skipping")
		return
	}
	waitingOn := s.waitingOnColumns(table, columns)

	for _, batch := range batches {
		rows := batch.Payload.RowIDs
		if len(rows) == 0 {
			continue
		}
		log := s.logger.WithFields(ctx, map[string]interface{}{"job_id": batch.JobID, "table_id": table.ID})
		if err := s.markBatchQueued(ctx, table, workspaceID, batch, columns, waitingOn); err != nil {
			log.WithError(err).Warn("Failed to mark run cells queued")
			return
		}

		cells, err := s.repo.GetCellsByColumnIDsAndRowIDs(ctx, table.ID, workspaceID, columns, rows)
		if err != nil {
			log.WithError(err).Warn("Failed to load queued cells for SSE")
			continue
		}
		payload, err := json.Marshal(queuedRowsPayload(cells, waitingOn))
		if err != nil {
			log.WithError(err).Warn("Failed to marshal queued cells SSE payload")
			continue
		}
		if err := s.eventProducer.PublishTableData(ctx, &events.TableDataEventPayload{
			EventType: "row_updated",
			TableID:   table.ID,
			RowIDs:    rows,
			Timestamp: time.Now(),
			Rows:      payload,
		}); err != nil {
			log.WithError(err).Warn("Failed to publish queued cells SSE event")
		}
	}
}

// markBatchQueued marks the batch's cells queued. A filtered multi-column run marks only the
// cells its filter picks, because the workflow leaves the other cells of those rows alone.
func (s *service) markBatchQueued(ctx context.Context, table *models.TableInstance, workspaceID string, batch JobBatch, columns []string, waitingOn map[string]string) error {
	p := batch.Payload
	if !p.OnlyEmpty && !p.FailedOnly {
		return s.repo.MarkCellsQueued(ctx, batch.JobID, p.RowIDs, columns, waitingOn)
	}
	cells, err := s.repo.GetCellsByColumnIDsAndRowIDs(ctx, table.ID, workspaceID, columns, p.RowIDs)
	if err != nil {
		return err
	}
	byKey := make(map[[2]string]*models.CellData, len(cells))
	for i := range cells {
		byKey[[2]string{cells[i].RowID, cells[i].ColumnID}] = &cells[i]
	}
	for _, col := range columns {
		var rows []string
		for _, row := range p.RowIDs {
			if cellMatchesRunFilter(byKey[[2]string{row, col}], p.OnlyEmpty, p.FailedOnly) {
				rows = append(rows, row)
			}
		}
		if len(rows) == 0 {
			continue
		}
		if err := s.repo.MarkCellsQueued(ctx, batch.JobID, rows, []string{col}, waitingOn); err != nil {
			return err
		}
	}
	return nil
}

// freeStaleQueuedCells resets, in memory, queued cells whose job is not in activeJobs to the
// status they had before queueing (idle when unknown), so a job that ended without a completion
// event does not keep its cells busy forever.
func freeStaleQueuedCells(cells []models.CellData, activeJobs []models.JobQueue) {
	active := make(map[string]bool, len(activeJobs))
	for _, job := range activeJobs {
		active[job.ID] = true
	}
	for i := range cells {
		cell := &cells[i]
		if cell.ProcessingStatus == cellStatusQueued && (cell.JobID == nil || !active[*cell.JobID]) {
			cell.ProcessingStatus = "idle"
			if cell.QueuedFromStatus != nil {
				cell.ProcessingStatus = *cell.QueuedFromStatus
			}
		}
	}
}

// releaseQueuedCells resets cells still queued by these jobs to their prior status. Best effort.
func (s *service) releaseQueuedCells(ctx context.Context, jobIDs []string) {
	if err := s.repo.ReleaseQueuedCells(ctx, jobIDs); err != nil {
		s.logger.WithError(ctx, err).WithFields(map[string]interface{}{"job_ids": jobIDs}).Warn("Failed to release queued cells")
	}
}

// releaseStaleQueuedRows frees queued cells whose job is no longer active, in the database and
// in rows. This catches a job that ended but whose completion event was lost. It runs one
// active-jobs query, and only when a page has a queued cell. A job whose worker died is failed
// by the workflow service's lost-job sweep, after which its cells are freed here too.
func (s *service) releaseStaleQueuedRows(ctx context.Context, tableID string, rows []models.TableRow) {
	queuedJobs := map[string]bool{}
	for _, row := range rows {
		for _, cell := range row.CellDatas {
			if cell.ProcessingStatus == cellStatusQueued && cell.JobID != nil {
				queuedJobs[*cell.JobID] = true
			}
		}
	}
	if len(queuedJobs) == 0 {
		return
	}
	active, err := s.repo.GetJobsByTableInstanceID(ctx, tableID, activeJobStatuses)
	if err != nil {
		return
	}
	for _, job := range active {
		delete(queuedJobs, job.ID)
	}
	if len(queuedJobs) == 0 {
		return
	}
	stale := make([]string, 0, len(queuedJobs))
	for id := range queuedJobs {
		stale = append(stale, id)
	}
	s.releaseQueuedCells(ctx, stale)
	for i := range rows {
		freeStaleQueuedCells(rows[i].CellDatas, active)
	}
}

// queuedColumns returns the columns a run computes: the target columns, or every runnable
// column when the run names none. Waterfall providers are left out because the workflow
// stops at the first provider that finds a value, so most of them are never touched.
func queuedColumns(table *models.TableInstance, targetColumns []string) []string {
	var out []string
	for _, col := range table.Columns {
		if col.WaterfallGroupID != nil && col.ParentColumnID != nil {
			continue
		}
		if len(targetColumns) > 0 {
			if slices.Contains(targetColumns, col.ID) {
				out = append(out, col.ID)
			}
		} else if isRunnableColumnType(col.ColumnType) {
			out = append(out, col.ID)
		}
	}
	return out
}

// waitingOnColumns maps each column to the first column it depends on (run_settings.depends_on)
// that is also part of the run, so the queued cell can say what it waits for.
func (s *service) waitingOnColumns(table *models.TableInstance, columns []string) map[string]string {
	waitingOn := map[string]string{}
	for _, col := range table.Columns {
		if !slices.Contains(columns, col.ID) {
			continue
		}
		// run_settings come from the config of the column's type, as the workflow reads them.
		if cfg := columnTypeConfig(&col); cfg != nil {
			if dep := firstDependsOn(s.parseJSONBToMap, cfg, columns); dep != "" {
				waitingOn[col.ID] = dep
			}
		}
	}
	return waitingOn
}

func firstDependsOn(parse func(interface{}) (map[string]interface{}, error), config interface{}, columns []string) string {
	if config == nil {
		return ""
	}
	configMap, err := parse(config)
	if err != nil {
		return ""
	}
	runSettings, _ := configMap["run_settings"].(map[string]interface{})
	dependsOn, _ := runSettings["depends_on"].([]interface{})
	for _, dep := range dependsOn {
		if id, ok := dep.(string); ok && slices.Contains(columns, id) {
			return id
		}
	}
	return ""
}

// queuedRowsPayload builds the row_updated rows map (rowId -> columnId -> cell) for queued cells.
func queuedRowsPayload(cells []models.CellData, waitingOn map[string]string) map[string]map[string]interface{} {
	byRow := map[string][]models.CellData{}
	for _, cell := range cells {
		if cell.ProcessingStatus == cellStatusQueued {
			if dep, ok := waitingOn[cell.ColumnID]; ok {
				cell.WaitingOnColumnID = &dep
			}
		}
		byRow[cell.RowID] = append(byRow[cell.RowID], cell)
	}
	rows := make(map[string]map[string]interface{}, len(byRow))
	for rowID, rowCells := range byRow {
		rows[rowID] = webhookSSECells(rowCells)
	}
	return rows
}

// withQueuedFields adds waitingOnColumnId to a cell response map when the cell is queued.
func withQueuedFields(cellData map[string]interface{}, cell *models.CellData) map[string]interface{} {
	if cell.ProcessingStatus == cellStatusQueued && cell.WaitingOnColumnID != nil {
		cellData["waitingOnColumnId"] = *cell.WaitingOnColumnID
	}
	return cellData
}

// dropActiveRunCells removes from rows every row that already has a cell of the run in flight
// (queued or processing under a queued/running job), so a second request for the same cells,
// from a double click or another tab, neither queues nor charges them again. It returns a
// conflict error when nothing is left. The caller holds the table claim (withRunClaim), so no
// other run marks cells between this check and markRunCellsQueued. A cell whose job ended is free.
func (s *service) dropActiveRunCells(ctx context.Context, table *models.TableInstance, workspaceID string, targetColumns []string, rows []string) ([]string, error) {
	columns := queuedColumns(table, targetColumns)
	if len(columns) == 0 || len(rows) == 0 {
		return rows, nil
	}
	// Jobs first: with no queued or running job on the table no cell can be in flight, and the
	// common case then loads no cells at all.
	jobs, err := s.repo.GetJobsByTableInstanceID(ctx, table.ID, activeJobStatuses)
	if err != nil {
		return nil, fmt.Errorf("failed to load active jobs for in-flight check: %w", err)
	}
	if len(jobs) == 0 {
		return rows, nil
	}
	live := make(map[string]bool, len(jobs))
	for _, job := range jobs {
		live[job.ID] = true
	}
	inFlight := map[string]bool{}
	// Chunked: one IN list of every row of a big run passes PostgreSQL's 65535 parameter limit.
	for chunk := range slices.Chunk(rows, inFlightCheckRowChunk) {
		cells, err := s.repo.GetCellsByColumnIDsAndRowIDs(ctx, table.ID, workspaceID, columns, chunk)
		if err != nil {
			return nil, fmt.Errorf("failed to load cells for in-flight check: %w", err)
		}
		for i := range cells {
			c := &cells[i]
			busy := c.ProcessingStatus == cellStatusQueued || c.ProcessingStatus == "processing"
			if busy && c.JobID != nil && live[*c.JobID] {
				inFlight[c.RowID] = true
			}
		}
	}
	if len(inFlight) == 0 {
		return rows, nil
	}
	kept := make([]string, 0, len(rows))
	for _, id := range rows {
		if !inFlight[id] {
			kept = append(kept, id)
		}
	}
	if len(kept) == 0 {
		return nil, backenderr.NewConflictError("These cells are already running. Wait for the current run to finish.", nil)
	}
	return kept, nil
}
