package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// WorkbookMember represents a per-workbook RBAC membership assignment (used for agency client scoping & handover).
type WorkbookMember struct {
	ID              string         `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	WorkbookID      string         `gorm:"column:workbookId;type:uuid;not null;index:idx_workbook_member_workbook" json:"workbookId"`
	WorkspaceID     string         `gorm:"column:workspaceId;type:uuid;not null;index:idx_workbook_member_workspace_user,priority:1" json:"workspaceId"`
	UserID          string         `gorm:"column:userId;type:uuid;not null;index:idx_workbook_member_workspace_user,priority:2" json:"userId"`
	Role            WorkspaceRole  `gorm:"column:role;type:varchar(32);not null;default:'VIEWER'" json:"role"`
	CreatedByUserID *string        `gorm:"column:createdByUserId;type:uuid" json:"createdByUserId,omitempty"`
	CreatedAt       time.Time      `gorm:"column:createdAt;autoCreateTime" json:"createdAt"`
	UpdatedAt       time.Time      `gorm:"column:updatedAt;autoUpdateTime" json:"updatedAt"`
	DeletedAt       gorm.DeletedAt `gorm:"column:deletedAt;index" json:"deletedAt,omitempty"`

	// Relations
	User     *User     `gorm:"foreignKey:UserID" json:"user,omitempty"`
	Workbook *Workbook `gorm:"foreignKey:WorkbookID" json:"workbook,omitempty"`
}

// TableName specifies the table name for WorkbookMember model.
func (WorkbookMember) TableName() string {
	return "WorkbookMember"
}

// BeforeCreate generates UUIDv7 for the ID field.
func (w *WorkbookMember) BeforeCreate(tx *gorm.DB) error {
	if w.ID == "" {
		w.ID = uuid.Must(uuid.NewV7()).String()
	}
	return nil
}
