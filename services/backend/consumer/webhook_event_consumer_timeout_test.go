package consumer

import (
	"context"
	"encoding/json"
	"strconv"
	"sync"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
)

func TestWebhookEventConsumer_HandlerGetsDeadline(t *testing.T) {
	var hasDeadline bool
	svc := &fakeWebhookService{processFn: func(ctx context.Context, _ *events.WebhookEventPayload) error {
		_, hasDeadline = ctx.Deadline()
		return nil
	}}
	c := NewWebhookEventConsumer(nil, svc, newTestLogger(), &entities.Config{WebhookWorkspaceMaxInflight: 1}, nil)
	body, _ := json.Marshal(events.WebhookEventPayload{EventID: "e", WorkspaceID: "ws-1"})
	c.handleDelivery(context.Background(), amqp.Delivery{Acknowledger: &fakeAcknowledger{}, Body: body})
	if !hasDeadline {
		t.Fatal("handler ctx has no deadline")
	}
}

func TestWebhookEventConsumer_HandlerTimeoutStopsRefreshAndRetries(t *testing.T) {
	rdb := testRedis(t)
	ctx := context.Background()
	ws := "ws-timeout-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	t.Cleanup(func() { rdb.Del(ctx, webhookWorkspaceSlotKey(ws)) })

	// A handler that ignores ctx and hangs past the deadline; released at the end of the test.
	release := make(chan struct{})
	svc := &fakeWebhookService{processFn: func(hctx context.Context, _ *events.WebhookEventPayload) error {
		<-release
		return hctx.Err()
	}}
	c := NewWebhookEventConsumer(nil, svc, newTestLogger(), &entities.Config{WebhookWorkspaceMaxInflight: 1}, rawRedis{c: rdb})
	c.slotTTL = 300 * time.Millisecond
	c.handlerTimeout = 200 * time.Millisecond
	var mu sync.Mutex
	var published []publishedWebhookMsg
	c.publishFn = func(_ context.Context, queue string, pub amqp.Publishing) error {
		mu.Lock()
		defer mu.Unlock()
		published = append(published, publishedWebhookMsg{queue: queue, pub: pub})
		return nil
	}
	body, _ := json.Marshal(events.WebhookEventPayload{EventID: "e", WorkspaceID: ws})
	done := make(chan struct{})
	go func() {
		c.handleDelivery(ctx, amqp.Delivery{Acknowledger: &fakeAcknowledger{}, Body: body})
		close(done)
	}()

	// Past deadline + slot TTL the slot must expire even though the handler is still stuck.
	time.Sleep(900 * time.Millisecond)
	ok, tok := c.acquireWorkspace(ctx, ws)
	if !ok {
		t.Fatal("slot still held after handler deadline: refresh did not stop")
	}
	c.releaseWorkspace(ctx, ws, tok)

	close(release)
	<-done
	mu.Lock()
	defer mu.Unlock()
	if len(published) != 1 || published[0].queue != webhookRetryQueue(0) {
		t.Fatalf("expected one retry publish to %s, got %+v", webhookRetryQueue(0), published)
	}
	if got := extractWebhookRetryCount(published[0].pub.Headers); got != 1 {
		t.Fatalf("expected retry count 1, got %d", got)
	}
}
