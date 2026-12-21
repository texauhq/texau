package services

import (
	"context"
	"sync"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

const webhookRunFlushTimeout = 2 * time.Minute

// webhookBatchKey groups webhook rows that can share one RunTable call.
type webhookBatchKey struct {
	tableID, userID, workspaceID, orgID string
}

type webhookBatch struct {
	rowIDs   []string
	seen     map[string]struct{}
	eventIDs []string
	timer    *time.Timer
}

// webhookRunBatcher collects row IDs per table and runs them once after window, or as soon as
// maxRows are waiting. In-process only: pending rows of a crashed process are not run (the rows
// themselves are stored and can be run manually).
type webhookRunBatcher struct {
	window  time.Duration
	maxRows int
	flush   func(key webhookBatchKey, rowIDs, eventIDs []string)

	mu      sync.Mutex
	pending map[webhookBatchKey]*webhookBatch
	closed  bool // set by stop; wg.Add only happens under mu while !closed, so never after Wait
	wg      sync.WaitGroup
}

func newWebhookRunBatcher(window time.Duration, maxRows int, flush func(webhookBatchKey, []string, []string)) *webhookRunBatcher {
	return &webhookRunBatcher{window: window, maxRows: maxRows, flush: flush, pending: map[webhookBatchKey]*webhookBatch{}}
}

func (b *webhookRunBatcher) add(key webhookBatchKey, rowID, eventID string) {
	b.mu.Lock()
	if b.closed {
		// Shutting down: nothing will flush later, so run this row now.
		b.mu.Unlock()
		b.flush(key, []string{rowID}, []string{eventID})
		return
	}
	batch := b.pending[key]
	if batch == nil {
		batch = &webhookBatch{seen: map[string]struct{}{}}
		b.pending[key] = batch
		batch.timer = time.AfterFunc(b.window, func() { b.flushKey(key) })
	}
	if _, dup := batch.seen[rowID]; !dup {
		batch.seen[rowID] = struct{}{}
		batch.rowIDs = append(batch.rowIDs, rowID)
	}
	batch.eventIDs = append(batch.eventIDs, eventID)
	full := b.maxRows > 0 && len(batch.rowIDs) >= b.maxRows
	b.mu.Unlock()
	if full {
		go b.flushKey(key)
	}
}

func (b *webhookRunBatcher) flushKey(key webhookBatchKey) {
	b.mu.Lock()
	batch := b.pending[key]
	delete(b.pending, key)
	if batch != nil {
		batch.timer.Stop()
		b.wg.Add(1) // pending is emptied by stop under mu, so a batch found here means !closed
	}
	b.mu.Unlock()
	if batch == nil {
		return
	}
	defer b.wg.Done()
	b.flush(key, batch.rowIDs, batch.eventIDs)
}

// stop flushes every pending batch in parallel and waits for in-progress flushes, bounded by ctx.
// Calling it again is a no-op. Flushes still running when ctx ends are left to finish on their own.
func (b *webhookRunBatcher) stop(ctx context.Context) {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return
	}
	b.closed = true
	pending := b.pending
	b.pending = map[webhookBatchKey]*webhookBatch{}
	var flushes sync.WaitGroup
	for k, batch := range pending {
		batch.timer.Stop()
		flushes.Add(1)
		go func(k webhookBatchKey, batch *webhookBatch) {
			defer flushes.Done()
			b.flush(k, batch.rowIDs, batch.eventIDs)
		}(k, batch)
	}
	b.mu.Unlock()

	done := make(chan struct{})
	go func() { flushes.Wait(); b.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-ctx.Done():
	}
}

// runBatcher returns the batcher, or nil when batching is off (WEBHOOK_RUN_BATCH_WINDOW_MS <= 0).
func (s *service) runBatcher() *webhookRunBatcher {
	s.webhookBatcherOnce.Do(func() {
		if s.config == nil || s.config.WebhookRunBatchWindowMs <= 0 {
			return
		}
		s.webhookBatcher = newWebhookRunBatcher(
			time.Duration(s.config.WebhookRunBatchWindowMs)*time.Millisecond,
			s.config.WebhookRunBatchMaxRows,
			s.flushWebhookRun,
		)
	})
	return s.webhookBatcher
}

// FlushWebhookRuns runs all pending webhook batches (called on shutdown).
func (s *service) FlushWebhookRuns(ctx context.Context) {
	if b := s.runBatcher(); b != nil {
		b.stop(ctx)
	}
}

// flushWebhookRun runs the table once for all batched rows. The rows and events are already
// stored as SUCCESS, so a failed run keeps that status and records the "automatic run failed"
// message on every affected event, exactly like the per-event path did.
func (s *service) flushWebhookRun(key webhookBatchKey, rowIDs, eventIDs []string) {
	ctx, cancel := context.WithTimeout(context.Background(), webhookRunFlushTimeout)
	defer cancel()
	_, err := s.RunTable(ctx, key.tableID, key.userID, key.workspaceID, &requests.RunTableRequest{
		OrganizationID: key.orgID,
		TargetType:     requests.JobTargetTypeRow,
		RowIDs:         rowIDs,
		JobType:        "webhook",
	})
	if err == nil {
		return
	}
	s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
		"table_id":     key.tableID,
		"workspace_id": key.workspaceID,
		"rows":         len(rowIDs),
		"events":       len(eventIDs),
	}).Error("Failed to run table for batched webhook rows")
	msg := webhookRunFailedMessage(err)
	for _, id := range eventIDs {
		if uerr := s.repo.UpdateWebhookEventStatus(ctx, id, models.WebhookEventStatusSuccess, &msg); uerr != nil {
			s.logger.WithError(ctx, uerr).WithFields(map[string]interface{}{"event_id": id}).Error("Failed to record webhook run failure on event")
		}
	}
}
