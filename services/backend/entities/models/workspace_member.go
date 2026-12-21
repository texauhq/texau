package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// WorkspaceRole represents the role of a workspace member
type WorkspaceRole string

const (
	WorkspaceRoleOwner  WorkspaceRole = "OWNER"
	WorkspaceRoleAdmin  WorkspaceRole = "ADMIN"
	WorkspaceRoleEditor WorkspaceRole = "EDITOR"
	WorkspaceRoleViewer WorkspaceRole = "VIEWER"
)

var workspaceRoleHierarchy = map[WorkspaceRole]int{
	WorkspaceRoleViewer: 0,
	WorkspaceRoleEditor: 1,
	WorkspaceRoleAdmin:  2,
	WorkspaceRoleOwner:  3,
}

// HasWorkspaceRoleOrAbove checks if userRole meets or exceeds minRole.
func HasWorkspaceRoleOrAbove(userRole, minRole WorkspaceRole) bool {
	userLevel, userOk := workspaceRoleHierarchy[userRole]
	minLevel, minOk := workspaceRoleHierarchy[minRole]
	if !userOk || !minOk {
		return false
	}
	return userLevel >= minLevel
}

// WorkspaceMember represents a member of a workspace
type WorkspaceMember struct {
	ID          string         `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	WorkspaceID string         `gorm:"column:workspaceId;type:uuid;not null;index:idx_workspace_user,priority:1" json:"workspaceId"`
	UserID      string         `gorm:"column:userId;type:uuid;not null;index:idx_workspace_user,priority:2" json:"userId"`
	Role        WorkspaceRole  `gorm:"type:varchar(50);not null;default:'VIEWER'" json:"role"`
	CreatedAt   time.Time      `gorm:"column:createdAt;autoCreateTime" json:"createdAt"`
	UpdatedAt   time.Time      `gorm:"column:updatedAt;autoUpdateTime" json:"updatedAt"`
	DeletedAt   gorm.DeletedAt `gorm:"column:deletedAt;index" json:"deletedAt,omitempty"`

	// Relations
	User      *User      `gorm:"foreignKey:UserID" json:"user,omitempty"`
	Workspace *Workspace `gorm:"foreignKey:WorkspaceID" json:"workspace,omitempty"`
}

// TableName specifies the table name for WorkspaceMember model
func (WorkspaceMember) TableName() string {
	return "WorkspaceMember"
}

// BeforeCreate generates UUIDv7 for the ID field
func (w *WorkspaceMember) BeforeCreate(tx *gorm.DB) error {
	if w.ID == "" {
		w.ID = uuid.Must(uuid.NewV7()).String()
	}
	return nil
}
