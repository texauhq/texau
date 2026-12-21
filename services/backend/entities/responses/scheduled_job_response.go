package responses

import (
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// ScheduledJobResponse represents the response for a scheduled job
type ScheduledJobResponse struct {
	ID              string  `json:"id"`
	Name            string  `json:"name"`
	WorkspaceID     string  `json:"workspaceId"`
	TableInstanceID string  `json:"tableInstanceId"`
	TableName       *string `json:"tableName,omitempty"`
	CreatedByUserID *string `json:"createdByUserId,omitempty"`
	UpdatedByUserID *string `json:"updatedByUserId,omitempty"`

	// Mode
	Mode   models.ScheduledJobMode `json:"mode"`
	Filter map[string]interface{}  `json:"filter,omitempty"`

	// Cron-based scheduling
	CronExpression *string                   `json:"cronExpression,omitempty"`
	UserTimezone   *string                   `json:"userTimezone,omitempty"`
	StartDate      *time.Time                `json:"startDate,omitempty"`
	EndDate        *time.Time                `json:"endDate,omitempty"`
	RetryAttempt   *int                      `json:"retryAttempt,omitempty"`
	Status         models.ScheduledJobStatus `json:"status"`

	// One-time scheduling
	ScheduledAt *time.Time `json:"scheduledAt,omitempty"`

	Priority int `json:"priority"`

	// Execution Tracking
	LastExecutionAt     *time.Time        `json:"lastExecutionAt,omitempty"`
	LastExecutionStatus *models.JobStatus `json:"lastExecutionStatus,omitempty"`
	NextExecutionAt     *time.Time        `json:"nextExecutionAt,omitempty"`
	ExecutionCount      int               `json:"executionCount"`

	// Incremental Run Tracking
	LastExecutedJobID *string `json:"lastExecutedJobId,omitempty"`

	// Credit Management
	EstimatedCreditsPerRun *int `json:"estimatedCreditsPerRun,omitempty"`

	// Error
	ErrorMsg *string `json:"errorMsg,omitempty"`

	// Timestamps
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`

	// Relations (optional)
	CreatedBy *UserBasicInfo `json:"createdBy,omitempty"`
	UpdatedBy *UserBasicInfo `json:"updatedBy,omitempty"`
}

// ScheduledJobListItemResponse represents a scheduled job item in a list
type ScheduledJobListItemResponse struct {
	ID                  string                    `json:"id"`
	Name                string                    `json:"name"`
	WorkspaceID         string                    `json:"workspaceId"`
	TableInstanceID     string                    `json:"tableInstanceId"`
	TableName           *string                   `json:"tableName,omitempty"`
	Mode                models.ScheduledJobMode   `json:"mode"`
	Status              models.ScheduledJobStatus `json:"status"`
	CronExpression      *string                   `json:"cronExpression,omitempty"`
	UserTimezone        string                    `json:"userTimezone,omitempty"`
	ScheduledAt         *time.Time                `json:"scheduledAt,omitempty"`
	Priority            int                       `json:"priority"`
	LastExecutionAt     *time.Time                `json:"lastExecutionAt,omitempty"`
	LastExecutionStatus *models.JobStatus         `json:"lastExecutionStatus,omitempty"`
	NextExecutionAt     *time.Time                `json:"nextExecutionAt,omitempty"`
	ExecutionCount      int                       `json:"executionCount"`
	CreatedAt           time.Time                 `json:"createdAt"`
	UpdatedAt           time.Time                 `json:"updatedAt"`
}

// ScheduledJobListResponse represents the paginated list response
type ScheduledJobListResponse struct {
	Data       []ScheduledJobListItemResponse `json:"data"`
	Pagination PaginationResponse             `json:"pagination"`
}

// ToScheduledJobResponse converts a ScheduledJob model to ScheduledJobResponse
func ToScheduledJobResponse(job *models.ScheduledJob) *ScheduledJobResponse {
	response := &ScheduledJobResponse{
		ID:                     job.ID,
		Name:                   job.Name,
		WorkspaceID:            job.WorkspaceID,
		TableInstanceID:        job.TableInstanceID,
		CreatedByUserID:        job.CreatedByUserID,
		UpdatedByUserID:        job.UpdatedByUserID,
		Mode:                   job.Mode,
		CronExpression:         job.CronExpression,
		UserTimezone:           job.UserTimezone,
		StartDate:              job.StartDate,
		EndDate:                job.EndDate,
		RetryAttempt:           job.RetryAttempt,
		Status:                 job.Status,
		ScheduledAt:            job.ScheduledAt,
		Priority:               job.Priority,
		LastExecutionAt:        job.LastExecutionAt,
		LastExecutionStatus:    job.LastExecutionStatus,
		NextExecutionAt:        job.NextExecutionAt,
		ExecutionCount:         job.ExecutionCount,
		LastExecutedJobID:      job.LastExecutedJobID,
		EstimatedCreditsPerRun: job.EstimatedCreditsPerRun,
		ErrorMsg:               job.ErrorMsg,
		CreatedAt:              job.CreatedAt,
		UpdatedAt:              job.UpdatedAt,
	}

	// Filter is now properly typed as JSONB which implements Scanner
	if job.Filter != nil {
		response.Filter = job.Filter
	}

	// Extract table name from TableInstance relation if available
	if job.TableInstance != nil {
		response.TableName = &job.TableInstance.Name
	}

	// Add user info if available
	if job.CreatedBy != nil {
		response.CreatedBy = &UserBasicInfo{
			ID:        job.CreatedBy.ID,
			Email:     job.CreatedBy.Email,
			FirstName: job.CreatedBy.FirstName,
			LastName:  job.CreatedBy.LastName,
		}
	}

	if job.UpdatedBy != nil {
		response.UpdatedBy = &UserBasicInfo{
			ID:        job.UpdatedBy.ID,
			Email:     job.UpdatedBy.Email,
			FirstName: job.UpdatedBy.FirstName,
			LastName:  job.UpdatedBy.LastName,
		}
	}

	return response
}

// ToScheduledJobListItemResponse converts a ScheduledJob model to ScheduledJobListItemResponse
func ToScheduledJobListItemResponse(job *models.ScheduledJob) *ScheduledJobListItemResponse {
	response := &ScheduledJobListItemResponse{
		ID:                  job.ID,
		Name:                job.Name,
		WorkspaceID:         job.WorkspaceID,
		TableInstanceID:     job.TableInstanceID,
		Mode:                job.Mode,
		Status:              job.Status,
		CronExpression:      job.CronExpression,
		ScheduledAt:         job.ScheduledAt,
		Priority:            job.Priority,
		LastExecutionAt:     job.LastExecutionAt,
		LastExecutionStatus: job.LastExecutionStatus,
		NextExecutionAt:     job.NextExecutionAt,
		ExecutionCount:      job.ExecutionCount,
		CreatedAt:           job.CreatedAt,
		UpdatedAt:           job.UpdatedAt,
	}

	// Extract user timezone if available
	if job.UserTimezone != nil {
		response.UserTimezone = *job.UserTimezone
	}

	// Extract table name from TableInstance relation if available
	if job.TableInstance != nil {
		response.TableName = &job.TableInstance.Name
	}

	return response
}

// JobQueueHistoryResponse represents a job queue entry in the history
type JobQueueHistoryResponse struct {
	ID                  string      `json:"id"`
	OrganizationID      string      `json:"organizationId"`
	TableInstanceID     string      `json:"tableInstanceId"`
	JobType             string      `json:"jobType"`
	TargetType          string      `json:"targetType"`
	TargetRows          []string    `json:"targetRows"`
	TargetColumns       []string    `json:"targetColumns"`
	TargetCellID        *string     `json:"targetCellId,omitempty"`
	WaterfallGroupID    *string     `json:"waterfallGroupId,omitempty"`
	RowLimit            *int        `json:"rowLimit,omitempty"`
	StartingRow         int         `json:"startingRow"`
	ActualRowsProcessed int         `json:"actualRowsProcessed"`
	ExternalJobID       *string     `json:"externalJobId,omitempty"`
	EstimatedCredits    *int        `json:"estimatedCredits,omitempty"`
	ActualCreditsUsed   int         `json:"actualCreditsUsed"`
	CreditCheckPassed   bool        `json:"creditCheckPassed"`
	Status              string      `json:"status"`
	Priority            int         `json:"priority"`
	Attempts            int         `json:"attempts"`
	MaxAttempts         int         `json:"maxAttempts"`
	QueuedAt            time.Time   `json:"queuedAt"`
	StartedAt           *time.Time  `json:"startedAt,omitempty"`
	CompletedAt         *time.Time  `json:"completedAt,omitempty"`
	ResultSummary       interface{} `json:"resultSummary"`
	ErrorMessage        *string     `json:"errorMessage,omitempty"`
	CreatedByUserID     *string     `json:"createdByUserId,omitempty"`
	ScheduledJobID      *string     `json:"scheduledJobId,omitempty"`
	CreatedAt           time.Time   `json:"createdAt"`
}

// ScheduledJobHistoryResponse represents the paginated job history response
type ScheduledJobHistoryResponse struct {
	Data       []JobQueueHistoryResponse `json:"data"`
	Pagination PaginationResponse        `json:"pagination"`
}

// ToJobQueueHistoryResponse converts a JobQueue model to JobQueueHistoryResponse
func ToJobQueueHistoryResponse(job *models.JobQueue) *JobQueueHistoryResponse {
	return &JobQueueHistoryResponse{
		ID:                  job.ID,
		OrganizationID:      job.OrganizationID,
		TableInstanceID:     job.TableInstanceID,
		JobType:             job.JobType,
		TargetType:          string(job.TargetType),
		TargetRows:          job.TargetRows,
		TargetColumns:       job.TargetColumns,
		TargetCellID:        job.TargetCellID,
		WaterfallGroupID:    job.WaterfallGroupID,
		RowLimit:            job.RowLimit,
		StartingRow:         job.StartingRow,
		ActualRowsProcessed: job.ActualRowsProcessed,
		ExternalJobID:       job.ExternalJobID,
		EstimatedCredits:    job.EstimatedCredits,
		ActualCreditsUsed:   job.ActualCreditsUsed,
		CreditCheckPassed:   job.CreditCheckPassed,
		Status:              job.Status,
		Priority:            job.Priority,
		Attempts:            job.Attempts,
		MaxAttempts:         job.MaxAttempts,
		QueuedAt:            job.QueuedAt,
		StartedAt:           job.StartedAt,
		CompletedAt:         job.CompletedAt,
		ResultSummary:       job.ResultSummary,
		ErrorMessage:        job.ErrorMessage,
		CreatedByUserID:     job.CreatedByUserID,
		ScheduledJobID:      job.ScheduledJobID,
		CreatedAt:           job.CreatedAt,
	}
}
