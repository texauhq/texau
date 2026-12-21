package notifications

import (
	"context"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	notifsse "github.com/texauhq/texau-v3-workflows/services/backend/notifications/sse"
)

// UnreadCountFn is looked up by the dispatcher after a delivery so it can refresh
// each recipient's badge. It's passed as a function (rather than a data.Repo
// dependency) to avoid a circular import between the data and notifications
// packages. The wiring in main.go supplies the real implementation.
type UnreadCountFn func(ctx context.Context, userID string) (int, error)

// Dispatcher fans a newly-created AuditLog row out to every registered recipient
// via the notification SSE manager. It is deliberately fire-and-forget: callers
// (the AuditLog repo hook) never block, and any failure is logged but swallowed —
// notification delivery must never fail an audit write.
type Dispatcher struct {
	registry      *Registry
	sseManager    *notifsse.Manager
	recipientLook RecipientLookup
	unreadCount   UnreadCountFn
	logger        *clients.Logger
}

// NewDispatcher wires a Dispatcher. unreadCount is optional — pass nil to skip
// badge-refresh pushes (e.g. in tests).
func NewDispatcher(
	registry *Registry,
	sseManager *notifsse.Manager,
	recipientLook RecipientLookup,
	unreadCount UnreadCountFn,
	logger *clients.Logger,
) *Dispatcher {
	return &Dispatcher{
		registry:      registry,
		sseManager:    sseManager,
		recipientLook: recipientLook,
		unreadCount:   unreadCount,
		logger:        logger,
	}
}

// Dispatch looks up the descriptor for the audit log's event type, resolves the
// recipient set, and broadcasts a "notification" SSE event to each user. It
// returns immediately; the actual delivery happens on a detached goroutine.
func (d *Dispatcher) Dispatch(ctx context.Context, log *models.AuditLog) {
	if log == nil {
		return
	}

	// Detach from the caller's context so audit-log write completion doesn't
	// cancel us. We still give ourselves a finite budget so a misbehaving
	// recipient resolver can't leak goroutines.
	go func(entry models.AuditLog) {
		detached, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		d.dispatch(detached, &entry)
	}(*log)
}

func (d *Dispatcher) dispatch(ctx context.Context, log *models.AuditLog) {
	d.logger.WithFields(ctx, logrus.Fields{
		"event_type":           log.EventType,
		"audit_log_id":         log.ID,
		"initiated_by_user_id": log.InitiatedByUserID,
		"affected_user_id":     log.AffectedUserID,
	}).Info("notification dispatcher: processing audit log")

	desc, ok := d.registry.Get(log.EventType)
	if !ok {
		// Not a notification-worthy event — nothing to do.
		d.logger.WithFields(ctx, logrus.Fields{"event_type": log.EventType}).Info("notification dispatcher: event type not registered, skipping")
		return
	}

	if desc.ResolveRecipients == nil {
		d.logger.WithFields(ctx, logrus.Fields{
			"event_type":   log.EventType,
			"audit_log_id": log.ID,
		}).Warn("notification descriptor has no recipient resolver, skipping")
		return
	}

	recipients := desc.ResolveRecipients(log, d.recipientLook)
	d.logger.WithFields(ctx, logrus.Fields{
		"event_type": log.EventType,
		"recipients": recipients,
	}).Info("notification dispatcher: resolved recipients")

	if len(recipients) == 0 {
		return
	}

	rendered := desc.Render(log)
	event := &notifsse.Event{
		AuditLogID: log.ID,
		EventType:  log.EventType,
		Title:      rendered.Title,
		Body:       rendered.Body,
		Category:   rendered.Category,
		Details:    detailsToMap(log.Details),
		CreatedAt:  log.CreatedAt,
	}
	payload := event.ToSSEFormat()

	seen := make(map[string]struct{}, len(recipients))
	for _, userID := range recipients {
		if userID == "" {
			continue
		}
		if _, dup := seen[userID]; dup {
			continue
		}
		seen[userID] = struct{}{}

		clientCount := d.sseManager.ClientCount(userID)
		d.logger.WithFields(ctx, logrus.Fields{
			"user_id":      userID,
			"client_count": clientCount,
		}).Info("notification dispatcher: broadcasting to user")

		d.sseManager.Broadcast(userID, payload, "notification")

		// Refresh the badge. Best-effort: failure logs but doesn't abort delivery.
		if d.unreadCount != nil {
			if count, err := d.unreadCount(ctx, userID); err == nil {
				ev := &notifsse.UnreadCountEvent{Count: count}
				d.sseManager.Broadcast(userID, ev.ToSSEFormat(), "unread_count")
			} else {
				d.logger.WithError(ctx, err).WithFields(logrus.Fields{
					"user_id": userID,
				}).Warn("failed to refresh unread count after notification")
			}
		}
	}

	d.logger.WithFields(ctx, logrus.Fields{
		"event_type":      log.EventType,
		"audit_log_id":    log.ID,
		"recipient_count": len(seen),
	}).Info("notification dispatched")
}
