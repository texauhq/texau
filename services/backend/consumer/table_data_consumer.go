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
	"github.com/texauhq/texau-v3-workflows/services/backend/sse"
)

// TableDataConsumer handles table data update messages from RabbitMQ
// It forwards events to the SSE manager for broadcasting to connected clients
type TableDataConsumer struct {
	rabbitMQ *clients.RabbitMQClient
	logger   *clients.Logger
	manager  *sse.SSEManager
	repo     data.RepositoryManager
	progress *jobProgress
	stopChan chan struct{}
	channel  *amqp.Channel
}

// NewTableDataConsumer creates a new table data consumer
func NewTableDataConsumer(
	rabbitMQ *clients.RabbitMQClient,
	logger *clients.Logger,
	manager *sse.SSEManager,
	repo data.RepositoryManager,
) *TableDataConsumer {
	return &TableDataConsumer{
		rabbitMQ: rabbitMQ,
		logger:   logger,
		manager:  manager,
		repo:     repo,
		progress: newJobProgress(repo, manager, logger),
		stopChan: make(chan struct{}),
	}
}

// setupConsumerChannel declares the fanout exchange, creates a fresh exclusive
// auto-delete queue (new name on each call), binds it, sets QoS, and starts
// consuming. Called at startup and again on each reconnect.
func (c *TableDataConsumer) setupConsumerChannel(ctx context.Context) (<-chan amqp.Delivery, error) {
	ch, err := c.rabbitMQ.OpenChannel()
	if err != nil {
		return nil, err
	}

	if err = ch.ExchangeDeclare(events.ExchangeTableData, "fanout", true, false, false, false, nil); err != nil {
		_ = ch.Close()
		return nil, fmt.Errorf("failed to declare exchange: %w", err)
	}

	// Empty name → RabbitMQ assigns a unique name. Exclusive + auto-delete so
	// the queue disappears when the connection drops (expected for SSE fanout).
	queue, err := ch.QueueDeclare("", false, true, true, false, nil)
	if err != nil {
		_ = ch.Close()
		return nil, fmt.Errorf("failed to declare queue: %w", err)
	}

	if err = ch.QueueBind(queue.Name, "", events.ExchangeTableData, false, nil); err != nil {
		_ = ch.Close()
		return nil, fmt.Errorf("failed to bind queue: %w", err)
	}

	if err = ch.Qos(10, 0, false); err != nil {
		_ = ch.Close()
		return nil, fmt.Errorf("failed to set QoS: %w", err)
	}

	msgs, err := ch.Consume(queue.Name, "", true, false, false, false, nil) // auto-ack
	if err != nil {
		_ = ch.Close()
		return nil, fmt.Errorf("failed to start consuming: %w", err)
	}

	if c.channel != nil {
		_ = c.channel.Close()
	}
	c.channel = ch

	c.logger.WithFields(ctx, map[string]interface{}{
		"queue":    queue.Name,
		"exchange": events.ExchangeTableData,
	}).Info("Table data consumer channel ready")

	return msgs, nil
}

// Start begins consuming messages from the table data queue.
// The goroutine automatically reconnects when the AMQP channel is closed.
func (c *TableDataConsumer) Start(ctx context.Context) error {
	c.logger.Info(ctx, "Starting table data consumer")

	msgs, err := c.setupConsumerChannel(ctx)
	if err != nil {
		return err
	}

	go c.processMessages(context.Background(), msgs)
	return nil
}

// processMessages handles incoming messages with automatic reconnection.
func (c *TableDataConsumer) processMessages(ctx context.Context, initialMsgs <-chan amqp.Delivery) {
	defer func() {
		if r := recover(); r != nil {
			c.logger.WithFields(ctx, map[string]interface{}{
				"panic": fmt.Sprintf("%v", r),
			}).Error("Table data processor recovered from panic")
		}
	}()

	c.logger.Info(ctx, "Table data message processor started")
	currentMsgs := initialMsgs

	for {
		select {
		case <-c.stopChan:
			c.logger.Info(ctx, "Table data consumer stopping")
			return
		case <-ctx.Done():
			c.logger.Info(ctx, "Table data consumer stopping due to context cancellation")
			return
		case msg, ok := <-currentMsgs:
			if !ok {
				c.logger.Warn(ctx, "Table data consumer channel closed, reconnecting...")
				backoff := time.Second
				const maxBackoff = 30 * time.Second
			reconnectLoop:
				for {
					select {
					case <-c.stopChan:
						return
					default:
					}
					c.rabbitMQ.Reconnect(ctx)
					newMsgs, err := c.setupConsumerChannel(ctx)
					if err != nil {
						c.logger.WithError(ctx, err).WithFields(map[string]interface{}{
							"backoff": backoff.String(),
						}).Warn("Table data consumer reconnect failed, retrying...")
						select {
						case <-c.stopChan:
							return
						case <-time.After(backoff):
						}
						if backoff < maxBackoff {
							backoff *= 2
						}
						continue
					}
					c.logger.Info(ctx, "Table data consumer reconnected successfully")
					currentMsgs = newMsgs
					break reconnectLoop
				}
				continue
			}
			msgCtx := context.Background()
			if msg.MessageId != "" {
				msgCtx = clients.WithValue(msgCtx, clients.RequestIDKey, msg.MessageId)
			}
			c.handleMessage(msgCtx, msg)
		}
	}
}

// handleMessage processes a single message
func (c *TableDataConsumer) handleMessage(ctx context.Context, msg amqp.Delivery) {
	defer func() {
		if r := recover(); r != nil {
			c.logger.WithFields(ctx, map[string]interface{}{
				"panic": fmt.Sprintf("%v", r),
			}).Error("Table data handler recovered from panic")
		}
	}()

	// Parse the payload
	var payload events.TableDataEventPayload
	if err := json.Unmarshal(msg.Body, &payload); err != nil {
		c.logger.WithError(ctx, err).Error("Failed to unmarshal table data payload")
		return
	}

	c.logger.WithFields(ctx, map[string]interface{}{
		"event_type": payload.EventType,
		"table_id":   payload.TableID,
		"row_count":  len(payload.RowIDs),
	}).Info("Received table data update event")

	wsID := resolveTableWorkspaceID(ctx, c.repo, payload.TableID, payload.WorkspaceID)

	switch payload.EventType {
	case "job_status_updated":
		// Use a dedicated SSE named event ("execution_status") so the frontend can
		// listen with EventSource.addEventListener("execution_status", ...) separately
		// from row-data events.
		statusEvent := &sse.ExecutionStatusEvent{
			TableID:      payload.TableID,
			JobID:        payload.JobID,
			Status:       payload.Status,
			ErrorMessage: payload.ErrorMessage,
		}
		c.manager.BroadcastNamedWorkspace(payload.TableID, wsID, statusEvent.ToSSEFormat(), "execution_status")
		c.logger.WithFields(ctx, map[string]interface{}{
			"table_id":     payload.TableID,
			"job_id":       payload.JobID,
			"status":       payload.Status,
			"client_count": c.manager.GetClientCount(payload.TableID),
		}).Info("Job status update broadcast to SSE clients")
		c.progress.jobEnded(ctx, payload.TableID, payload.JobID, payload.Status, payload.ErrorMessage)

	default:
		// row_added, row_updated, row_deleted
		event := &sse.TableDataEvent{
			EventType: payload.EventType,
			TableID:   payload.TableID,
			RowIDs:    payload.RowIDs,
			Timestamp: payload.Timestamp,
			Rows:      payload.Rows,
			Cells:     payload.Cells,
		}
		c.manager.BroadcastWorkspace(payload.TableID, wsID, event)
		c.logger.WithFields(ctx, map[string]interface{}{
			"event_type":   payload.EventType,
			"table_id":     payload.TableID,
			"client_count": c.manager.GetClientCount(payload.TableID),
		}).Info("Table data update broadcast to SSE clients")
		c.progress.cellsChanged(payload.TableID)
	}
}

func resolveTableWorkspaceID(ctx context.Context, repo data.RepositoryManager, tableID, workspaceID string) string {
	if workspaceID != "" {
		return workspaceID
	}
	if repo == nil || tableID == "" {
		return ""
	}
	table, err := repo.GetTableByID(ctx, tableID, "")
	if err != nil || table == nil {
		return ""
	}
	return table.WorkspaceID
}

// Stop gracefully stops the consumer
func (c *TableDataConsumer) Stop(ctx context.Context) error {
	close(c.stopChan)
	// Close the dedicated channel
	if c.channel != nil {
		if err := c.channel.Close(); err != nil {
			c.logger.WithError(ctx, err).Error("Failed to close table data consumer channel")
			return err
		}
		c.logger.Info(ctx, "Table data consumer channel closed")
	}
	return nil
}
