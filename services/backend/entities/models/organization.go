package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Organization represents an organization in the system
type Organization struct {
	ID        string      `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	Name      string      `gorm:"not null" json:"name"`
	Slug      string      `gorm:"uniqueIndex;not null" json:"slug"`
	UserID    string      `gorm:"column:userId;type:uuid;not null" json:"userId"`
	Settings  interface{} `gorm:"type:jsonb" json:"settings,omitempty"`
	PlanTier  string      `gorm:"column:planTier;type:varchar(50);default:'free'" json:"planTier"`
	IsActive  bool        `gorm:"column:isActive;default:true" json:"isActive"`
	DeletedAt *time.Time  `gorm:"column:deletedAt" json:"deletedAt,omitempty"`
	CreatedAt time.Time   `gorm:"column:createdAt;autoCreateTime" json:"createdAt"`
	UpdatedAt time.Time   `gorm:"column:updatedAt;autoUpdateTime" json:"updatedAt"`

	// Relations
	WaterfallTemplates []WaterfallTemplate `gorm:"foreignKey:OrganizationID" json:"waterfallTemplates,omitempty"`
}

// TableName specifies the table name for Organization model
func (Organization) TableName() string {
	return "Organization"
}

// BeforeCreate generates UUIDv7 for the ID field
func (o *Organization) BeforeCreate(tx *gorm.DB) error {
	if o.ID == "" {
		o.ID = uuid.Must(uuid.NewV7()).String()
	}
	return nil
}
