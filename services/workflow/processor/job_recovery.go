package workflow

import (
	"context"
	"encoding/json"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

const (
	// JobHeartbeatInterval is how often a pod stamps "heartbeatAt" on every job it holds
	// (queued in memory or running).
	JobHeartbeatInterval = 30 * time.Second
	// staleHeartbeatAfter: three missed heartbeats mean no pod holds the job.
	staleHeartbeatAfter = 3 * JobHeartbeatInterval
	// unclaimedQueuedAfter: a queued job no pod has received yet may still wait in RabbitMQ
	// (long deploy, backlog). It gets much longer before it counts as lost.
	unclaimedQueuedAfter = 60 * time.Minute
	// lostJobPage is the page size of the stale job query.
	lostJobPage = 100
	// maxRecoveryAttempts bounds how many times RecoverLostJobs re-drives an interrupted job
	// before failing it permanently.
	maxRecoveryAttempts = 2
	jobPayloadTTL       = 24 * time.Hour
	lostJobError        = "the run was interrupted by a service restart, please run it again"
)

func jobPayloadKey(jobID string) string {
	return "workflow:job:" + jobID + ":payload"
}

func (we *WorkflowExecutor) cacheJobPayload(ctx context.Context, payload *entities.EventPayload) {
	if we.redisClient == nil || payload == nil || payload.JobId == "" {
		return
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return
	}
	_ = we.redisClient.Set(ctx, jobPayloadKey(payload.JobId), string(raw), jobPayloadTTL)
}

// HeartbeatJobs stamps the heartbeat of the jobs this pod holds.
func (we *WorkflowExecutor) HeartbeatJobs(ctx context.Context, jobIDs []string) error {
	return we.dataManager.TouchJobs(ctx, jobIDs)
}

// RecoverLostJobs fails queued or running jobs that no pod holds any more: their messages were
// acked and then lost when a pod stopped. A job is failed only when this sweep and the previous
// one both saw it stale, so one late heartbeat (DB blip, pod busy) never kills a live job.
// The job ends as failed, its "processing" cells as failed, and the table and the backend
// (which releases the queued cells) are notified. A late message for it is then a no-op
// (StartJob only moves a queued job). Not safe for concurrent calls; one sweep loop per pod.
func (we *WorkflowExecutor) RecoverLostJobs(ctx context.Context) []entities.LostJob {
	now := time.Now()
	cutoff := entities.StaleJobCutoff{
		HeartbeatBefore: now.Add(-staleHeartbeatAfter),
		CreatedBefore:   now.Add(-unclaimedQueuedAfter),
	}

	stale := map[string]bool{}
	var lost []entities.LostJob
	afterID := ""
	for {
		jobs, err := we.dataManager.ListStaleJobs(ctx, cutoff, afterID, lostJobPage)
		if err != nil {
			we.logger.WithError(ctx, err).Warn("Lost job sweep: failed to list stale jobs")
			break
		}
		for _, job := range jobs {
			stale[job.ID] = true
			if !we.staleJobs[job.ID] {
				continue // first sighting: confirm on the next sweep
			}
			if job.Attempts < maxRecoveryAttempts {
				if l, ok := we.redriveLostJob(ctx, job, cutoff); ok {
					delete(stale, job.ID)
					lost = append(lost, l)
				}
				continue
			}
			if l, ok := we.failLostJob(ctx, job, cutoff); ok {
				lost = append(lost, l)
			}
		}
		if len(jobs) < lostJobPage {
			break
		}
		afterID = jobs[len(jobs)-1].ID
	}
	we.staleJobs = stale
	return lost
}

// failLostJob claims one stale job (conditional update) and notifies everyone as the job's own
// terminal path would. Returns false when the job ended or heartbeated meanwhile.
func (we *WorkflowExecutor) failLostJob(ctx context.Context, job entities.JobQueue, cutoff entities.StaleJobCutoff) (entities.LostJob, bool) {
	errMsg := lostJobError
	claimed, err := we.dataManager.FailLostJob(ctx, job.ID, job.TableInstanceID, errMsg, cutoff)
	if err != nil {
		we.logger.WithError(ctx, err).WithFields(map[string]any{"job_id": job.ID}).Error("Lost job sweep: failed to fail job")
		return entities.LostJob{}, false
	}
	if !claimed {
		return entities.LostJob{}, false
	}

	we.logger.WithFields(ctx, map[string]any{
		"job_id":            job.ID,
		"table_instance_id": job.TableInstanceID,
		"previous_status":   job.Status,
	}).Warn("Lost job sweep: failed a job no pod was holding")

	userID := ""
	if job.CreatedByUserID != nil {
		userID = *job.CreatedByUserID
	}
	msg := &entities.WorkflowMessage{EventPayload: &entities.EventPayload{
		JobId:           job.ID,
		TableInstanceID: job.TableInstanceID,
		OrganizationID:  job.OrganizationID,
		UserID:          userID,
		SchedulerId:     job.ScheduledJobID,
	}}
	triggerType := "manual"
	if job.ScheduledJobID != nil {
		triggerType = "scheduled"
	}
	startedAt := job.QueuedAt
	if job.StartedAt != nil {
		startedAt = *job.StartedAt
	}
	// The job row has no workspace; the credit release and the slot release both need it.
	table, err := we.dataManager.GetTableInstance(ctx, job.TableInstanceID, []string{"workspaceId"})
	if err != nil {
		we.logger.WithError(ctx, err).WithFields(map[string]any{"job_id": job.ID}).Warn("Lost job sweep: failed to read workspace, slot and credit hold not released")
	} else {
		msg.EventPayload.WorkspaceID = table.WorkspaceID
	}
	we.terminateWorkflow(ctx, msg, entities.JobStatusFailed, entities.TableInstanceStatusError, &errMsg, triggerType, startedAt)
	return entities.LostJob{ID: job.ID, WorkspaceID: msg.EventPayload.WorkspaceID}, true
}

// redriveLostJob validates the cached original EventPayload, atomically claims the stale job
// (when attempts < maxRecoveryAttempts), resets it to queued, and re-publishes to RabbitMQ.
// On Redis payload miss or validation failure it fails closed (failLostJob) so security policies
// and entitlements are never bypassed. If RabbitMQ publish fails after claim, it transitions the
// queued job to failed cleanly so credits and UI state are released.
func (we *WorkflowExecutor) redriveLostJob(ctx context.Context, job entities.JobQueue, cutoff entities.StaleJobCutoff) (entities.LostJob, bool) {
	workspaceID := ""
	table, err := we.dataManager.GetTableInstance(ctx, job.TableInstanceID, []string{"workspaceId"})
	if err != nil {
		we.logger.WithError(ctx, err).WithFields(map[string]any{"job_id": job.ID}).Warn("Lost job sweep: failed to read workspace for re-drive")
	} else {
		workspaceID = table.WorkspaceID
	}

	payload, ok := we.buildRedrivePayload(ctx, job, workspaceID)
	if !ok {
		we.logger.WithFields(ctx, map[string]any{"job_id": job.ID}).Warn("Lost job sweep: cached payload missing, failing closed instead of re-driving")
		return we.failLostJob(ctx, job, cutoff)
	}
	validation := (&entities.WorkflowMessage{EventPayload: &payload}).Validate()
	if !validation.IsValid {
		we.logger.WithFields(ctx, map[string]any{
			"job_id": job.ID,
			"errors": validation.String(),
		}).Error("Lost job sweep: re-drive payload failed validation, failing closed")
		return we.failLostJob(ctx, job, cutoff)
	}

	body, err := json.Marshal(payload)
	if err != nil {
		we.logger.WithError(ctx, err).WithFields(map[string]any{"job_id": job.ID}).Error("Lost job sweep: failed to marshal re-drive payload, failing closed")
		return we.failLostJob(ctx, job, cutoff)
	}

	claimed, err := we.dataManager.RedriveLostJob(ctx, job.ID, job.TableInstanceID, cutoff, maxRecoveryAttempts)
	if err != nil {
		we.logger.WithError(ctx, err).WithFields(map[string]any{"job_id": job.ID}).Error("Lost job sweep: failed to claim job for re-drive")
		return entities.LostJob{}, false
	}
	if !claimed {
		return entities.LostJob{}, false
	}

	if err := we.publishRedrive(ctx, body); err != nil {
		we.logger.WithError(ctx, err).WithFields(map[string]any{"job_id": job.ID}).Error("Lost job sweep: failed to publish re-drive message, failing job")
		we.failClaimedRedriveJob(ctx, job, payload.WorkspaceID)
		return entities.LostJob{ID: job.ID, WorkspaceID: payload.WorkspaceID}, true
	}

	we.logger.WithFields(ctx, map[string]any{
		"job_id":            job.ID,
		"table_instance_id": job.TableInstanceID,
		"attempt":           job.Attempts + 1,
	}).Warn("Lost job sweep: re-drove interrupted job")
	return entities.LostJob{ID: job.ID, WorkspaceID: payload.WorkspaceID}, true
}

func (we *WorkflowExecutor) buildRedrivePayload(ctx context.Context, job entities.JobQueue, workspaceID string) (entities.EventPayload, bool) {
	if we.redisClient == nil {
		return entities.EventPayload{}, false
	}
	var raw string
	if err := we.redisClient.Get(ctx, jobPayloadKey(job.ID), &raw); err != nil || raw == "" {
		return entities.EventPayload{}, false
	}
	var cached entities.EventPayload
	if err := json.Unmarshal([]byte(raw), &cached); err != nil {
		return entities.EventPayload{}, false
	}
	cached.Timestamp = time.Now()
	if cached.WorkspaceID == "" {
		cached.WorkspaceID = workspaceID
	}
	if cached.UserID == "" && job.CreatedByUserID != nil {
		cached.UserID = *job.CreatedByUserID
	}
	return cached, true
}

// failClaimedRedriveJob marks a claimed queued re-drive job failed via FailLostJob (which
// transitions queued -> failed) and calls terminateWorkflow so credits and UI state are released.
func (we *WorkflowExecutor) failClaimedRedriveJob(ctx context.Context, job entities.JobQueue, workspaceID string) {
	errMsg := lostJobError
	future := time.Now().Add(time.Hour)
	_, _ = we.dataManager.FailLostJob(ctx, job.ID, job.TableInstanceID, errMsg, entities.StaleJobCutoff{
		HeartbeatBefore: future,
		CreatedBefore:   future,
	})
	userID := ""
	if job.CreatedByUserID != nil {
		userID = *job.CreatedByUserID
	}
	msg := &entities.WorkflowMessage{EventPayload: &entities.EventPayload{
		JobId:           job.ID,
		TableInstanceID: job.TableInstanceID,
		OrganizationID:  job.OrganizationID,
		WorkspaceID:     workspaceID,
		UserID:          userID,
		SchedulerId:     job.ScheduledJobID,
	}}
	triggerType := "manual"
	if job.ScheduledJobID != nil {
		triggerType = "scheduled"
	}
	startedAt := job.QueuedAt
	if job.StartedAt != nil {
		startedAt = *job.StartedAt
	}
	we.terminateWorkflow(ctx, msg, entities.JobStatusFailed, entities.TableInstanceStatusError, &errMsg, triggerType, startedAt)
}

func (we *WorkflowExecutor) publishRedrive(ctx context.Context, body []byte) error {
	if we.redrivePublish != nil {
		return we.redrivePublish(ctx, body)
	}
	if we.rabbitMQ != nil {
		return we.rabbitMQ.Publish(ctx, body)
	}
	return nil
}
