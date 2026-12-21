package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// AIModel represents an AI model configuration in the system
type AIModel struct {
	ID                   string    `gorm:"column:id;type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	Name                 string    `gorm:"column:name;type:varchar(255);not null" json:"name"`
	Provider             string    `gorm:"column:provider;type:varchar(100);not null" json:"provider"`
	ModelKey             string    `gorm:"column:modelKey;type:varchar(255);not null;uniqueIndex" json:"modelKey"`
	Description          *string   `gorm:"column:description;type:text" json:"description,omitempty"`
	CreditCostEstimate   int       `gorm:"column:creditCostEstimate;default:0" json:"creditCostEstimate"`
	MaxTokens            *int      `gorm:"column:maxTokens" json:"maxTokens,omitempty"`
	MaxInputCharacter    int       `gorm:"column:maxInputCharacter;not null" json:"maxInputCharacter"`
	MaxOutputTokens      int       `gorm:"column:maxOutputTokens;not null" json:"maxOutputTokens"`
	IsActive             bool      `gorm:"column:isActive;default:true" json:"isActive"`
	IsWebSearchAvailable bool      `gorm:"column:isWebSearchAvailable;default:false" json:"isWebSearchAvailable"`
	CreatedAt            time.Time `gorm:"column:createdAt;autoCreateTime" json:"createdAt"`
	UpdatedAt            time.Time `gorm:"column:updatedAt;autoUpdateTime" json:"updatedAt"`
}

// TableName specifies the table name for AIModel
func (AIModel) TableName() string {
	return "AIModel"
}

// BeforeCreate generates UUIDv7 for the ID field
func (a *AIModel) BeforeCreate(tx *gorm.DB) error {
	if a.ID == "" {
		a.ID = uuid.Must(uuid.NewV7()).String()
	}
	return nil
}
