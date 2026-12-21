package consumer

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/aws/secretsmanager"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

// NotificationConsumer handles notification messages from RabbitMQ
type NotificationConsumer struct {
	rabbitMQ    *clients.RabbitMQClient
	service     services.Service
	config      *entities.Config
	queueConfig *QueueConfig
	logger      *clients.Logger
	handler     *NotificationHandler
	stopChan    chan struct{}
	workQueue   chan *NotificationMessage
}

// NotificationMessage wraps notification payload with metadata
type NotificationMessage struct {
	Payload       interface{}
	MessageConfig *MessageConfig
	EventType     string
	Delivery      *amqp.Delivery // acked by the worker after processing
}

// NewNotificationConsumer creates a new notification consumer
func NewNotificationConsumer(
	rabbitMQ *clients.RabbitMQClient,
	service services.Service,
	repo data.RepositoryManager,
	config *entities.Config,
	logger *clients.Logger,
	secretsManager secretsmanager.Client,
) *NotificationConsumer {
	queueConfig := DefaultQueueConfig(config.RabbitMQNotificationQueue)

	// Initialize email provider using factory (supports Bird, SendGrid, AWS SES, etc.)
	emailProvider, err := clients.NewEmailProvider(config, logger)
	if err != nil {
		logger.WithError(context.TODO(), err).Error("Failed to initialize email provider, using Customer.io as fallback")
		emailProvider = clients.NewCustomerIOClient(config, logger)
	}

	// Initialize Slack client. footer icon follows APP_URL; empty keeps the hosted favicon.
	slackClient := clients.NewSlackClient(config, logger, appLink(config.AppURL, "/favicon.ico", "https://texau.com/favicon.ico"))

	// Initialize Microsoft Teams client
	teamsClient := clients.NewTeamsClient(config, logger)

	// Create handler with all notification providers
	handler := NewNotificationHandler(emailProvider, slackClient, teamsClient, logger, config.FrontendURL, repo, secretsManager, config)

	return &NotificationConsumer{
		rabbitMQ:    rabbitMQ,
		service:     service,
		config:      config,
		queueConfig: queueConfig,
		logger:      logger,
		handler:     handler,
		stopChan:    make(chan struct{}),
		workQueue:   make(chan *NotificationMessage, queueConfig.WorkerPoolSize*2),
	}
}

// Start begins consuming messages from the notification queue
func (c *NotificationConsumer) Start(ctx context.Context) error {
	c.logger.WithFields(ctx, map[string]interface{}{
		"queue":   c.queueConfig.QueueName,
		"workers": c.queueConfig.WorkerPoolSize,
	}).Info("Starting notification consumer")

	// Declare the exchange (synchronized)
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

	// Declare the dead-letter exchange if enabled (synchronized)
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

	// Declare the queue with optional DLX (synchronized)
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

	// Bind the queue to the exchange (synchronized)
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

	// Set QoS (prefetch count) (synchronized)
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
	}).Info("Queue setup completed")

	// Use ConsumeFromQueue with background context for automatic reconnection handling
	messages := c.rabbitMQ.ConsumeFromQueue(context.Background(), c.queueConfig.QueueName)

	// Start worker pool
	for i := range c.queueConfig.WorkerPoolSize {
		go c.worker(context.Background(), i+1)
	}

	// Start message dispatcher
	go c.dispatchMessages(context.Background(), messages)

	c.logger.Info(ctx, "Notification consumer started successfully")
	return nil
}

// dispatchMessages validates and routes messages to worker pool
func (c *NotificationConsumer) dispatchMessages(ctx context.Context, messages <-chan amqp.Delivery) {
	// Add panic recovery to prevent dispatcher crashes
	defer func() {
		if r := recover(); r != nil {
			c.logger.WithFields(ctx, map[string]interface{}{
				"panic": fmt.Sprintf("%v", r),
			}).Error("Notification dispatcher recovered from panic")
		}
	}()

	c.logger.Info(ctx, "Message dispatcher started")

	for {
		select {
		case <-c.stopChan:
			c.logger.Info(ctx, "Message dispatcher stopping due to stop signal")
			return
		case msg, ok := <-messages:
			if !ok {
				c.logger.Info(ctx, "Messages channel closed, dispatcher exiting")
				return
			}

			c.logger.WithFields(ctx, map[string]interface{}{
				"message_id": msg.MessageId,
			}).Debug("Received message from RabbitMQ")

			// Create context with message metadata
			msgCtx := ctx
			if msg.MessageId != "" {
				msgCtx = clients.WithValue(msgCtx, clients.RequestIDKey, msg.MessageId)
			}
			if msg.CorrelationId != "" {
				msgCtx = clients.WithValue(msgCtx, clients.CorrelationIDKey, msg.CorrelationId)
			}

			// Parse message
			notificationMsg, err := c.parseMessage(msgCtx, &msg)
			if err != nil {
				c.logger.WithError(msgCtx, err).WithFields(map[string]interface{}{
					"routing_key": msg.RoutingKey,
				}).Error("Message parsing failed")
				_ = msg.Nack(false, false) // No requeue - goes to DLX
				continue
			}

			c.logger.WithFields(msgCtx, map[string]interface{}{
				"event_type":  notificationMsg.EventType,
				"routing_key": notificationMsg.MessageConfig.RoutingKey,
			}).Debug("Message validated successfully, routing to worker pool")

			// Hand off to the worker pool; the worker acks after processing.
			// The unacked delivery count is bounded by the channel prefetch.
			notificationMsg.Delivery = &msg
			select {
			case c.workQueue <- notificationMsg:
				c.logger.Debug(msgCtx, "Message sent to worker pool")
			case <-c.stopChan:
				_ = msg.Nack(false, true) // Requeue if shutting down
				c.logger.Info(msgCtx, "Message dispatcher stopping, nacking last message")
				return
			}
		}
	}
}

// parseMessage parses the incoming notification message
func (c *NotificationConsumer) parseMessage(ctx context.Context, msg *amqp.Delivery) (*NotificationMessage, error) {
	messageConfig := &MessageConfig{
		DeliveryTag:   msg.DeliveryTag,
		Redelivered:   msg.Redelivered,
		CorrelationID: msg.CorrelationId,
		MessageID:     msg.MessageId,
		RoutingKey:    msg.RoutingKey,
		ReceivedAt:    time.Now(),
	}

	// Parse notification payload (generic map for now)
	var payload map[string]interface{}
	if err := json.Unmarshal(msg.Body, &payload); err != nil {
		return nil, fmt.Errorf("failed to parse notification payload: %w", err)
	}

	return &NotificationMessage{
		Payload:       payload,
		MessageConfig: messageConfig,
		EventType:     "notification",
	}, nil
}

// worker processes messages from the work queue
func (c *NotificationConsumer) worker(ctx context.Context, workerID int) {
	// Add panic recovery to prevent worker crashes from taking down the entire service
	defer func() {
		if r := recover(); r != nil {
			c.logger.WithFields(ctx, map[string]interface{}{
				"worker_id": workerID,
				"panic":     fmt.Sprintf("%v", r),
			}).Error("Notification worker recovered from panic")
		}
	}()

	c.logger.WithFields(ctx, map[string]interface{}{
		"worker_id": workerID,
		"queue":     c.queueConfig.QueueName,
	}).Info("Notification worker started")

	for {
		select {
		case <-c.stopChan:
			c.logger.WithFields(ctx, map[string]interface{}{
				"worker_id": workerID,
			}).Info("Worker stopping")
			return
		case notificationMsg, ok := <-c.workQueue:
			if !ok {
				c.logger.WithFields(ctx, map[string]interface{}{
					"worker_id": workerID,
				}).Info("Work queue closed, worker stopping")
				return
			}

			// Create fresh context with message metadata
			workCtx := clients.WithValue(ctx, "worker_id", fmt.Sprintf("notification-worker-%d", workerID))
			workCtx = c.enrichContext(workCtx, notificationMsg)

			c.logger.WithFields(workCtx, map[string]interface{}{
				"event_type":  notificationMsg.EventType,
				"routing_key": notificationMsg.MessageConfig.RoutingKey,
			}).Debug("Worker received notification message")

			// Process the notification with panic recovery
			func() {
				defer func() {
					if r := recover(); r != nil {
						settleDelivery(notificationMsg.Delivery, errPermanent)
						c.logger.WithFields(workCtx, map[string]interface{}{
							"panic":       fmt.Sprintf("%v", r),
							"event_type":  notificationMsg.EventType,
							"routing_key": notificationMsg.MessageConfig.RoutingKey,
						}).Error("Recovered from panic during notification processing")
					}
				}()

				err := c.processNotification(workCtx, notificationMsg)
				settleDelivery(notificationMsg.Delivery, err)
				if err != nil {
					c.logger.WithError(workCtx, err).Error("Failed to process notification")
				} else {
					c.logger.Info(workCtx, "Notification processed successfully")
				}
			}()
		}
	}
}

// processNotification handles the notification message
func (c *NotificationConsumer) processNotification(ctx context.Context, msg *NotificationMessage) error {
	// The payload can carry secrets such as acceptance_token; never log it whole.
	c.logger.Info(ctx, "Processing notification")

	// Parse the payload into NotificationPayload struct
	payloadBytes, err := json.Marshal(msg.Payload)
	if err != nil {
		return fmt.Errorf("failed to marshal payload: %w", err)
	}

	var notification NotificationPayload
	if err := json.Unmarshal(payloadBytes, &notification); err != nil {
		return fmt.Errorf("%w: failed to unmarshal notification payload: %v", errPermanent, err)
	}

	c.logger.WithFields(ctx, map[string]interface{}{
		"type":            notification.Type,
		"notification_id": notification.NotificationID,
		"recipient_count": len(notification.RecipientIDs),
	}).Info("Parsed notification payload")

	// Switch case based on notification type; capture result so we can persist a record
	var handleErr error
	switch notification.Type {
	case NotificationTypeInvite:
		handleErr = c.handler.HandleInvite(ctx, &notification)
	case NotificationTypeInviteReminder:
		handleErr = c.handler.HandleInviteReminder(ctx, &notification, false)
	case NotificationTypeInviteFinal:
		handleErr = c.handler.HandleInviteReminder(ctx, &notification, true)
	case NotificationTypeScheduler:
		handleErr = c.handler.HandleScheduler(ctx, &notification)
	case NotificationTypeJob:
		handleErr = c.handler.HandleJob(ctx, &notification)
	case NotificationTypeAccessGranted:
		handleErr = c.handler.HandleAccessGranted(ctx, &notification)
	case NotificationTypeCreditsWarning, NotificationTypeCreditsLow, NotificationTypeCreditsExhausted, NotificationTypeTableLimitReached:
		// Acknowledge stale messages without delivering or persisting them.
		return nil
	case NotificationTypeIntegrationDisconnect, NotificationTypeIntegrationReminder:
		handleErr = c.handler.HandleIntegrationDisconnected(ctx, &notification)
	case NotificationTypeOwnershipTransferred:
		handleErr = c.handler.HandleOwnershipTransferred(ctx, &notification)
	case NotificationTypeMemberJoined:
		handleErr = c.handler.HandleMemberJoined(ctx, &notification)
	case "table_alert_triggered":
		handleErr = c.handler.HandleTableAlert(ctx, &notification)
	default:
		handleErr = fmt.Errorf("%w: unknown notification type: %s", errPermanent, notification.Type)
	}

	// Persist a Notification record regardless of success or failure (best-effort, non-blocking)
	c.handler.PersistNotification(ctx, &notification, handleErr)

	return handleErr
}

// enrichContext adds message metadata to context
func (c *NotificationConsumer) enrichContext(ctx context.Context, msg *NotificationMessage) context.Context {
	if msg.MessageConfig.MessageID != "" {
		ctx = clients.WithValue(ctx, clients.RequestIDKey, msg.MessageConfig.MessageID)
	}
	if msg.MessageConfig.CorrelationID != "" {
		ctx = clients.WithValue(ctx, clients.CorrelationIDKey, msg.MessageConfig.CorrelationID)
	}
	ctx = clients.WithValue(ctx, "event_type", msg.EventType)
	ctx = clients.WithValue(ctx, "routing_key", msg.MessageConfig.RoutingKey)
	return ctx
}

// Stop gracefully stops the consumer
func (c *NotificationConsumer) Stop(ctx context.Context) error {
	c.logger.Info(ctx, "Stopping notification consumer")
	// workQueue is left open so a dispatcher still sending cannot panic; the broker requeues unacked deliveries.
	close(c.stopChan)
	return nil
}
