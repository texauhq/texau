package data

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm/clause"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// CreateNotification persists a notification record.
// The write is fire-and-forget (best-effort, non-blocking) — identical to CreateAuditLog.
func (m *postgresRepositoryManager) CreateNotification(ctx context.Context, notification *models.Notification) error {
	n := *notification

	go func(entry models.Notification) {
		ctx2, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if err := m.db.WithContext(ctx2).Create(&entry).Error; err != nil {
			m.logger.WithError(ctx2, err).Error("Failed to create notification record (async)")
		}
	}(n)

	return nil
}

// NotificationRow is an AuditLog augmented with the per-user read timestamp from
// the NotificationRead LEFT JOIN. ReadAt is nil for unread rows and set to the
// time the user marked the notification read otherwise. AuditLog has no ReadAt
// field of its own, so this scan struct carries it back to the service layer.
type NotificationRow struct {
	models.AuditLog
	ReadAt *time.Time `gorm:"column:readAt"`
}

// GetNotificationsForUser returns the paginated full notification history (read
// and unread) for a specific user. A row is "relevant" when affectedUserId equals
// the user, or (only when affectedUserId is unset) initiatedByUserId equals the
// user and no affectedUserEmail is set either — an invite to an email with no account
// is not the inviter's. affectedUserId always wins so rows with both fields set (e.g. workspace
// invites) surface only to the affected user, not the initiator too. The caller
// passes the registered event types so the query never surfaces events for
// which no descriptor exists.
//
// Read state comes from a LEFT JOIN on NotificationRead: nr."readAt" is populated
// for rows the user has marked read and NULL otherwise, so the result is the
// user's complete history ordered createdAt DESC.
func (m *postgresRepositoryManager) GetNotificationsForUser(
	ctx context.Context,
	userID string,
	registeredEventTypes []string,
	page, limit int,
) ([]NotificationRow, int, error) {
	if len(registeredEventTypes) == 0 {
		return nil, 0, nil
	}

	offset := (page - 1) * limit
	if offset < 0 {
		offset = 0
	}

	// Count query (no ::text cast needed — just counting rows). Full history now,
	// so no read-exclusion filter.
	var total int64
	if err := m.db.WithContext(ctx).
		Model(&models.AuditLog{}).
		Where(`"eventType" IN ? AND ("affectedUserId" = ? OR ("affectedUserId" IS NULL AND "affectedUserEmail" IS NULL AND "initiatedByUserId" = ?))`,
			registeredEventTypes, userID, userID).
		Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// Select the details column cast to text so the driver returns it as a string
	// regardless of how jsonb scans into the interface{} field. The service then
	// passes it through to the response as json.RawMessage without re-encoding.
	// nr."readAt" comes from the LEFT JOIN and is NULL for unread rows.
	var rows []NotificationRow
	err := m.db.WithContext(ctx).Raw(`
		SELECT
			a.id, a."eventType", a."affectedUserId", a."affectedUserEmail",
			a."initiatedByUserId", a."organizationId", a."workspaceId",
			a.message, a.details::text AS details, a.status, a."errorMessage",
			a.source, a."externalReference", a."sourceIp", a."createdAt",
			nr."readAt" AS "readAt"
		FROM "AuditLog" a
		LEFT JOIN "NotificationRead" nr
			ON nr."auditLogId" = a.id AND nr."userId" = ?
		WHERE a."eventType" IN ?
		  AND (a."affectedUserId" = ? OR (a."affectedUserId" IS NULL AND a."affectedUserEmail" IS NULL AND a."initiatedByUserId" = ?))
		ORDER BY a."createdAt" DESC
		LIMIT ? OFFSET ?
	`, userID, registeredEventTypes, userID, userID, limit, offset).Scan(&rows).Error

	return rows, int(total), err
}

// GetNotificationReadMap returns a set of auditLogIDs that the user has already
// read. The caller uses this to set ReadAt on individual notification responses
// without issuing a separate query per row.
func (m *postgresRepositoryManager) GetNotificationReadMap(ctx context.Context, userID string, auditLogIDs []string) (map[string]bool, error) {
	if len(auditLogIDs) == 0 {
		return map[string]bool{}, nil
	}

	var readIDs []string
	err := m.db.WithContext(ctx).
		Model(&models.NotificationRead{}).
		Where(`"userId" = ? AND "auditLogId" IN ?`, userID, auditLogIDs).
		Pluck(`"auditLogId"`, &readIDs).Error
	if err != nil {
		return nil, err
	}

	out := make(map[string]bool, len(readIDs))
	for _, id := range readIDs {
		out[id] = true
	}
	return out, nil
}

// GetUnreadNotificationCount returns the count of AuditLog rows matching the
// registered event types that the user has NOT yet marked as read.
func (m *postgresRepositoryManager) GetUnreadNotificationCount(
	ctx context.Context,
	userID string,
	registeredEventTypes []string,
) (int, error) {
	if len(registeredEventTypes) == 0 {
		return 0, nil
	}

	var count int64
	err := m.db.WithContext(ctx).
		Model(&models.AuditLog{}).
		Where(`"eventType" IN ? AND ("affectedUserId" = ? OR ("affectedUserId" IS NULL AND "affectedUserEmail" IS NULL AND "initiatedByUserId" = ?))`,
			registeredEventTypes, userID, userID).
		Where(`id NOT IN (SELECT "auditLogId" FROM "NotificationRead" WHERE "userId" = ?)`, userID).
		Count(&count).Error

	return int(count), err
}

// MarkNotificationsRead upserts NotificationRead rows for the given auditLogIDs.
// Uses ON CONFLICT DO NOTHING so re-marking an already-read notification is a no-op.
func (m *postgresRepositoryManager) MarkNotificationsRead(ctx context.Context, userID string, auditLogIDs []string) error {
	if len(auditLogIDs) == 0 {
		return nil
	}

	records := make([]models.NotificationRead, 0, len(auditLogIDs))
	for _, id := range auditLogIDs {
		records = append(records, models.NotificationRead{
			UserID:     userID,
			AuditLogID: id,
			ReadAt:     time.Now().UTC(),
		})
	}

	return m.db.WithContext(ctx).
		Clauses(clause.OnConflict{DoNothing: true}).
		CreateInBatches(&records, 50).Error
}

// MarkAllNotificationsRead bulk-inserts NotificationRead rows for all unread
// notifications the user has, scoped to the registered event types. It returns the
// audit log IDs it marked so the caller can offer an undo.
func (m *postgresRepositoryManager) MarkAllNotificationsRead(
	ctx context.Context,
	userID string,
	registeredEventTypes []string,
) ([]string, error) {
	if len(registeredEventTypes) == 0 {
		return nil, nil
	}

	// One statement: RETURNING lists only the rows this call inserted, so the undo token never
	// covers notifications a concurrent call marked read.
	var auditLogIDs []string
	err := m.db.WithContext(ctx).Raw(`
		INSERT INTO "NotificationRead" (id, "userId", "auditLogId", "readAt")
		SELECT gen_random_uuid(), ?, a.id, NOW()
		FROM "AuditLog" a
		WHERE a."eventType" IN ? AND (a."affectedUserId" = ? OR (a."affectedUserId" IS NULL AND a."affectedUserEmail" IS NULL AND a."initiatedByUserId" = ?))
			AND NOT EXISTS (SELECT 1 FROM "NotificationRead" r WHERE r."userId" = ? AND r."auditLogId" = a.id)
		ON CONFLICT ("userId", "auditLogId") DO NOTHING
		RETURNING "auditLogId"
	`, userID, registeredEventTypes, userID, userID, userID).Scan(&auditLogIDs).Error
	if err != nil {
		return nil, fmt.Errorf("MarkAllNotificationsRead: %w", err)
	}
	return auditLogIDs, nil
}

// MarkNotificationsUnread deletes the user's NotificationRead rows for the given audit logs.
func (m *postgresRepositoryManager) MarkNotificationsUnread(ctx context.Context, userID string, auditLogIDs []string) error {
	if len(auditLogIDs) == 0 {
		return nil
	}
	return m.db.WithContext(ctx).
		Where(`"userId" = ? AND "auditLogId" IN ?`, userID, auditLogIDs).
		Delete(&models.NotificationRead{}).Error
}

// GetNotificationWorkspaceMemberUserIDs returns the user IDs of all active members
// of a workspace. Used by the dispatcher to fan notifications to broadcast recipients.
func (m *postgresRepositoryManager) GetNotificationWorkspaceMemberUserIDs(ctx context.Context, workspaceID string) ([]string, error) {
	var ids []string
	err := m.db.WithContext(ctx).
		Model(&models.WorkspaceMember{}).
		Where(`"workspaceId" = ?`, workspaceID).
		Pluck(`"userId"`, &ids).Error
	return ids, err
}

// GetNotificationOrganizationMemberUserIDs returns the user IDs associated with an
// organization. The current schema has no OrganizationMember join table; the closest
// proxy is the Organization owner (userId). Notification descriptors that need a
// broader set should use GetNotificationWorkspaceMemberUserIDs across the org's
// workspaces instead.
func (m *postgresRepositoryManager) GetNotificationOrganizationMemberUserIDs(ctx context.Context, organizationID string) ([]string, error) {
	var ids []string
	err := m.db.WithContext(ctx).
		Model(&models.Organization{}).
		Where(`id = ?`, organizationID).
		Pluck(`"userId"`, &ids).Error
	return ids, err
}
