package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Workspace represents a workspace in the system
type Workspace struct {
	ID             string     `gorm:"column:id;type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	Name           string     `gorm:"column:name;not null" json:"name"`
	Slug           *string    `gorm:"column:slug" json:"slug,omitempty"` // unique among live workspaces; app.texau.com/<slug>
	SubscriptionId *string    `gorm:"column:subscriptionId;type:uuid;uniqueIndex" json:"subscriptionId,omitempty"`
	OrgID          string     `gorm:"column:orgId;type:uuid;not null" json:"orgId"`
	UserID         string     `gorm:"column:userId;type:uuid;not null" json:"userId"`
	Description    *string    `gorm:"column:description" json:"description,omitempty"`
	Settings       JSONB      `gorm:"column:settings;type:jsonb" json:"settings,omitempty"`
	IsActive       bool       `gorm:"column:isActive;default:true" json:"isActive"`
	IsReadOnly     bool       `gorm:"column:isReadOnly;default:false" json:"isReadOnly"`
	ReadOnlyReason *string    `gorm:"column:readOnlyReason" json:"-"`
	DeletedAt      *time.Time `gorm:"column:deletedAt" json:"deletedAt,omitempty"`
	CreatedAt      time.Time  `gorm:"column:createdAt;autoCreateTime" json:"createdAt"`
	UpdatedAt      time.Time  `gorm:"column:updatedAt;autoUpdateTime" json:"updatedAt"`
}

// WorkspaceSettingCheckoutFailed is a reserved key that must stay out of client settings.
const WorkspaceSettingCheckoutFailed = "_checkoutFailed"

// TableName specifies the table name for Workspace model
func (Workspace) TableName() string {
	return "Workspace"
}

// AfterFind hides the server's own key.
func (w *Workspace) AfterFind(tx *gorm.DB) error {
	delete(w.Settings, WorkspaceSettingCheckoutFailed)
	return nil
}

// BeforeCreate generates UUIDv7 for the ID field
func (w *Workspace) BeforeCreate(tx *gorm.DB) error {
	if w.ID == "" {
		w.ID = uuid.Must(uuid.NewV7()).String()
	}
	return nil
}
