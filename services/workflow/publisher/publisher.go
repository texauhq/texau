package publisher

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

type Publisher interface {
	PublishNotification(ctx context.Context, schedulerID, recipientID, jobID, status string) error
}

type NotificationPublisher struct {
	rabbitMQ *clients.RabbitMQClient
	config   *entities.Config
	logger   *clients.Logger
}

func NewPublisher(rabbitMQ *clients.RabbitMQClient, config *entities.Config, logger *clients.Logger) Publisher {
	return &NotificationPublisher{
		rabbitMQ: rabbitMQ,
		config:   config,
		logger:   logger,
	}
}

func (p *NotificationPublisher) PublishNotification(ctx context.Context, schedulerID, recipientID, jobID, status string) error {
	notificationID, _ := uuid.NewV7()

	formattedMessage := p.formatMessage(status, jobID)

	payload := entities.NotificationPayload{
		Type:           "scheduler",
		NotificationID: notificationID.String(),
		RecipientIDs:   []string{recipientID},
		JobID:          jobID,
		Status:         status,
		Message:        formattedMessage,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		p.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"job_id":       jobID,
			"scheduler_id": schedulerID,
			"status":       status,
		}).Error("Failed to marshal notification payload")
		return err
	}

	if err := p.rabbitMQ.PublishToQueue(ctx, p.config.RabbitMQNotificationQueue, body); err != nil {
		p.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"job_id":       jobID,
			"scheduler_id": schedulerID,
			"status":       status,
			"queue":        p.config.RabbitMQNotificationQueue,
		}).Error("Failed to publish notification to RabbitMQ")
		return err
	}

	p.logger.WithFields(ctx, map[string]interface{}{
		"job_id":       jobID,
		"scheduler_id": schedulerID,
		"status":       status,
		"queue":        p.config.RabbitMQNotificationQueue,
	}).Info("Published notification to RabbitMQ")

	return nil
}

func (p *NotificationPublisher) formatMessage(status, jobID string) string {
	switch status {
	case entities.JobStatusCompleted:
		return fmt.Sprintf("Your scheduled job %s has completed successfully.", jobID)
	case entities.JobStatusFailed:
		return fmt.Sprintf("Your scheduled job %s has failed.", jobID)
	default:
		return fmt.Sprintf("Your scheduled job %s status: %s", jobID, status)
	}
}
