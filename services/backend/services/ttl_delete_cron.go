package services

import (
	"context"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	"github.com/texauhq/texau-v3-workflows/services/backend/producer"
)

// TTL (in days) for each soft-deletable model before permanent deletion
var ttlDays = map[string]int{
	"TableColumn":   30,
	"TableInstance": 30,
	"TableRow":      30,
	"Workspace":     30,
	"TableTemplate": 30,
	"Prompt":        30,
}

// TTLDeleteCron scans the database daily for soft-deleted records past their TTL
// and publishes deletion events to RabbitMQ for permanent removal
type TTLDeleteCron struct {
	repo      data.RepositoryManager
	producer  producer.EventProducer
	logger    *clients.Logger
	stopChan  chan struct{}
	cancelCtx context.CancelFunc
}

// NewTTLDeleteCron creates a new TTL delete cron service
func NewTTLDeleteCron(
	repo data.RepositoryManager,
	producer producer.EventProducer,
	logger *clients.Logger,
) *TTLDeleteCron {
	return &TTLDeleteCron{
		repo:     repo,
		producer: producer,
		logger:   logger,
		stopChan: make(chan struct{}),
	}
}

// Start begins the cron job. It runs the deletion scan immediately on startup,
// then daily at 1:00 AM UTC.
func (c *TTLDeleteCron) Start(ctx context.Context) {
	c.logger.Info(ctx, "Starting TTL delete cron service")

	// dedicated background context for the cron loop.
	cronCtx, cancel := context.WithCancel(context.Background())
	c.cancelCtx = cancel

	go func() {
		// Calculate time until next 1:00 AM UTC
		ticker := time.NewTimer(c.timeUntilNext1AM())
		defer ticker.Stop()

		for {
			select {
			case <-c.stopChan:
				c.logger.Info(cronCtx, "TTL delete cron service stopping")
				return
			case <-ticker.C:
				c.processDeletionQueue(cronCtx)
				// Reset timer for next 1:00 AM UTC
				ticker.Reset(c.timeUntilNext1AM())
			}
		}
	}()
}

// Stop gracefully stops the cron service
func (c *TTLDeleteCron) Stop() {
	if c.cancelCtx != nil {
		c.cancelCtx()
	}
	close(c.stopChan)
}

// timeUntilNext1AM calculates the duration until the next 1:00 AM UTC
func (c *TTLDeleteCron) timeUntilNext1AM() time.Duration {
	now := time.Now().UTC()
	next := time.Date(now.Year(), now.Month(), now.Day(), 1, 0, 0, 0, time.UTC)
	if now.After(next) {
		next = next.Add(24 * time.Hour)
	}
	return next.Sub(now)
}

// processDeletionQueue scans for soft-deleted records past their TTL and publishes
// deletion events to RabbitMQ
func (c *TTLDeleteCron) processDeletionQueue(ctx context.Context) {
	c.logger.Info(ctx, "TTL delete cron: scanning DB for soft-deleted records past TTL...")

	totalPublished := 0

	for modelName, days := range ttlDays {
		cutoff := time.Now().UTC().Add(-time.Duration(days) * 24 * time.Hour)

		ids, err := c.repo.GetSoftDeletedRecordsBefore(ctx, modelName, cutoff)
		if err != nil {
			c.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"model_name": modelName,
			}).Error("Failed to scan soft-deleted records")
			continue
		}

		if len(ids) == 0 {
			continue
		}

		c.logger.WithFields(ctx, map[string]interface{}{
			"model_name": modelName,
			"count":      len(ids),
			"ttl_days":   days,
		}).Info("Found soft-deleted records past TTL")

		for _, id := range ids {
			payload := &events.TTLDeletePayload{
				ModelName: modelName,
				ID:        id,
			}

			if err := c.producer.PublishTTLDelete(ctx, payload); err != nil {
				c.logger.WithError(ctx, err).WithFields(map[string]interface{}{
					"model_name": modelName,
					"record_id":  id,
				}).Error("Failed to publish TTL delete event")
				continue
			}

			totalPublished++
		}
	}

	c.logger.WithFields(ctx, map[string]interface{}{
		"total_published": totalPublished,
	}).Info("TTL delete cron: finished pushing deleted items to queue")
}
