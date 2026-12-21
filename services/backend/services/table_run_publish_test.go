package services

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/gateway"
	"github.com/texauhq/texau-v3-workflows/services/backend/gateway/interfaces"
)

// releasedHolds records the credit holds released through TrackQuotaJobFailed.
type releasedHolds struct {
	interfaces.QuotaService
	jobIDs []string
}

func (q *releasedHolds) TrackQuotaJobFailed(_ context.Context, _, _, _, jobID string) (*interfaces.CancelDecision, error) {
	q.jobIDs = append(q.jobIDs, jobID)
	return &interfaces.CancelDecision{}, nil
}

// failNthProducer fails the publish with the given 1-based index.
type failNthProducer struct {
	stubEventProducer
	failAt int
	calls  int
}

func (p *failNthProducer) PublishTableExecution(_ context.Context, _ *events.TableExecutionPayload) error {
	p.calls++
	if p.calls == p.failAt {
		return errors.New("broker down")
	}
	return nil
}

type statusRepo struct {
	releaseRepo
	statuses map[string]string
}

func (r *statusRepo) BulkUpdateJobStatus(_ context.Context, jobIDs []string, status string) error {
	for _, id := range jobIDs {
		r.statuses[id] = status
	}
	return nil
}

// When batch 2 of 3 fails to publish, the run reports an error, so batch 1 must not keep
// running and none of the three jobs may stay queued.
func TestPublishJobBatches_FailureStopsEveryBatch(t *testing.T) {
	repo := &statusRepo{statuses: map[string]string{}}
	quota := &releasedHolds{}
	svc := &service{
		repo:          repo,
		eventProducer: &failNthProducer{failAt: 2},
		redisClient:   &stubRedisClient{},
		gateway:       &gateway.Gateway{QuotaService: quota},
		logger:        clients.NewLogger(&entities.Config{LogLevel: "error"}),
	}
	batches := []JobBatch{
		{JobID: "j1", Payload: &events.TableExecutionPayload{}},
		{JobID: "j2", Payload: &events.TableExecutionPayload{}},
		{JobID: "j3", Payload: &events.TableExecutionPayload{}},
	}

	err := svc.publishJobBatches(context.Background(), batches)

	require.Error(t, err)
	require.Equal(t, map[string]string{"j1": "cancelled", "j2": "failed", "j3": "failed"}, repo.statuses)
	require.ElementsMatch(t, []string{"j1", "j2", "j3"}, flatten(repo.released))
	// The jobs that never reached the workflow give their credit hold back now; j1 gives its
	// back when the workflow ends it.
	require.ElementsMatch(t, []string{"j2", "j3"}, quota.jobIDs)
}

func flatten(ids [][]string) []string {
	var out []string
	for _, group := range ids {
		out = append(out, group...)
	}
	return out
}

// ctxCheckRepo records whether each cleanup call got a context that was still usable.
type ctxCheckRepo struct {
	statusRepo
	deadCtx []string
}

func (r *ctxCheckRepo) BulkUpdateJobStatus(ctx context.Context, jobIDs []string, status string) error {
	if ctx.Err() != nil {
		r.deadCtx = append(r.deadCtx, "status:"+status)
		return ctx.Err()
	}
	return r.statusRepo.BulkUpdateJobStatus(ctx, jobIDs, status)
}

func (r *ctxCheckRepo) ReleaseQueuedCells(ctx context.Context, jobIDs []string) error {
	if ctx.Err() != nil {
		r.deadCtx = append(r.deadCtx, "release")
		return ctx.Err()
	}
	return r.statusRepo.ReleaseQueuedCells(ctx, jobIDs)
}

type ctxCheckQuota struct {
	releasedHolds
	dead int
}

func (q *ctxCheckQuota) TrackQuotaJobFailed(ctx context.Context, a, b, c, jobID string) (*interfaces.CancelDecision, error) {
	if ctx.Err() != nil {
		q.dead++
		return nil, ctx.Err()
	}
	return q.releasedHolds.TrackQuotaJobFailed(ctx, a, b, c, jobID)
}

// R5-m1: when the hard time limit of a token's table lock ends the request context in the
// middle of publishing, the cleanup (cancel/fail the jobs, release credit holds and queued
// cells) still runs, on a fresh short-lived context rather than the expired one.
func TestPublishJobBatches_CleanupAfterDeadlineUsesFreshContext(t *testing.T) {
	repo := &ctxCheckRepo{statusRepo: statusRepo{statuses: map[string]string{}}}
	quota := &ctxCheckQuota{}
	svc := &service{
		repo:          repo,
		eventProducer: &failNthProducer{failAt: 2},
		redisClient:   &stubRedisClient{},
		gateway:       &gateway.Gateway{QuotaService: quota},
		logger:        clients.NewLogger(&entities.Config{LogLevel: "error"}),
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // the deadline has passed by the time the publish fails
	err := svc.publishJobBatches(ctx, []JobBatch{
		{JobID: "j1", Payload: &events.TableExecutionPayload{}},
		{JobID: "j2", Payload: &events.TableExecutionPayload{}},
	})
	require.Error(t, err)
	require.Empty(t, repo.deadCtx)
	require.Zero(t, quota.dead)
	require.Equal(t, map[string]string{"j1": "cancelled", "j2": "failed"}, repo.statuses)
	require.Equal(t, []string{"j2"}, quota.jobIDs)
}

type jobRecordRepo struct {
	nopRepo
	created []*models.JobQueue
	dead    int
}

func (r *jobRecordRepo) CreateJobQueue(ctx context.Context, job *models.JobQueue) error {
	if ctx.Err() != nil {
		r.dead++
		return ctx.Err()
	}
	r.created = append(r.created, job)
	return nil
}

// R5-m1: the failed-run record is written even when the run's context has run out.
func TestRecordFailedRunStart_WritesOnFreshContext(t *testing.T) {
	repo := &jobRecordRepo{}
	svc := &service{repo: repo, logger: clients.NewLogger(&entities.Config{LogLevel: "error"})}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	svc.recordFailedRunStart(ctx, "t1", "ws", "u1", &requests.RunTableRequest{TargetType: requests.JobTargetTypeCell}, "busy")
	require.Zero(t, repo.dead)
	require.Len(t, repo.created, 1)
	require.Equal(t, "failed", repo.created[0].Status)
}
