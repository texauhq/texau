package rabbitmq

import (
	"context"
	"fmt"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/config"
	"github.com/texauhq/texau-v3-workflows/pkg/observability/logging"
)

// Client represents a RabbitMQ client with auto-reconnection
type Client struct {
	connection *amqp.Connection
	channel    *amqp.Channel
	config     *config.RabbitMQConfig
	logger     *logging.Logger
	mu         sync.RWMutex
	connected  bool
	stopChan   chan struct{}
}

// NewClient creates a new RabbitMQ client
func NewClient(cfg *config.RabbitMQConfig, log *logging.Logger) (*Client, error) {
	if log == nil {
		panic("logger is required for RabbitMQ client")
	}

	client := &Client{
		config:   cfg,
		logger:   log,
		stopChan: make(chan struct{}),
	}

	if err := client.connect(); err != nil {
		return nil, err
	}

	return client, nil
}

// connect establishes connection and channel
func (c *Client) connect() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	conn, err := amqp.Dial(c.config.URL)
	if err != nil {
		c.logger.WithError(context.Background(), err).Error("Failed to connect to RabbitMQ")
		return fmt.Errorf("dial error: %w", err)
	}

	ch, err := conn.Channel()
	if err != nil {
		_ = conn.Close()
		c.logger.WithError(context.Background(), err).Error("Failed to open RabbitMQ channel")
		return fmt.Errorf("channel error: %w", err)
	}

	// Declare the queue if specified (idempotent operation)
	// This creates the queue if it doesn't exist, or verifies it exists with the same parameters
	if c.config.Queue != "" {
		_, err = ch.QueueDeclare(
			c.config.Queue,
			c.config.Durable,
			c.config.AutoDelete,
			false, // exclusive
			false, // no-wait
			nil,   // args
		)
		if err != nil {
			// If QueueDeclare fails due to parameter mismatch (PRECONDITION_FAILED),
			// fall back to passive mode to at least verify the queue exists
			c.logger.WithError(context.Background(), err).Warn("QueueDeclare failed, trying passive mode")
			_, passiveErr := ch.QueueDeclarePassive(
				c.config.Queue,
				c.config.Durable,
				c.config.AutoDelete,
				false, // exclusive
				false, // no-wait
				nil,   // args
			)
			if passiveErr != nil {
				_ = ch.Close()
				_ = conn.Close()
				c.logger.WithError(context.Background(), passiveErr).Error("Failed to verify RabbitMQ queue exists")
				return fmt.Errorf("queue declare error: %w (passive check also failed: %w)", err, passiveErr)
			}
			c.logger.Warn(context.Background(), "Queue exists with different parameters, proceeding with passive verification")
		}
	}

	c.connection = conn
	c.channel = ch
	c.connected = true

	c.logger.Info(context.Background(), "Successfully connected to RabbitMQ")
	return nil
}

// Close gracefully shuts down the RabbitMQ connection and channel
func (c *Client) Close() error {
	close(c.stopChan)

	c.mu.Lock()
	defer c.mu.Unlock()

	c.connected = false

	if c.channel != nil {
		if err := c.channel.Close(); err != nil {
			c.logger.WithError(context.Background(), err).Error("Failed to close channel")
		}
	}
	if c.connection != nil {
		if err := c.connection.Close(); err != nil {
			c.logger.WithError(context.Background(), err).Error("Failed to close connection")
			return err
		}
	}
	return nil
}

// reconnect attempts to reconnect with exponential backoff
func (c *Client) reconnect(ctx context.Context) {
	// Check if context is already cancelled before starting reconnection
	select {
	case <-ctx.Done():
		c.logger.Info(context.Background(), "Context already cancelled, skipping reconnection")
		return
	default:
	}

	c.mu.Lock()
	if !c.connected {
		c.mu.Unlock()
		return // Already reconnecting
	}
	c.connected = false

	// Close existing connections
	if c.channel != nil {
		_ = c.channel.Close()
		c.channel = nil
	}
	if c.connection != nil {
		_ = c.connection.Close()
		c.connection = nil
	}
	c.mu.Unlock()

	backoff := c.config.ReconnectDelay
	maxBackoff := c.config.MaxReconnectTime
	attempt := 1

	for {
		select {
		case <-ctx.Done():
			c.logger.Info(context.Background(), "Context cancelled during reconnection")
			return
		case <-c.stopChan:
			c.logger.Info(context.Background(), "Stop signal received during reconnection")
			return
		case <-time.After(backoff):
			c.logger.WithFields(context.Background(), map[string]interface{}{
				"attempt": attempt,
				"backoff": backoff.String(),
			}).Info("Attempting to reconnect to RabbitMQ...")

			err := c.connect()
			if err == nil {
				c.logger.Info(context.Background(), "Successfully reconnected to RabbitMQ")
				c.mu.Lock()
				c.connected = true
				c.mu.Unlock()
				return
			}

			c.logger.WithError(context.Background(), err).WithFields(map[string]interface{}{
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
