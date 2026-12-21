package services

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

// unconnectedColumn is a column a run leaves out because its package has no connection.
type unconnectedColumn struct {
	ID  string
	Err *backenderr.DomainError
}

// leaveOutUnconnectedColumns is the account check of a run (validateAndAssignAccountsSkipping on
// each column of accountColumns, every column when empty) that, instead of refusing the run,
// leaves out the columns that need an integration connection and have none. It finds the columns of the run that need an integration connection
// and have none. The run goes on without them: the returned table, plan and target columns do
// not have them, and the returned request lists them in SkipColumnIDs, as for a waterfall left
// out of a run. The caller writes their failed cells (writeUnconnectedCells) once the rows are known.
//
// The run is refused with the missing-connection error when nothing else would run: the user
// ran that one column, or every runnable column of the run lacks a connection. Waterfall
// providers are not skipped here; the waterfall falls through to its next provider at run time.
// Any other account error is returned as it is.
func (s *service) leaveOutUnconnectedColumns(ctx context.Context, req *requests.RunTableRequest, table *models.TableInstance, plan runPlan, targetColumns, accountColumns []string, tolerate map[string]bool) (*requests.RunTableRequest, *models.TableInstance, runPlan, []string, []unconnectedColumn, error) {
	var unconnected []unconnectedColumn
	for i := range table.Columns {
		col := &table.Columns[i]
		if len(accountColumns) > 0 && !slices.Contains(accountColumns, col.ID) {
			continue
		}
		err := s.validateAndAssignAccountsSkipping(ctx, table, []string{col.ID}, tolerate)
		if err == nil {
			continue
		}
		if de, ok := backenderr.IsDomainError(err); ok && de.Code == backenderr.CodeMissingIntegrationAccount && !isWaterfallProviderColumn(col) && !tolerate[col.ID] {
			unconnected = append(unconnected, unconnectedColumn{ID: col.ID, Err: de})
			continue
		}
		return nil, nil, runPlan{}, nil, nil, err
	}
	if len(unconnected) == 0 {
		return req, table, plan, targetColumns, nil, nil
	}

	left := map[string]bool{}
	ids := make([]string, len(unconnected))
	for i, u := range unconnected {
		left[u.ID] = true
		ids[i] = u.ID
	}
	// Does anything else run? The named columns, or every runnable column when none is named.
	runs := false
	for i := range table.Columns {
		col := &table.Columns[i]
		named := len(targetColumns) > 0 && slices.Contains(targetColumns, col.ID)
		if !left[col.ID] && (named || (len(targetColumns) == 0 && isRunnableColumnType(col.ColumnType) && !isWaterfallProviderColumn(col))) {
			runs = true
		}
	}
	if !runs {
		return nil, nil, runPlan{}, nil, nil, unconnected[0].Err
	}

	cp := *table
	cp.Columns = make([]models.TableColumn, 0, len(table.Columns))
	for i := range table.Columns {
		if !left[table.Columns[i].ID] {
			cp.Columns = append(cp.Columns, table.Columns[i])
		}
	}
	rest := slices.DeleteFunc(slices.Clone(targetColumns), func(id string) bool { return left[id] })
	reqCopy := *req
	reqCopy.SkipColumnIDs = append(slices.Clone(req.SkipColumnIDs), ids...)
	s.logger.WithFields(ctx, map[string]interface{}{"table_id": table.ID, "column_ids": ids}).
		Warn("Leaving columns without a connected account out of the run")
	return &reqCopy, &cp, s.planRun(&reqCopy, &cp, rest), rest, unconnected, nil
}

// writeUnconnectedCells writes the missing-connection error as a failed cell of each skipped
// column on each row of the run, so the user sees why the column did not run. It goes through
// repo.BulkUpsertCellData. A cell that holds a result or is in flight is left alone, and the
// run's only-empty and failed-only filters apply. Best effort: a failure never blocks the run.
func (s *service) writeUnconnectedCells(ctx context.Context, table *models.TableInstance, workspaceID string, unconnected []unconnectedColumn, batches []JobBatch) {
	if len(unconnected) == 0 {
		return
	}
	columns := make([]string, len(unconnected))
	for i, u := range unconnected {
		columns[i] = u.ID
	}
	for _, batch := range batches {
		p := batch.Payload
		log := s.logger.WithFields(ctx, map[string]interface{}{"job_id": batch.JobID, "table_id": table.ID})
		for rows := range slices.Chunk(p.RowIDs, inFlightCheckRowChunk) {
			if err := s.writeUnconnectedChunk(ctx, table, workspaceID, columns, unconnected, rows, p); err != nil {
				log.WithError(err).Warn("Failed to write the cells of columns left out of the run")
			}
		}
	}
}

func (s *service) writeUnconnectedChunk(ctx context.Context, table *models.TableInstance, workspaceID string, columns []string, unconnected []unconnectedColumn, rows []string, p *events.TableExecutionPayload) error {
	existing, err := s.repo.GetCellsByColumnIDsAndRowIDs(ctx, table.ID, workspaceID, columns, rows)
	if err != nil {
		return fmt.Errorf("failed to load cells: %w", err)
	}
	byKey := make(map[[2]string]*models.CellData, len(existing))
	for i := range existing {
		byKey[[2]string{existing[i].RowID, existing[i].ColumnID}] = &existing[i]
	}
	var cells []*models.CellData
	var written []string
	for _, u := range unconnected {
		msg := u.Err.GetMessage()
		for _, row := range rows {
			old := byKey[[2]string{row, u.ID}]
			if old != nil && old.ProcessingStatus != "idle" && old.ProcessingStatus != "failed" && old.ProcessingStatus != "validation_failed" {
				continue // a result, or a cell in flight
			}
			if (p.OnlyEmpty || p.FailedOnly) && !cellMatchesRunFilter(old, p.OnlyEmpty, p.FailedOnly) {
				continue
			}
			cells = append(cells, &models.CellData{RowID: row, ColumnID: u.ID, ProcessingStatus: "failed", ValidationError: &msg})
			written = append(written, row)
		}
	}
	if len(cells) == 0 {
		return nil
	}
	if err := s.repo.BulkUpsertCellData(ctx, cells); err != nil {
		return fmt.Errorf("failed to write cells: %w", err)
	}
	fresh, err := s.repo.GetCellsByColumnIDsAndRowIDs(ctx, table.ID, workspaceID, columns, written)
	if err != nil {
		return fmt.Errorf("failed to load cells for SSE: %w", err)
	}
	payload, err := json.Marshal(queuedRowsPayload(fresh, nil))
	if err != nil {
		return err
	}
	return s.eventProducer.PublishTableData(ctx, &events.TableDataEventPayload{
		EventType: "row_updated", TableID: table.ID, RowIDs: written, Timestamp: time.Now(), Rows: payload,
	})
}
