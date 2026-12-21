package consumer

import (
	"context"
	"time"
)

// Consumer is the interface that all RabbitMQ consumers must implement
type Consumer interface {
	Start(ctx context.Context) error
	Stop(ctx context.Context) error
}

// QueueConfig holds configuration for a specific queue consumer
type QueueConfig struct {
	QueueName      string
	ExchangeName   string
	RoutingKey     string
	WorkerPoolSize int
	EnableDLX      bool
	PrefetchCount  int
}

// MessageConfig holds RabbitMQ message metadata
type MessageConfig struct {
	DeliveryTag   uint64
	Redelivered   bool
	CorrelationID string
	MessageID     string
	RoutingKey    string
	ReceivedAt    time.Time
}

// DefaultQueueConfig returns sensible defaults for queue configuration
func DefaultQueueConfig(queueName string) *QueueConfig {
	return &QueueConfig{
		QueueName:      queueName,
		ExchangeName:   "texau.events",
		RoutingKey:     queueName,
		WorkerPoolSize: 5,
		EnableDLX:      true,
		PrefetchCount:  1,
	}
}
