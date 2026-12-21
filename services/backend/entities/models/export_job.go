package models

import "time"

// ExportStatus represents the current state of an export job
// Must match Prisma enum: ExportCSVJobStatus
type ExportStatus string

const (
	ExportStatusPending    ExportStatus = "PENDING"
	ExportStatusProcessing ExportStatus = "PROCESSING"
	ExportStatusCompleted  ExportStatus = "COMPLETED"
	ExportStatusFailed     ExportStatus = "FAILED"
	ExportStatusExpired    ExportStatus = "EXPIRED"
)

// ExportCSVJob represents a CSV export job
type ExportCSVJob struct {
	ID                   string       `gorm:"type:uuid;primaryKey" json:"id"`
	WorkspaceID          string       `gorm:"column:workspaceId;type:uuid;not null;index" json:"workspaceId"`
	TableInstanceID      string       `gorm:"column:tableInstanceId;type:uuid;not null;index" json:"tableId"`
	UserID               string       `gorm:"column:userId;type:uuid;not null" json:"userId"`
	FileName             string       `gorm:"column:fileName;type:varchar(255);not null" json:"fileName"`
	Status               ExportStatus `gorm:"type:varchar(50);not null;default:'PENDING'" json:"status"`
	UploadedFilePath     *string      `gorm:"column:uploadedFilePath;type:text" json:"uploadedFilePath,omitempty"`
	ExpiresAt            *time.Time   `gorm:"column:expiresAt;type:timestamptz" json:"expiresAt,omitempty"`
	TotalRecordsCount    int          `gorm:"column:totalRecordsCount;default:0" json:"totalRecordsInViewCount"`
	RecordsExportedCount int          `gorm:"column:recordsExportedCount;default:0" json:"recordsExportedCount"`
	ErrorMessage         *string      `gorm:"column:errorMessage;type:text" json:"errorMessage,omitempty"`
	CreatedAt            time.Time    `gorm:"column:createdAt;autoCreateTime" json:"createdAt"`
	UpdatedAt            time.Time    `gorm:"column:updatedAt;autoUpdateTime" json:"updatedAt"`

	// Transient field - not stored in DB, only used in API responses
	DownloadURL *string `gorm:"-" json:"downloadUrl,omitempty"`
}

// TableName specifies the table name for GORM
func (ExportCSVJob) TableName() string {
	return "ExportCSVJob"
}

// ObjectKey isolates same-name exports and stays stable across retries of this job.
func (j ExportCSVJob) ObjectKey() string {
	return j.WorkspaceID + "/exports/" + j.ID + "/" + j.FileName + ".csv"
}
