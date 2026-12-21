package services

import (
	"context"
	"fmt"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

// activeJobStatuses are the JobQueue statuses of a job that has not ended. CancelTableJobs uses the same set.
var activeJobStatuses = []string{"queued", "running"}

// GetActiveJobs lists the queued and running jobs of a table.
// A job with no target columns (a table run) lists the columns the run computes.
func (s *service) GetActiveJobs(ctx context.Context, tableID string, workspaceID string) (*responses.ActiveJobsResponse, error) {
	table, err := s.repo.GetTableByIDWithColumns(ctx, tableID, workspaceID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Table not found")
		return nil, backenderr.NewNotFoundError("Table not found")
	}

	jobs, err := s.repo.GetJobsByTableInstanceID(ctx, tableID, activeJobStatuses)
	if err != nil {
		return nil, fmt.Errorf("failed to get active jobs: %w", err)
	}

	resp := &responses.ActiveJobsResponse{Jobs: make([]responses.ActiveJob, 0, len(jobs))}
	for _, job := range jobs {
		columnIDs := []string(job.TargetColumns)
		if len(columnIDs) == 0 {
			columnIDs = queuedColumns(table, nil)
		}
		if columnIDs == nil {
			columnIDs = []string{}
		}
		startedAt := job.QueuedAt
		if job.StartedAt != nil {
			startedAt = *job.StartedAt
		}
		counts, countErr := s.repo.CountJobCellStatuses(ctx, job.ID)
		if countErr != nil {
			if s.logger != nil {
				s.logger.WithError(ctx, countErr).WithFields(map[string]interface{}{
					"job_id": job.ID,
				}).Warn("Failed to count job cell statuses for active job")
			}
			counts = nil
		}
		colsProgress, done, total := buildActiveJobProgress(&job, columnIDs, counts)
		resp.Jobs = append(resp.Jobs, responses.ActiveJob{
			JobID:     job.ID,
			ColumnIDs: columnIDs,
			StartedAt: startedAt,
			Done:      done,
			Total:     total,
			Columns:   colsProgress,
		})
	}
	return resp, nil
}

func buildActiveJobProgress(
	job *models.JobQueue,
	columnIDs []string,
	counts map[string]map[string]int,
) (map[string]responses.ActiveJobColumnProgress, int, int) {
	targetIDs := columnIDs
	if len(targetIDs) == 0 && len(counts) > 0 {
		targetIDs = make([]string, 0, len(counts))
		for colID := range counts {
			targetIDs = append(targetIDs, colID)
		}
	}
	if len(targetIDs) == 0 {
		return nil, 0, 0
	}

	cols := make(map[string]responses.ActiveJobColumnProgress, len(targetIDs))
	totalDone := 0
	totalCells := 0
	targetRows := len(job.TargetRows)
	for _, colID := range targetIDs {
		c := counts[colID]
		found := c["completed"]
		noMatch := c["not_found"] + c["condition_not_met"]
		failed := c["failed"] + c["validation_failed"]
		notRun := c["skipped"]
		done := found + noMatch + failed + notRun

		inJob := 0
		for _, n := range c {
			inJob += n
		}
		total := targetRows
		if inJob > total {
			total = inJob
		}

		cols[colID] = responses.ActiveJobColumnProgress{
			Done:    done,
			Total:   total,
			Found:   found,
			NoMatch: noMatch,
			Failed:  failed,
			NotRun:  notRun,
		}
		totalDone += done
		totalCells += total
	}
	return cols, totalDone, totalCells
}

// GetColumnStats counts the empty and failed cells of every column of a table.
// A row with no cell in a column counts as empty, as it does for onlyEmpty runs.
func (s *service) GetColumnStats(ctx context.Context, tableID string, workspaceID string) (*responses.ColumnStatsResponse, error) {
	table, err := s.repo.GetTableByIDWithColumns(ctx, tableID, workspaceID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Table not found")
		return nil, backenderr.NewNotFoundError("Table not found")
	}
	rowCount, err := s.repo.CountTableRows(ctx, tableID)
	if err != nil {
		return nil, fmt.Errorf("failed to count table rows: %w", err)
	}
	cellStats, err := s.repo.CountColumnCellStats(ctx, tableID)
	if err != nil {
		return nil, err
	}

	resp := &responses.ColumnStatsResponse{Columns: make(map[string]responses.ColumnStat, len(table.Columns))}
	for _, col := range table.Columns {
		stat := cellStats[col.ID]
		resp.Columns[col.ID] = responses.ColumnStat{Empty: max(rowCount-stat.Filled, 0), Failed: stat.Failed}
	}
	return resp, nil
}
