package models

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"gorm.io/gorm"
)

// NotificationAggregatedStatus represents the overall delivery result
type NotificationAggregatedStatus string

const (
	NotificationAggregatedStatusPending NotificationAggregatedStatus = "pending"
	NotificationAggregatedStatusSuccess NotificationAggregatedStatus = "success"
	NotificationAggregatedStatusPartial NotificationAggregatedStatus = "partial"
	NotificationAggregatedStatusFailed  NotificationAggregatedStatus = "failed"
	NotificationAggregatedStatusSkipped NotificationAggregatedStatus = "skipped"
)

// ChannelDeliveryStatus captures the per-channel send result stored in channelStatus JSONB
type ChannelDeliveryStatus struct {
	Channel      string  `json:"channel"`
	Success      bool    `json:"success"`
	Timestamp    string  `json:"timestamp"`
	ErrorMessage *string `json:"errorMessage"`
}

// Notification records every notification dispatched by the system.
// Maps to the "Notification" table (schema defined via Prisma).
type Notification struct {
	ID               string                       `json:"id" gorm:"column:id;primaryKey;type:uuid"`
	Type             *string                      `json:"type,omitempty" gorm:"column:type"`
	Channels         pq.StringArray               `json:"channels,omitempty" gorm:"column:channels;type:_NotificationChannel"`
	AggregatedStatus NotificationAggregatedStatus `json:"aggregatedStatus" gorm:"column:aggregatedStatus;default:pending"`
	ChannelStatus    []ChannelDeliveryStatus      `json:"channelStatus,omitempty" gorm:"column:channelStatus;type:jsonb;serializer:json"`
	WorkspaceID      *string                      `json:"workspaceId,omitempty" gorm:"column:workspaceId;type:uuid"`
	Subject          *string                      `json:"subject,omitempty" gorm:"column:subject"`
	IdempotencyKey   *string                      `json:"idempotencyKey,omitempty" gorm:"column:idempotencyKey;uniqueIndex"`
	TriggerEvent     *string                      `json:"triggerEvent,omitempty" gorm:"column:triggerEvent"`
	ErrorMessage     *string                      `json:"errorMessage,omitempty" gorm:"column:errorMessage"`
	Metadata         json.RawMessage              `json:"metadata,omitempty" gorm:"column:metadata;type:jsonb"`
	CreatedAt        time.Time                    `json:"createdAt" gorm:"column:createdAt;autoCreateTime"`
	UpdatedAt        *time.Time                   `json:"updatedAt,omitempty" gorm:"column:updatedAt;autoUpdateTime"`
	UserID           *string                      `json:"userId,omitempty" gorm:"column:userId;type:uuid"`
}

// TableName specifies the PostgreSQL table name
func (Notification) TableName() string {
	return "Notification"
}

// BeforeCreate generates a UUIDv7 primary key
func (n *Notification) BeforeCreate(tx *gorm.DB) error {
	if n.ID == "" {
		n.ID = uuid.Must(uuid.NewV7()).String()
	}
	return nil
}
