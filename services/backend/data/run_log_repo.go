package data

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// runGapSeconds is how far apart two batches of the same run can be created.
// One run request creates its batches in a tight loop, so 10s is generous.
const runGapSeconds = 10

type runLogRow struct {
	ID             string             `gorm:"column:id"`
	JobIDs         models.StringArray `gorm:"column:job_ids"`
	StartedAt      time.Time          `gorm:"column:started_at"`
	CompletedAt    *time.Time         `gorm:"column:completed_at"`
	Status         string             `gorm:"column:status"`
	JobType        string             `gorm:"column:job_type"`
	TargetType     string             `gorm:"column:target_type"`
	ScheduledJobID *string            `gorm:"column:scheduled_job_id"`
	TableID        string             `gorm:"column:table_id"`
	TableName      string             `gorm:"column:table_name"`
	TableDeleted   bool               `gorm:"column:table_deleted"`
	TargetColumns  models.StringArray `gorm:"column:target_columns"`
	Rows           int                `gorm:"column:rows"`
	Credits        float64            `gorm:"column:credits"`
	ErrorMessage   *string            `gorm:"column:error_message"`
	UserID         *string            `gorm:"column:user_id"`
	UserEmail      *string            `gorm:"column:user_email"`
	UserFirstName  *string            `gorm:"column:user_first_name"`
	UserLastName   *string            `gorm:"column:user_last_name"`
	UserAvatarURL  *string            `gorm:"column:user_avatar_url"`
	Total          int                `gorm:"column:total"`
}

// ListRuns returns the workspace's runs, newest first, and the total number of runs.
// A run is the set of JobQueue batches one run request created: same table, user,
// job type, target type, schedule and target columns, each created within
// runGapSeconds of the previous one.
func (m *postgresRepositoryManager) ListRuns(ctx context.Context, workspaceID string, f models.RunLogFilter) ([]models.RunLogEntry, int, error) {
	where := []string{`t."workspaceId" = ?`}
	args := []any{workspaceID}
	if f.TableID != "" {
		where = append(where, `j."tableInstanceId" = ?`)
		args = append(args, f.TableID)
	}
	if f.UserID != "" {
		where = append(where, `j."createdByUserId" = ?`)
		args = append(args, f.UserID)
	}
	having := ""
	if f.BilledOnly {
		having = `HAVING sum(COALESCE("actualCreditsUsed", 0)) > 0`
	}
	args = append(args, f.Limit, f.Offset)

	query := fmt.Sprintf(`
WITH batches AS (
	SELECT j.id, j."tableInstanceId", j."createdByUserId", j."targetType", j."jobType",
	       j."scheduledJobId", j."targetColumns", j."targetRows", j."createdAt", j."completedAt",
	       j.status, j."actualCreditsUsed", j."errorMessage",
	       CASE WHEN j."createdAt" - lag(j."createdAt") OVER w <= interval '%[1]d seconds' THEN 0 ELSE 1 END AS is_start
	FROM "JobQueue" j
	JOIN "TableInstance" t ON t.id = j."tableInstanceId"
	WHERE %[2]s
	WINDOW w AS (PARTITION BY j."tableInstanceId", j."createdByUserId", j."targetType", j."jobType",
	                          j."scheduledJobId", j."targetColumns" ORDER BY j."createdAt", j.id)
), numbered AS (
	SELECT b.*, sum(is_start) OVER (
		PARTITION BY "tableInstanceId", "createdByUserId", "targetType", "jobType", "scheduledJobId", "targetColumns"
		ORDER BY "createdAt", id) AS run_no
	FROM batches b
), runs AS (
	SELECT (array_agg(id ORDER BY "createdAt", id))[1]::text AS id,
	       array_agg(id ORDER BY "createdAt", id) AS job_ids,
	       min("createdAt") AS started_at,
	       CASE WHEN bool_or(status IN ('queued', 'running')) THEN NULL ELSE max("completedAt") END AS completed_at,
	       CASE WHEN bool_or(status IN ('queued', 'running')) THEN 'running'
	            WHEN bool_or(status = 'failed') THEN 'failed'
	            WHEN bool_or(status = 'cancelled') THEN 'cancelled'
	            ELSE 'completed' END AS status,
	       "jobType" AS job_type, "targetType"::text AS target_type, "scheduledJobId"::text AS scheduled_job_id,
	       "tableInstanceId" AS table_id, "createdByUserId" AS user_id, "targetColumns" AS target_columns,
	       sum(COALESCE(cardinality("targetRows"), 0))::int AS rows,
	       sum(COALESCE("actualCreditsUsed", 0)) / 1000.0 AS credits,
	       (array_agg("errorMessage" ORDER BY "createdAt") FILTER (WHERE "errorMessage" IS NOT NULL))[1] AS error_message
	FROM numbered
	GROUP BY "tableInstanceId", "createdByUserId", "targetType", "jobType", "scheduledJobId", "targetColumns", run_no
	%[3]s
)
SELECT r.id, r.job_ids, r.started_at, r.completed_at, r.status, r.job_type, r.target_type, r.scheduled_job_id,
       r.table_id::text AS table_id, t.name AS table_name, t."deletedAt" IS NOT NULL AS table_deleted,
       r.target_columns, r.rows, r.credits, r.error_message,
       u.id::text AS user_id, u.email AS user_email, u."firstName" AS user_first_name,
       u."lastName" AS user_last_name, u."avatarUrl" AS user_avatar_url,
       count(*) OVER () AS total
FROM runs r
JOIN "TableInstance" t ON t.id = r.table_id
LEFT JOIN "User" u ON u.id = r.user_id
ORDER BY r.started_at DESC, r.id
LIMIT ? OFFSET ?`, runGapSeconds, strings.Join(where, " AND "), having)

	var rows []runLogRow
	if err := m.getDB(ctx).Raw(query, args...).Scan(&rows).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to list runs")
		return nil, 0, fmt.Errorf("failed to list runs: %w", err)
	}

	total := 0
	if len(rows) > 0 {
		total = rows[0].Total
	} else if f.Offset > 0 {
		// Past the last page: count without paging so the client still gets the total.
		_, t, err := m.ListRuns(ctx, workspaceID, models.RunLogFilter{TableID: f.TableID, UserID: f.UserID, BilledOnly: f.BilledOnly, Limit: 1})
		if err != nil {
			return nil, 0, err
		}
		total = t
	}

	entries := make([]models.RunLogEntry, len(rows))
	var jobIDs, columnIDs []string
	for i, r := range rows {
		jobIDs = append(jobIDs, r.JobIDs...)
		columnIDs = append(columnIDs, r.TargetColumns...)
		entries[i] = models.RunLogEntry{
			ID: r.ID, JobIDs: r.JobIDs, StartedAt: r.StartedAt, CompletedAt: r.CompletedAt,
			Status: r.Status, JobType: r.JobType, TargetType: r.TargetType, ScheduledJobID: r.ScheduledJobID,
			TableID: r.TableID, TableName: r.TableName, TableDeleted: r.TableDeleted,
			Columns: []models.RunLogColumn{}, Rows: r.Rows, CreditsUsed: r.Credits, ErrorMessage: r.ErrorMessage,
		}
		if r.UserID != nil {
			entries[i].User = &models.RunLogUser{ID: *r.UserID, Email: deref(r.UserEmail),
				FirstName: deref(r.UserFirstName), LastName: deref(r.UserLastName), AvatarURL: r.UserAvatarURL}
		}
	}
	if len(entries) == 0 {
		return entries, total, nil
	}

	counts, err := m.runRowOutcomes(ctx, jobIDs)
	if err != nil {
		return nil, 0, err
	}
	names, err := m.columnNames(ctx, workspaceID, columnIDs)
	if err != nil {
		return nil, 0, err
	}
	for i, r := range rows {
		for _, id := range r.JobIDs {
			c := counts[id]
			entries[i].Found += c.Found
			entries[i].NotFound += c.NotFound
			entries[i].Failed += c.Failed
		}
		for _, id := range r.TargetColumns {
			entries[i].Columns = append(entries[i].Columns, models.RunLogColumn{ID: id, Name: names[id]})
		}
	}
	return entries, total, nil
}

type rowOutcome struct {
	JobID    string `gorm:"column:job_id"`
	Found    int    `gorm:"column:found"`
	NotFound int    `gorm:"column:not_found"`
	Failed   int    `gorm:"column:failed"`
}

// cellHasValue is true when a cell holds any value.
const cellHasValue = `(COALESCE(c."valueText", '') <> '' OR c."valueNumber" IS NOT NULL OR c."valueBoolean" IS NOT NULL OR c."valueDate" IS NOT NULL OR c."valueJson" IS NOT NULL)`

// runRowOutcomes counts, per job, rows found, not found and failed over the job's target columns.
// Counts are read live from CellData, so a later run over the same cells moves them;
// snapshot counts into JobQueue.resultSummary at completion if the log must be frozen.
func (m *postgresRepositoryManager) runRowOutcomes(ctx context.Context, jobIDs []string) (map[string]rowOutcome, error) {
	var out []rowOutcome
	err := m.getDB(ctx).Raw(`
SELECT job_id,
       count(*) FILTER (WHERE found) AS found,
       count(*) FILTER (WHERE NOT found AND failed) AS failed,
       count(*) FILTER (WHERE NOT found AND NOT failed AND not_found) AS not_found
FROM (
	SELECT c."jobId"::text AS job_id, c."rowId",
	       bool_or(c."processingStatus" = 'completed' AND `+cellHasValue+`) AS found,
	       bool_or(c."processingStatus" IN ('failed', 'validation_failed')) AS failed,
	       bool_or(c."processingStatus" = 'not_found' OR (c."processingStatus" = 'completed' AND NOT `+cellHasValue+`)) AS not_found
	FROM "CellData" c
	JOIN "JobQueue" j ON j.id = c."jobId"
	WHERE c."jobId" IN ?
	  AND (cardinality(j."targetColumns") = 0 OR c."columnId" = ANY (j."targetColumns"))
	GROUP BY c."jobId", c."rowId"
) per_row
GROUP BY job_id`, jobIDs).Scan(&out).Error
	if err != nil {
		m.logger.WithError(ctx, err).Error("Failed to count run outcomes")
		return nil, fmt.Errorf("failed to count run outcomes: %w", err)
	}
	byJob := make(map[string]rowOutcome, len(out))
	for _, o := range out {
		byJob[o.JobID] = o
	}
	return byJob, nil
}

// columnNames maps column ids (deleted ones included) to display names.
func (m *postgresRepositoryManager) columnNames(ctx context.Context, workspaceID string, ids []string) (map[string]string, error) {
	names := map[string]string{}
	if len(ids) == 0 {
		return names, nil
	}
	var out []struct {
		ID   string `gorm:"column:id"`
		Name string `gorm:"column:name"`
	}
	if err := m.getDB(ctx).Raw(`SELECT c.id::text AS id, COALESCE(NULLIF(c."displayName", ''), c."columnName") AS name FROM "TableColumn" c JOIN "TableInstance" t ON t.id = c."tableInstanceId" WHERE c.id::text IN ? AND t."workspaceId" = ?`, ids, workspaceID).Scan(&out).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to load column names")
		return nil, fmt.Errorf("failed to load column names: %w", err)
	}
	for _, o := range out {
		names[o.ID] = o.Name
	}
	return names, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
