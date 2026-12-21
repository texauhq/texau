package data

import (
	"context"
	"fmt"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"gorm.io/gorm"
)

// CreateJobQueue inserts a new JobQueue row.
func (m *PostgresManager) CreateJobQueue(ctx context.Context, job *entities.JobQueue) error {
	spanCtx, span := m.startDataOperationSpan(ctx, "create_job_queue")
	defer m.endSpan(span)
	ctx = spanCtx

	if job == nil {
		return fmt.Errorf("job is required")
	}
	m.setSpanAttribute(span, "db.job_id", job.ID)

	if err := m.DB.WithContext(ctx).Create(job).Error; err != nil {
		m.Logger.WithError(ctx, err).Error("Failed to create JobQueue")
		m.setSpanError(span, err)
		return fmt.Errorf("failed to create job queue: %w", err)
	}
	return nil
}

// buildJobQueueUpdates constructs the column update map for UpdateJobQueue.
// actualRowsProcessed and actualCreditsUsed are always written (including 0) so
// zero-row or zero-credit completions persist instead of leaving stale values.
func buildJobQueueUpdates(job entities.JobQueue) map[string]interface{} {
	updates := make(map[string]interface{})

	if job.Status != "" {
		updates["status"] = job.Status
	}

	if job.StartedAt != nil {
		updates["startedAt"] = job.StartedAt
	}
	if job.CompletedAt != nil {
		updates["completedAt"] = job.CompletedAt
	}

	if job.ErrorMessage != nil {
		updates["errorMessage"] = job.ErrorMessage
	}

	if job.ResultSummary != nil {
		updates["resultSummary"] = job.ResultSummary
	}

	updates["actualRowsProcessed"] = job.ActualRowsProcessed
	updates["actualCreditsUsed"] = job.ActualCreditsUsed

	if job.Attempts > 0 {
		updates["attempts"] = job.Attempts
	}

	if job.LastProcessedRowID != nil {
		updates["lastProcessedRowId"] = job.LastProcessedRowID
	}

	return updates
}

// UpdateJobQueue updates a job queue entry by ID
func (m *PostgresManager) UpdateJobQueue(ctx context.Context, job entities.JobQueue) error {
	// Start tracing span
	spanCtx, span := m.startDataOperationSpan(ctx, "update_job_queue")
	defer m.endSpan(span)
	ctx = spanCtx

	m.setSpanAttribute(span, "db.job_id", job.ID)

	if job.ID == "" {
		return fmt.Errorf("job ID is required for update")
	}

	updates := buildJobQueueUpdates(job)

	m.setSpanAttribute(span, "db.updated_fields", len(updates))

	// A terminal status is written only over "running" (or the same status), except "failed"
	// may also transition a "queued" job whose broker publish failed before it ever started.
	// A job a cancel or the lost-job sweep already ended keeps its status.
	query := m.DB.WithContext(ctx).Model(&entities.JobQueue{}).Where("id = ?", job.ID)
	terminal := job.Status == entities.JobStatusCompleted || job.Status == entities.JobStatusFailed || job.Status == entities.JobStatusCancelled
	if terminal {
		allowed := []string{entities.JobStatusRunning, job.Status}
		if job.Status == entities.JobStatusFailed {
			allowed = append(allowed, entities.JobStatusQueued)
		}
		query = query.Where(`"status" IN ?`, allowed)
	}
	result := query.Updates(updates)

	if result.Error != nil {
		m.Logger.WithError(ctx, result.Error).Error("Failed to update JobQueue")
		m.setSpanError(span, result.Error)
		return fmt.Errorf("failed to update job queue: %w", result.Error)
	}

	if result.RowsAffected == 0 && terminal {
		return fmt.Errorf("job %s not set to %s: %w", job.ID, job.Status, entities.ErrJobStatusChanged)
	}
	if result.RowsAffected == 0 {
		m.Logger.WithFields(ctx, map[string]interface{}{
			"job_id": job.ID,
		}).Warn("No JobQueue entry found to update")
	}

	m.Logger.WithFields(ctx, map[string]interface{}{
		"job_id":         job.ID,
		"updated_fields": len(updates),
	}).Info("Successfully updated JobQueue")

	return nil
}

// GetJobQueueStatus retrieves the current status of a job
func (m *PostgresManager) GetJobQueueStatus(ctx context.Context, jobID string) (string, error) {
	// Start tracing span
	spanCtx, span := m.startDataOperationSpan(ctx, "get_job_queue_status")
	defer m.endSpan(span)
	ctx = spanCtx

	m.setSpanAttribute(span, "db.job_id", jobID)

	var job entities.JobQueue
	if err := m.DB.WithContext(ctx).
		Select("status").
		Where("id = ?", jobID).
		First(&job).Error; err != nil {
		m.Logger.WithError(ctx, err).Error("Failed to get job status")
		m.setSpanError(span, err)
		return "", fmt.Errorf("failed to get job status: %w", err)
	}

	m.setSpanAttribute(span, "db.status", job.Status)

	return job.Status, nil
}

// GetTotalCreditsUsedByJobID returns the credits used for a job from JobQueue.actualCreditsUsed.
func (m *PostgresManager) GetTotalCreditsUsedByJobID(ctx context.Context, jobID string) (int, error) {
	spanCtx, span := m.startDataOperationSpan(ctx, "get_total_credits_used_by_job_id")
	defer m.endSpan(span)
	ctx = spanCtx

	m.setSpanAttribute(span, "db.job_id", jobID)

	var totalCredits int
	if err := m.DB.WithContext(ctx).
		Model(&entities.JobQueue{}).
		Select(`COALESCE(MAX("actualCreditsUsed"), 0)`).
		Where(`"id" = ?`, jobID).
		Scan(&totalCredits).Error; err != nil {
		m.Logger.WithError(ctx, err).Error("Failed to get total credits used by job ID")
		m.setSpanError(span, err)
		return 0, fmt.Errorf("failed to get total credits used by job ID: %w", err)
	}

	return totalCredits, nil
}

// StartJob moves a queued job to running and stamps its heartbeat. Returns false when the job
// is no longer queued (cancelled, failed by the lost-job sweep, or started elsewhere).
func (m *PostgresManager) StartJob(ctx context.Context, jobID string, startedAt time.Time) (bool, error) {
	res := m.DB.WithContext(ctx).Model(&entities.JobQueue{}).
		Where(`"id" = ? AND "status" = ?`, jobID, entities.JobStatusQueued).
		Updates(map[string]interface{}{
			"status":      entities.JobStatusRunning,
			"startedAt":   startedAt,
			"heartbeatAt": startedAt,
		})
	if res.Error != nil {
		return false, fmt.Errorf("failed to start job %s: %w", jobID, res.Error)
	}
	return res.RowsAffected == 1, nil
}

// TouchJobs stamps the heartbeat of the given jobs that are still queued or running.
func (m *PostgresManager) TouchJobs(ctx context.Context, jobIDs []string) error {
	if len(jobIDs) == 0 {
		return nil
	}
	if err := m.DB.WithContext(ctx).Model(&entities.JobQueue{}).
		Where(`"id" IN ? AND "status" IN ?`, jobIDs, []string{entities.JobStatusQueued, entities.JobStatusRunning}).
		Update("heartbeatAt", time.Now()).Error; err != nil {
		return fmt.Errorf("failed to touch %d jobs: %w", len(jobIDs), err)
	}
	return nil
}

// staleJobWhere matches queued or running jobs no pod holds: a stale heartbeat, or no heartbeat
// and queued/created before the cutoff (the message never reached a pod).
const staleJobWhere = `"status" IN ? AND (("heartbeatAt" IS NOT NULL AND "heartbeatAt" < ?) OR ("heartbeatAt" IS NULL AND COALESCE("queuedAt", "createdAt") < ?))`

func staleJobArgs(cutoff entities.StaleJobCutoff) []interface{} {
	return []interface{}{[]string{entities.JobStatusQueued, entities.JobStatusRunning}, cutoff.HeartbeatBefore, cutoff.CreatedBefore}
}

// ListStaleJobs returns up to limit stale jobs (see staleJobWhere) with an id after afterID,
// in id order, so a caller can page through all of them.
func (m *PostgresManager) ListStaleJobs(ctx context.Context, cutoff entities.StaleJobCutoff, afterID string, limit int) ([]entities.JobQueue, error) {
	query := m.DB.WithContext(ctx).Where(staleJobWhere, staleJobArgs(cutoff)...)
	if afterID != "" {
		query = query.Where(`"id" > ?`, afterID)
	}
	var jobs []entities.JobQueue
	if err := query.Order(`"id"`).Limit(limit).Find(&jobs).Error; err != nil {
		return nil, fmt.Errorf("failed to list stale jobs: %w", err)
	}
	return jobs, nil
}

// FailLostJob marks a job failed if it is still stale (see staleJobWhere), and fails the cells it
// left in "processing". Returns false when the job ended or heartbeated meanwhile.
func (m *PostgresManager) FailLostJob(ctx context.Context, jobID, tableInstanceID, errMsg string, cutoff entities.StaleJobCutoff) (bool, error) {
	claimed := false
	err := m.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&entities.JobQueue{}).
			Where(`"id" = ?`, jobID).Where(staleJobWhere, staleJobArgs(cutoff)...).
			Updates(map[string]interface{}{
				"status":       entities.JobStatusFailed,
				"completedAt":  time.Now(),
				"errorMessage": errMsg,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return nil
		}
		claimed = true
		// Cells are filtered through the indexed columnId and locked in (rowId, columnId)
		// order, the order the bulk writers use.
		return tx.Exec(`
			UPDATE "CellData" SET "processingStatus" = 'failed', "errorMessage" = ?, "updatedAt" = NOW()
			WHERE "id" IN (
				SELECT "id" FROM "CellData"
				WHERE "columnId" IN (SELECT "id" FROM "TableColumn" WHERE "tableInstanceId" = ?)
					AND "jobId" = ? AND "processingStatus" = 'processing'
				ORDER BY "rowId", "columnId" FOR UPDATE
			) AND "processingStatus" = 'processing'
		`, errMsg, tableInstanceID, jobID).Error
	})
	if err != nil {
		return false, fmt.Errorf("failed to fail lost job %s: %w", jobID, err)
	}
	return claimed, nil
}

// RedriveLostJob atomically resets a stale job back to queued, increments its attempts
// counter (when attempts < maxAttempts), refreshes queuedAt and clears heartbeatAt (NULL so
// unclaimedQueuedAfter applies while waiting in RabbitMQ), and resets any "processing" cells
// back to "queued". Returns false when another pod claimed/ended/heartbeated the job or
// maxAttempts was reached.
func (m *PostgresManager) RedriveLostJob(ctx context.Context, jobID, tableInstanceID string, cutoff entities.StaleJobCutoff, maxAttempts int) (bool, error) {
	claimed := false
	now := time.Now()
	err := m.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&entities.JobQueue{}).
			Where(`"id" = ? AND "attempts" < ?`, jobID, maxAttempts).
			Where(staleJobWhere, staleJobArgs(cutoff)...).
			Updates(map[string]interface{}{
				"status":      entities.JobStatusQueued,
				"attempts":    gorm.Expr(`"attempts" + 1`),
				"queuedAt":    now,
				"heartbeatAt": nil,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return nil
		}
		claimed = true
		return tx.Exec(`
			UPDATE "CellData" SET "processingStatus" = 'queued', "updatedAt" = NOW()
			WHERE "id" IN (
				SELECT "id" FROM "CellData"
				WHERE "columnId" IN (SELECT "id" FROM "TableColumn" WHERE "tableInstanceId" = ?)
					AND "jobId" = ? AND "processingStatus" = 'processing'
				ORDER BY "rowId", "columnId" FOR UPDATE
			) AND "processingStatus" = 'processing'
		`, tableInstanceID, jobID).Error
	})
	if err != nil {
		return false, fmt.Errorf("failed to redrive lost job %s: %w", jobID, err)
	}
	return claimed, nil
}
