package producer

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
)

// EventProducer defines the interface for publishing events
type EventProducer interface {
	PublishEvent(ctx context.Context, eventType string, payload interface{}) error
	PublishTableExecution(ctx context.Context, payload *events.TableExecutionPayload) error
	PublishCSVImport(ctx context.Context, payload *events.CSVImportPayload) error
	PublishCSVExport(ctx context.Context, payload *events.ExportJobEvent) error
	PublishNotification(ctx context.Context, payload *events.NotificationPayload) error
	PublishTTLDelete(ctx context.Context, payload *events.TTLDeletePayload) error
	PublishWebhookEvent(ctx context.Context, direction string, payload *events.WebhookEventPayload) error
	PublishTableData(ctx context.Context, payload *events.TableDataEventPayload) error
	PublishSendEmail(ctx context.Context, payload *events.SendEmailPayload) error
}

// eventProducer implements EventProducer
type eventProducer struct {
	rabbitMQ *clients.RabbitMQClient
	logger   *clients.Logger
}

// NewEventProducer creates a new event producer
func NewEventProducer(rabbitMQ *clients.RabbitMQClient, logger *clients.Logger) EventProducer {
	return &eventProducer{
		rabbitMQ: rabbitMQ,
		logger:   logger,
	}
}

// Event represents a generic event structure
type Event struct {
	Type      string      `json:"type"`
	Payload   interface{} `json:"payload"`
	Timestamp string      `json:"timestamp"`
}

func (p *eventProducer) PublishEvent(ctx context.Context, eventType string, payload interface{}) error {
	// Create event
	event := Event{
		Type:      eventType,
		Payload:   payload,
		Timestamp: fmt.Sprintf("%d", ctx.Value("timestamp")),
	}

	// Marshal to JSON
	body, err := json.Marshal(event)
	if err != nil {
		p.logger.WithError(ctx, err).Error("Failed to marshal event")
		return fmt.Errorf("failed to marshal event: %w", err)
	}

	// Publish to RabbitMQ
	if err := p.rabbitMQ.Publish(ctx, body); err != nil {
		p.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"event_type": eventType,
		}).Error("Failed to publish event")
		return fmt.Errorf("failed to publish event: %w", err)
	}

	p.logger.WithFields(ctx, map[string]interface{}{
		"event_type": eventType,
	}).Debug("Event published successfully")

	return nil
}

// PublishTableExecution publishes a table execution event to RabbitMQ
func (p *eventProducer) PublishTableExecution(ctx context.Context, payload *events.TableExecutionPayload) error {
	// Marshal payload to JSON
	body, err := json.Marshal(payload)
	if err != nil {
		p.logger.WithError(ctx, err).Error("Failed to marshal table execution payload")
		return fmt.Errorf("failed to marshal table execution payload: %w", err)
	}

	routingKey := events.RoutingTableExecution
	if payload.PriorityQueue {
		routingKey = events.RoutingTableExecutionPriority
	}

	// Publish to RabbitMQ exchange with routing key
	if err := p.rabbitMQ.PublishToExchange(ctx, events.ExchangeTexauEvents, routingKey, body); err != nil {
		p.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"exchange":    events.ExchangeTexauEvents,
			"routing_key": routingKey,
			"job_id":      payload.JobID,
		}).Error("Failed to publish table execution event")
		return fmt.Errorf("failed to publish table execution event: %w", err)
	}

	p.logger.WithFields(ctx, map[string]interface{}{
		"exchange":    events.ExchangeTexauEvents,
		"routing_key": routingKey,
		"job_id":      payload.JobID,
	}).Info("Table execution event published successfully")

	return nil
}

// PublishCSVImport publishes a CSV import event to RabbitMQ
func (p *eventProducer) PublishCSVImport(ctx context.Context, payload *events.CSVImportPayload) error {
	// Marshal payload to JSON
	body, err := json.Marshal(payload)
	if err != nil {
		p.logger.WithError(ctx, err).Error("Failed to marshal CSV import payload")
		return fmt.Errorf("failed to marshal CSV import payload: %w", err)
	}

	// Publish to RabbitMQ exchange with routing key
	if err := p.rabbitMQ.PublishToExchange(ctx, events.ExchangeTexauEvents, events.RoutingCSVImport, body); err != nil {
		p.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"exchange":    events.ExchangeTexauEvents,
			"routing_key": events.RoutingCSVImport,
			"file_id":     payload.FileID,
		}).Error("Failed to publish CSV import event")
		return fmt.Errorf("failed to publish CSV import event: %w", err)
	}

	p.logger.WithFields(ctx, map[string]interface{}{
		"exchange":    events.ExchangeTexauEvents,
		"routing_key": events.RoutingCSVImport,
		"file_id":     payload.FileID,
	}).Info("CSV import event published successfully")

	return nil
}

// PublishTTLDelete publishes a TTL deletion event to RabbitMQ
func (p *eventProducer) PublishTTLDelete(ctx context.Context, payload *events.TTLDeletePayload) error {
	body, err := json.Marshal(payload)
	if err != nil {
		p.logger.WithError(ctx, err).Error("Failed to marshal TTL delete payload")
		return fmt.Errorf("failed to marshal TTL delete payload: %w", err)
	}

	if err := p.rabbitMQ.PublishToExchange(ctx, events.ExchangeTexauEvents, events.RoutingTTLDelete, body); err != nil {
		p.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"exchange":    events.ExchangeTexauEvents,
			"routing_key": events.RoutingTTLDelete,
			"model_name":  payload.ModelName,
			"record_id":   payload.ID,
		}).Error("Failed to publish TTL delete event")
		return fmt.Errorf("failed to publish TTL delete event: %w", err)
	}

	p.logger.WithFields(ctx, map[string]interface{}{
		"exchange":    events.ExchangeTexauEvents,
		"routing_key": events.RoutingTTLDelete,
		"model_name":  payload.ModelName,
		"record_id":   payload.ID,
	}).Info("TTL delete event published successfully")

	return nil
}

// PublishCSVExport publishes a CSV export event to RabbitMQ
func (p *eventProducer) PublishCSVExport(ctx context.Context, payload *events.ExportJobEvent) error {
	// Marshal payload to JSON
	body, err := json.Marshal(payload)
	if err != nil {
		p.logger.WithError(ctx, err).Error("Failed to marshal CSV export payload")
		return fmt.Errorf("failed to marshal CSV export payload: %w", err)
	}

	// Publish to RabbitMQ exchange with routing key
	if err := p.rabbitMQ.PublishToExchange(ctx, events.ExchangeTexauEvents, events.RoutingCSVExport, body); err != nil {
		p.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"exchange":      events.ExchangeTexauEvents,
			"routing_key":   events.RoutingCSVExport,
			"export_job_id": payload.ExportJobID,
		}).Error("Failed to publish CSV export event")
		return fmt.Errorf("failed to publish CSV export event: %w", err)
	}

	p.logger.WithFields(ctx, map[string]interface{}{
		"exchange":      events.ExchangeTexauEvents,
		"routing_key":   events.RoutingCSVExport,
		"export_job_id": payload.ExportJobID,
	}).Info("CSV export event published successfully")

	return nil
}

// PublishNotification publishes a notification event to RabbitMQ
func (p *eventProducer) PublishNotification(ctx context.Context, payload *events.NotificationPayload) error {
	body, err := json.Marshal(payload)
	if err != nil {
		p.logger.WithError(ctx, err).Error("Failed to marshal notification payload")
		return fmt.Errorf("failed to marshal notification payload: %w", err)
	}

	if err := p.rabbitMQ.PublishToExchange(ctx, events.ExchangeTexauEvents, events.RoutingNotification, body); err != nil {
		p.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"exchange":        events.ExchangeTexauEvents,
			"routing_key":     events.RoutingNotification,
			"notification_id": payload.NotificationID,
			"type":            payload.Type,
		}).Error("Failed to publish notification event")
		return fmt.Errorf("failed to publish notification event: %w", err)
	}

	p.logger.WithFields(ctx, map[string]interface{}{
		"exchange":        events.ExchangeTexauEvents,
		"routing_key":     events.RoutingNotification,
		"notification_id": payload.NotificationID,
		"type":            payload.Type,
	}).Info("Notification event published successfully")

	return nil
}

// PublishWebhookEvent publishes an accepted incoming webhook request for asynchronous processing
func (p *eventProducer) PublishWebhookEvent(ctx context.Context, direction string, payload *events.WebhookEventPayload) error {
	body, err := json.Marshal(payload)
	if err != nil {
		p.logger.WithError(ctx, err).Error("Failed to marshal webhook event payload")
		return fmt.Errorf("failed to marshal webhook event payload: %w", err)
	}

	routingKey := events.RoutingWebhookEventPrefix + direction
	if err := p.rabbitMQ.PublishToExchange(ctx, events.ExchangeTexauEvents, routingKey, body); err != nil {
		p.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"exchange":    events.ExchangeTexauEvents,
			"routing_key": routingKey,
			"event_id":    payload.EventID,
		}).Error("Failed to publish webhook event")
		return fmt.Errorf("failed to publish webhook event: %w", err)
	}

	p.logger.WithFields(ctx, map[string]interface{}{
		"routing_key": routingKey,
		"event_id":    payload.EventID,
	}).Info("Webhook event published successfully")

	return nil
}

// PublishTableData publishes a table data change to the fanout exchange so every
// backend instance can relay it to its connected SSE clients
func (p *eventProducer) PublishTableData(ctx context.Context, payload *events.TableDataEventPayload) error {
	body, err := json.Marshal(payload)
	if err != nil {
		p.logger.WithError(ctx, err).Error("Failed to marshal table data payload")
		return fmt.Errorf("failed to marshal table data payload: %w", err)
	}

	if err := p.rabbitMQ.PublishToExchange(ctx, events.ExchangeTableData, "", body); err != nil {
		p.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"exchange":   events.ExchangeTableData,
			"event_type": payload.EventType,
			"table_id":   payload.TableID,
		}).Error("Failed to publish table data event")
		return fmt.Errorf("failed to publish table data event: %w", err)
	}

	return nil
}

// PublishSendEmail wraps the payload in the MessageEnvelope expected by EmailConsumer
// and publishes it to texau.events / send.email
func (p *eventProducer) PublishSendEmail(ctx context.Context, payload *events.SendEmailPayload) error {
	envelope := events.MessageEnvelope{
		ID:        uuid.NewString(),
		Type:      events.RoutingSendEmail,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Payload:   *payload,
	}
	body, err := json.Marshal(envelope)
	if err != nil {
		p.logger.WithError(ctx, err).Error("Failed to marshal send email payload")
		return fmt.Errorf("failed to marshal send email payload: %w", err)
	}

	if err := p.rabbitMQ.PublishToExchange(ctx, events.ExchangeTexauEvents, events.RoutingSendEmail, body); err != nil {
		p.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"exchange":        events.ExchangeTexauEvents,
			"routing_key":     events.RoutingSendEmail,
			"idempotency_key": payload.Meta.IdempotencyKey,
		}).Error("Failed to publish send email event")
		return fmt.Errorf("failed to publish send email event: %w", err)
	}

	return nil
}

// PublishToExchange publishes raw JSON bytes to the given RabbitMQ exchange and routing key.
func (p *eventProducer) PublishToExchange(ctx context.Context, exchange, routingKey string, body []byte) error {
	if p == nil || p.rabbitMQ == nil {
		return nil
	}
	return p.rabbitMQ.PublishToExchange(ctx, exchange, routingKey, body)
}
