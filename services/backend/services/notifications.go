package services

import (
	"context"
	"encoding/json"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/notifications"
)

// notifRegistry is a package-level pointer set by SetNotificationRegistry so that
// service methods can call registry.Get without storing it inside the service struct
// (which would require changing the NewService signature). It is written once at
// startup and read-only thereafter, so no mutex is needed.
var notifRegistry *notifications.Registry

// SetNotificationRegistry stores the application's registry for use by service
// methods. Called from main.go via fx.Invoke after FX wires the registry.
func SetNotificationRegistry(r *notifications.Registry, svc Service) {
	notifRegistry = r
	// Also snapshot the event types into the concrete service so repo queries
	// can filter without importing the notifications package.
	if s, ok := svc.(*service); ok {
		s.notifEventTypes = r.EventTypes()
	}
}

// ListNotifications returns the paginated full notification history (read and
// unread) for a user, ordered createdAt DESC. Each item's ReadAt is nil when
// unread and set to the read timestamp otherwise (from the NotificationRead join).
func (s *service) ListNotifications(ctx context.Context, userID string, page, limit int) (*responses.NotificationListResponse, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}

	if len(s.notifEventTypes) == 0 {
		return &responses.NotificationListResponse{
			Notifications: []responses.NotificationResponse{},
			Page:          page,
			Limit:         limit,
		}, nil
	}

	logs, total, err := s.repo.GetNotificationsForUser(ctx, userID, s.notifEventTypes, page, limit)
	if err != nil {
		return nil, err
	}

	reg := notifRegistry
	items := make([]responses.NotificationResponse, 0, len(logs))
	for _, log := range logs {
		var title, body, category string
		if reg != nil {
			if desc, ok := reg.Get(log.EventType); ok {
				r := desc.Render(&log.AuditLog)
				title, body, category = r.Title, r.Body, r.Category
			}
		}

		details := json.RawMessage(notifications.NormalizeDetailsJSON(log.Details))

		items = append(items, responses.NotificationResponse{
			ID:        log.ID,
			EventType: log.EventType,
			Title:     title,
			Body:      body,
			Category:  category,
			Details:   details,
			CreatedAt: log.CreatedAt,
			ReadAt:    log.ReadAt, // nil for unread rows, set from the NotificationRead join for read rows
		})
	}

	return &responses.NotificationListResponse{
		Notifications: items,
		Total:         total,
		Page:          page,
		Limit:         limit,
		HasMore:       page*limit < total,
	}, nil
}

// GetUnreadNotificationCount returns the badge count for a user.
func (s *service) GetUnreadNotificationCount(ctx context.Context, userID string) (int, error) {
	return s.repo.GetUnreadNotificationCount(ctx, userID, s.notifEventTypes)
}

// MarkNotificationsRead marks specific notifications as read.
func (s *service) MarkNotificationsRead(ctx context.Context, userID string, auditLogIDs []string) error {
	filtered := make([]string, 0, len(auditLogIDs))
	for _, id := range auditLogIDs {
		if id != "" {
			filtered = append(filtered, id)
		}
	}
	return s.repo.MarkNotificationsRead(ctx, userID, filtered)
}

// MarkAllNotificationsRead marks every unread notification for the user as read and
// returns an undo token for exactly those notifications. The token is empty when it
// could not be stored; the notifications stay read either way.
func (s *service) MarkAllNotificationsRead(ctx context.Context, userID string) (string, error) {
	ids, err := s.repo.MarkAllNotificationsRead(ctx, userID, s.notifEventTypes)
	if err != nil {
		return "", err
	}
	token, err := s.issueUndoToken(ctx, undoKindMarkAllRead, userID, ids)
	if err != nil {
		s.logger.WithError(ctx, err).WithField("user_id", userID).Warn("mark-all-read undo token not issued")
		return "", nil
	}
	return token, nil
}

// UndoMarkAllNotificationsRead marks the notifications saved with the token unread again.
func (s *service) UndoMarkAllNotificationsRead(ctx context.Context, userID, undoToken string) error {
	ids, err := s.consumeUndoToken(ctx, undoKindMarkAllRead, userID, undoToken)
	if err != nil {
		return err
	}
	return s.repo.MarkNotificationsUnread(ctx, userID, ids)
}
