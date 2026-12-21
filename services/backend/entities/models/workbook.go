package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Workbook represents a container that groups multiple TableInstances together
type Workbook struct {
	ID              string         `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	WorkspaceID     string         `gorm:"column:workspaceId;type:uuid;not null;index" json:"workspaceId"`
	Name            string         `gorm:"column:name;type:varchar(255);not null" json:"name"`
	Description     *string        `gorm:"column:description;type:text" json:"description,omitempty"`
	Settings        JSONB          `gorm:"column:settings;type:jsonb;not null;default:'{}'" json:"settings"`
	IsActive        bool           `gorm:"column:isActive;not null;default:true" json:"isActive"`
	CreatedByUserID *string        `gorm:"column:createdByUserId;type:uuid" json:"createdByUserId,omitempty"`
	UpdatedByUserID *string        `gorm:"column:updatedByUserId;type:uuid" json:"updatedByUserId,omitempty"`
	CreatedAt       time.Time      `gorm:"column:createdAt;autoCreateTime" json:"createdAt"`
	UpdatedAt       time.Time      `gorm:"column:updatedAt;autoUpdateTime" json:"updatedAt"`
	DeletedAt       gorm.DeletedAt `gorm:"column:deletedAt;index" json:"deletedAt,omitempty"`

	// Relations
	Tables    []TableInstance `gorm:"foreignKey:WorkbookID" json:"tables,omitempty"`
	CreatedBy *User           `gorm:"foreignKey:CreatedByUserID;references:ID" json:"createdBy,omitempty"`
	UpdatedBy *User           `gorm:"foreignKey:UpdatedByUserID;references:ID" json:"updatedBy,omitempty"`
}

// TableName specifies the table name for Workbook model
func (Workbook) TableName() string {
	return "Workbook"
}

// BeforeCreate generates UUIDv7 for the ID field
func (w *Workbook) BeforeCreate(tx *gorm.DB) error {
	if w.ID == "" {
		w.ID = uuid.Must(uuid.NewV7()).String()
	}
	if len(w.Settings) == 0 {
		w.Settings = JSONB{}
	}
	return nil
}
