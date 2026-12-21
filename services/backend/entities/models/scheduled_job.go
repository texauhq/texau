package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ScheduledJobMode represents the scheduling mode
type ScheduledJobMode string

const (
	ScheduledJobModeOnce     ScheduledJobMode = "once"
	ScheduledJobModeInterval ScheduledJobMode = "interval"
)

// ScheduledJobStatus represents the status of a scheduled job
type ScheduledJobStatus string

const (
	ScheduledJobStatusActive    ScheduledJobStatus = "active"
	ScheduledJobStatusPaused    ScheduledJobStatus = "paused"
	ScheduledJobStatusCompleted ScheduledJobStatus = "completed"
	ScheduledJobStatusFailed    ScheduledJobStatus = "failed"
)

// JobStatus represents the execution status of a job
type JobStatus string

const (
	JobStatusQueued    JobStatus = "queued"
	JobStatusRunning   JobStatus = "running"
	JobStatusCompleted JobStatus = "completed"
	JobStatusFailed    JobStatus = "failed"
	JobStatusCancelled JobStatus = "cancelled"
)

// ScheduledJob represents a scheduled job in the system
type ScheduledJob struct {
	ID              string  `gorm:"column:id;type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	Name            string  `gorm:"column:name;type:varchar(255);not null" json:"name"`
	WorkspaceID     string  `gorm:"column:workspaceId;type:uuid;not null;index:idx_scheduled_job_workspace" json:"workspaceId"`
	TableInstanceID string  `gorm:"column:tableInstanceId;type:uuid;not null;index:idx_scheduled_job_table" json:"tableInstanceId"`
	CreatedByUserID *string `gorm:"column:createdByUserId;type:uuid" json:"createdByUserId,omitempty"`
	UpdatedByUserID *string `gorm:"column:updatedByUserId;type:uuid" json:"updatedByUserId,omitempty"`

	// Mode
	Mode   ScheduledJobMode `gorm:"column:mode;type:varchar(50);not null;index:idx_scheduled_job_mode" json:"mode"`
	Filter JSONB            `gorm:"column:filter;type:jsonb" json:"filter,omitempty"`

	// Cron-based scheduling
	CronExpression *string            `gorm:"column:cronExpression;type:varchar(100)" json:"cronExpression,omitempty"`
	UserTimezone   *string            `gorm:"column:userTimezone;type:varchar(50);default:'UTC'" json:"userTimezone,omitempty"`
	StartDate      *time.Time         `gorm:"column:startDate;type:timestamptz" json:"startDate,omitempty"`
	EndDate        *time.Time         `gorm:"column:endDate;type:timestamptz" json:"endDate,omitempty"`
	RetryAttempt   *int               `gorm:"column:retryAttempt" json:"retryAttempt,omitempty"`
	Status         ScheduledJobStatus `gorm:"column:status;type:varchar(50);not null;default:'active'" json:"status"`

	// One-time scheduling
	ScheduledAt *time.Time `gorm:"column:scheduledAt;type:timestamptz" json:"scheduledAt,omitempty"`

	Priority int `gorm:"column:priority;not null;default:5" json:"priority"`

	// Execution Tracking
	LastExecutionAt     *time.Time `gorm:"column:lastExecutionAt;type:timestamptz" json:"lastExecutionAt,omitempty"`
	LastExecutionStatus *JobStatus `gorm:"column:lastExecutionStatus;type:varchar(50)" json:"lastExecutionStatus,omitempty"`
	NextExecutionAt     *time.Time `gorm:"column:nextExecutionAt;type:timestamptz;index:idx_scheduled_job_next_execution" json:"nextExecutionAt,omitempty"`
	ExecutionCount      int        `gorm:"column:executionCount;not null;default:0" json:"executionCount"`

	// Incremental Run Tracking
	LastExecutedJobID *string `gorm:"column:lastExecutedJobId;type:uuid" json:"lastExecutedJobId,omitempty"`

	// Scheduler Provider Info (for periodic jobs, used for unregistering)
	Provider   *string `gorm:"column:provider;type:varchar(50)" json:"provider,omitempty"`
	ProviderID *string `gorm:"column:providerId;type:varchar(255)" json:"providerId,omitempty"`

	// Credit Management
	EstimatedCreditsPerRun *int `gorm:"column:estimatedCreditsPerRun" json:"estimatedCreditsPerRun,omitempty"`

	// Error
	ErrorMsg *string `gorm:"column:errorMsg;type:varchar(255)" json:"errorMsg,omitempty"`

	// Timestamps
	CreatedAt time.Time  `gorm:"column:createdAt;autoCreateTime" json:"createdAt"`
	UpdatedAt time.Time  `gorm:"column:updatedAt;autoUpdateTime" json:"updatedAt"`
	DeletedAt *time.Time `gorm:"column:deletedAt" json:"deletedAt,omitempty"`
	IsDeleted bool       `gorm:"column:isDeleted;default:false" json:"isDeleted"`

	// Relations
	Workspace       *Workspace     `gorm:"foreignKey:WorkspaceID;references:ID" json:"workspace,omitempty"`
	TableInstance   *TableInstance `gorm:"foreignKey:TableInstanceID;references:ID" json:"tableInstance,omitempty"`
	CreatedBy       *User          `gorm:"foreignKey:CreatedByUserID;references:ID" json:"createdBy,omitempty"`
	UpdatedBy       *User          `gorm:"foreignKey:UpdatedByUserID;references:ID" json:"updatedBy,omitempty"`
	LastExecutedJob *JobQueue      `gorm:"foreignKey:LastExecutedJobID;references:ID" json:"lastExecutedJob,omitempty"`
}

// TableName specifies the table name for ScheduledJob model
func (ScheduledJob) TableName() string {
	return "ScheduledJob"
}

// BeforeCreate generates UUIDv7 for the ID field
func (s *ScheduledJob) BeforeCreate(tx *gorm.DB) error {
	if s.ID == "" {
		s.ID = uuid.Must(uuid.NewV7()).String()
	}
	return nil
}
