package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// WorkspaceInvite represents an invitation to join a workspace
type WorkspaceInvite struct {
	ID            string         `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	WorkspaceID   string         `gorm:"column:workspaceId;type:uuid;not null;index" json:"workspaceId"`
	Email         string         `gorm:"type:varchar(255);not null;index" json:"email"`
	Role          WorkspaceRole  `gorm:"type:varchar(50);not null;default:'VIEWER'" json:"role"`
	InviterUserID string         `gorm:"column:inviterUserId;type:uuid;not null" json:"inviterUserId"`
	ExpiresAt     time.Time      `gorm:"column:expiresAt;type:timestamptz;not null" json:"expiresAt"`
	AcceptedAt    *time.Time     `gorm:"column:acceptedAt;type:timestamptz" json:"acceptedAt,omitempty"`
	DeletedAt     gorm.DeletedAt `gorm:"column:deletedAt;type:timestamptz" json:"deletedAt,omitempty"`
	CreatedAt     time.Time      `gorm:"column:createdAt;autoCreateTime" json:"createdAt"`
	UpdatedAt     time.Time      `gorm:"column:updatedAt;autoUpdateTime" json:"updatedAt"`

	// Relations
	Workspace *Workspace `gorm:"foreignKey:WorkspaceID" json:"workspace,omitempty"`
	Inviter   *User      `gorm:"foreignKey:InviterUserID" json:"inviter,omitempty"`
}

// TableName specifies the table name for WorkspaceInvite model
func (WorkspaceInvite) TableName() string {
	return "WorkspaceInvite"
}

// BeforeCreate generates UUIDv7 for the ID field
func (w *WorkspaceInvite) BeforeCreate(tx *gorm.DB) error {
	if w.ID == "" {
		w.ID = uuid.Must(uuid.NewV7()).String()
	}
	return nil
}
