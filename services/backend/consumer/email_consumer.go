package consumer

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
)

// EmailConsumer handles email messages from the billing service
type EmailConsumer struct {
	rabbitMQ    *clients.RabbitMQClient
	config      *entities.Config
	queueConfig *QueueConfig
	logger      *clients.Logger
	handler     *EmailHandler
	stopChan    chan struct{}
	workQueue   chan *EmailMessage
}

// EmailMessage wraps email envelope with metadata
type EmailMessage struct {
	Envelope      *events.MessageEnvelope
	MessageConfig *MessageConfig
	Delivery      *amqp.Delivery // acked by the worker after HandleEmail returns
}

// NewEmailConsumer creates a new email consumer
func NewEmailConsumer(
	rabbitMQ *clients.RabbitMQClient,
	config *entities.Config,
	logger *clients.Logger,
) *EmailConsumer {
	// Create queue config for send.email queue
	queueConfig := &QueueConfig{
		QueueName:      events.QueueSendEmail,
		ExchangeName:   events.ExchangeTexauEvents,
		RoutingKey:     events.RoutingSendEmail,
		WorkerPoolSize: 3, // 3 workers for email sending
		EnableDLX:      true,
		PrefetchCount:  1,
	}

	emailProvider, err := clients.NewEmailProvider(config, logger)
	if err != nil {
		logger.WithFields(context.Background(), map[string]interface{}{
			"error": err.Error(),
		}).Warn("Failed to initialize configured email provider, falling back to Customer.io")
		emailProvider = clients.NewCustomerIOClient(config, logger)
	}
	handler := NewEmailHandler(withEditionLogo(emailProvider, config, config.FrontendURL), logger)

	return &EmailConsumer{
		rabbitMQ:    rabbitMQ,
		config:      config,
		queueConfig: queueConfig,
		logger:      logger,
		handler:     handler,
		stopChan:    make(chan struct{}),
		workQueue:   make(chan *EmailMessage, queueConfig.WorkerPoolSize*2),
	}
}

// Start begins consuming messages from the email queue
func (c *EmailConsumer) Start(ctx context.Context) error {
	c.logger.WithFields(ctx, map[string]interface{}{
		"queue":       c.queueConfig.QueueName,
		"exchange":    c.queueConfig.ExchangeName,
		"routing_key": c.queueConfig.RoutingKey,
		"workers":     c.queueConfig.WorkerPoolSize,
		"enable_dlx":  c.queueConfig.EnableDLX,
	}).Info("Starting email consumer")

	// Declare the exchange
	err := c.rabbitMQ.ExchangeDeclare(
		c.queueConfig.ExchangeName, // exchange name
		"topic",                    // type
		true,                       // durable
		false,                      // auto-deleted
		false,                      // internal
		false,                      // no-wait
		nil,                        // arguments
	)
	if err != nil {
		c.logger.WithError(ctx, err).Error("Failed to declare exchange")
		return fmt.Errorf("failed to declare exchange: %w", err)
	}

	// Declare the dead-letter exchange if enabled
	if c.queueConfig.EnableDLX {
		err = c.rabbitMQ.ExchangeDeclare(
			events.ExchangeDLX, // exchange name
			"topic",            // type
			true,               // durable
			false,              // auto-deleted
			false,              // internal
			false,              // no-wait
			nil,                // arguments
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
		c.queueConfig.QueueName, // queue name
		true,                    // durable
		false,                   // delete when unused
		false,                   // exclusive
		false,                   // no-wait
		queueArgs,               // arguments with optional DLX
	)
	if err != nil {
		c.logger.WithError(ctx, err).Error("Failed to declare queue")
		return fmt.Errorf("failed to declare queue: %w", err)
	}

	// Bind the queue to the exchange
	err = c.rabbitMQ.QueueBind(
		queue.Name,                 // queue name
		c.queueConfig.RoutingKey,   // routing key
		c.queueConfig.ExchangeName, // exchange
		false,                      // no-wait
		nil,                        // arguments
	)
	if err != nil {
		c.logger.WithError(ctx, err).Error("Failed to bind queue")
		return fmt.Errorf("failed to bind queue: %w", err)
	}

	// Set QoS (prefetch count)
	err = c.rabbitMQ.Qos(
		c.queueConfig.PrefetchCount, // prefetch count - fair dispatch
		0,                           // prefetch size
		false,                       // global
	)
	if err != nil {
		c.logger.WithError(ctx, err).Error("Failed to set QoS")
		return fmt.Errorf("failed to set QoS: %w", err)
	}

	c.logger.WithFields(ctx, map[string]interface{}{
		"queue":       queue.Name,
		"exchange":    c.queueConfig.ExchangeName,
		"routing_key": c.queueConfig.RoutingKey,
	}).Info("Email queue setup completed")

	// Use ConsumeFromQueue with background context for automatic reconnection handling
	messages := c.rabbitMQ.ConsumeFromQueue(context.Background(), c.queueConfig.QueueName)

	// Start worker pool
	for i := range c.queueConfig.WorkerPoolSize {
		go c.worker(context.Background(), i+1)
	}

	// Start message dispatcher
	go c.dispatchMessages(context.Background(), messages)

	c.logger.Info(ctx, "Email consumer started successfully")
	return nil
}

// dispatchMessages validates and routes messages to worker pool
func (c *EmailConsumer) dispatchMessages(ctx context.Context, messages <-chan amqp.Delivery) {
	// Add panic recovery to prevent dispatcher crashes
	defer func() {
		if r := recover(); r != nil {
			c.logger.WithFields(ctx, map[string]interface{}{
				"panic": fmt.Sprintf("%v", r),
			}).Error("Email dispatcher recovered from panic")
		}
	}()

	c.logger.Info(ctx, "Email message dispatcher started")

	for {
		select {
		case <-c.stopChan:
			c.logger.Info(ctx, "Email message dispatcher stopping due to stop signal")
			return
		case msg, ok := <-messages:
			if !ok {
				c.logger.Info(ctx, "Messages channel closed, email dispatcher exiting")
				return
			}

			c.logger.WithFields(ctx, map[string]interface{}{
				"message_id":  msg.MessageId,
				"routing_key": msg.RoutingKey,
			}).Debug("Received email message from RabbitMQ")

			// Create context with message metadata
			msgCtx := ctx
			if msg.MessageId != "" {
				msgCtx = clients.WithValue(msgCtx, clients.RequestIDKey, msg.MessageId)
			}
			if msg.CorrelationId != "" {
				msgCtx = clients.WithValue(msgCtx, clients.CorrelationIDKey, msg.CorrelationId)
			}

			// Parse message envelope
			emailMsg, err := c.parseMessage(msgCtx, &msg)
			if err != nil {
				c.logger.WithError(msgCtx, err).WithFields(map[string]interface{}{
					"routing_key": msg.RoutingKey,
					"body":        string(msg.Body),
				}).Error("Email message parsing failed")
				_ = msg.Nack(false, false) // No requeue - goes to DLX
				continue
			}

			c.logger.WithFields(msgCtx, map[string]interface{}{
				"envelope_id":     emailMsg.Envelope.ID,
				"envelope_type":   emailMsg.Envelope.Type,
				"recipient":       emailMsg.Envelope.Payload.To,
				"idempotency_key": emailMsg.Envelope.Payload.Meta.IdempotencyKey,
			}).Debug("Email message validated successfully, routing to worker pool")

			// Hand off to the worker pool; the worker acks once the email is sent.
			// The unacked delivery count is bounded by the channel prefetch.
			emailMsg.Delivery = &msg
			select {
			case c.workQueue <- emailMsg:
				c.logger.Debug(msgCtx, "Email message sent to worker pool")
			case <-c.stopChan:
				_ = msg.Nack(false, true) // Requeue if shutting down
				c.logger.Info(msgCtx, "Email message dispatcher stopping, nacking last message")
				return
			}
		}
	}
}

// parseMessage parses the incoming email message envelope
func (c *EmailConsumer) parseMessage(ctx context.Context, msg *amqp.Delivery) (*EmailMessage, error) {
	messageConfig := &MessageConfig{
		DeliveryTag:   msg.DeliveryTag,
		Redelivered:   msg.Redelivered,
		CorrelationID: msg.CorrelationId,
		MessageID:     msg.MessageId,
		RoutingKey:    msg.RoutingKey,
		ReceivedAt:    time.Now(),
	}

	// Parse MessageEnvelope from Node.js billing service
	var envelope events.MessageEnvelope
	if err := json.Unmarshal(msg.Body, &envelope); err != nil {
		return nil, fmt.Errorf("failed to parse message envelope: %w", err)
	}

	// Validate envelope type
	if envelope.Type != "send.email" {
		return nil, fmt.Errorf("invalid message type: expected 'send.email', got '%s'", envelope.Type)
	}

	return &EmailMessage{
		Envelope:      &envelope,
		MessageConfig: messageConfig,
	}, nil
}

// worker processes messages from the work queue
func (c *EmailConsumer) worker(ctx context.Context, workerID int) {
	// Add panic recovery to prevent worker crashes from taking down the entire service
	defer func() {
		if r := recover(); r != nil {
			c.logger.WithFields(ctx, map[string]interface{}{
				"worker_id": workerID,
				"panic":     fmt.Sprintf("%v", r),
			}).Error("Email worker recovered from panic")
		}
	}()

	c.logger.WithFields(ctx, map[string]interface{}{
		"worker_id": workerID,
		"queue":     c.queueConfig.QueueName,
	}).Info("Email worker started")

	for {
		select {
		case <-c.stopChan:
			c.logger.WithFields(ctx, map[string]interface{}{
				"worker_id": workerID,
			}).Info("Email worker stopping")
			return
		case emailMsg, ok := <-c.workQueue:
			if !ok {
				c.logger.WithFields(ctx, map[string]interface{}{
					"worker_id": workerID,
				}).Info("Email work queue closed, worker stopping")
				return
			}

			// Create fresh context with message metadata
			workCtx := clients.WithValue(ctx, "worker_id", fmt.Sprintf("email-worker-%d", workerID))
			workCtx = c.enrichContext(workCtx, emailMsg)

			c.logger.WithFields(workCtx, map[string]interface{}{
				"envelope_id":     emailMsg.Envelope.ID,
				"envelope_type":   emailMsg.Envelope.Type,
				"recipient":       emailMsg.Envelope.Payload.To,
				"idempotency_key": emailMsg.Envelope.Payload.Meta.IdempotencyKey,
			}).Debug("Email worker received message")

			// Process the email with panic recovery
			func() {
				defer func() {
					if r := recover(); r != nil {
						settleDelivery(emailMsg.Delivery, errPermanent)
						c.logger.WithFields(workCtx, map[string]interface{}{
							"panic":     fmt.Sprintf("%v", r),
							"recipient": emailMsg.Envelope.Payload.To,
							"subject":   emailMsg.Envelope.Payload.Subject,
						}).Error("Recovered from panic during email processing")
					}
				}()

				err := c.handler.HandleEmail(workCtx, emailMsg.Envelope)
				settleDelivery(emailMsg.Delivery, err)
				if err != nil {
					c.logger.WithError(workCtx, err).WithFields(map[string]interface{}{
						"recipient": emailMsg.Envelope.Payload.To,
						"subject":   emailMsg.Envelope.Payload.Subject,
					}).Error("Failed to process email")
				} else {
					c.logger.WithFields(workCtx, map[string]interface{}{
						"recipient": emailMsg.Envelope.Payload.To,
						"subject":   emailMsg.Envelope.Payload.Subject,
					}).Info("Email processed successfully")
				}
			}()
		}
	}
}

// enrichContext adds message metadata to context
func (c *EmailConsumer) enrichContext(ctx context.Context, msg *EmailMessage) context.Context {
	if msg.MessageConfig.MessageID != "" {
		ctx = clients.WithValue(ctx, clients.RequestIDKey, msg.MessageConfig.MessageID)
	}
	if msg.MessageConfig.CorrelationID != "" {
		ctx = clients.WithValue(ctx, clients.CorrelationIDKey, msg.MessageConfig.CorrelationID)
	}
	ctx = clients.WithValue(ctx, "envelope_id", msg.Envelope.ID)
	ctx = clients.WithValue(ctx, "envelope_type", msg.Envelope.Type)
	ctx = clients.WithValue(ctx, "routing_key", msg.MessageConfig.RoutingKey)
	return ctx
}

// Stop gracefully stops the consumer
func (c *EmailConsumer) Stop(ctx context.Context) error {
	c.logger.Info(ctx, "Stopping email consumer")
	c.handler.Stop()
	// workQueue is left open: the dispatcher may still be sending, and unacked deliveries are
	// requeued by the broker when the channel closes.
	close(c.stopChan)
	return nil
}
