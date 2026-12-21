package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// JobTargetType represents the type of target for a job
type JobTargetType string

const (
	JobTargetTypeCell   JobTargetType = "cell"
	JobTargetTypeRow    JobTargetType = "row"
	JobTargetTypeColumn JobTargetType = "column"
	JobTargetTypeTable  JobTargetType = "table"
)

// JobQueue represents a job in the queue
type JobQueue struct {
	ID                  string        `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	OrganizationID      string        `gorm:"column:organizationId;type:uuid;not null;index" json:"organizationId"`
	TableInstanceID     string        `gorm:"column:tableInstanceId;type:uuid;not null;index" json:"tableInstanceId"`
	JobType             string        `gorm:"column:jobType;type:varchar(100);not null" json:"jobType"`
	TargetType          JobTargetType `gorm:"column:targetType;type:varchar(50);not null" json:"targetType"`
	TargetRows          StringArray   `gorm:"column:targetRows;type:text[];index" json:"targetRows"`
	TargetColumns       StringArray   `gorm:"column:targetColumns;type:text[]" json:"targetColumns"`
	TargetCellID        *string       `gorm:"column:targetCellId;type:uuid" json:"targetCellId,omitempty"`
	WaterfallGroupID    *string       `gorm:"column:waterfallGroupId;type:uuid;index" json:"waterfallGroupId,omitempty"`
	RowLimit            *int          `gorm:"column:rowLimit;type:int" json:"rowLimit,omitempty"`
	StartingRow         int           `gorm:"column:startingRow;type:int;not null;default:1" json:"startingRow"`
	ActualRowsProcessed int           `gorm:"column:actualRowsProcessed;type:int;not null;default:0" json:"actualRowsProcessed"`
	ExternalJobID       *string       `gorm:"column:externalJobId;type:varchar(255)" json:"externalJobId,omitempty"`
	EstimatedCredits    *int          `gorm:"column:estimatedCredits;type:int" json:"estimatedCredits,omitempty"`
	ActualCreditsUsed   int           `gorm:"column:actualCreditsUsed;type:int;not null;default:0" json:"actualCreditsUsed"`
	CreditCheckPassed   bool          `gorm:"column:creditCheckPassed;default:false" json:"creditCheckPassed"`
	Status              string        `gorm:"type:varchar(50);not null;default:'queued';index" json:"status"`
	Priority            int           `gorm:"type:int;not null;default:5" json:"priority"`
	Attempts            int           `gorm:"type:int;not null;default:0" json:"attempts"`
	MaxAttempts         int           `gorm:"column:maxAttempts;type:int;not null;default:3" json:"maxAttempts"`
	QueuedAt            time.Time     `gorm:"column:queuedAt;type:timestamptz;autoCreateTime" json:"queuedAt"`
	StartedAt           *time.Time    `gorm:"column:startedAt;type:timestamptz" json:"startedAt,omitempty"`
	CompletedAt         *time.Time    `gorm:"column:completedAt;type:timestamptz" json:"completedAt,omitempty"`
	ResultSummary       interface{}   `gorm:"column:resultSummary;type:jsonb;default:'{}'" json:"resultSummary"`
	ErrorMessage        *string       `gorm:"column:errorMessage;type:text" json:"errorMessage,omitempty"`
	CreatedByUserID     *string       `gorm:"column:createdByUserId;type:uuid" json:"createdByUserId,omitempty"`
	ScheduledJobID      *string       `gorm:"column:scheduledJobId;type:uuid" json:"scheduledJobId,omitempty"`
	CreatedAt           time.Time     `gorm:"column:createdAt;autoCreateTime" json:"createdAt"`
}

// TableName specifies the table name for JobQueue model
func (JobQueue) TableName() string {
	return "JobQueue"
}

// BeforeCreate generates UUIDv7 for the ID field
func (j *JobQueue) BeforeCreate(tx *gorm.DB) error {
	if j.ID == "" {
		j.ID = uuid.Must(uuid.NewV7()).String()
	}
	return nil
}
