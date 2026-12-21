package rabbitmq

import (
	"context"
	"fmt"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

// Publish publishes a message to the default queue
func (c *Client) Publish(ctx context.Context, body []byte) error {
	if c.config.Queue == "" {
		return fmt.Errorf("no default queue configured")
	}
	return c.PublishToQueue(ctx, c.config.Queue, body)
}

// PublishToQueue publishes a message directly to a queue
func (c *Client) PublishToQueue(ctx context.Context, queue string, body []byte) error {
	c.mu.RLock()
	ch := c.channel
	c.mu.RUnlock()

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
func (c *Client) PublishToExchange(ctx context.Context, exchange, routingKey string, body []byte) error {
	c.mu.RLock()
	ch := c.channel
	c.mu.RUnlock()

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
func (c *Client) IsConnected() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.connected && c.connection != nil && !c.connection.IsClosed()
}

// HealthCheck performs a health check on the RabbitMQ connection
func (c *Client) HealthCheck(ctx context.Context) error {
	c.mu.RLock()
	conn := c.connection
	ch := c.channel
	connected := c.connected
	c.mu.RUnlock()

	if !connected {
		return fmt.Errorf("not connected to RabbitMQ")
	}

	if conn == nil || conn.IsClosed() {
		return fmt.Errorf("connection is closed")
	}

	if ch == nil {
		return fmt.Errorf("channel is nil")
	}

	// Try to verify the queue exists as a health check (if configured)
	if c.config.Queue != "" {
		_, err := ch.QueueDeclarePassive(
			c.config.Queue,
			c.config.Durable,
			c.config.AutoDelete,
			false, // exclusive
			false, // no-wait
			nil,   // args
		)
		if err != nil {
			return fmt.Errorf("queue health check failed: %w", err)
		}
	}

	return nil
}

// GetChannel safely retrieves the current channel with read lock
func (c *Client) GetChannel() *amqp.Channel {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.channel
}

// ExchangeDeclare safely declares an exchange
func (c *Client) ExchangeDeclare(name, kind string, durable, autoDelete, internal, noWait bool, args amqp.Table) error {
	c.mu.RLock()
	ch := c.channel
	c.mu.RUnlock()

	if ch == nil {
		return fmt.Errorf("channel is nil")
	}

	return ch.ExchangeDeclare(name, kind, durable, autoDelete, internal, noWait, args)
}

// QueueDeclare safely declares a queue
func (c *Client) QueueDeclare(name string, durable, autoDelete, exclusive, noWait bool, args amqp.Table) (amqp.Queue, error) {
	c.mu.RLock()
	ch := c.channel
	c.mu.RUnlock()

	if ch == nil {
		return amqp.Queue{}, fmt.Errorf("channel is nil")
	}

	return ch.QueueDeclare(name, durable, autoDelete, exclusive, noWait, args)
}

// QueueBind safely binds a queue to an exchange
func (c *Client) QueueBind(name, key, exchange string, noWait bool, args amqp.Table) error {
	c.mu.RLock()
	ch := c.channel
	c.mu.RUnlock()

	if ch == nil {
		return fmt.Errorf("channel is nil")
	}

	return ch.QueueBind(name, key, exchange, noWait, args)
}

// Qos safely sets QoS
func (c *Client) Qos(prefetchCount, prefetchSize int, global bool) error {
	c.mu.RLock()
	ch := c.channel
	c.mu.RUnlock()

	if ch == nil {
		return fmt.Errorf("channel is nil")
	}

	return ch.Qos(prefetchCount, prefetchSize, global)
}

// Consume provides a message channel with automatic reconnection
func (c *Client) Consume(ctx context.Context, queueName string) <-chan amqp.Delivery {
	outputChan := make(chan amqp.Delivery)

	go func() {
		defer close(outputChan)

		for {
			select {
			case <-ctx.Done():
				c.logger.WithFields(context.Background(), map[string]interface{}{
					"queue": queueName,
				}).Info("Context cancelled, stopping consumer")
				return
			case <-c.stopChan:
				c.logger.WithFields(context.Background(), map[string]interface{}{
					"queue": queueName,
				}).Info("Stop signal received, stopping consumer")
				return
			default:
			}

			// Start consuming
			c.mu.RLock()
			ch := c.channel
			c.mu.RUnlock()

			if ch == nil {
				c.logger.WithFields(context.Background(), map[string]interface{}{
					"queue": queueName,
				}).Warn("Channel is nil, attempting reconnection...")
				if c.config.AutoReconnect {
					c.reconnect(ctx)
				}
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
			if err != nil {
				c.logger.WithError(context.Background(), err).WithFields(map[string]interface{}{
					"queue": queueName,
				}).Error("Failed to start consuming, retrying...")
				if c.config.AutoReconnect {
					c.reconnect(ctx)
				}
				continue
			}

			c.logger.WithFields(context.Background(), map[string]interface{}{
				"queue": queueName,
			}).Info("Successfully started consuming messages")

			// Forward messages until channel closes
			for msg := range msgs {
				select {
				case <-ctx.Done():
					return
				case <-c.stopChan:
					return
				case outputChan <- msg:
				}
			}

			// Channel closed, attempt reconnection if enabled
			if c.config.AutoReconnect {
				c.logger.WithFields(context.Background(), map[string]interface{}{
					"queue": queueName,
				}).Warn("Message channel closed, attempting to reconnect...")
				c.reconnect(ctx)
			} else {
				return
			}
		}
	}()

	return outputChan
}
