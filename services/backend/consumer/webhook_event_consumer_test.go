package consumer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

type fakeWebhookService struct {
	services.Service
	processFn func(ctx context.Context, payload *events.WebhookEventPayload) error
}

func (f *fakeWebhookService) ProcessWebhookEvent(ctx context.Context, payload *events.WebhookEventPayload) error {
	if f.processFn != nil {
		return f.processFn(ctx, payload)
	}
	return nil
}

type fakeAcknowledger struct {
	acked    int
	nacked   int
	requeued bool
	rejected int
	lastTag  uint64
}

func (a *fakeAcknowledger) Ack(tag uint64, _ bool) error {
	a.acked++
	a.lastTag = tag
	return nil
}

func (a *fakeAcknowledger) Nack(tag uint64, _ bool, requeue bool) error {
	a.nacked++
	a.requeued = requeue
	a.lastTag = tag
	return nil
}

func (a *fakeAcknowledger) Reject(tag uint64, requeue bool) error {
	a.rejected++
	a.requeued = requeue
	a.lastTag = tag
	return nil
}

type publishedWebhookMsg struct {
	queue string
	pub   amqp.Publishing
}

func TestWebhookEventConsumer_SuccessAcksWithoutRetryOrDLQ(t *testing.T) {
	var called bool
	svc := &fakeWebhookService{
		processFn: func(_ context.Context, payload *events.WebhookEventPayload) error {
			called = true
			if payload.EventID != "evt-1" {
				t.Errorf("expected evt-1, got %q", payload.EventID)
			}
			return nil
		},
	}

	var published []publishedWebhookMsg
	c := NewWebhookEventConsumer(nil, svc, newTestLogger(), nil, nil)
	c.publishFn = func(_ context.Context, queue string, pub amqp.Publishing) error {
		published = append(published, publishedWebhookMsg{queue: queue, pub: pub})
		return nil
	}

	ack := &fakeAcknowledger{}
	body, _ := json.Marshal(events.WebhookEventPayload{EventID: "evt-1", ConfigID: "cfg-1", TableID: "tbl-1"})
	c.handleDelivery(context.Background(), amqp.Delivery{
		Acknowledger: ack,
		DeliveryTag:  1,
		Body:         body,
	})

	if !called {
		t.Fatal("expected ProcessWebhookEvent to be called")
	}
	if ack.acked != 1 || ack.nacked != 0 {
		t.Fatalf("expected Ack=1 Nack=0, got Ack=%d Nack=%d", ack.acked, ack.nacked)
	}
	if len(published) != 0 {
		t.Fatalf("expected 0 republished/DLQ messages, got %d", len(published))
	}
}

func TestWebhookEventConsumer_BoundedRetryWithExponentialBackoff(t *testing.T) {
	svc := &fakeWebhookService{
		processFn: func(_ context.Context, _ *events.WebhookEventPayload) error {
			return errors.New("transient downstream db error")
		},
	}

	var published []publishedWebhookMsg
	c := NewWebhookEventConsumer(nil, svc, newTestLogger(), nil, nil)
	c.publishFn = func(_ context.Context, queue string, pub amqp.Publishing) error {
		published = append(published, publishedWebhookMsg{queue: queue, pub: pub})
		return nil
	}

	body, _ := json.Marshal(events.WebhookEventPayload{EventID: "evt-retry", ConfigID: "cfg-1", TableID: "tbl-1"})

	// Attempts with x-retry-count = 0, 1, 2 go to delay queues retry.0/1/2 and increment x-retry-count.
	var currentHeaders amqp.Table
	for attempt := 0; attempt < WebhookMaxRetries; attempt++ {
		ack := &fakeAcknowledger{}
		c.handleDelivery(context.Background(), amqp.Delivery{
			Acknowledger: ack,
			DeliveryTag:  uint64(attempt + 1),
			RoutingKey:   "webhook.event.incoming",
			Headers:      currentHeaders,
			Body:         body,
		})
		if ack.acked != 1 || ack.nacked != 0 {
			t.Fatalf("attempt %d: expected Ack=1 Nack=0, got Ack=%d Nack=%d", attempt, ack.acked, ack.nacked)
		}
		if len(published) != attempt+1 {
			t.Fatalf("attempt %d: expected %d published messages, got %d", attempt, attempt+1, len(published))
		}
		last := published[len(published)-1]
		if last.queue != webhookRetryQueue(attempt) {
			t.Fatalf("attempt %d: expected republish to %q, got %q", attempt, webhookRetryQueue(attempt), last.queue)
		}
		if got := extractWebhookRetryCount(last.pub.Headers); got != attempt+1 {
			t.Fatalf("attempt %d: expected x-retry-count=%d, got %d", attempt, attempt+1, got)
		}
		currentHeaders = last.pub.Headers
	}

	// Attempt 4 (x-retry-count == 3 == WebhookMaxRetries): must dead-letter to webhook_events.dlq, no sleep.
	dlqAck := &fakeAcknowledger{}
	c.handleDelivery(context.Background(), amqp.Delivery{
		Acknowledger: dlqAck,
		DeliveryTag:  99,
		RoutingKey:   "webhook.event.incoming",
		Headers:      currentHeaders,
		Body:         body,
	})
	if dlqAck.acked != 1 || dlqAck.nacked != 0 {
		t.Fatalf("DLQ attempt: expected Ack=1 Nack=0, got Ack=%d Nack=%d", dlqAck.acked, dlqAck.nacked)
	}
	last := published[len(published)-1]
	if last.queue != events.QueueWebhookEventsDLQ {
		t.Fatalf("expected DLQ queue %q, got %q", events.QueueWebhookEventsDLQ, last.queue)
	}
	var dlqMsg WebhookDLQMessage
	if err := json.Unmarshal(last.pub.Body, &dlqMsg); err != nil {
		t.Fatalf("failed to unmarshal DLQ payload: %v", err)
	}
	if dlqMsg.RetryCount != WebhookMaxRetries {
		t.Fatalf("expected DLQ retry_count=%d, got %d", WebhookMaxRetries, dlqMsg.RetryCount)
	}
	if dlqMsg.Error != "transient downstream db error" {
		t.Fatalf("unexpected DLQ error metadata: %q", dlqMsg.Error)
	}
	if dlqMsg.RoutingKey != "webhook.event.incoming" {
		t.Fatalf("unexpected DLQ routing_key: %q", dlqMsg.RoutingKey)
	}
	var orig events.WebhookEventPayload
	if err := json.Unmarshal(dlqMsg.OriginalPayload, &orig); err != nil || orig.EventID != "evt-retry" {
		t.Fatalf("expected original payload evt-retry in DLQ, got %s (err=%v)", string(dlqMsg.OriginalPayload), err)
	}
}

func TestWebhookEventConsumer_MalformedJSONDeadLettersSafely(t *testing.T) {
	var published []publishedWebhookMsg
	c := NewWebhookEventConsumer(nil, &fakeWebhookService{}, newTestLogger(), nil, nil)
	c.publishFn = func(_ context.Context, queue string, pub amqp.Publishing) error {
		published = append(published, publishedWebhookMsg{queue: queue, pub: pub})
		return nil
	}

	ack := &fakeAcknowledger{}
	c.handleDelivery(context.Background(), amqp.Delivery{
		Acknowledger: ack,
		DeliveryTag:  7,
		Headers:      amqp.Table{WebhookRetryHeader: int32(WebhookMaxRetries)},
		Body:         []byte("{not-valid-json"),
	})

	if ack.acked != 1 {
		t.Fatalf("expected Ack=1 after DLQ publish, got %d", ack.acked)
	}
	if len(published) != 1 || published[0].queue != events.QueueWebhookEventsDLQ {
		t.Fatalf("expected 1 DLQ publish, got %+v", published)
	}
	var dlqMsg WebhookDLQMessage
	if err := json.Unmarshal(published[0].pub.Body, &dlqMsg); err != nil {
		t.Fatalf("failed to decode DLQ envelope for malformed JSON: %v", err)
	}
	if dlqMsg.Error == "" || string(dlqMsg.OriginalPayload) != `"{not-valid-json"` {
		t.Fatalf("unexpected DLQ envelope: %+v", dlqMsg)
	}
}

func TestExtractWebhookRetryCount(t *testing.T) {
	cases := []struct {
		name    string
		headers amqp.Table
		want    int
	}{
		{"nil", nil, 0},
		{"missing", amqp.Table{"other": 1}, 0},
		{"int", amqp.Table{WebhookRetryHeader: 2}, 2},
		{"int32", amqp.Table{WebhookRetryHeader: int32(3)}, 3},
		{"int64", amqp.Table{WebhookRetryHeader: int64(1)}, 1},
		{"float64", amqp.Table{WebhookRetryHeader: float64(2)}, 2},
		{"string", amqp.Table{WebhookRetryHeader: " 3 "}, 3},
		{"negative int clamped", amqp.Table{WebhookRetryHeader: -1}, 0},
		{"negative int32 clamped", amqp.Table{WebhookRetryHeader: int32(-5)}, 0},
		{"negative string clamped", amqp.Table{WebhookRetryHeader: "-4"}, 0},
	}
	for _, tc := range cases {
		if got := extractWebhookRetryCount(tc.headers); got != tc.want {
			t.Errorf("%s: extractWebhookRetryCount = %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestWebhookEventConsumer_DLQErrorHeaderTruncatedUTF8Safe(t *testing.T) {
	// Construct a >512-byte multi-byte UTF-8 error ("€" is 3 bytes each -> 600 bytes).
	longErr := strings.Repeat("€", 200)
	svc := &fakeWebhookService{
		processFn: func(_ context.Context, _ *events.WebhookEventPayload) error {
			return errors.New(longErr)
		},
	}

	var published []publishedWebhookMsg
	c := NewWebhookEventConsumer(nil, svc, newTestLogger(), nil, nil)
	c.publishFn = func(_ context.Context, queue string, pub amqp.Publishing) error {
		published = append(published, publishedWebhookMsg{queue: queue, pub: pub})
		return nil
	}

	body, _ := json.Marshal(events.WebhookEventPayload{EventID: "evt-long-err", ConfigID: "cfg-1", TableID: "tbl-1"})
	ack := &fakeAcknowledger{}
	c.handleDelivery(context.Background(), amqp.Delivery{
		Acknowledger: ack,
		DeliveryTag:  42,
		Headers:      amqp.Table{WebhookRetryHeader: int32(WebhookMaxRetries)},
		Body:         body,
	})

	if len(published) != 1 || published[0].queue != events.QueueWebhookEventsDLQ {
		t.Fatalf("expected 1 DLQ publish, got %+v", published)
	}
	hdrVal, ok := published[0].pub.Headers["x-dlq-error"].(string)
	if !ok {
		t.Fatalf("expected string x-dlq-error header, got %T", published[0].pub.Headers["x-dlq-error"])
	}
	if len(hdrVal) > webhookDLQErrorHeaderMaxBytes {
		t.Fatalf("expected x-dlq-error len <= %d, got %d", webhookDLQErrorHeaderMaxBytes, len(hdrVal))
	}
	if !utf8.ValidString(hdrVal) {
		t.Fatalf("expected valid UTF-8 in truncated x-dlq-error header")
	}
}

func TestWebhookEventConsumer_WillRetryOnlyBeforeLastAttempt(t *testing.T) {
	var got []bool
	svc := &fakeWebhookService{processFn: func(_ context.Context, p *events.WebhookEventPayload) error {
		got = append(got, p.WillRetry)
		return errors.New("boom")
	}}
	c := NewWebhookEventConsumer(nil, svc, newTestLogger(), nil, nil)
	c.publishFn = func(context.Context, string, amqp.Publishing) error { return nil }
	body, _ := json.Marshal(events.WebhookEventPayload{EventID: "e"})
	for n := 0; n <= WebhookMaxRetries; n++ {
		c.handleDelivery(context.Background(), amqp.Delivery{
			Acknowledger: &fakeAcknowledger{},
			Headers:      amqp.Table{WebhookRetryHeader: int32(n)},
			Body:         body,
		})
	}
	want := []bool{true, true, true, false}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("WillRetry sequence = %v, want %v", got, want)
		}
	}
}

func TestWebhookEventConsumer_PublishFailureRequeues(t *testing.T) {
	svc := &fakeWebhookService{processFn: func(context.Context, *events.WebhookEventPayload) error { return errors.New("boom") }}
	c := NewWebhookEventConsumer(nil, svc, newTestLogger(), nil, nil)
	c.publishFn = func(context.Context, string, amqp.Publishing) error { return errors.New("broker down") }
	body, _ := json.Marshal(events.WebhookEventPayload{EventID: "e"})
	for _, retries := range []int32{0, int32(WebhookMaxRetries)} { // retry publish, then DLQ publish
		ack := &fakeAcknowledger{}
		c.handleDelivery(context.Background(), amqp.Delivery{Acknowledger: ack, Headers: amqp.Table{WebhookRetryHeader: retries}, Body: body})
		if ack.nacked != 1 || !ack.requeued || ack.acked != 0 {
			t.Fatalf("retries=%d: want nack with requeue, got %+v", retries, ack)
		}
	}
}

func TestWebhookEventConsumer_PanicOutsideHandlerIsRecovered(t *testing.T) {
	c := NewWebhookEventConsumer(nil, &fakeWebhookService{}, newTestLogger(), nil, nil)
	c.publishFn = func(context.Context, string, amqp.Publishing) error { panic("publish exploded") }
	svc := &fakeWebhookService{processFn: func(context.Context, *events.WebhookEventPayload) error { return errors.New("boom") }}
	c.service = svc
	ack := &fakeAcknowledger{}
	body, _ := json.Marshal(events.WebhookEventPayload{EventID: "e"})
	c.handleDelivery(context.Background(), amqp.Delivery{Acknowledger: ack, Body: body}) // must not panic
	if ack.nacked != 1 || ack.requeued {
		t.Fatalf("want nack without requeue, got %+v", ack)
	}
}

type flushCaptureService struct {
	fakeWebhookService
	mu          sync.Mutex
	flushCtxErr error
	hasDeadline bool
	flushed     int
}

func (f *flushCaptureService) FlushWebhookRuns(ctx context.Context) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.flushed++
	f.flushCtxErr = ctx.Err()
	_, f.hasDeadline = ctx.Deadline()
}

func TestWebhookEventConsumer_StopExpiredCtxFlushesWithFreshTimeout(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	svc := &flushCaptureService{}
	svc.processFn = func(context.Context, *events.WebhookEventPayload) error {
		close(started)
		<-release
		return nil
	}
	t.Cleanup(func() { close(release) })

	c := NewWebhookEventConsumer(nil, svc, newTestLogger(), nil, nil)
	body, _ := json.Marshal(events.WebhookEventPayload{EventID: "evt-timeout"})
	c.dispatch(amqp.Delivery{Acknowledger: &fakeAcknowledger{}, Body: body})
	<-started

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := c.Stop(ctx); err != nil {
		t.Fatalf("Stop returned unexpected error: %v", err)
	}

	svc.mu.Lock()
	flushed := svc.flushed
	ctxErr := svc.flushCtxErr
	hasDeadline := svc.hasDeadline
	svc.mu.Unlock()
	if flushed != 1 {
		t.Fatalf("expected 1 flush, got %d", flushed)
	}
	if ctxErr != nil {
		t.Fatalf("expected live flush ctx during FlushWebhookRuns after stop timeout, got %v", ctxErr)
	}
	if !hasDeadline {
		t.Fatal("expected bounded deadline on fallback flush context")
	}
}

func TestWebhookEventConsumer_ChannelAccessRacingStopIsSafe(t *testing.T) {
	c := NewWebhookEventConsumer(nil, &flushCaptureService{}, newTestLogger(), nil, nil)

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				_ = c.defaultPublish(context.Background(), "q", amqp.Publishing{})
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for j := 0; j < 20; j++ {
			c.chanMu.Lock()
			c.channel = nil
			c.chanMu.Unlock()
		}
	}()
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = c.Stop(context.Background())
	}()
	wg.Wait()
}

func TestWebhookEventConsumer_DeletedTableAcksWithoutRetry(t *testing.T) {
	svc := &fakeWebhookService{
		processFn: func(_ context.Context, _ *events.WebhookEventPayload) error {
			return fmt.Errorf("process: %w", services.ErrWebhookTableDeleted)
		},
	}
	var published []publishedWebhookMsg
	c := NewWebhookEventConsumer(nil, svc, newTestLogger(), nil, nil)
	c.publishFn = func(_ context.Context, queue string, pub amqp.Publishing) error {
		published = append(published, publishedWebhookMsg{queue: queue, pub: pub})
		return nil
	}
	ack := &fakeAcknowledger{}
	body, _ := json.Marshal(events.WebhookEventPayload{EventID: "evt-del", ConfigID: "cfg-1", TableID: "tbl-1"})
	c.handleDelivery(context.Background(), amqp.Delivery{Acknowledger: ack, DeliveryTag: 1, RoutingKey: "webhook.event.incoming", Body: body})

	if ack.acked != 1 || ack.nacked != 0 {
		t.Fatalf("expected Ack=1 Nack=0, got Ack=%d Nack=%d", ack.acked, ack.nacked)
	}
	if len(published) != 0 {
		t.Fatalf("expected no retry or DLQ publish, got %d", len(published))
	}
}

func TestWebhookEventConsumer_GenericNotFoundStillRetries(t *testing.T) {
	svc := &fakeWebhookService{
		processFn: func(_ context.Context, _ *events.WebhookEventPayload) error {
			return backendErrors.NewNotFoundError("workbook not found")
		},
	}
	var published []publishedWebhookMsg
	c := NewWebhookEventConsumer(nil, svc, newTestLogger(), nil, nil)
	c.publishFn = func(_ context.Context, queue string, pub amqp.Publishing) error {
		published = append(published, publishedWebhookMsg{queue: queue, pub: pub})
		return nil
	}
	ack := &fakeAcknowledger{}
	body, _ := json.Marshal(events.WebhookEventPayload{EventID: "evt-nf", ConfigID: "cfg-1", TableID: "tbl-1"})
	c.handleDelivery(context.Background(), amqp.Delivery{Acknowledger: ack, DeliveryTag: 1, RoutingKey: "webhook.event.incoming", Body: body})

	if len(published) != 1 {
		t.Fatalf("expected a retry publish for a non-table NotFound error, got %d", len(published))
	}
}
