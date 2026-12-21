package models

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Cell history sources.
const (
	CellSourceManual  = "manual"
	CellSourcePaste   = "paste"
	CellSourceFill    = "fill"
	CellSourceClear   = "clear"
	CellSourceAPI     = "api"
	CellSourceWebhook = "webhook"
)

// CellHistory records one change to one cell and who made it ("CellHistory", migration 0011).
// There are no foreign keys: history outlives deleted rows until retention removes it.
type CellHistory struct {
	ID              string          `gorm:"column:id;type:uuid;primaryKey" json:"id"`
	TableInstanceID string          `gorm:"column:tableInstanceId;type:uuid;not null" json:"tableInstanceId"`
	RowID           string          `gorm:"column:rowId;type:uuid;not null" json:"rowId"`
	ColumnID        string          `gorm:"column:columnId;type:uuid;not null" json:"columnId"`
	RowVersion      int             `gorm:"column:rowVersion;not null" json:"rowVersion"`
	OldValue        json.RawMessage `gorm:"column:oldValue;type:jsonb" json:"oldValue,omitempty"`
	NewValue        json.RawMessage `gorm:"column:newValue;type:jsonb" json:"newValue,omitempty"`
	ActorType       string          `gorm:"column:actorType;not null" json:"actorType"`
	ActorID         string          `gorm:"column:actorId;not null" json:"actorId"`
	ActorLabel      *string         `gorm:"column:actorLabel" json:"actorLabel,omitempty"`
	Source          string          `gorm:"column:source;not null" json:"source"`
	ClientRequestID *string         `gorm:"column:clientRequestId;type:uuid" json:"clientRequestId,omitempty"`
	CreatedAt       time.Time       `gorm:"column:createdAt;type:timestamptz;not null;autoCreateTime" json:"createdAt"`
}

// TableName specifies the table name for the CellHistory model.
func (CellHistory) TableName() string {
	return "CellHistory"
}

// BeforeCreate generates a UUIDv7 for the ID field.
func (h *CellHistory) BeforeCreate(tx *gorm.DB) error {
	if h.ID == "" {
		h.ID = uuid.Must(uuid.NewV7()).String()
	}
	return nil
}
