package consumer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/redis/go-redis/v9"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

const (
	// WebhookMaxRetries is the maximum number of retry attempts before dead-lettering.
	WebhookMaxRetries = 3
	// WebhookRetryHeader is the AMQP header tracking how many retries a delivery has undergone.
	WebhookRetryHeader = "x-retry-count"
	// webhookRetryBaseBackoff is the initial exponential backoff delay (1s, 2s, 4s).
	webhookRetryBaseBackoff = time.Second
	// webhookDLQErrorHeaderMaxBytes bounds the x-dlq-error AMQP header so large errors
	// never risk exceeding the AMQP frame size.
	webhookDLQErrorHeaderMaxBytes = 512
)

// webhookRetryQueue is the delay queue holding deliveries waiting for retry number level+1.
func webhookRetryQueue(level int) string {
	return fmt.Sprintf("%s.retry.%d", events.QueueWebhookEvents, level)
}

// WebhookDLQMessage is published to webhook_events.dlq when a webhook delivery exhausts all retries.
type WebhookDLQMessage struct {
	OriginalPayload json.RawMessage `json:"original_payload"`
	Error           string          `json:"error"`
	RetryCount      int             `json:"retry_count"`
	RoutingKey      string          `json:"routing_key,omitempty"`
	FailedAt        time.Time       `json:"failed_at"`
}

// WebhookEventConsumer processes incoming webhook deliveries queued by the public
// POST /webhooks/:endpoint_id endpoint (queue "webhook_events", routing key "webhook.event.*").
type WebhookEventConsumer struct {
	rabbitMQ    *clients.RabbitMQClient
	service     services.Service
	logger      *clients.Logger
	stopChan    chan struct{}
	chanMu      sync.RWMutex
	channel     *amqp.Channel
	maxRetries  int
	baseBackoff time.Duration
	publishFn   func(ctx context.Context, queue string, pub amqp.Publishing) error

	workers int
	sem     chan struct{}  // bounds concurrent deliveries
	wg      sync.WaitGroup // in-flight deliveries, drained on Stop

	// Workspace cap: shared across replicas through Redis; the in-process map is the fallback when
	// Redis is absent or erroring.
	redis      *redis.Client
	wsMu       sync.Mutex
	wsInFlight map[string]int
	wsCap      int
	slotTTL    time.Duration

	// handlerTimeout bounds one delivery's handler run; slot refresh stops at the same deadline.
	handlerTimeout time.Duration

	stopMu  sync.Mutex // guards stopped and wg.Add against Stop's wg.Wait
	stopped bool
	stopOne sync.Once
}

const (
	// webhookHandlerTimeout is the deadline for one delivery's handler. A handler stuck past it fails
	// through the normal retry path and stops refreshing its workspace slot.
	webhookHandlerTimeout = 2 * time.Minute
	// webhookWorkspaceSlotTTL bounds how long a crashed replica's slots stay counted. Each slot has
	// its own expiry, so denied acquires never extend a leaked slot.
	webhookWorkspaceSlotTTL = 60 * time.Second
	// webhookDeferHeader counts how often a delivery was deferred by the workspace cap.
	webhookDeferHeader = "x-defer-count"
	// webhookDeferWarnEvery is how many deferrals pass between Warn logs for one delivery. Deferral
	// is never capped: an over-cap event waits (1s, 2s, 4s, then webhookDeferQueue) until a slot frees.
	webhookDeferWarnEvery = 20
	// webhookDeferQueueTTL is the wait on the long deferral queue once the retry-queue steps are used.
	webhookDeferQueueTTL = 15 * time.Second
)

// webhookDeferQueue is the long delay queue for deliveries deferred past the retry-queue steps.
var webhookDeferQueue = events.QueueWebhookEvents + ".defer"

var (
	// Slots are ZSET members (one unique token per acquire) scored by expiry time in ms.
	// KEYS[1]=zset, ARGV[1]=cap, ARGV[2]=ttl ms, ARGV[3]=token.
	// Extends a held slot; a slot already expired or released is not recreated.
	// KEYS[1]=zset, ARGV[1]=ttl ms, ARGV[2]=token.
	refreshWorkspaceSlotScript = redis.NewScript(`
if not redis.call('ZSCORE', KEYS[1], ARGV[2]) then
  return 0
end
local t = redis.call('TIME')
local now = t[1] * 1000 + math.floor(t[2] / 1000)
redis.call('ZADD', KEYS[1], 'XX', now + tonumber(ARGV[1]), ARGV[2])
redis.call('PEXPIRE', KEYS[1], ARGV[1])
return 1`)

	acquireWorkspaceSlotScript = redis.NewScript(`
local t = redis.call('TIME')
local now = t[1] * 1000 + math.floor(t[2] / 1000)
redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', now)
if redis.call('ZCARD', KEYS[1]) >= tonumber(ARGV[1]) then
  return 0
end
redis.call('ZADD', KEYS[1], now + tonumber(ARGV[2]), ARGV[3])
redis.call('PEXPIRE', KEYS[1], ARGV[2])
return 1`)
)

func webhookRawRedis(rc clients.RedisClient) *redis.Client {
	if rc == nil {
		return nil
	}
	return rc.GetRawClient()
}

func webhookWorkspaceSlotKey(ws string) string { return "backend:webhook:ws_inflight:" + ws }

const (
	defaultWebhookConsumerWorkers = 16
	defaultWebhookWorkspaceCap    = 4
)

// NewWebhookEventConsumer creates a new webhook event consumer.
func NewWebhookEventConsumer(
	rabbitMQ *clients.RabbitMQClient,
	service services.Service,
	logger *clients.Logger,
	cfg *entities.Config,
	redisClient clients.RedisClient,
) *WebhookEventConsumer {
	workers, wsCap := defaultWebhookConsumerWorkers, defaultWebhookWorkspaceCap
	if cfg != nil {
		if cfg.WebhookConsumerWorkers > 0 {
			workers = cfg.WebhookConsumerWorkers
		}
		if cfg.WebhookWorkspaceMaxInflight != 0 {
			wsCap = cfg.WebhookWorkspaceMaxInflight // <= 0 disables the cap
		}
	}
	c := &WebhookEventConsumer{
		workers:        workers,
		sem:            make(chan struct{}, workers),
		wsInFlight:     map[string]int{},
		wsCap:          wsCap,
		slotTTL:        webhookWorkspaceSlotTTL,
		handlerTimeout: webhookHandlerTimeout,
		redis:          webhookRawRedis(redisClient),
		rabbitMQ:       rabbitMQ,
		service:        service,
		logger:         logger,
		stopChan:       make(chan struct{}),
		maxRetries:     WebhookMaxRetries,
		baseBackoff:    webhookRetryBaseBackoff,
	}
	c.publishFn = c.defaultPublish
	return c
}

func (c *WebhookEventConsumer) defaultPublish(ctx context.Context, queue string, pub amqp.Publishing) error {
	c.chanMu.RLock()
	ch := c.channel
	c.chanMu.RUnlock()
	if ch == nil {
		return fmt.Errorf("webhook event consumer channel is nil")
	}
	return ch.PublishWithContext(ctx, "", queue, false, false, pub)
}

// setupConsumerChannel declares the exchange/queue and registers the AMQP consumer on a
// fresh channel. Called at startup and again on each reconnect.
func (c *WebhookEventConsumer) setupConsumerChannel(ctx context.Context) (<-chan amqp.Delivery, error) {
	ch, err := c.rabbitMQ.OpenChannel()
	if err != nil {
		return nil, err
	}

	if err = ch.ExchangeDeclare(events.ExchangeTexauEvents, "topic", true, false, false, false, nil); err != nil {
		_ = ch.Close()
		return nil, fmt.Errorf("failed to declare exchange: %w", err)
	}

	// The queue already exists in every environment without arguments; declaring it with
	// different arguments (e.g. a dead-letter exchange) would fail with PRECONDITION_FAILED.
	if _, err = ch.QueueDeclare(events.QueueWebhookEvents, true, false, false, false, nil); err != nil {
		_ = ch.Close()
		return nil, fmt.Errorf("failed to declare queue: %w", err)
	}

	// Declare the dedicated dead-letter queue where exhausted webhook deliveries are published
	// explicitly so failed events are never silently dropped.
	if _, err = ch.QueueDeclare(events.QueueWebhookEventsDLQ, true, false, false, false, nil); err != nil {
		_ = ch.Close()
		return nil, fmt.Errorf("failed to declare webhook DLQ: %w", err)
	}

	// Delay queues: one per retry level, each with a fixed TTL, so nothing sleeps in the consumer.
	// Expired messages dead-letter through the default exchange back onto webhook_events.
	for i := 0; i < c.retryLimit(); i++ {
		if _, err = ch.QueueDeclare(webhookRetryQueue(i), true, false, false, false, amqp.Table{
			"x-message-ttl":             int32(c.retryBackoff(i).Milliseconds()),
			"x-dead-letter-exchange":    "",
			"x-dead-letter-routing-key": events.QueueWebhookEvents,
		}); err != nil {
			_ = ch.Close()
			return nil, fmt.Errorf("failed to declare webhook retry queue: %w", err)
		}
	}

	// Long deferral queue for over-cap deliveries, declared like the retry queues.
	if _, err = ch.QueueDeclare(webhookDeferQueue, true, false, false, false, amqp.Table{
		"x-message-ttl":             int32(webhookDeferQueueTTL.Milliseconds()),
		"x-dead-letter-exchange":    "",
		"x-dead-letter-routing-key": events.QueueWebhookEvents,
	}); err != nil {
		_ = ch.Close()
		return nil, fmt.Errorf("failed to declare webhook defer queue: %w", err)
	}

	if err = ch.QueueBind(
		events.QueueWebhookEvents,
		events.RoutingWebhookEventPattern,
		events.ExchangeTexauEvents,
		false, nil,
	); err != nil {
		_ = ch.Close()
		return nil, fmt.Errorf("failed to bind queue: %w", err)
	}

	if err = ch.Qos(2*c.workers, 0, false); err != nil {
		_ = ch.Close()
		return nil, fmt.Errorf("failed to set QoS: %w", err)
	}

	msgs, err := ch.Consume(events.QueueWebhookEvents, "", false, false, false, false, nil)
	if err != nil {
		_ = ch.Close()
		return nil, fmt.Errorf("failed to register consumer: %w", err)
	}

	c.chanMu.Lock()
	select {
	case <-c.stopChan:
		c.chanMu.Unlock()
		_ = ch.Close()
		return nil, context.Canceled
	default:
	}
	oldCh := c.channel
	c.channel = ch
	c.chanMu.Unlock()
	if oldCh != nil {
		_ = oldCh.Close()
	}
	return msgs, nil
}

// Start begins consuming from "webhook_events".
// The goroutine automatically reconnects when the AMQP channel is closed.
func (c *WebhookEventConsumer) Start(ctx context.Context) error {
	c.logger.WithFields(ctx, map[string]interface{}{
		"queue":       events.QueueWebhookEvents,
		"routing_key": events.RoutingWebhookEventPattern,
		"exchange":    events.ExchangeTexauEvents,
	}).Info("Starting webhook event consumer")

	msgs, err := c.setupConsumerChannel(ctx)
	if err != nil {
		return err
	}

	c.logger.Info(ctx, "Webhook event consumer started")
	go c.processMessages(context.Background(), msgs)
	return nil
}

func (c *WebhookEventConsumer) processMessages(ctx context.Context, initialMsgs <-chan amqp.Delivery) {
	defer func() {
		if r := recover(); r != nil {
			c.logger.WithFields(ctx, map[string]interface{}{
				"panic": fmt.Sprintf("%v", r),
			}).Error("Webhook event consumer recovered from panic")
		}
	}()

	currentMsgs := initialMsgs

	for {
		select {
		case <-c.stopChan:
			c.logger.Info(ctx, "Webhook event consumer stopping")
			return
		case <-ctx.Done():
			return
		case msg, ok := <-currentMsgs:
			if !ok {
				c.logger.Warn(ctx, "Webhook event consumer channel closed, reconnecting...")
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
						}).Warn("Webhook event consumer reconnect failed, retrying...")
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
					c.logger.Info(ctx, "Webhook event consumer reconnected successfully")
					currentMsgs = newMsgs
					break reconnectLoop
				}
				continue
			}
			c.dispatch(msg)
		}
	}
}

// dispatch hands a delivery to a pooled worker, blocking while all workers are busy (prefetch
// bounds how many deliveries wait here). On shutdown the delivery is requeued unprocessed.
func (c *WebhookEventConsumer) dispatch(msg amqp.Delivery) {
	select {
	case c.sem <- struct{}{}:
	case <-c.stopChan:
		_ = msg.Nack(false, true)
		return
	}
	// Add only while not stopped, so wg.Add never races Stop's wg.Wait.
	c.stopMu.Lock()
	if c.stopped {
		c.stopMu.Unlock()
		<-c.sem
		_ = msg.Nack(false, true)
		return
	}
	c.wg.Add(1)
	c.stopMu.Unlock()
	go func() {
		defer func() { <-c.sem; c.wg.Done() }()
		c.handleDelivery(context.Background(), msg)
	}()
}

func (c *WebhookEventConsumer) retryLimit() int {
	if c.maxRetries <= 0 {
		return WebhookMaxRetries
	}
	return c.maxRetries
}

// handleDelivery processes one message. A panic is recovered per message so the consumer keeps
// running; the poison message is rejected without requeue.
func (c *WebhookEventConsumer) handleDelivery(ctx context.Context, msg amqp.Delivery) {
	defer func() {
		if r := recover(); r != nil {
			c.logger.WithFields(ctx, map[string]interface{}{"panic": fmt.Sprintf("%v", r)}).Error("Webhook event delivery panicked; rejecting message")
			_ = msg.Nack(false, false)
		}
	}()
	retryCount := extractWebhookRetryCount(msg.Headers)
	maxRetries := c.retryLimit()

	// hctx carries the handler deadline; ctx stays live for ack, defer, retry publish and slot release.
	timeout := c.handlerTimeout
	if timeout <= 0 {
		timeout = webhookHandlerTimeout
	}
	hctx, cancelHandler := context.WithTimeout(ctx, timeout)
	defer cancelHandler()

	if ws := webhookWorkspaceKey(msg.Body); ws != "" && c.wsCap > 0 {
		acquired, token := c.acquireWorkspace(ctx, ws)
		if !acquired {
			c.deferDelivery(ctx, msg, ws, extractIntHeader(msg.Headers, webhookDeferHeader))
			return
		}
		stopRefresh := c.keepSlotAlive(hctx, ws, token)
		defer func() {
			stopRefresh()
			c.releaseWorkspace(ctx, ws, token)
		}()
	}

	err := c.handleMessage(hctx, msg, retryCount < maxRetries)
	if err == nil {
		_ = msg.Ack(false)
		return
	}
	if errors.Is(err, services.ErrWebhookBusy) {
		// Contended upsert key: wait and retry without burning a retry attempt.
		c.deferDelivery(ctx, msg, "", extractIntHeader(msg.Headers, webhookDeferHeader))
		return
	}
	if services.WebhookDestinationUnavailable(err) {
		// ProcessWebhookEvent already recorded the failure.
		c.logger.WithError(ctx, err).WithFields(map[string]interface{}{"routing_key": msg.RoutingKey}).Warn("Dropping webhook event for unavailable destination")
		_ = msg.Ack(false)
		return
	}
	c.failDelivery(ctx, msg, retryCount, maxRetries, err)
}

// failDelivery schedules a bounded retry for a failed delivery, or dead-letters it once retries are exhausted.
func (c *WebhookEventConsumer) failDelivery(ctx context.Context, msg amqp.Delivery, retryCount, maxRetries int, err error) {

	if retryCount < maxRetries {
		nextRetry := retryCount + 1
		backoff := c.retryBackoff(retryCount)
		c.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"retry_count": nextRetry,
			"max_retries": maxRetries,
			"backoff":     backoff.String(),
		}).Warn("Failed to process webhook event; scheduling bounded retry")

		headers := amqp.Table{}
		for k, v := range msg.Headers {
			headers[k] = v
		}
		headers[WebhookRetryHeader] = int32(nextRetry)

		pub := amqp.Publishing{
			DeliveryMode: amqp.Persistent,
			ContentType:  msg.ContentType,
			Headers:      headers,
			Body:         msg.Body,
			Timestamp:    time.Now().UTC(),
		}
		if pub.ContentType == "" {
			pub.ContentType = "application/json"
		}

		if pubErr := c.publish(ctx, webhookRetryQueue(retryCount), pub); pubErr != nil {
			c.logger.WithError(ctx, pubErr).WithFields(map[string]interface{}{
				"retry_count": nextRetry,
			}).Error("Failed to publish webhook event to retry queue; requeueing")
			_ = msg.Nack(false, true)
			return
		}
		_ = msg.Ack(false)
		return
	}

	// Retries exhausted: publish original payload + error metadata to webhook_events.dlq.
	c.logger.WithError(ctx, err).WithFields(map[string]interface{}{
		"retry_count": retryCount,
		"dlq":         events.QueueWebhookEventsDLQ,
	}).Error("Webhook event exhausted retries; publishing to DLQ")

	rawPayload := json.RawMessage(msg.Body)
	if !json.Valid(rawPayload) {
		quoted, _ := json.Marshal(string(msg.Body))
		rawPayload = quoted
	}

	dlqMsg := WebhookDLQMessage{
		OriginalPayload: rawPayload,
		Error:           err.Error(),
		RetryCount:      retryCount,
		RoutingKey:      msg.RoutingKey,
		FailedAt:        time.Now().UTC(),
	}
	dlqBody, marshalErr := json.Marshal(dlqMsg)
	if marshalErr != nil {
		c.logger.WithError(ctx, marshalErr).Error("Failed to marshal webhook DLQ message")
		_ = msg.Nack(false, false)
		return
	}

	dlqHeaders := amqp.Table{
		WebhookRetryHeader: int32(retryCount),
		"x-dlq-error":      truncateUTF8Bytes(err.Error(), webhookDLQErrorHeaderMaxBytes),
	}
	pub := amqp.Publishing{
		DeliveryMode: amqp.Persistent,
		ContentType:  "application/json",
		Headers:      dlqHeaders,
		Body:         dlqBody,
		Timestamp:    time.Now().UTC(),
	}
	if pubErr := c.publish(ctx, events.QueueWebhookEventsDLQ, pub); pubErr != nil {
		c.logger.WithError(ctx, pubErr).Error("Failed to publish exhausted webhook event to DLQ; requeueing")
		_ = msg.Nack(false, true)
		return
	}
	_ = msg.Ack(false)
}

// webhookWorkspaceKey is the fairness key of a delivery ("" when the payload carries none, e.g.
// messages queued before workspace_id existed; those are not capped).
func webhookWorkspaceKey(body []byte) string {
	var p struct {
		WorkspaceID string `json:"workspace_id"`
	}
	_ = json.Unmarshal(body, &p)
	return p.WorkspaceID
}

// acquireWorkspace reports whether ws is under its in-flight cap and, if so, takes a slot.
// A non-empty token means the slot is held in Redis (release must go there too).
func (c *WebhookEventConsumer) acquireWorkspace(ctx context.Context, ws string) (bool, string) {
	if c.redis != nil {
		token := uuid.NewString()
		key := webhookWorkspaceSlotKey(ws)
		// Short timeout: a slow Redis must not stall every delivery; the local cap takes over.
		rctx, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
		ok, err := acquireWorkspaceSlotScript.Run(rctx, c.redis, []string{key}, c.wsCap, c.slotTTL.Milliseconds(), token).Int()
		cancel()
		if err == nil {
			if ok == 1 {
				return true, token
			}
			return false, ""
		}
		// The script may have run before the timeout fired; drop the token so it cannot leak.
		c.removeSlot(ctx, key, token)
		c.logger.WithError(ctx, err).WithFields(map[string]interface{}{"workspace_id": ws}).Warn("Webhook workspace cap: Redis unavailable, using in-process cap")
	}
	return c.acquireLocalWorkspace(ws), ""
}

func (c *WebhookEventConsumer) removeSlot(ctx context.Context, key, token string) {
	// Fresh context: ctx may be done and the slot must still be released.
	rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
	defer cancel()
	if err := c.redis.ZRem(rctx, key, token).Err(); err != nil {
		// The slot expires after slotTTL, so a failed release heals itself.
		c.logger.WithError(ctx, err).WithFields(map[string]interface{}{"key": key}).Warn("Webhook workspace cap: failed to release Redis slot")
	}
}

// keepSlotAlive refreshes a Redis slot while the handler runs, so a delivery that outlives
// slotTTL (the non-batched RunTable path) keeps counting against the cap. No-op for local slots.
func (c *WebhookEventConsumer) keepSlotAlive(ctx context.Context, ws, token string) (stop func()) {
	if token == "" || c.redis == nil || c.slotTTL <= 0 {
		return func() {}
	}
	done := make(chan struct{})
	finished := make(chan struct{})
	key := webhookWorkspaceSlotKey(ws)
	go func() {
		defer close(finished)
		t := time.NewTicker(c.slotTTL / 3)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-ctx.Done(): // handler deadline: let the slot TTL free it
				return
			case <-t.C:
				rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
				if err := refreshWorkspaceSlotScript.Run(rctx, c.redis, []string{key}, c.slotTTL.Milliseconds(), token).Err(); err != nil {
					c.logger.WithError(ctx, err).WithFields(map[string]interface{}{"workspace_id": ws}).Warn("Webhook workspace cap: failed to refresh Redis slot")
				}
				cancel()
			}
		}
	}()
	return func() { close(done); <-finished }
}

func (c *WebhookEventConsumer) releaseWorkspace(ctx context.Context, ws string, token string) {
	if token != "" {
		c.removeSlot(ctx, webhookWorkspaceSlotKey(ws), token)
		return
	}
	c.releaseLocalWorkspace(ws)
}

func (c *WebhookEventConsumer) acquireLocalWorkspace(ws string) bool {
	c.wsMu.Lock()
	defer c.wsMu.Unlock()
	if c.wsInFlight[ws] >= c.wsCap {
		return false
	}
	c.wsInFlight[ws]++
	return true
}

func (c *WebhookEventConsumer) releaseLocalWorkspace(ws string) {
	c.wsMu.Lock()
	defer c.wsMu.Unlock()
	if c.wsInFlight[ws] <= 1 {
		delete(c.wsInFlight, ws)
		return
	}
	c.wsInFlight[ws]--
}

// deferDelivery parks an over-cap delivery on a delay queue (1s, 2s, 4s by defer count) and acks
// the original. x-retry-count is left untouched, so deferral does not consume a retry attempt.
func (c *WebhookEventConsumer) deferDelivery(ctx context.Context, msg amqp.Delivery, ws string, deferred int) {
	headers := amqp.Table{}
	for k, v := range msg.Headers {
		headers[k] = v
	}
	headers[webhookDeferHeader] = int32(deferred + 1)
	pub := amqp.Publishing{
		DeliveryMode: amqp.Persistent,
		ContentType:  msg.ContentType,
		Headers:      headers,
		Body:         msg.Body,
		Timestamp:    time.Now().UTC(),
	}
	if pub.ContentType == "" {
		pub.ContentType = "application/json"
	}
	queue := webhookDeferQueue
	if deferred < c.retryLimit() {
		queue = webhookRetryQueue(deferred)
	}
	if err := c.publish(ctx, queue, pub); err != nil {
		c.logger.WithError(ctx, err).WithFields(map[string]interface{}{"workspace_id": ws}).Error("Failed to defer over-cap webhook event; requeueing")
		_ = msg.Nack(false, true)
		return
	}
	if n := deferred + 1; n%webhookDeferWarnEvery == 0 {
		var p events.WebhookEventPayload
		_ = json.Unmarshal(msg.Body, &p)
		c.logger.WithFields(ctx, map[string]interface{}{"workspace_id": ws, "event_id": p.EventID, "cap": c.wsCap, "defer_count": n}).Warn("Webhook event deferred repeatedly (workspace over concurrency cap or upsert key busy)")
	}
	_ = msg.Ack(false)
}

func (c *WebhookEventConsumer) publish(ctx context.Context, queue string, pub amqp.Publishing) error {
	if c.publishFn != nil {
		return c.publishFn(ctx, queue, pub)
	}
	return c.defaultPublish(ctx, queue, pub)
}

func (c *WebhookEventConsumer) retryBackoff(retryCount int) time.Duration {
	base := c.baseBackoff
	if base <= 0 {
		base = webhookRetryBaseBackoff
	}
	if retryCount < 0 {
		retryCount = 0
	}
	return base << uint(retryCount)
}

func truncateUTF8Bytes(s string, maxBytes int) string {
	if maxBytes <= 0 || len(s) <= maxBytes {
		return s
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}

func extractWebhookRetryCount(headers amqp.Table) int {
	return extractIntHeader(headers, WebhookRetryHeader)
}

func extractIntHeader(headers amqp.Table, key string) int {
	if headers == nil {
		return 0
	}
	raw, ok := headers[key]
	if !ok || raw == nil {
		return 0
	}
	n := 0
	switch v := raw.(type) {
	case int:
		n = v
	case int8:
		n = int(v)
	case int16:
		n = int(v)
	case int32:
		n = int(v)
	case int64:
		n = int(v)
	case uint:
		n = int(v)
	case uint8:
		n = int(v)
	case uint16:
		n = int(v)
	case uint32:
		n = int(v)
	case uint64:
		n = int(v)
	case float32:
		n = int(v)
	case float64:
		n = int(v)
	case string:
		if parsed, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			n = parsed
		}
	}
	if n < 0 {
		return 0
	}
	return n
}

func (c *WebhookEventConsumer) handleMessage(ctx context.Context, msg amqp.Delivery, willRetry bool) (retErr error) {
	defer func() {
		if r := recover(); r != nil {
			retErr = fmt.Errorf("panic in webhook event handler: %v", r)
		}
	}()

	var payload events.WebhookEventPayload
	if err := json.Unmarshal(msg.Body, &payload); err != nil {
		return fmt.Errorf("failed to unmarshal payload: %w", err)
	}

	c.logger.WithFields(ctx, map[string]interface{}{
		"event_id":  payload.EventID,
		"config_id": payload.ConfigID,
		"table_id":  payload.TableID,
	}).Info("Received webhook event")

	payload.WillRetry = willRetry
	return c.service.ProcessWebhookEvent(ctx, &payload)
}

// Stop gracefully stops the consumer: no new deliveries are dispatched, in-flight ones finish and
// ack on the still-open channel, pending run batches are flushed, and only then is the channel
// closed. ctx bounds the waits.
func (c *WebhookEventConsumer) Stop(ctx context.Context) error {
	c.stopOne.Do(func() {
		c.stopMu.Lock()
		c.stopped = true
		c.stopMu.Unlock()
		close(c.stopChan)
	})

	drained := make(chan struct{})
	go func() { c.wg.Wait(); close(drained) }()
	timedOut := false
	select {
	case <-drained:
	case <-ctx.Done():
		timedOut = true
		c.logger.Warn(ctx, "Webhook event consumer stop timed out waiting for in-flight deliveries")
	}

	flushCtx := ctx
	var cancelFlush context.CancelFunc
	if timedOut || ctx.Err() != nil {
		flushCtx, cancelFlush = context.WithTimeout(context.Background(), 5*time.Second)
		defer cancelFlush()
	}
	c.service.FlushWebhookRuns(flushCtx)

	c.chanMu.Lock()
	ch := c.channel
	c.channel = nil
	c.chanMu.Unlock()
	if ch != nil {
		if err := ch.Close(); err != nil {
			return fmt.Errorf("failed to close webhook event consumer channel: %w", err)
		}
	}
	return nil
}
