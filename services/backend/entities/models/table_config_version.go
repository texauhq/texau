package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// TableConfigVersion stores an immutable snapshot of a table's column and config state.
type TableConfigVersion struct {
	ID              string    `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	WorkspaceID     string    `gorm:"column:workspaceId;type:uuid;not null;index" json:"workspaceId"`
	TableInstanceID string    `gorm:"column:tableInstanceId;type:uuid;not null;index" json:"tableInstanceId"`
	VersionNumber   int       `gorm:"column:versionNumber;not null" json:"versionNumber"`
	Reason          string    `gorm:"column:reason;type:varchar(128);not null;default:'auto'" json:"reason"`
	Snapshot        JSONB     `gorm:"column:snapshot;type:jsonb;not null" json:"snapshot"`
	CreatedByUserID *string   `gorm:"column:createdByUserId;type:uuid" json:"createdByUserId,omitempty"`
	CreatedAt       time.Time `gorm:"column:createdAt;autoCreateTime" json:"createdAt"`
}

// TableName specifies the table name for TableConfigVersion.
func (TableConfigVersion) TableName() string {
	return "TableConfigVersion"
}

// BeforeCreate generates a UUIDv7 ID when empty.
func (v *TableConfigVersion) BeforeCreate(_ *gorm.DB) error {
	if v.ID == "" {
		v.ID = uuid.Must(uuid.NewV7()).String()
	}
	if v.Reason == "" {
		v.Reason = "auto"
	}
	return nil
}
