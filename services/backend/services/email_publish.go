package services

import (
	"context"
	"fmt"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
)

// publishEmail publishes payload to texau.events / send.email for the EmailConsumer.
func (s *service) publishEmail(ctx context.Context, payload events.SendEmailPayload) error {
	if err := s.eventProducer.PublishSendEmail(ctx, &payload); err != nil {
		return fmt.Errorf("failed to publish email to RabbitMQ: %w", err)
	}
	return nil
}
