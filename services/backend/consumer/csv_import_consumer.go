package consumer

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

// CSVImportConsumer handles CSV import messages from RabbitMQ
type CSVImportConsumer struct {
	rabbitMQ *clients.RabbitMQClient
	service  services.Service
	logger   *clients.Logger
	stopChan chan struct{}
	channel  *amqp.Channel // Dedicated channel for this consumer (avoids sharing with producer)
}

// NewCSVImportConsumer creates a new CSV import consumer
func NewCSVImportConsumer(
	rabbitMQ *clients.RabbitMQClient,
	service services.Service,
	logger *clients.Logger,
) *CSVImportConsumer {
	return &CSVImportConsumer{
		rabbitMQ: rabbitMQ,
		service:  service,
		logger:   logger,
		stopChan: make(chan struct{}),
	}
}

// setupConsumerChannel declares all exchanges/queues and registers the AMQP
// consumer on a fresh channel. Called once at startup and again on each reconnect.
func (c *CSVImportConsumer) setupConsumerChannel(ctx context.Context) (<-chan amqp.Delivery, error) {
	ch, err := c.rabbitMQ.OpenChannel()
	if err != nil {
		return nil, err
	}

	if err = ch.ExchangeDeclare(events.ExchangeTexauEvents, "topic", true, false, false, false, nil); err != nil {
		_ = ch.Close()
		return nil, fmt.Errorf("failed to declare exchange: %w", err)
	}

	if err = ch.ExchangeDeclare(events.ExchangeDLX, "topic", true, false, false, false, nil); err != nil {
		_ = ch.Close()
		return nil, fmt.Errorf("failed to declare DLX exchange: %w", err)
	}

	queue, err := ch.QueueDeclare(
		events.QueueCSVImport,
		true, false, false, false,
		amqp.Table{"x-dead-letter-exchange": events.ExchangeDLX},
	)
	if err != nil {
		_ = ch.Close()
		return nil, fmt.Errorf("failed to declare queue: %w", err)
	}

	if err = ch.QueueBind(queue.Name, events.RoutingCSVImport, events.ExchangeTexauEvents, false, nil); err != nil {
		_ = ch.Close()
		return nil, fmt.Errorf("failed to bind queue: %w", err)
	}

	if err = ch.Qos(1, 0, false); err != nil {
		_ = ch.Close()
		return nil, fmt.Errorf("failed to set QoS: %w", err)
	}

	msgs, err := ch.Consume(queue.Name, "", false, false, false, false, nil)
	if err != nil {
		_ = ch.Close()
		return nil, fmt.Errorf("failed to start consuming: %w", err)
	}

	if c.channel != nil {
		_ = c.channel.Close()
	}
	c.channel = ch
	return msgs, nil
}

// Start begins consuming messages from the CSV import queue.
// The goroutine automatically reconnects when the AMQP channel is closed.
func (c *CSVImportConsumer) Start(ctx context.Context) error {
	c.logger.Info(ctx, "Starting CSV import consumer")

	msgs, err := c.setupConsumerChannel(ctx)
	if err != nil {
		return err
	}

	c.logger.WithFields(ctx, map[string]interface{}{
		"queue":       events.QueueCSVImport,
		"exchange":    events.ExchangeTexauEvents,
		"routing_key": events.RoutingCSVImport,
	}).Info("CSV import consumer started successfully")

	go c.processMessages(context.Background(), msgs)
	return nil
}

// processMessages handles incoming messages with automatic reconnection.
func (c *CSVImportConsumer) processMessages(ctx context.Context, initialMsgs <-chan amqp.Delivery) {
	defer func() {
		if r := recover(); r != nil {
			c.logger.WithFields(ctx, map[string]interface{}{
				"panic": fmt.Sprintf("%v", r),
			}).Error("CSV import processor recovered from panic")
		}
	}()

	c.logger.Info(ctx, "CSV import message processor started")
	currentMsgs := initialMsgs

	for {
		select {
		case <-c.stopChan:
			c.logger.Info(ctx, "CSV import consumer stopping")
			return
		case <-ctx.Done():
			c.logger.Info(ctx, "CSV import consumer stopping due to context cancellation")
			return
		case msg, ok := <-currentMsgs:
			if !ok {
				c.logger.Warn(ctx, "CSV import consumer channel closed, reconnecting...")
				backoff := time.Second
				const maxBackoff = 30 * time.Second
			reconnectLoop:
				for {
					select {
					case <-c.stopChan:
						return
					default:
					}
					c.rabbitMQ.Reconnect(ctx)
					newMsgs, err := c.setupConsumerChannel(ctx)
					if err != nil {
						c.logger.WithError(ctx, err).WithFields(map[string]interface{}{
							"backoff": backoff.String(),
						}).Warn("CSV import consumer reconnect failed, retrying...")
						select {
						case <-c.stopChan:
							return
						case <-time.After(backoff):
						}
						if backoff < maxBackoff {
							backoff *= 2
						}
						continue
					}
					c.logger.Info(ctx, "CSV import consumer reconnected successfully")
					currentMsgs = newMsgs
					break reconnectLoop
				}
				continue
			}
			msgCtx := context.Background()
			if msg.MessageId != "" {
				msgCtx = clients.WithValue(msgCtx, clients.RequestIDKey, msg.MessageId)
			}
			if msg.CorrelationId != "" {
				msgCtx = clients.WithValue(msgCtx, clients.CorrelationIDKey, msg.CorrelationId)
			}
			c.handleMessage(msgCtx, msg)
		}
	}
}

// handleMessage processes a single message
func (c *CSVImportConsumer) handleMessage(ctx context.Context, msg amqp.Delivery) {
	// Add panic recovery for individual message processing
	defer func() {
		if r := recover(); r != nil {
			c.logger.WithFields(ctx, map[string]interface{}{
				"panic":       fmt.Sprintf("%v", r),
				"routing_key": msg.RoutingKey,
			}).Error("CSV import handler recovered from panic")
			// Reject the message without requeue on panic
			if nackErr := msg.Nack(false, false); nackErr != nil {
				c.logger.WithError(ctx, nackErr).Error("Failed to nack message after panic")
			}
		}
	}()

	// Parse the payload
	var payload events.CSVImportPayload
	if err := json.Unmarshal(msg.Body, &payload); err != nil {
		c.logger.WithError(ctx, err).Error("Failed to unmarshal CSV import payload")
		// Reject the message without requeue (dead letter)
		if nackErr := msg.Nack(false, false); nackErr != nil {
			c.logger.WithError(ctx, nackErr).Error("Failed to nack message")
		}
		return
	}

	// Enrich context with payload identifiers for logging
	ctx = clients.WithValue(ctx, clients.UserIDKey, payload.UserID)

	c.logger.WithFields(ctx, map[string]interface{}{
		"file_id":      payload.FileID,
		"workspace_id": payload.WorkspaceID,
	}).Info("Processing CSV import")

	// Process the import
	if err := c.service.HandleImportMessage(ctx, &payload); err != nil {
		c.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"file_id":      payload.FileID,
			"workspace_id": payload.WorkspaceID,
		}).Error("Failed to process CSV import")

		// Reject the message without requeue (dead letter)
		if nackErr := msg.Nack(false, false); nackErr != nil {
			c.logger.WithError(ctx, nackErr).Error("Failed to nack message")
		}
		return
	}

	// Acknowledge the message
	if err := msg.Ack(false); err != nil {
		c.logger.WithError(ctx, err).Error("Failed to ack message")
	}

	c.logger.WithFields(ctx, map[string]interface{}{
		"file_id":      payload.FileID,
		"workspace_id": payload.WorkspaceID,
	}).Info("CSV import message processed successfully")
}

// Stop gracefully stops the consumer
func (c *CSVImportConsumer) Stop() {
	close(c.stopChan)
	// Close the dedicated channel
	if c.channel != nil {
		if err := c.channel.Close(); err != nil {
			c.logger.WithError(context.Background(), err).Error("Failed to close CSV import consumer channel")
		} else {
			c.logger.Info(context.Background(), "CSV import consumer channel closed")
		}
	}
}
