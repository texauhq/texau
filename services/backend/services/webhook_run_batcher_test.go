package services

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// A row added after stop must run immediately instead of being lost in a map nobody flushes.
func TestWebhookRunBatcher_AddAfterStopFlushesInline(t *testing.T) {
	rec := &batchRecorder{}
	b := newWebhookRunBatcher(time.Hour, 100, rec.flush)
	b.stop(context.Background())
	b.add(batchKeyA, "late", "e")
	if calls := rec.snapshot(); len(calls) != 1 || fmt.Sprint(calls[0].rows) != "[late]" {
		t.Fatalf("late row not flushed inline: %+v", calls)
	}
}

// Concurrent add/stop must not Add to the WaitGroup after Wait; run with -race.
func TestWebhookRunBatcher_ConcurrentAddAndStop(t *testing.T) {
	var flushed int32
	for i := 0; i < 50; i++ {
		b := newWebhookRunBatcher(time.Millisecond, 2, func(_ webhookBatchKey, rows, _ []string) {
			atomic.AddInt32(&flushed, int32(len(rows)))
		})
		var wg sync.WaitGroup
		for j := 0; j < 8; j++ {
			wg.Add(1)
			go func(j int) { defer wg.Done(); b.add(batchKeyA, fmt.Sprintf("r%d", j), "e") }(j)
		}
		b.stop(context.Background())
		wg.Wait()
	}
	if atomic.LoadInt32(&flushed) != 50*8 {
		t.Fatalf("lost rows: flushed %d, want %d", flushed, 50*8)
	}
}

// Stop returns when ctx ends even if a flush hangs.
func TestWebhookRunBatcher_StopBoundedByContext(t *testing.T) {
	block := make(chan struct{})
	defer close(block)
	b := newWebhookRunBatcher(time.Hour, 100, func(webhookBatchKey, []string, []string) { <-block })
	b.add(batchKeyA, "r1", "e1")
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	b.stop(ctx)
	if time.Since(start) > 2*time.Second {
		t.Fatal("stop ignored ctx")
	}
}

// The upsert lock must make find+write atomic per key: without it several goroutines see "no row".
func TestLockWebhookUpsert_SerializesCheckThenAct(t *testing.T) {
	svc := newWebhookTestService(newWebhookRepo(newWebhookConfig(models.Base64JSONB{}, models.Base64JSONB{})), &webhookProducerFake{})
	var rows int32
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, unlock, err := svc.lockWebhookUpsert(context.Background(), whTableID, whEmailCol, "a@example.com")
			if err != nil {
				t.Error(err)
				return
			}
			defer unlock()
			if atomic.LoadInt32(&rows) == 0 { // find
				time.Sleep(5 * time.Millisecond)
				atomic.AddInt32(&rows, 1) // insert
			}
		}()
	}
	wg.Wait()
	if rows != 1 {
		t.Fatalf("expected one inserted row, got %d", rows)
	}
}

type batchCall struct {
	key  webhookBatchKey
	rows []string
}

type batchRecorder struct {
	mu    sync.Mutex
	calls []batchCall
}

func (r *batchRecorder) flush(k webhookBatchKey, rows, _ []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, batchCall{k, append([]string(nil), rows...)})
}

func (r *batchRecorder) snapshot() []batchCall {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]batchCall(nil), r.calls...)
}

var batchKeyA = webhookBatchKey{tableID: "t1", userID: "u", workspaceID: "w"}

func TestWebhookRunBatcher_FlushesBySize(t *testing.T) {
	rec := &batchRecorder{}
	b := newWebhookRunBatcher(time.Hour, 3, rec.flush)
	for i := 0; i < 3; i++ {
		b.add(batchKeyA, fmt.Sprintf("r%d", i), fmt.Sprintf("e%d", i))
	}
	deadline := time.Now().Add(2 * time.Second)
	for len(rec.snapshot()) == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	calls := rec.snapshot()
	if len(calls) != 1 || len(calls[0].rows) != 3 {
		t.Fatalf("expected one flush of 3 rows, got %+v", calls)
	}
}

func TestWebhookRunBatcher_FlushesByTimeOncePerTable(t *testing.T) {
	rec := &batchRecorder{}
	b := newWebhookRunBatcher(30*time.Millisecond, 100, rec.flush)
	other := webhookBatchKey{tableID: "t2", userID: "u", workspaceID: "w"}
	b.add(batchKeyA, "r1", "e1")
	b.add(batchKeyA, "r2", "e2")
	b.add(batchKeyA, "r2", "e3") // same row updated twice: run once
	b.add(other, "r9", "e4")
	time.Sleep(200 * time.Millisecond)
	calls := rec.snapshot()
	if len(calls) != 2 {
		t.Fatalf("expected one flush per table, got %+v", calls)
	}
	sort.Slice(calls, func(i, j int) bool { return calls[i].key.tableID < calls[j].key.tableID })
	if fmt.Sprint(calls[0].rows) != "[r1 r2]" || fmt.Sprint(calls[1].rows) != "[r9]" {
		t.Fatalf("unexpected rows: %+v", calls)
	}
}

func TestWebhookRunBatcher_StopFlushesPendingOnce(t *testing.T) {
	rec := &batchRecorder{}
	b := newWebhookRunBatcher(time.Hour, 100, rec.flush)
	b.add(batchKeyA, "r1", "e1")
	b.add(batchKeyA, "r2", "e2")
	b.stop(context.Background())
	b.stop(context.Background())
	calls := rec.snapshot()
	if len(calls) != 1 || fmt.Sprint(calls[0].rows) != "[r1 r2]" {
		t.Fatalf("expected one flush with both rows, got %+v", calls)
	}
}
