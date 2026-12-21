package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// NotificationRead records that a user has marked an AuditLog-backed notification as read.
// The AuditLog row itself is the source of truth for notification content; this table only
// tracks per-user read state via a unique (userId, auditLogId) pair.
type NotificationRead struct {
	ID         string    `json:"id" gorm:"column:id;primaryKey;type:uuid"`
	UserID     string    `json:"userId" gorm:"column:userId;type:uuid;not null;uniqueIndex:NotificationRead_userId_auditLogId_key"`
	AuditLogID string    `json:"auditLogId" gorm:"column:auditLogId;type:uuid;not null;uniqueIndex:NotificationRead_userId_auditLogId_key"`
	ReadAt     time.Time `json:"readAt" gorm:"column:readAt;autoCreateTime"`
}

func (NotificationRead) TableName() string {
	return "NotificationRead"
}

// BeforeCreate generates a UUIDv7 primary key if none is set.
func (n *NotificationRead) BeforeCreate(tx *gorm.DB) error {
	if n.ID == "" {
		n.ID = uuid.Must(uuid.NewV7()).String()
	}
	return nil
}
