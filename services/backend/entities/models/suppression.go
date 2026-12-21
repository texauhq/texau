package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// SuppressionKind constants define supported suppression list match dimensions.
const (
	SuppressionKindEmail   = "email"
	SuppressionKindDomain  = "domain"
	SuppressionKindCompany = "company"
)

// SuppressionList stores workspace-level do-not-contact / suppression entries.
type SuppressionList struct {
	ID              string    `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	WorkspaceID     string    `gorm:"column:workspaceId;type:uuid;not null;index" json:"workspaceId"`
	Kind            string    `gorm:"column:kind;type:varchar(32);not null;default:'email'" json:"kind"`
	Value           string    `gorm:"column:value;type:text;not null" json:"value"`
	Reason          *string   `gorm:"column:reason;type:text" json:"reason,omitempty"`
	CreatedByUserID *string   `gorm:"column:createdByUserId;type:uuid" json:"createdByUserId,omitempty"`
	CreatedAt       time.Time `gorm:"column:createdAt;autoCreateTime" json:"createdAt"`
	UpdatedAt       time.Time `gorm:"column:updatedAt;autoUpdateTime" json:"updatedAt"`
}

// TableName specifies the table name for SuppressionList.
func (SuppressionList) TableName() string {
	return "SuppressionList"
}

// BeforeCreate generates a UUIDv7 ID when empty.
func (s *SuppressionList) BeforeCreate(_ *gorm.DB) error {
	if s.ID == "" {
		s.ID = uuid.Must(uuid.NewV7()).String()
	}
	return nil
}
