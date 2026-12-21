package consumer

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/redis/go-redis/v9"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

func TestWebhookEventConsumer_DispatchBoundsConcurrencyToWorkers(t *testing.T) {
	const workers, total = 3, 12
	var cur, peak int32
	release := make(chan struct{})
	svc := &fakeWebhookService{
		processFn: func(_ context.Context, _ *events.WebhookEventPayload) error {
			n := atomic.AddInt32(&cur, 1)
			for {
				p := atomic.LoadInt32(&peak)
				if n <= p || atomic.CompareAndSwapInt32(&peak, p, n) {
					break
				}
			}
			<-release
			atomic.AddInt32(&cur, -1)
			return nil
		},
	}
	c := NewWebhookEventConsumer(nil, svc, newTestLogger(), &entities.Config{WebhookConsumerWorkers: workers}, nil)
	body, _ := json.Marshal(events.WebhookEventPayload{EventID: "e"})

	done := make(chan struct{})
	go func() {
		for i := 0; i < total; i++ {
			c.dispatch(amqp.Delivery{Acknowledger: &fakeAcknowledger{}, Body: body})
		}
		close(done)
	}()
	time.Sleep(100 * time.Millisecond)
	if got := atomic.LoadInt32(&cur); got != workers {
		t.Fatalf("expected %d concurrent handlers while saturated, got %d", workers, got)
	}
	close(release)
	<-done
	c.wg.Wait()
	if p := atomic.LoadInt32(&peak); p > workers {
		t.Fatalf("peak concurrency %d exceeded workers %d", p, workers)
	}
}

func TestWebhookEventConsumer_WorkspaceCapDefersWithoutConsumingRetry(t *testing.T) {
	var processed int
	svc := &fakeWebhookService{processFn: func(_ context.Context, _ *events.WebhookEventPayload) error {
		processed++
		return nil
	}}
	var published []publishedWebhookMsg
	c := NewWebhookEventConsumer(nil, svc, newTestLogger(), &entities.Config{WebhookWorkspaceMaxInflight: 1}, nil)
	c.publishFn = func(_ context.Context, queue string, pub amqp.Publishing) error {
		published = append(published, publishedWebhookMsg{queue: queue, pub: pub})
		return nil
	}
	body, _ := json.Marshal(events.WebhookEventPayload{EventID: "e", WorkspaceID: "ws-1"})
	if !c.acquireLocalWorkspace("ws-1") { // simulate one in-flight event for ws-1
		t.Fatal("expected first acquire to succeed")
	}

	ack := &fakeAcknowledger{}
	c.handleDelivery(context.Background(), amqp.Delivery{Acknowledger: ack, Body: body, Headers: amqp.Table{WebhookRetryHeader: int32(1)}})
	if processed != 0 || ack.acked != 1 || ack.nacked != 0 {
		t.Fatalf("over-cap event must be deferred and acked: processed=%d ack=%d nack=%d", processed, ack.acked, ack.nacked)
	}
	if len(published) != 1 || published[0].queue != webhookRetryQueue(0) {
		t.Fatalf("expected one publish to %s, got %+v", webhookRetryQueue(0), published)
	}
	if got := extractWebhookRetryCount(published[0].pub.Headers); got != 1 {
		t.Fatalf("deferral must not change x-retry-count, got %d", got)
	}

	// another workspace is unaffected, and ws-1 works again once a slot frees up
	other, _ := json.Marshal(events.WebhookEventPayload{EventID: "o", WorkspaceID: "ws-2"})
	c.handleDelivery(context.Background(), amqp.Delivery{Acknowledger: &fakeAcknowledger{}, Body: other})
	c.releaseLocalWorkspace("ws-1")
	c.handleDelivery(context.Background(), amqp.Delivery{Acknowledger: &fakeAcknowledger{}, Body: body})
	if processed != 2 {
		t.Fatalf("expected 2 processed events, got %d", processed)
	}
}

func TestWebhookWorkspaceCap_SharedAcrossReplicasViaRedis(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("TEST_REDIS_ADDR not set")
	}
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	ctx := context.Background()
	ws := "ws-cap-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	t.Cleanup(func() { rdb.Del(ctx, webhookWorkspaceSlotKey(ws)) })

	cfg := &entities.Config{WebhookWorkspaceMaxInflight: 1}
	a := NewWebhookEventConsumer(nil, &fakeWebhookService{}, newTestLogger(), cfg, rawRedis{c: rdb})
	b := NewWebhookEventConsumer(nil, &fakeWebhookService{}, newTestLogger(), cfg, rawRedis{c: rdb})

	ok, tok := a.acquireWorkspace(ctx, ws)
	if !ok || tok == "" {
		t.Fatalf("replica a: acquired=%v token=%q, want true and a token", ok, tok)
	}
	if ok, _ := b.acquireWorkspace(ctx, ws); ok {
		t.Fatal("replica b got a slot while replica a holds the only one")
	}
	a.releaseWorkspace(ctx, ws, tok)
	if ok, _ := b.acquireWorkspace(ctx, ws); !ok {
		t.Fatal("replica b did not get the slot after replica a released it")
	}
}

func TestWebhookWorkspaceCap_FallsBackToLocalWhenRedisDown(t *testing.T) {
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", MaxRetries: -1})
	c := NewWebhookEventConsumer(nil, &fakeWebhookService{}, newTestLogger(), &entities.Config{WebhookWorkspaceMaxInflight: 1}, rawRedis{c: rdb})
	ctx := context.Background()

	ok, tok := c.acquireWorkspace(ctx, "ws-1")
	if !ok || tok != "" {
		t.Fatalf("acquired=%v token=%q, want true and no token", ok, tok)
	}
	if ok, _ := c.acquireWorkspace(ctx, "ws-1"); ok {
		t.Fatal("local fallback did not enforce the cap")
	}
	c.releaseWorkspace(ctx, "ws-1", "")
	if ok, _ := c.acquireWorkspace(ctx, "ws-1"); !ok {
		t.Fatal("local fallback did not release the slot")
	}
}

func testRedis(t *testing.T) *redis.Client {
	t.Helper()
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("TEST_REDIS_ADDR not set")
	}
	return redis.NewClient(&redis.Options{Addr: addr})
}

func TestWebhookWorkspaceCap_LeakedSlotExpiresDespiteDeniedAcquires(t *testing.T) {
	rdb := testRedis(t)
	ctx := context.Background()
	ws := "ws-leak-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	t.Cleanup(func() { rdb.Del(ctx, webhookWorkspaceSlotKey(ws)) })

	c := NewWebhookEventConsumer(nil, &fakeWebhookService{}, newTestLogger(), &entities.Config{WebhookWorkspaceMaxInflight: 1}, rawRedis{c: rdb})
	c.slotTTL = 400 * time.Millisecond

	if ok, _ := c.acquireWorkspace(ctx, ws); !ok { // leaked: never released
		t.Fatal("first acquire failed")
	}
	deadline := time.Now().Add(250 * time.Millisecond)
	for time.Now().Before(deadline) { // repeated denials must not extend the leaked slot
		if ok, _ := c.acquireWorkspace(ctx, ws); ok {
			t.Fatal("acquired while the only slot is held")
		}
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(300 * time.Millisecond)
	if ok, _ := c.acquireWorkspace(ctx, ws); !ok {
		t.Fatal("leaked slot did not expire after its TTL")
	}
}

// A failed or timed-out Redis acquire must not leave a slot behind.
func TestWebhookWorkspaceCap_FailedAcquireDoesNotLeak(t *testing.T) {
	rdb := testRedis(t)
	ctx := context.Background()
	ws := "ws-timeout-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	key := webhookWorkspaceSlotKey(ws)
	t.Cleanup(func() { rdb.Del(ctx, key) })

	c := NewWebhookEventConsumer(nil, &fakeWebhookService{}, newTestLogger(), &entities.Config{WebhookWorkspaceMaxInflight: 1}, rawRedis{c: rdb})
	// An already-cancelled context makes the script call fail client-side.
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	ok, tok := c.acquireWorkspace(cctx, ws)
	if !ok || tok != "" {
		t.Fatalf("expected local fallback (true, no token), got %v %q", ok, tok)
	}
	if n, _ := rdb.ZCard(ctx, key).Result(); n != 0 {
		t.Fatalf("Redis slot leaked after failed acquire: zcard=%d", n)
	}
}

func TestWebhookEventConsumer_DeferNeverFailsAndUsesLongQueue(t *testing.T) {
	svc := &fakeWebhookService{}
	var published []publishedWebhookMsg
	c := NewWebhookEventConsumer(nil, svc, newTestLogger(), &entities.Config{WebhookWorkspaceMaxInflight: 1}, nil)
	c.publishFn = func(_ context.Context, queue string, pub amqp.Publishing) error {
		published = append(published, publishedWebhookMsg{queue: queue, pub: pub})
		return nil
	}
	body, _ := json.Marshal(events.WebhookEventPayload{EventID: "e", WorkspaceID: "ws-1"})
	c.acquireLocalWorkspace("ws-1") // keep ws-1 full

	var hdr amqp.Table
	const rounds = 3 * webhookDeferWarnEvery
	for i := 0; i < rounds; i++ {
		c.handleDelivery(context.Background(), amqp.Delivery{Acknowledger: &fakeAcknowledger{}, Body: body, Headers: hdr})
		hdr = published[len(published)-1].pub.Headers
	}
	if len(published) != rounds {
		t.Fatalf("expected %d deferrals, got %d", rounds, len(published))
	}
	for i, m := range published {
		want := webhookDeferQueue
		if i < c.retryLimit() {
			want = webhookRetryQueue(i)
		}
		if m.queue != want {
			t.Fatalf("defer %d went to %s, want %s", i, m.queue, want)
		}
		if got := extractWebhookRetryCount(m.pub.Headers); got != 0 {
			t.Fatalf("defer %d bumped x-retry-count to %d", i, got)
		}
	}
}

func TestWebhookEventConsumer_BusyUpsertDefersWithoutRetryBump(t *testing.T) {
	svc := &fakeWebhookService{processFn: func(context.Context, *events.WebhookEventPayload) error {
		return fmt.Errorf("lock: %w", services.ErrWebhookBusy)
	}}
	var published []publishedWebhookMsg
	c := NewWebhookEventConsumer(nil, svc, newTestLogger(), &entities.Config{}, nil)
	c.publishFn = func(_ context.Context, queue string, pub amqp.Publishing) error {
		published = append(published, publishedWebhookMsg{queue: queue, pub: pub})
		return nil
	}
	body, _ := json.Marshal(events.WebhookEventPayload{EventID: "e"})
	ack := &fakeAcknowledger{}
	c.handleDelivery(context.Background(), amqp.Delivery{Acknowledger: ack, Body: body, Headers: amqp.Table{WebhookRetryHeader: int32(2)}})
	if ack.acked != 1 || len(published) != 1 || published[0].queue != webhookRetryQueue(0) {
		t.Fatalf("expected one deferral to %s, ack=%d published=%+v", webhookRetryQueue(0), ack.acked, published)
	}
	if got := extractWebhookRetryCount(published[0].pub.Headers); got != 2 {
		t.Fatalf("retry count changed to %d", got)
	}
}

func TestWebhookEventConsumer_SlotRefreshedWhileHandlerRuns(t *testing.T) {
	rdb := testRedis(t)
	ctx := context.Background()
	ws := "ws-refresh-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	t.Cleanup(func() { rdb.Del(ctx, webhookWorkspaceSlotKey(ws)) })
	c := NewWebhookEventConsumer(nil, &fakeWebhookService{}, newTestLogger(), &entities.Config{WebhookWorkspaceMaxInflight: 1}, rawRedis{c: rdb})
	c.slotTTL = 600 * time.Millisecond

	ok, tok := c.acquireWorkspace(ctx, ws)
	if !ok {
		t.Fatal("acquire failed")
	}
	stop := c.keepSlotAlive(ctx, ws, tok)
	time.Sleep(1500 * time.Millisecond) // well past the TTL
	if ok, _ := c.acquireWorkspace(ctx, ws); ok {
		t.Fatal("slot expired while the handler was still running")
	}
	stop()
	c.releaseWorkspace(ctx, ws, tok)
	if ok, _ := c.acquireWorkspace(ctx, ws); !ok {
		t.Fatal("slot not released")
	}
}

type flushCountingService struct {
	fakeWebhookService
	flushes int32
}

func (f *flushCountingService) FlushWebhookRuns(context.Context) { atomic.AddInt32(&f.flushes, 1) }

func TestWebhookEventConsumer_StopDrainsInFlightThenFlushesOnce(t *testing.T) {
	release := make(chan struct{})
	started := make(chan struct{})
	svc := &flushCountingService{}
	svc.processFn = func(context.Context, *events.WebhookEventPayload) error {
		close(started)
		<-release
		return nil
	}
	c := NewWebhookEventConsumer(nil, svc, newTestLogger(), nil, nil)
	ack := &fakeAcknowledger{}
	body, _ := json.Marshal(events.WebhookEventPayload{EventID: "e"})
	c.dispatch(amqp.Delivery{Acknowledger: ack, Body: body})
	<-started

	stopped := make(chan error)
	go func() { stopped <- c.Stop(context.Background()) }()
	select {
	case <-stopped:
		t.Fatal("Stop returned while a delivery was still in flight")
	case <-time.After(100 * time.Millisecond):
	}
	if atomic.LoadInt32(&svc.flushes) != 0 {
		t.Fatal("flushed before in-flight work finished")
	}
	close(release)
	if err := <-stopped; err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if ack.acked != 1 {
		t.Fatalf("in-flight delivery must be acked before Stop returns, acked=%d", ack.acked)
	}
	if got := atomic.LoadInt32(&svc.flushes); got != 1 {
		t.Fatalf("expected exactly one flush, got %d", got)
	}
	_ = c.Stop(context.Background()) // idempotent: must not panic on double close
}

// Dispatch racing Stop must never call wg.Add after wg.Wait; run with -race.
func TestWebhookEventConsumer_DispatchRacingStopIsSafe(t *testing.T) {
	for i := 0; i < 50; i++ {
		c := NewWebhookEventConsumer(nil, &flushCountingService{}, newTestLogger(), &entities.Config{WebhookConsumerWorkers: 4}, nil)
		body, _ := json.Marshal(events.WebhookEventPayload{EventID: "e"})
		done := make(chan struct{})
		go func() {
			for j := 0; j < 20; j++ {
				c.dispatch(amqp.Delivery{Acknowledger: &fakeAcknowledger{}, Body: body})
			}
			close(done)
		}()
		_ = c.Stop(context.Background())
		<-done
		c.wg.Wait()
	}
}
