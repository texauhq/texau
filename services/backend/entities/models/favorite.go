package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// FavoriteItemType represents the type of item that can be favorited
type FavoriteItemType string

const (
	FavoriteItemTypeTableInstance     FavoriteItemType = "table_instance"
	FavoriteItemTypeTableTemplate     FavoriteItemType = "table_template"
	FavoriteItemTypeWaterfallTemplate FavoriteItemType = "waterfall_template"
	FavoriteItemTypePrompt            FavoriteItemType = "prompt"
	FavoriteItemTypeWorkbook          FavoriteItemType = "workbook"
)

// Favorite represents a user's favorite item within a workspace
type Favorite struct {
	ID          string           `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID      string           `gorm:"column:userId;type:uuid;not null;index" json:"userId"`
	WorkspaceID string           `gorm:"column:workspaceId;type:uuid;not null;index" json:"workspaceId"`
	ItemType    FavoriteItemType `gorm:"column:itemType;type:varchar(50);not null;index" json:"itemType"`
	ItemID      string           `gorm:"column:itemId;type:uuid;not null;index" json:"itemId"`
	CreatedAt   time.Time        `gorm:"column:createdAt;type:timestamptz;default:now()" json:"createdAt"`
	UpdatedAt   time.Time        `gorm:"column:updatedAt;type:timestamptz;default:now()" json:"updatedAt"`

	// Relations
	User      User      `gorm:"foreignKey:UserID;references:ID;onDelete:Cascade" json:"-"`
	Workspace Workspace `gorm:"foreignKey:WorkspaceID;references:ID;onDelete:Cascade" json:"-"`
}

// TableName specifies the table name for Favorite model
func (Favorite) TableName() string {
	return "Favorite"
}

// BeforeCreate generates UUIDv7 for the ID field
func (f *Favorite) BeforeCreate(tx *gorm.DB) error {
	if f.ID == "" {
		f.ID = uuid.Must(uuid.NewV7()).String()
	}
	return nil
}
