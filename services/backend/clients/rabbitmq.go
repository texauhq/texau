package clients

import (
	"context"
	"fmt"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

type RabbitMQClient struct {
	Connection *amqp.Connection
	Channel    *amqp.Channel
	Config     *entities.Config
	Logger     *Logger
	mu         sync.RWMutex
	connected  bool
	reconnWait chan struct{} // non-nil while a reconnect loop is running; closed on completion
	stopChan   chan struct{}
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

	// Declare the queue (idempotent operation)
	// This creates the queue if it doesn't exist, or verifies it exists with the same parameters
	_, err = ch.QueueDeclare(
		r.Config.RabbitMQQueue,
		true,  // durable
		false, // auto-delete
		false, // exclusive
		false, // no-wait
		nil,   // args
	)
	if err != nil {
		// If QueueDeclare fails due to parameter mismatch (PRECONDITION_FAILED),
		// fall back to passive mode to at least verify the queue exists
		r.Logger.WithFields(context.Background(), map[string]interface{}{
			"queue": r.Config.RabbitMQQueue,
			"error": err.Error(),
		}).Warn("QueueDeclare failed, trying passive mode")
		_, passiveErr := ch.QueueDeclarePassive(
			r.Config.RabbitMQQueue,
			true,  // durable
			false, // auto-delete
			false, // exclusive
			false, // no-wait
			nil,   // args
		)
		if passiveErr != nil {
			_ = ch.Close()
			_ = conn.Close()
			r.Logger.WithFields(context.Background(), map[string]interface{}{
				"queue": r.Config.RabbitMQQueue,
				"error": passiveErr.Error(),
			}).Error("Failed to verify RabbitMQ queue exists")
			return fmt.Errorf("queue declare error: %w (passive check also failed: %w)", err, passiveErr)
		}
		r.Logger.Warn(context.Background(), "Queue exists with different parameters, proceeding with passive verification")
	}

	r.Connection = conn
	r.Channel = ch
	r.connected = true

	r.Logger.Info(context.Background(), "Successfully connected to RabbitMQ")

	return nil
}

// Close gracefully shuts down the RabbitMQ connection and channel
func (r *RabbitMQClient) Close() error {
	close(r.stopChan)

	r.mu.Lock()
	defer r.mu.Unlock()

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
	return r.PublishToQueue(ctx, r.Config.RabbitMQQueue, body)
}

// PublishToQueue publishes a message directly to a queue
func (r *RabbitMQClient) PublishToQueue(ctx context.Context, queue string, body []byte) error {
	r.mu.RLock()
	ch := r.Channel
	r.mu.RUnlock()

	if ch == nil {
		return fmt.Errorf("channel is nil")
	}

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

// PublishToExchange publishes a message to an exchange with a routing key
func (r *RabbitMQClient) PublishToExchange(ctx context.Context, exchange, routingKey string, body []byte) error {
	r.mu.RLock()
	ch := r.Channel
	r.mu.RUnlock()

	if ch == nil {
		return fmt.Errorf("channel is nil")
	}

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
		return fmt.Errorf("publish to exchange error: %w", err)
	}

	return nil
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

	// Try to verify the queue exists as a health check
	_, err := ch.QueueDeclarePassive(
		r.Config.RabbitMQQueue,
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

// Reconnect blocks until the RabbitMQ connection is re-established, the
// context is cancelled, or the client is stopped. If a reconnect attempt is
// already in progress (started by another goroutine), this call waits for that
// attempt to finish rather than returning immediately. Safe to call
// concurrently from multiple consumers.
func (r *RabbitMQClient) Reconnect(ctx context.Context) {
	r.reconnect(ctx)
}

// GetChannel safely retrieves the current channel with read lock
func (r *RabbitMQClient) GetChannel() *amqp.Channel {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.Channel
}

// OpenChannel safely opens a new AMQP channel from the current connection.
// Callers that manage their own channels (e.g. fanout consumers) should use
// this instead of accessing the Connection field directly to avoid data races
// with concurrent reconnects.
func (r *RabbitMQClient) OpenChannel() (*amqp.Channel, error) {
	r.mu.RLock()
	conn := r.Connection
	r.mu.RUnlock()

	if conn == nil || conn.IsClosed() {
		return nil, fmt.Errorf("RabbitMQ connection is nil or closed")
	}
	ch, err := conn.Channel()
	if err != nil {
		return nil, fmt.Errorf("failed to open channel: %w", err)
	}
	return ch, nil
}

// ExchangeDeclare safely declares an exchange with synchronization
func (r *RabbitMQClient) ExchangeDeclare(name, kind string, durable, autoDelete, internal, noWait bool, args amqp.Table) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.Channel == nil {
		return fmt.Errorf("channel is nil")
	}

	return r.Channel.ExchangeDeclare(name, kind, durable, autoDelete, internal, noWait, args)
}

// QueueDeclare safely declares a queue with synchronization
func (r *RabbitMQClient) QueueDeclare(name string, durable, autoDelete, exclusive, noWait bool, args amqp.Table) (amqp.Queue, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.Channel == nil {
		return amqp.Queue{}, fmt.Errorf("channel is nil")
	}

	return r.Channel.QueueDeclare(name, durable, autoDelete, exclusive, noWait, args)
}

// QueueBind safely binds a queue to an exchange with synchronization
func (r *RabbitMQClient) QueueBind(name, key, exchange string, noWait bool, args amqp.Table) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.Channel == nil {
		return fmt.Errorf("channel is nil")
	}

	return r.Channel.QueueBind(name, key, exchange, noWait, args)
}

// Qos safely sets QoS with synchronization
func (r *RabbitMQClient) Qos(prefetchCount, prefetchSize int, global bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.Channel == nil {
		return fmt.Errorf("channel is nil")
	}

	return r.Channel.Qos(prefetchCount, prefetchSize, global)
}

// ConsumeFromQueue provides a message channel with automatic reconnection for a specific queue
func (r *RabbitMQClient) ConsumeFromQueue(ctx context.Context, queueName string) <-chan amqp.Delivery {
	outputChan := make(chan amqp.Delivery)

	go func() {
		defer close(outputChan)

		for {
			select {
			case <-ctx.Done():
				r.Logger.WithFields(context.Background(), map[string]interface{}{
					"queue": queueName,
				}).Info("Context cancelled, stopping consumer")
				return
			case <-r.stopChan:
				r.Logger.WithFields(context.Background(), map[string]interface{}{
					"queue": queueName,
				}).Info("Stop signal received, stopping consumer")
				return
			default:
			}

			// Start consuming
			r.mu.Lock()
			ch := r.Channel
			if ch == nil {
				r.mu.Unlock()
				r.Logger.WithFields(context.Background(), map[string]interface{}{
					"queue": queueName,
				}).Warn("Channel is nil, attempting reconnection...")
				r.reconnect(ctx)
				continue
			}

			msgs, err := ch.Consume(
				queueName, // queue
				"",        // consumer tag
				false,     // auto-ack
				false,     // exclusive
				false,     // no-local
				false,     // no-wait
				nil,       // args
			)
			r.mu.Unlock()

			if err != nil {
				r.Logger.WithError(context.Background(), err).WithFields(map[string]interface{}{
					"queue": queueName,
				}).Error("Failed to start consuming, retrying...")
				r.reconnect(ctx)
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

			// Channel closed, attempt reconnection
			r.Logger.WithFields(context.Background(), map[string]interface{}{
				"queue": queueName,
			}).Warn("Message channel closed, attempting to reconnect...")
			r.reconnect(ctx)
		}
	}()

	return outputChan
}

// reconnect attempts to reconnect with exponential backoff.
// If another goroutine is already reconnecting, this call blocks on that
// goroutine's completion channel rather than returning immediately, so that
// callers always observe a settled state when reconnect returns.
func (r *RabbitMQClient) reconnect(ctx context.Context) {
	r.mu.Lock()
	if !r.connected {
		// A reconnect is already in progress. Wait for it to finish so the
		// caller blocks until the connection is actually available (or until
		// the context/stop signal fires).
		wait := r.reconnWait
		r.mu.Unlock()
		if wait != nil {
			select {
			case <-wait:
			case <-ctx.Done():
			case <-r.stopChan:
			}
		}
		return
	}
	r.connected = false

	// Create the wait channel before releasing the lock so that any goroutine
	// that calls reconnect() concurrently will see a non-nil reconnWait.
	wait := make(chan struct{})
	r.reconnWait = wait

	// Nil out the shared pointers under the lock so concurrent readers
	// immediately observe nil. The actual Close() calls happen after the lock
	// is released to avoid blocking other goroutines during network I/O.
	oldCh := r.Channel
	oldConn := r.Connection
	r.Channel = nil
	r.Connection = nil
	r.mu.Unlock()

	// Unblock all concurrent waiters on every exit path (success, ctx cancel,
	// stop signal) and clear the field so future reconnects start fresh.
	defer func() {
		r.mu.Lock()
		r.reconnWait = nil
		r.mu.Unlock()
		close(wait)
	}()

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
				r.mu.Lock()
				r.connected = true
				r.mu.Unlock()
				return
			}

			r.Logger.WithError(context.Background(), err).WithFields(map[string]interface{}{
				"attempt": attempt,
			}).Warn("Reconnection attempt failed")

			// Exponential backoff with max limit
			backoff *= 2
			if backoff > maxBackoff {
				backoff = maxBackoff
			}
			attempt++
		}
	}
}
