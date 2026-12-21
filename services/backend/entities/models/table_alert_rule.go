package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ActionCategoryMonitors is the canonical catalog/alert category for zero-credit monitors.
const ActionCategoryMonitors = "monitors"

// AlertCondition constants define supported TableAlertRule evaluation conditions.
const (
	AlertConditionCellChanged       = "cell_changed"
	AlertConditionValueEquals       = "value_equals"
	AlertConditionValueContains     = "value_contains"
	AlertConditionValueGT           = "value_gt"
	AlertConditionValueLT           = "value_lt"
	AlertConditionNonEmpty          = "non_empty"
	AlertConditionRowAdded          = "row_added"
	AlertConditionErrorRateExceeded = "error_rate_exceeded"
)

// AlertChannel constants define supported alert delivery channels.
const (
	AlertChannelWebhook = "webhook"
	AlertChannelSlack   = "slack"
	AlertChannelEmail   = "email"
	AlertChannelInApp   = "in_app"
)

// TableAlertRule defines a zero-credit monitoring rule on a table.
type TableAlertRule struct {
	ID              string     `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	WorkspaceID     string     `gorm:"column:workspaceId;type:uuid;not null;index" json:"workspaceId"`
	TableInstanceID string     `gorm:"column:tableInstanceId;type:uuid;not null;index" json:"tableInstanceId"`
	Name            string     `gorm:"column:name;type:varchar(255);not null" json:"name"`
	Category        string     `gorm:"column:category;type:varchar(64);not null;default:'monitors'" json:"category"`
	ConditionType   string     `gorm:"column:conditionType;type:varchar(64);not null" json:"conditionType"`
	ColumnID        *string    `gorm:"column:columnId;type:uuid" json:"columnId,omitempty"`
	ConditionConfig JSONB      `gorm:"column:conditionConfig;type:jsonb;not null;default:'{}'" json:"conditionConfig"`
	Channel         string     `gorm:"column:channel;type:varchar(32);not null;default:'webhook'" json:"channel"`
	Destination     JSONB      `gorm:"column:destination;type:jsonb;not null;default:'{}'" json:"destination"`
	Enabled         bool       `gorm:"column:enabled;not null;default:true" json:"enabled"`
	CreditsCost     int        `gorm:"column:creditsCost;not null;default:0" json:"creditsCost"`
	LastTriggeredAt *time.Time `gorm:"column:lastTriggeredAt;type:timestamptz" json:"lastTriggeredAt,omitempty"`
	TriggerCount    int        `gorm:"column:triggerCount;not null;default:0" json:"triggerCount"`
	CreatedByUserID *string    `gorm:"column:createdByUserId;type:uuid" json:"createdByUserId,omitempty"`
	CreatedAt       time.Time  `gorm:"column:createdAt;autoCreateTime" json:"createdAt"`
	UpdatedAt       time.Time  `gorm:"column:updatedAt;autoUpdateTime" json:"updatedAt"`
}

// TableName specifies the table name for TableAlertRule.
func (TableAlertRule) TableName() string {
	return "TableAlertRule"
}

// BeforeCreate generates a UUIDv7 ID when empty and enforces zero-credit invariant.
func (r *TableAlertRule) BeforeCreate(_ *gorm.DB) error {
	if r.ID == "" {
		r.ID = uuid.Must(uuid.NewV7()).String()
	}
	if r.Category == "" {
		r.Category = ActionCategoryMonitors
	}
	r.CreditsCost = 0
	return nil
}
