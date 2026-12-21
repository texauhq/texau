package models

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ActionPackage represents an action package entity
type ActionPackage struct {
	ID              string          `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	PackageKey      string          `gorm:"column:packageKey;type:varchar(100);not null;uniqueIndex" json:"packageKey"`
	DisplayName     string          `gorm:"column:displayName;type:varchar(255);not null" json:"displayName"`
	Description     *string         `gorm:"column:description;type:text" json:"description,omitempty"`
	IsTexauProvided bool            `gorm:"column:isTexauProvided;default:false" json:"isTexauProvided"`
	IconURL         *string         `gorm:"column:iconUrl;type:varchar(500)" json:"iconUrl,omitempty"`
	Categories      StringArray     `gorm:"column:categories;type:varchar(100)[];default:'{}'" json:"categories"`
	TestConfig      json.RawMessage `gorm:"column:testConfig;type:jsonb;not null" json:"testConfig"`
	AuthConfig      json.RawMessage `gorm:"column:authConfig;type:jsonb;not null" json:"authConfig"`
	IsActive        bool            `gorm:"column:isActive;default:true" json:"isActive"`
	IsSystemPackage bool            `gorm:"column:isSystemPackage;default:true" json:"isSystemPackage"`
	CreatedAt       time.Time       `gorm:"column:createdAt;type:timestamptz;default:now()" json:"createdAt"`
	UpdatedAt       time.Time       `gorm:"column:updatedAt;type:timestamptz;default:now()" json:"updatedAt"`
}

// TableName specifies the table name for the ActionPackage model
func (ActionPackage) TableName() string {
	return "ActionPackage"
}

// BeforeCreate generates UUIDv7 for the ID field
func (p *ActionPackage) BeforeCreate(tx *gorm.DB) error {
	if p.ID == "" {
		p.ID = uuid.Must(uuid.NewV7()).String()
	}
	return nil
}
