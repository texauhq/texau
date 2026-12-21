package models

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// WaterfallGroup represents a grouping of processors/actions for waterfall execution
type WaterfallGroup struct {
	ID                                 string          `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	TableInstanceID                    *string         `gorm:"column:tableInstanceId;type:uuid;index:idx_waterfall_groups_table;uniqueIndex:uq_waterfall_group_name,priority:1" json:"tableInstanceId,omitempty"`
	Name                               string          `gorm:"column:name;type:varchar(255);not null;uniqueIndex:uq_waterfall_group_name,priority:2" json:"name"`
	Description                        *string         `gorm:"column:description;type:text" json:"description,omitempty"`
	StopOnFirstSuccess                 bool            `gorm:"column:stopOnFirstSuccess;default:true" json:"stopOnFirstSuccess"`
	MaxProvidersToTry                  *int            `gorm:"column:maxProvidersToTry" json:"maxProvidersToTry,omitempty"`
	AggregatedRequiredInputColumnIDs   StringArray     `gorm:"column:aggregatedRequiredInputColumnIds;type:uuid[]" json:"aggregatedRequiredInputColumnIds"`
	AggregatedRequiredInputColumnNames StringArray     `gorm:"column:aggregatedRequiredInputColumnNames;type:text[]" json:"aggregatedRequiredInputColumnNames"`
	AggregatedInputMapping             json.RawMessage `gorm:"column:aggregatedInputMapping;type:jsonb;default:'[]'" json:"aggregatedInputMapping"`
	ValidationConfig                   interface{}     `gorm:"column:validationConfig;type:jsonb" json:"validationConfig,omitempty"`
	AdditionalSettings                 JSONB           `gorm:"column:additionalSettings;type:jsonb;default:'{}'" json:"additionalSettings"`
	RunSettings                        JSONB           `gorm:"column:runSettings;type:jsonb;default:'{}'" json:"runSettings"`
	ConditionConfig                    interface{}     `gorm:"column:conditionConfig;type:jsonb" json:"conditionConfig,omitempty"`
	CreditCostEstimate                 int             `gorm:"column:creditCostEstimate;type:int;not null;default:0" json:"creditCostEstimate"`
	CreatedAt                          time.Time       `gorm:"column:createdAt;type:timestamptz;autoCreateTime" json:"createdAt"`
	UpdatedAt                          time.Time       `gorm:"column:updatedAt;type:timestamptz;autoUpdateTime" json:"updatedAt"`

	// Relations
	TableInstance *TableInstance `gorm:"foreignKey:TableInstanceID" json:"tableInstance,omitempty"`
	TableColumns  []TableColumn  `gorm:"foreignKey:WaterfallGroupID" json:"tableColumns,omitempty"`
	JobQueues     []JobQueue     `gorm:"foreignKey:WaterfallGroupID" json:"jobQueues,omitempty"`
}

// TableName specifies the table name for WaterfallGroup model
func (WaterfallGroup) TableName() string {
	return "WaterfallGroup"
}

// BeforeCreate generates UUIDv7 for the ID field
func (w *WaterfallGroup) BeforeCreate(tx *gorm.DB) error {
	if w.ID == "" {
		w.ID = uuid.Must(uuid.NewV7()).String()
	}
	return nil
}
