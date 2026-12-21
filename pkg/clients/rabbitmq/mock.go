package rabbitmq

import (
	"context"
	"sync"

	amqp "github.com/rabbitmq/amqp091-go"
)

// MockClient is a mock implementation of the RabbitMQ Client for testing
type MockClient struct {
	mu sync.RWMutex

	// Published messages are stored here for assertion
	PublishedMessages []PublishedMessage

	// Errors to return for specific methods
	PublishError           error
	PublishToQueueError    error
	PublishToExchangeError error
	ConsumeError           error
	QueueDeclareError      error
	ExchangeDeclareError   error

	// Control flags
	Connected bool
}

// PublishedMessage represents a message that was published through the mock
type PublishedMessage struct {
	Queue      string
	Exchange   string
	RoutingKey string
	Body       []byte
	Context    context.Context
}

// NewMockClient creates a new mock RabbitMQ client
func NewMockClient() *MockClient {
	return &MockClient{
		PublishedMessages: make([]PublishedMessage, 0),
		Connected:         true,
	}
}

// Publish publishes a message to the default queue
func (m *MockClient) Publish(ctx context.Context, body []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.PublishError != nil {
		return m.PublishError
	}

	m.PublishedMessages = append(m.PublishedMessages, PublishedMessage{
		Queue:   "default",
		Body:    body,
		Context: ctx,
	})

	return nil
}

// PublishToQueue publishes a message to a specific queue
func (m *MockClient) PublishToQueue(ctx context.Context, queue string, body []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.PublishToQueueError != nil {
		return m.PublishToQueueError
	}

	m.PublishedMessages = append(m.PublishedMessages, PublishedMessage{
		Queue:   queue,
		Body:    body,
		Context: ctx,
	})

	return nil
}

// PublishToExchange publishes a message to an exchange with a routing key
func (m *MockClient) PublishToExchange(ctx context.Context, exchange string, routingKey string, body []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.PublishToExchangeError != nil {
		return m.PublishToExchangeError
	}

	m.PublishedMessages = append(m.PublishedMessages, PublishedMessage{
		Exchange:   exchange,
		RoutingKey: routingKey,
		Body:       body,
		Context:    ctx,
	})

	return nil
}

// Consume consumes messages from a queue (mock returns empty channel)
func (m *MockClient) Consume(ctx context.Context, queue string, consumer string) (<-chan amqp.Delivery, error) {
	if m.ConsumeError != nil {
		return nil, m.ConsumeError
	}

	// Return a channel that will be closed when context is done
	ch := make(chan amqp.Delivery)
	go func() {
		<-ctx.Done()
		close(ch)
	}()

	return ch, nil
}

// QueueDeclare declares a queue
func (m *MockClient) QueueDeclare(name string, durable, autoDelete bool) error {
	if m.QueueDeclareError != nil {
		return m.QueueDeclareError
	}
	return nil
}

// ExchangeDeclare declares an exchange
func (m *MockClient) ExchangeDeclare(name, kind string, durable, autoDelete bool) error {
	if m.ExchangeDeclareError != nil {
		return m.ExchangeDeclareError
	}
	return nil
}

// QueueBind binds a queue to an exchange
func (m *MockClient) QueueBind(queue, routingKey, exchange string) error {
	return nil
}

// IsConnected returns whether the mock client is connected
func (m *MockClient) IsConnected() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.Connected
}

// Close closes the mock client
func (m *MockClient) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Connected = false
	return nil
}

// GetPublishedMessages returns all published messages (for assertions)
func (m *MockClient) GetPublishedMessages() []PublishedMessage {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.PublishedMessages
}

// ClearPublishedMessages clears the published messages list
func (m *MockClient) ClearPublishedMessages() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.PublishedMessages = make([]PublishedMessage, 0)
}

// SetPublishError sets the error to return from Publish
func (m *MockClient) SetPublishError(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.PublishError = err
}
