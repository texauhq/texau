package clients

import (
	"context"
	"fmt"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// consumerPrefetch caps unacknowledged deliveries per consumer.
const consumerPrefetch = 100

type RabbitMQClient struct {
	Connection   *amqp.Connection
	Channel      *amqp.Channel
	Config       *entities.Config
	Logger       *Logger
	mu           sync.RWMutex
	publishMu    sync.Mutex // serializes all PublishWithContext calls — AMQP channels are not concurrent-safe
	rpcMu        sync.Mutex // Consumer setup and health checks share one AMQP reply stream.
	connected    bool
	reconnecting chan struct{} // closed when the shared channel recovery ends
	stopChan     chan struct{}
}

// NewRabbitMQ initializes a new RabbitMQ client
func NewRabbitMQ(config *entities.Config, log *Logger) (*RabbitMQClient, error) {
	client := &RabbitMQClient{
		Config:   config,
		Logger:   log,
		stopChan: make(chan struct{}),
	}

	err := client.connect()
	if err != nil {
		return nil, err
	}

	return client, nil
}

// connect establishes connection and channel
func (r *RabbitMQClient) connect() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	select {
	case <-r.stopChan:
		return fmt.Errorf("RabbitMQ client stopped")
	default:
	}

	conn, err := amqp.Dial(r.Config.RabbitMQURL)
	if err != nil {
		r.Logger.WithFields(context.Background(), map[string]interface{}{
			"error": err.Error(),
		}).Error("Failed to connect to RabbitMQ")
		return fmt.Errorf("dial error: %w", err)
	}

	ch, err := conn.Channel()
	if err != nil {
		_ = conn.Close()
		r.Logger.WithFields(context.Background(), map[string]interface{}{
			"error": err.Error(),
		}).Error("Failed to open RabbitMQ channel")
		return fmt.Errorf("channel error: %w", err)
	}

	// Declare the DLX exchange (idempotent)
	err = ch.ExchangeDeclare(
		"dlx",   // dead letter exchange name
		"topic", // exchange type
		true,    // durable
		false,   // auto-delete
		false,   // internal
		false,   // no-wait
		nil,     // args
	)
	if err != nil {
		_ = ch.Close()
		_ = conn.Close()
		r.Logger.WithFields(context.Background(), map[string]interface{}{
			"exchange": "dlx",
			"error":    err.Error(),
		}).Error("Failed to declare DLX exchange")
		return fmt.Errorf("dlx exchange declare error: %w", err)
	}

	// Declare the main exchange (idempotent)
	err = ch.ExchangeDeclare(
		"texau.events", // exchange name
		"topic",        // exchange type
		true,           // durable
		false,          // auto-delete
		false,          // internal
		false,          // no-wait
		nil,            // args
	)
	if err != nil {
		_ = ch.Close()
		_ = conn.Close()
		r.Logger.WithFields(context.Background(), map[string]interface{}{
			"exchange": "texau.events",
			"error":    err.Error(),
		}).Error("Failed to declare exchange")
		return fmt.Errorf("exchange declare error: %w", err)
	}

	// Declare the queue with DLX configuration (matching backend setup)
	queueArgs := amqp.Table{
		"x-dead-letter-exchange": "dlx",
	}
	_, err = ch.QueueDeclare(
		r.Config.RabbitMQWorkflowQueue,
		true,      // durable
		false,     // auto-delete
		false,     // exclusive
		false,     // no-wait
		queueArgs, // args with DLX
	)
	if err != nil {
		_ = ch.Close()
		_ = conn.Close()
		r.Logger.WithFields(context.Background(), map[string]interface{}{
			"queue": r.Config.RabbitMQWorkflowQueue,
			"error": err.Error(),
		}).Error("Failed to declare queue")
		return fmt.Errorf("queue declare error: %w", err)
	}

	// Bind the queue to the exchange with the routing key
	err = ch.QueueBind(
		r.Config.RabbitMQWorkflowQueue, // queue name
		"table.run",                    // routing key
		"texau.events",                 // exchange name
		false,                          // no-wait
		nil,                            // args
	)
	if err != nil {
		_ = ch.Close()
		_ = conn.Close()
		r.Logger.WithFields(context.Background(), map[string]interface{}{
			"queue":       r.Config.RabbitMQWorkflowQueue,
			"exchange":    "texau.events",
			"routing_key": "table.run",
			"error":       err.Error(),
		}).Error("Failed to bind queue to exchange")
		return fmt.Errorf("queue bind error: %w", err)
	}

	r.Logger.WithFields(context.Background(), map[string]interface{}{
		"queue":       r.Config.RabbitMQWorkflowQueue,
		"exchange":    "texau.events",
		"routing_key": "table.run",
	}).Info("Queue bound to exchange successfully")

	// Declare and bind a dedicated priority queue for Enterprise / priority workflow runs.
	priorityQueueName := r.Config.RabbitMQWorkflowQueue + ".priority"
	if _, pErr := ch.QueueDeclare(priorityQueueName, true, false, false, false, queueArgs); pErr != nil {
		_ = ch.Close()
		_ = conn.Close()
		return fmt.Errorf("priority queue declare error: %w", pErr)
	}
	if bErr := ch.QueueBind(priorityQueueName, "table.run.priority", "texau.events", false, nil); bErr != nil {
		_ = ch.Close()
		_ = conn.Close()
		return fmt.Errorf("priority queue bind error: %w", bErr)
	}

	// Declare the table data fanout exchange for SSE broadcasts (idempotent)
	err = ch.ExchangeDeclare(
		"texau.table.data", // exchange name
		"fanout",           // type - fanout broadcasts to all bound queues
		true,               // durable
		false,              // auto-delete
		false,              // internal
		false,              // no-wait
		nil,                // args
	)
	if err != nil {
		_ = ch.Close()
		_ = conn.Close()
		r.Logger.WithFields(context.Background(), map[string]interface{}{
			"exchange": "texau.table.data",
			"error":    err.Error(),
		}).Error("Failed to declare table data exchange")
		return fmt.Errorf("table data exchange declare error: %w", err)
	}

	r.Connection = conn
	r.Channel = ch
	r.connected = true

	r.Logger.Info(context.Background(), "Successfully connected to RabbitMQ")

	return nil
}

// Close gracefully shuts down the RabbitMQ connection and channel
func (r *RabbitMQClient) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	select {
	case <-r.stopChan:
		return nil
	default:
		close(r.stopChan)
	}

	r.connected = false

	if r.Channel != nil {
		if err := r.Channel.Close(); err != nil {
			r.Logger.WithFields(context.Background(), map[string]interface{}{
				"error": err.Error(),
			}).Error("Failed to close channel")
		}
	}
	if r.Connection != nil {
		if err := r.Connection.Close(); err != nil {
			r.Logger.WithFields(context.Background(), map[string]interface{}{
				"error": err.Error(),
			}).Error("Failed to close connection")
			return err
		}
	}
	return nil
}

// Publish publishes a message to the queue (default behavior)
func (r *RabbitMQClient) Publish(ctx context.Context, body []byte) error {
	return r.PublishToQueue(ctx, r.Config.RabbitMQWorkflowQueue, body)
}

// PublishToQueue publishes a message directly to a queue
func (r *RabbitMQClient) PublishToQueue(ctx context.Context, queue string, body []byte) error {
	r.mu.RLock()
	ch := r.Channel
	r.mu.RUnlock()

	if ch == nil {
		return fmt.Errorf("channel is nil")
	}

	r.publishMu.Lock()
	defer r.publishMu.Unlock()

	err := ch.PublishWithContext(
		ctx,
		"",    // exchange (empty for default)
		queue, // routing key (queue name)
		false, // mandatory
		false, // immediate
		amqp.Publishing{
			DeliveryMode: amqp.Persistent,
			ContentType:  "application/json",
			Body:         body,
			Timestamp:    time.Now(),
		},
	)
	if err != nil {
		return fmt.Errorf("publish error: %w", err)
	}

	return nil
}

// PublishWithRoutingKey publishes a message to a named exchange with a specific routing key.
// Used for topic exchanges (e.g. texau.events) where routing key determines which queues receive the message.
func (r *RabbitMQClient) PublishWithRoutingKey(ctx context.Context, exchange, routingKey string, body []byte) error {
	r.mu.RLock()
	ch := r.Channel
	r.mu.RUnlock()

	if ch == nil {
		return fmt.Errorf("channel is nil")
	}

	r.publishMu.Lock()
	defer r.publishMu.Unlock()

	err := ch.PublishWithContext(
		ctx,
		exchange,   // exchange
		routingKey, // routing key
		false,      // mandatory
		false,      // immediate
		amqp.Publishing{
			DeliveryMode: amqp.Persistent,
			ContentType:  "application/json",
			Body:         body,
			Timestamp:    time.Now(),
		},
	)
	if err != nil {
		return fmt.Errorf("publish with routing key error: %w", err)
	}

	return nil
}

// PublishToExchange publishes a message to a named exchange (e.g. fanout for SSE broadcasts)
func (r *RabbitMQClient) PublishToExchange(ctx context.Context, exchange string, body []byte) error {
	r.mu.RLock()
	ch := r.Channel
	r.mu.RUnlock()

	if ch == nil {
		return fmt.Errorf("channel is nil")
	}

	r.publishMu.Lock()
	defer r.publishMu.Unlock()

	err := ch.PublishWithContext(
		ctx,
		exchange, // exchange
		"",       // routing key (ignored for fanout)
		false,    // mandatory
		false,    // immediate
		amqp.Publishing{
			DeliveryMode: amqp.Transient,
			ContentType:  "application/json",
			Body:         body,
			Timestamp:    time.Now(),
		},
	)
	if err != nil {
		return fmt.Errorf("publish to exchange error: %w", err)
	}

	return nil
}

// Consume starts consuming messages from the configured queue
func (r *RabbitMQClient) Consume() (<-chan amqp.Delivery, error) {
	return r.ConsumeQueue(r.Config.RabbitMQWorkflowQueue)
}

// ConsumeQueue starts consuming messages from a named queue.
func (r *RabbitMQClient) ConsumeQueue(queueName string) (<-chan amqp.Delivery, error) {
	return r.consumeOn(context.Background(), r.consumerChannel(), queueName)
}

func (r *RabbitMQClient) consumerChannel() *amqp.Channel {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.Channel
}

func (r *RabbitMQClient) consumeOn(ctx context.Context, ch *amqp.Channel, queueName string) (<-chan amqp.Delivery, error) {
	if ch == nil {
		return nil, fmt.Errorf("channel is nil")
	}

	r.rpcMu.Lock()
	defer r.rpcMu.Unlock()

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// Without a prefetch limit the broker pushes the whole backlog into this pod's memory.
	if err := ch.Qos(consumerPrefetch, 0, false); err != nil {
		return nil, fmt.Errorf("set prefetch: %w", err)
	}

	msgs, err := ch.ConsumeWithContext(
		ctx,
		queueName,
		"",    // consumer tag
		false, // auto-ack
		false, // exclusive
		false, // no-local
		false, // no-wait
		nil,   // args
	)
	if err != nil {
		r.Logger.WithFields(context.Background(), map[string]interface{}{
			"queue": queueName,
			"error": err.Error(),
		}).Error("Failed to register consumer")
		return nil, fmt.Errorf("consume error: %w", err)
	}
	return msgs, nil
}

// ConsumeWithReconnect returns a channel that automatically handles reconnections for the primary workflow queue.
func (r *RabbitMQClient) ConsumeWithReconnect(ctx context.Context) <-chan amqp.Delivery {
	return r.ConsumeWithReconnectQueue(ctx, r.Config.RabbitMQWorkflowQueue)
}

// ConsumeWithReconnectQueue returns a channel that automatically handles reconnections for queueName.
func (r *RabbitMQClient) ConsumeWithReconnectQueue(ctx context.Context, queueName string) <-chan amqp.Delivery {
	outputChan := make(chan amqp.Delivery)

	go func() {
		defer close(outputChan)

		for {
			select {
			case <-ctx.Done():
				r.Logger.Info(context.Background(), "Context cancelled, stopping consumer")
				return
			case <-r.stopChan:
				r.Logger.Info(context.Background(), "Stop signal received, stopping consumer")
				return
			default:
			}

			ch := r.consumerChannel()
			msgs, err := r.consumeOn(ctx, ch, queueName)
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				r.Logger.WithFields(context.Background(), map[string]interface{}{
					"queue": queueName,
					"error": err.Error(),
				}).Error("Failed to start consuming, retrying...")
				r.reconnect(ctx, ch)
				continue
			}

			r.Logger.WithFields(context.Background(), map[string]interface{}{
				"queue": queueName,
			}).Info("Successfully started consuming messages")

			// Forward messages until channel closes
			for msg := range msgs {
				select {
				case <-ctx.Done():
					return
				case <-r.stopChan:
					return
				case outputChan <- msg:
				}
			}

			// Cancelling one subscription must not interrupt the other queue.
			if ctx.Err() != nil {
				return
			}
			r.Logger.Warn(context.Background(), "Message channel closed, attempting to reconnect...")
			r.reconnect(ctx, ch)
		}
	}()

	return outputChan
}

// reconnect attempts to reconnect with exponential backoff
func (r *RabbitMQClient) reconnect(ctx context.Context, failed *amqp.Channel) {
	r.mu.Lock()
	// Both consumers share a channel. Wait for its owner instead of retrying on nil.
	if pending := r.reconnecting; pending != nil {
		r.mu.Unlock()
		select {
		case <-pending:
		case <-ctx.Done():
		case <-r.stopChan:
		}
		return
	}
	// A late failure from the old channel must not close its replacement.
	if r.Channel != failed {
		r.mu.Unlock()
		return
	}
	r.reconnecting = make(chan struct{})
	defer func() {
		r.mu.Lock()
		close(r.reconnecting)
		r.reconnecting = nil
		r.mu.Unlock()
	}()
	r.connected = false
	// Nil out the shared pointers while holding the lock so concurrent readers
	// (PublishToQueue, Consume, …) immediately observe nil and won't use the
	// stale objects. Close() calls are deferred until after the lock is
	// released to avoid blocking readers during potentially slow network I/O.
	oldCh := r.Channel
	oldConn := r.Connection
	r.Channel = nil
	r.Connection = nil
	r.mu.Unlock()

	if oldCh != nil {
		_ = oldCh.Close()
	}
	if oldConn != nil {
		_ = oldConn.Close()
	}

	backoff := time.Second
	maxBackoff := 30 * time.Second
	attempt := 1

	for {
		select {
		case <-ctx.Done():
			r.Logger.Info(context.Background(), "Context cancelled during reconnection")
			return
		case <-r.stopChan:
			r.Logger.Info(context.Background(), "Stop signal received during reconnection")
			return
		case <-time.After(backoff):
			r.Logger.WithFields(context.Background(), map[string]interface{}{
				"attempt": attempt,
				"backoff": backoff.String(),
			}).Info("Attempting to reconnect to RabbitMQ...")

			err := r.connect()
			if err == nil {
				r.Logger.Info(context.Background(), "Successfully reconnected to RabbitMQ")
				return
			}

			r.Logger.WithFields(context.Background(), map[string]interface{}{
				"attempt": attempt,
				"error":   err.Error(),
			}).Error("Reconnection attempt failed")

			// Exponential backoff
			backoff *= 2
			if backoff > maxBackoff {
				backoff = maxBackoff
			}
			attempt++
		}
	}
}

// IsConnected returns the current connection status
func (r *RabbitMQClient) IsConnected() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.connected && r.Connection != nil && !r.Connection.IsClosed()
}

// HealthCheck performs a health check on the RabbitMQ connection
func (r *RabbitMQClient) HealthCheck(ctx context.Context) error {
	r.mu.RLock()
	conn := r.Connection
	ch := r.Channel
	connected := r.connected
	r.mu.RUnlock()

	if !connected {
		return fmt.Errorf("not connected to RabbitMQ")
	}

	if conn == nil || conn.IsClosed() {
		return fmt.Errorf("connection is closed")
	}

	if ch == nil {
		return fmt.Errorf("channel is nil")
	}

	r.rpcMu.Lock()
	defer r.rpcMu.Unlock()

	// Verify the queue exists as a health check (using passive mode for health checks is fine)
	// Passive mode is appropriate here since we only want to check, not create during health check
	_, err := ch.QueueDeclarePassive(
		r.Config.RabbitMQWorkflowQueue,
		true,  // durable
		false, // auto-delete
		false, // exclusive
		false, // no-wait
		nil,   // args
	)
	if err != nil {
		return fmt.Errorf("queue health check failed: %w", err)
	}

	return nil
}
