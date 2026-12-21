package models

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// WorkspaceFunction defines a reusable multi-step subworkflow scoped to a workspace.
type WorkspaceFunction struct {
	ID              string          `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	WorkspaceID     string          `gorm:"column:workspaceId;type:uuid;not null;index" json:"workspaceId"`
	Name            string          `gorm:"column:name;type:varchar(255);not null" json:"name"`
	Slug            string          `gorm:"column:slug;type:varchar(128);not null" json:"slug"`
	Description     *string         `gorm:"column:description;type:text" json:"description,omitempty"`
	InputSchema     json.RawMessage `gorm:"column:inputSchema;type:jsonb;not null;default:'[]'" json:"inputSchema"`
	Steps           json.RawMessage `gorm:"column:steps;type:jsonb;not null;default:'[]'" json:"steps"`
	OutputMapping   JSONB           `gorm:"column:outputMapping;type:jsonb;not null;default:'{}'" json:"outputMapping"`
	IsActive        bool            `gorm:"column:isActive;not null;default:true" json:"isActive"`
	CreatedByUserID *string         `gorm:"column:createdByUserId;type:uuid" json:"createdByUserId,omitempty"`
	CreatedAt       time.Time       `gorm:"column:createdAt;autoCreateTime" json:"createdAt"`
	UpdatedAt       time.Time       `gorm:"column:updatedAt;autoUpdateTime" json:"updatedAt"`
}

// TableName specifies the table name for WorkspaceFunction.
func (WorkspaceFunction) TableName() string {
	return "WorkspaceFunction"
}

// BeforeCreate generates a UUIDv7 ID when empty.
func (f *WorkspaceFunction) BeforeCreate(_ *gorm.DB) error {
	if f.ID == "" {
		f.ID = uuid.Must(uuid.NewV7()).String()
	}
	if len(f.InputSchema) == 0 {
		f.InputSchema = json.RawMessage("[]")
	}
	if len(f.Steps) == 0 {
		f.Steps = json.RawMessage("[]")
	}
	return nil
}
