package ratelimit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
)

// DripResumePendingKey is the Redis ZSET holding due workflow:drip_resume payloads (score = resumeAt unix s).
const DripResumePendingKey = "workflow:drip_resume:pending"

type redisDripScheduler struct {
	redisClient clients.RedisClient
	logger      *clients.Logger
}

// NewRedisDripScheduler creates a Redis-backed DripScheduler for non-blocking workflow:drip_resume scheduling.
func NewRedisDripScheduler(redisClient clients.RedisClient, logger *clients.Logger) DripScheduler {
	return &redisDripScheduler{
		redisClient: redisClient,
		logger:      logger,
	}
}

// The backend scheduler currently reconstructs the workflow from a payload without reloading
// AgentGrantID or attaching models.ActorAgent + AgentPolicy to RunTable's context. Keep
// restricted runs off that queue until handleWorkflowDripResume reconstructs full agent authz.
var errRestrictedDripResume = errors.New("restricted caller cannot use the backend drip resume queue")

func (s *redisDripScheduler) ScheduleDripResume(ctx context.Context, payload DripResumePayload, delay time.Duration) error {
	if payload.AgentRestricted || payload.AgentGrantID != "" || len(payload.AgentApprovedColumnIDs) > 0 {
		return errRestrictedDripResume
	}
	if s.redisClient == nil || s.redisClient.RawClient() == nil {
		return fmt.Errorf("redis client unavailable for workflow:drip_resume")
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal drip_resume payload: %w", err)
	}
	score := float64(payload.ResumeAt)
	if score <= 0 {
		score = float64(time.Now().UTC().Add(delay).Unix())
	}
	if err := s.redisClient.RawClient().ZAdd(ctx, DripResumePendingKey, redis.Z{
		Score:  score,
		Member: string(raw),
	}).Err(); err != nil {
		return fmt.Errorf("failed to enqueue workflow:drip_resume: %w", err)
	}
	if s.logger != nil {
		s.logger.WithFields(ctx, map[string]interface{}{
			"task_type": DripResumeTaskType,
			"job_id":    payload.JobID,
			"row_id":    payload.RowID,
			"column_id": payload.ColumnID,
			"delay_ms":  delay.Milliseconds(),
			"resume_at": payload.ResumeAt,
		}).Info("Enqueued non-blocking workflow:drip_resume")
	}
	return nil
}
