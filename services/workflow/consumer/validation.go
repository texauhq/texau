package consumer

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/rabbitmq/amqp091-go"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

func (c *Consumer) validateAndParse(ctx context.Context, msg amqp091.Delivery) (*entities.WorkflowMessage, error) {
	//TODO: Check the body size against max allowed size from config and confirm struct w backend service

	// Parse JSON body into EventPayload
	var eventPayload entities.EventPayload
	if err := json.Unmarshal(msg.Body, &eventPayload); err != nil {
		c.logger.WithError(ctx, err).Error("Failed to parse JSON message")
		return nil, err
	}

	// Set defaults for EventPayload
	if eventPayload.Timestamp.IsZero() {
		eventPayload.Timestamp = time.Now()
	}

	// Create EventConfig with RabbitMQ metadata
	eventConfig := &entities.EventConfig{
		DeliveryTag:   msg.DeliveryTag,
		Redelivered:   msg.Redelivered,
		CorrelationID: msg.CorrelationId,
		ReceivedAt:    time.Now(),
	}

	// Create WorkflowMessage with structured data
	workflowMsg := &entities.WorkflowMessage{
		EventPayload: &eventPayload,
		EventConfig:  eventConfig,
	}

	// Validate schema
	validation := workflowMsg.Validate()
	if !validation.IsValid {
		c.logger.WithFields(ctx, map[string]interface{}{
			"table_instance_id": eventPayload.TableInstanceID,
			"job_id":            eventPayload.JobId,
			"user_id":           eventPayload.UserID,
			"errors":            validation.Errors,
		}).Error("Validation failed for workflow message")
		return nil, fmt.Errorf("validation failed: %s", validation.String())
	}

	return workflowMsg, nil
}
