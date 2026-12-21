package models

import "time"

// TrashItem is one soft-deleted workbook or table that can still be restored.
type TrashItem struct {
	Type         string    `json:"type" gorm:"column:type"` // workbook | table
	ID           string    `json:"id" gorm:"column:id"`
	Name         string    `json:"name" gorm:"column:name"`
	DeletedAt    time.Time `json:"deletedAt" gorm:"column:deleted_at"`
	PurgeAt      time.Time `json:"purgeAt" gorm:"-"`                // after this the item is gone for good
	WorkbookID   *string   `json:"workbookId,omitempty" gorm:"-"`   // tables only
	WorkbookName *string   `json:"workbookName,omitempty" gorm:"-"` // tables only
	TableCount   int       `json:"tableCount" gorm:"-"`             // workbooks only: tables restored with it
}
