package consumer

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
)

// TTLDeleteConsumer handles TTL deletion messages from RabbitMQ
type TTLDeleteConsumer struct {
	rabbitMQ    *clients.RabbitMQClient
	repo        data.RepositoryManager
	queueConfig *QueueConfig
	logger      *clients.Logger
	stopChan    chan struct{}
	workQueue   chan *TTLDeleteMessage
}

// TTLDeleteMessage wraps a TTL delete payload with metadata
type TTLDeleteMessage struct {
	Payload       *events.TTLDeletePayload
	MessageConfig *MessageConfig
}

// NewTTLDeleteConsumer creates a new TTL delete consumer
func NewTTLDeleteConsumer(
	rabbitMQ *clients.RabbitMQClient,
	repo data.RepositoryManager,
	logger *clients.Logger,
) *TTLDeleteConsumer {
	queueConfig := &QueueConfig{
		QueueName:      events.QueueTTLDelete,
		ExchangeName:   events.ExchangeTexauEvents,
		RoutingKey:     events.RoutingTTLDelete,
		WorkerPoolSize: 3,
		EnableDLX:      true,
		PrefetchCount:  1,
	}

	return &TTLDeleteConsumer{
		rabbitMQ:    rabbitMQ,
		repo:        repo,
		queueConfig: queueConfig,
		logger:      logger,
		stopChan:    make(chan struct{}),
		workQueue:   make(chan *TTLDeleteMessage, queueConfig.WorkerPoolSize*2),
	}
}

// Start begins consuming messages from the TTL delete queue
func (c *TTLDeleteConsumer) Start(ctx context.Context) error {
	c.logger.WithFields(ctx, map[string]interface{}{
		"queue":       c.queueConfig.QueueName,
		"exchange":    c.queueConfig.ExchangeName,
		"routing_key": c.queueConfig.RoutingKey,
		"workers":     c.queueConfig.WorkerPoolSize,
		"enable_dlx":  c.queueConfig.EnableDLX,
	}).Info("Starting TTL delete consumer")

	// Declare the exchange
	err := c.rabbitMQ.ExchangeDeclare(
		c.queueConfig.ExchangeName,
		"topic",
		true,
		false,
		false,
		false,
		nil,
	)
	if err != nil {
		c.logger.WithError(ctx, err).Error("Failed to declare exchange")
		return fmt.Errorf("failed to declare exchange: %w", err)
	}

	// Declare the dead-letter exchange if enabled
	if c.queueConfig.EnableDLX {
		err = c.rabbitMQ.ExchangeDeclare(
			events.ExchangeDLX,
			"topic",
			true,
			false,
			false,
			false,
			nil,
		)
		if err != nil {
			c.logger.WithError(ctx, err).Error("Failed to declare DLX exchange")
			return fmt.Errorf("failed to declare DLX exchange: %w", err)
		}
	}

	// Declare the queue with optional DLX
	queueArgs := amqp.Table{}
	if c.queueConfig.EnableDLX {
		queueArgs["x-dead-letter-exchange"] = events.ExchangeDLX
	}

	queue, err := c.rabbitMQ.QueueDeclare(
		c.queueConfig.QueueName,
		true,
		false,
		false,
		false,
		queueArgs,
	)
	if err != nil {
		c.logger.WithError(ctx, err).Error("Failed to declare queue")
		return fmt.Errorf("failed to declare queue: %w", err)
	}

	// Bind the queue to the exchange
	err = c.rabbitMQ.QueueBind(
		queue.Name,
		c.queueConfig.RoutingKey,
		c.queueConfig.ExchangeName,
		false,
		nil,
	)
	if err != nil {
		c.logger.WithError(ctx, err).Error("Failed to bind queue")
		return fmt.Errorf("failed to bind queue: %w", err)
	}

	// Set QoS (prefetch count)
	err = c.rabbitMQ.Qos(
		c.queueConfig.PrefetchCount,
		0,
		false,
	)
	if err != nil {
		c.logger.WithError(ctx, err).Error("Failed to set QoS")
		return fmt.Errorf("failed to set QoS: %w", err)
	}

	c.logger.WithFields(ctx, map[string]interface{}{
		"queue":       queue.Name,
		"exchange":    c.queueConfig.ExchangeName,
		"routing_key": c.queueConfig.RoutingKey,
	}).Info("TTL delete queue setup completed")

	// Start consuming messages
	messages := c.rabbitMQ.ConsumeFromQueue(context.Background(), c.queueConfig.QueueName)

	// Start worker pool
	for i := range c.queueConfig.WorkerPoolSize {
		go c.worker(context.Background(), i+1)
	}

	// Start message dispatcher
	go c.dispatchMessages(context.Background(), messages)

	c.logger.Info(ctx, "TTL delete consumer started successfully")
	return nil
}

// dispatchMessages validates and routes messages to worker pool
func (c *TTLDeleteConsumer) dispatchMessages(ctx context.Context, messages <-chan amqp.Delivery) {
	defer func() {
		if r := recover(); r != nil {
			c.logger.WithFields(ctx, map[string]interface{}{
				"panic": fmt.Sprintf("%v", r),
			}).Error("TTL delete dispatcher recovered from panic")
		}
	}()

	c.logger.Info(ctx, "TTL delete message dispatcher started")

	for {
		select {
		case <-c.stopChan:
			c.logger.Info(ctx, "TTL delete dispatcher stopping due to stop signal")
			return
		case msg, ok := <-messages:
			if !ok {
				c.logger.Info(ctx, "Messages channel closed, TTL delete dispatcher exiting")
				return
			}

			c.logger.WithFields(ctx, map[string]interface{}{
				"message_id":  msg.MessageId,
				"routing_key": msg.RoutingKey,
			}).Debug("Received TTL delete message from RabbitMQ")

			// Create context with message metadata
			msgCtx := ctx
			if msg.MessageId != "" {
				msgCtx = clients.WithValue(msgCtx, clients.RequestIDKey, msg.MessageId)
			}
			if msg.CorrelationId != "" {
				msgCtx = clients.WithValue(msgCtx, clients.CorrelationIDKey, msg.CorrelationId)
			}

			// Parse message
			deleteMsg, err := c.parseMessage(msgCtx, &msg)
			if err != nil {
				c.logger.WithError(msgCtx, err).WithFields(map[string]interface{}{
					"routing_key": msg.RoutingKey,
					"body":        string(msg.Body),
				}).Error("TTL delete message parsing failed")
				_ = msg.Nack(false, false)
				continue
			}

			c.logger.WithFields(msgCtx, map[string]interface{}{
				"model_name": deleteMsg.Payload.ModelName,
				"record_id":  deleteMsg.Payload.ID,
			}).Debug("TTL delete message validated successfully, routing to worker pool")

			// Send to work queue and ack immediately
			select {
			case c.workQueue <- deleteMsg:
				c.logger.Debug(msgCtx, "TTL delete message sent to worker pool")
				_ = msg.Ack(false)
			case <-c.stopChan:
				_ = msg.Nack(false, true)
				c.logger.Info(msgCtx, "TTL delete dispatcher stopping, nacking last message")
				return
			}
		}
	}
}

// parseMessage parses the incoming TTL delete message
func (c *TTLDeleteConsumer) parseMessage(ctx context.Context, msg *amqp.Delivery) (*TTLDeleteMessage, error) {
	messageConfig := &MessageConfig{
		DeliveryTag:   msg.DeliveryTag,
		Redelivered:   msg.Redelivered,
		CorrelationID: msg.CorrelationId,
		MessageID:     msg.MessageId,
		RoutingKey:    msg.RoutingKey,
		ReceivedAt:    time.Now(),
	}

	var payload events.TTLDeletePayload
	if err := json.Unmarshal(msg.Body, &payload); err != nil {
		return nil, fmt.Errorf("failed to parse TTL delete payload: %w", err)
	}

	// Validate required fields
	if payload.ModelName == "" {
		return nil, fmt.Errorf("missing modelName in TTL delete payload")
	}
	if payload.ID == "" {
		return nil, fmt.Errorf("missing id in TTL delete payload")
	}

	return &TTLDeleteMessage{
		Payload:       &payload,
		MessageConfig: messageConfig,
	}, nil
}

// worker processes messages from the work queue
func (c *TTLDeleteConsumer) worker(ctx context.Context, workerID int) {
	defer func() {
		if r := recover(); r != nil {
			c.logger.WithFields(ctx, map[string]interface{}{
				"worker_id": workerID,
				"panic":     fmt.Sprintf("%v", r),
			}).Error("TTL delete worker recovered from panic")
		}
	}()

	c.logger.WithFields(ctx, map[string]interface{}{
		"worker_id": workerID,
		"queue":     c.queueConfig.QueueName,
	}).Info("TTL delete worker started")

	for {
		select {
		case <-c.stopChan:
			c.logger.WithFields(ctx, map[string]interface{}{
				"worker_id": workerID,
			}).Info("TTL delete worker stopping")
			return
		case deleteMsg, ok := <-c.workQueue:
			if !ok {
				c.logger.WithFields(ctx, map[string]interface{}{
					"worker_id": workerID,
				}).Info("TTL delete work queue closed, worker stopping")
				return
			}

			workCtx := clients.WithValue(ctx, "worker_id", fmt.Sprintf("ttl-delete-worker-%d", workerID))
			workCtx = c.enrichContext(workCtx, deleteMsg)

			c.logger.WithFields(workCtx, map[string]interface{}{
				"model_name": deleteMsg.Payload.ModelName,
				"record_id":  deleteMsg.Payload.ID,
			}).Info("Processing TTL deletion")

			// Process the deletion with panic recovery
			func() {
				defer func() {
					if r := recover(); r != nil {
						c.logger.WithFields(workCtx, map[string]interface{}{
							"panic":      fmt.Sprintf("%v", r),
							"model_name": deleteMsg.Payload.ModelName,
							"record_id":  deleteMsg.Payload.ID,
						}).Error("Recovered from panic during TTL deletion")
					}
				}()

				if err := c.handleDelete(workCtx, deleteMsg.Payload); err != nil {
					c.logger.WithError(workCtx, err).WithFields(map[string]interface{}{
						"model_name": deleteMsg.Payload.ModelName,
						"record_id":  deleteMsg.Payload.ID,
					}).Error("Failed to process TTL deletion")
				} else {
					c.logger.WithFields(workCtx, map[string]interface{}{
						"model_name": deleteMsg.Payload.ModelName,
						"record_id":  deleteMsg.Payload.ID,
					}).Info("TTL deletion processed successfully")
				}
			}()
		}
	}
}

// handleDelete routes deletion to the appropriate model-specific handler
func (c *TTLDeleteConsumer) handleDelete(ctx context.Context, payload *events.TTLDeletePayload) error {
	switch payload.ModelName {
	case "TableInstance":
		return c.repo.HardDeleteTableInstance(ctx, payload.ID)
	case "TableColumn":
		return c.repo.HardDeleteTableColumn(ctx, payload.ID)
	case "TableRow":
		return c.repo.HardDeleteTableRow(ctx, payload.ID)
	case "Workspace":
		return c.repo.HardDeleteWorkspace(ctx, payload.ID)
	case "TableTemplate":
		return c.repo.HardDeleteTableTemplate(ctx, payload.ID)
	case "Prompt":
		return c.repo.HardDeletePrompt(ctx, payload.ID)
	default:
		c.logger.WithFields(ctx, map[string]interface{}{
			"model_name": payload.ModelName,
			"record_id":  payload.ID,
		}).Warn("Unknown model for TTL deletion, skipping")
		return fmt.Errorf("unknown model: %s", payload.ModelName)
	}
}

// enrichContext adds message metadata to context
func (c *TTLDeleteConsumer) enrichContext(ctx context.Context, msg *TTLDeleteMessage) context.Context {
	if msg.MessageConfig.MessageID != "" {
		ctx = clients.WithValue(ctx, clients.RequestIDKey, msg.MessageConfig.MessageID)
	}
	if msg.MessageConfig.CorrelationID != "" {
		ctx = clients.WithValue(ctx, clients.CorrelationIDKey, msg.MessageConfig.CorrelationID)
	}
	ctx = clients.WithValue(ctx, "model_name", msg.Payload.ModelName)
	ctx = clients.WithValue(ctx, "record_id", msg.Payload.ID)
	ctx = clients.WithValue(ctx, "routing_key", msg.MessageConfig.RoutingKey)
	return ctx
}

// Stop gracefully stops the consumer
func (c *TTLDeleteConsumer) Stop(ctx context.Context) error {
	c.logger.Info(ctx, "Stopping TTL delete consumer")
	// Only close stopChan. The dispatcher and workers both select on stopChan
	// and will exit cleanly.
	close(c.stopChan)
	return nil
}
