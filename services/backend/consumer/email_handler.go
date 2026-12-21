package consumer

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
)

// EmailHandler handles email sending with idempotency
type EmailHandler struct {
	emailProvider    clients.EmailProvider
	logger           *clients.Logger
	idempotencyCache *IdempotencyCache
}

// maxIdempotencyKeys bounds the cache so a flood of unique keys cannot exhaust memory.
const maxIdempotencyKeys = 100_000

// errPermanent marks a failure that retrying cannot fix; consumers dead-letter it instead of requeueing.
var errPermanent = errors.New("permanent failure")

// settleDelivery acks d after successful work. A permanent failure is nacked without requeue
// (dead-lettered when a DLX is set); any other failure is requeued once, then dead-lettered,
// so a message is neither lost nor redelivered forever.
func settleDelivery(d *amqp.Delivery, err error) {
	if d == nil {
		return
	}
	switch {
	case err == nil:
		_ = d.Ack(false)
	case errors.Is(err, errPermanent) || d.Redelivered:
		_ = d.Nack(false, false)
	default:
		_ = d.Nack(false, true)
	}
}

// IdempotencyCache stores processed idempotency keys to prevent duplicate sends
// TODO: Replace with Redis for production distributed systems
type IdempotencyCache struct {
	mu        sync.Mutex
	entries   map[string]time.Time
	ttl       time.Duration
	stopClean chan struct{}
}

// NewIdempotencyCache creates a new idempotency cache
func NewIdempotencyCache(ttl time.Duration) *IdempotencyCache {
	cache := &IdempotencyCache{
		entries:   make(map[string]time.Time),
		ttl:       ttl,
		stopClean: make(chan struct{}),
	}

	// Start cleanup goroutine
	go cache.cleanup()

	return cache
}

// cleanup removes expired entries every hour
func (c *IdempotencyCache) cleanup() {
	ticker := time.NewTicker(1 * time.Hour)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			c.mu.Lock()
			c.evictExpiredLocked(time.Now())
			c.mu.Unlock()
		case <-c.stopClean:
			return
		}
	}
}

func (c *IdempotencyCache) evictExpiredLocked(now time.Time) {
	for k, at := range c.entries {
		if now.Sub(at) > c.ttl {
			delete(c.entries, k)
		}
	}
}

// Stop gracefully stops the cleanup goroutine
func (c *IdempotencyCache) Stop() {
	close(c.stopClean)
}

// CheckAndSet checks if a key exists and sets it if not (atomic operation)
// Returns true if the key was newly set (not a duplicate), false if it already existed
func (c *IdempotencyCache) CheckAndSet(key string) bool {
	now := time.Now()
	c.mu.Lock()
	defer c.mu.Unlock()
	if at, ok := c.entries[key]; ok && now.Sub(at) <= c.ttl {
		return false
	}
	if len(c.entries) >= maxIdempotencyKeys {
		c.evictExpiredLocked(now)
		for k := range c.entries { // still full: drop arbitrary keys (a rare duplicate send beats OOM)
			if len(c.entries) < maxIdempotencyKeys {
				break
			}
			delete(c.entries, k)
		}
	}
	c.entries[key] = now
	return true
}

// Delete forgets key so a retry after a failed send is not mistaken for a duplicate.
func (c *IdempotencyCache) Delete(key string) {
	c.mu.Lock()
	delete(c.entries, key)
	c.mu.Unlock()
}

// Stop gracefully stops the email handler and its background goroutines.
func (h *EmailHandler) Stop() {
	h.idempotencyCache.Stop()
}

// NewEmailHandler creates a new email handler
func NewEmailHandler(emailProvider clients.EmailProvider, logger *clients.Logger) *EmailHandler {
	return &EmailHandler{
		emailProvider:    emailProvider,
		logger:           logger,
		idempotencyCache: NewIdempotencyCache(24 * time.Hour), // Keep keys for 24 hours
	}
}

// HandleEmail processes and sends an email from the billing service
func (h *EmailHandler) HandleEmail(ctx context.Context, envelope *events.MessageEnvelope) error {
	h.logger.WithFields(ctx, map[string]interface{}{
		"message_id":      envelope.ID,
		"message_type":    envelope.Type,
		"idempotency_key": envelope.Payload.Meta.IdempotencyKey,
		"recipient":       envelope.Payload.To,
		"subject":         envelope.Payload.Subject,
	}).Info("Processing email message")

	// Validate required fields
	if envelope.Payload.To == "" {
		return fmt.Errorf("%w: missing required field: to", errPermanent)
	}
	if envelope.Payload.Subject == "" {
		return fmt.Errorf("%w: missing required field: subject", errPermanent)
	}
	if envelope.Payload.HTML == "" {
		return fmt.Errorf("%w: missing required field: html", errPermanent)
	}

	// Check idempotency key to prevent duplicate sends
	if envelope.Payload.Meta.IdempotencyKey != "" {
		if !h.idempotencyCache.CheckAndSet(envelope.Payload.Meta.IdempotencyKey) {
			h.logger.WithFields(ctx, map[string]interface{}{
				"idempotency_key": envelope.Payload.Meta.IdempotencyKey,
				"recipient":       envelope.Payload.To,
			}).Warn("Duplicate message detected, skipping email send")
			return nil // Not an error - successfully handled duplicate
		}
	} else {
		h.logger.Warn(ctx, "Email message missing idempotency key - cannot prevent duplicates")
	}

	// Check if email is scheduled for future delivery
	if envelope.Payload.Meta.ScheduledAt != nil && *envelope.Payload.Meta.ScheduledAt != "" {
		scheduledTime, err := time.Parse(time.RFC3339, *envelope.Payload.Meta.ScheduledAt)
		if err != nil {
			h.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"scheduled_at": *envelope.Payload.Meta.ScheduledAt,
			}).Warn("Invalid scheduledAt timestamp format, sending immediately")
		} else if time.Now().Before(scheduledTime) {
			// TODO: Implement delayed sending (requires job scheduler or queue delay)
			h.logger.WithFields(ctx, map[string]interface{}{
				"scheduled_at": scheduledTime,
			}).Warn("Scheduled sending not yet implemented, sending immediately")
		}
	}

	recipients := []string{envelope.Payload.To}

	h.logger.WithFields(ctx, map[string]interface{}{
		"recipient": envelope.Payload.To,
		"subject":   envelope.Payload.Subject,
	}).Info("Sending email")

	err := h.emailProvider.SendEmail(ctx, recipients, envelope.Payload.Subject, envelope.Payload.HTML)
	if err != nil {
		h.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"recipient": envelope.Payload.To,
			"subject":   envelope.Payload.Subject,
		}).Error("Failed to send email")
		if key := envelope.Payload.Meta.IdempotencyKey; key != "" {
			h.idempotencyCache.Delete(key) // let the retry send
		}
		return fmt.Errorf("failed to send email: %w", err)
	}

	h.logger.WithFields(ctx, map[string]interface{}{
		"recipient":       envelope.Payload.To,
		"subject":         envelope.Payload.Subject,
		"idempotency_key": envelope.Payload.Meta.IdempotencyKey,
	}).Info("Email sent successfully")

	return nil
}
