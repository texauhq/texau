package services

import (
	"context"
	"fmt"
	"strconv"
	"time"
)

const (
	storagePruneBatchSize    = 5000
	storagePruneMaxBatches   = 20
	workspaceDbBytesCacheTTL = 2 * time.Hour
)

// PruneExpiredRawLogs clears expired CellData raw payload logs (rowResponse / waterfallExecutionLog)
// and deletes expired WebhookEvent rows according to each workspace's plan retention days.
// Workspaces on self_host_plan (nil retention days) are skipped.
func (s *service) PruneExpiredRawLogs(ctx context.Context) error {
	entitlements, err := s.repo.ListAllWorkspaceEntitlements(ctx)
	if err != nil {
		return fmt.Errorf("failed to list workspace entitlements for pruning: %w", err)
	}

	now := time.Now().UTC()
	var totalCellsPruned, totalWebhooksPruned int64

	for _, ent := range entitlements {
		if ent.IsSelfHost() {
			continue
		}
		if ent.RawLogRetentionDays != nil && *ent.RawLogRetentionDays > 0 {
			cutoff := now.AddDate(0, 0, -*ent.RawLogRetentionDays)
			for batch := 0; batch < storagePruneMaxBatches; batch++ {
				n, pErr := s.repo.PruneExpiredCellRawLogs(ctx, ent.WorkspaceID, cutoff, storagePruneBatchSize)
				if pErr != nil {
					s.logger.WithError(ctx, pErr).WithFields(map[string]interface{}{
						"workspace_id": ent.WorkspaceID,
					}).Warn("Failed to prune expired cell raw logs")
					break
				}
				totalCellsPruned += n
				if n < storagePruneBatchSize {
					break
				}
			}
		}

		if ent.WebhookRetentionDays != nil && *ent.WebhookRetentionDays > 0 {
			cutoff := now.AddDate(0, 0, -*ent.WebhookRetentionDays)
			for batch := 0; batch < storagePruneMaxBatches; batch++ {
				n, pErr := s.repo.PruneExpiredWebhookEvents(ctx, ent.WorkspaceID, cutoff, storagePruneBatchSize)
				if pErr != nil {
					s.logger.WithError(ctx, pErr).WithFields(map[string]interface{}{
						"workspace_id": ent.WorkspaceID,
					}).Warn("Failed to prune expired webhook events")
					break
				}
				totalWebhooksPruned += n
				if n < storagePruneBatchSize {
					break
				}
			}
		}
	}

	s.logger.WithFields(ctx, map[string]interface{}{
		"cells_pruned":          totalCellsPruned,
		"webhook_events_pruned": totalWebhooksPruned,
	}).Info("Completed daily raw log and webhook retention prune")
	return nil
}

// MeterWorkspaceStorageBytes computes approximate DB storage bytes and S3 object bytes per
// workspace and caches totals in Redis (`quota:ws:{wsID}:db_bytes` and `quota:ws:{wsID}:s3_bytes`)
// for fast write-path enforcement.
func (s *service) MeterWorkspaceStorageBytes(ctx context.Context) error {
	if s.redisClient == nil {
		return nil
	}
	totals, err := s.repo.EstimateWorkspaceDbBytes(ctx)
	if err != nil {
		return fmt.Errorf("failed to meter workspace DB bytes: %w", err)
	}
	for wsID, bytesUsed := range totals {
		if err := s.redisClient.Set(ctx, workspaceDbBytesRedisKey(wsID), strconv.FormatInt(bytesUsed, 10), workspaceDbBytesCacheTTL); err != nil {
			s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"workspace_id": wsID,
			}).Warn("Failed to cache workspace DB byte usage")
		}
	}

	if s.s3Client != nil {
		entitlements, lErr := s.repo.ListAllWorkspaceEntitlements(ctx)
		if lErr != nil {
			s.logger.WithError(ctx, lErr).Warn("Failed to list workspace entitlements for S3 byte metering")
			return nil
		}
		for _, ent := range entitlements {
			if ent.IsSelfHost() || ent.WorkspaceID == "" {
				continue
			}
			csvBytes, cErr := s.s3Client.SumPrefixBytes(ctx, ent.WorkspaceID+"/")
			if cErr != nil {
				s.logger.WithError(ctx, cErr).WithFields(map[string]interface{}{
					"workspace_id": ent.WorkspaceID,
				}).Warn("Failed to meter CSV S3 bytes")
				continue
			}
			whBytes, wErr := s.s3Client.SumPrefixBytes(ctx, "webhooks/"+ent.WorkspaceID+"/")
			if wErr != nil {
				s.logger.WithError(ctx, wErr).WithFields(map[string]interface{}{
					"workspace_id": ent.WorkspaceID,
				}).Warn("Failed to meter webhook S3 bytes")
				continue
			}
			totalS3 := csvBytes + whBytes
			if sErr := s.redisClient.Set(ctx, workspaceS3BytesRedisKey(ent.WorkspaceID), strconv.FormatInt(totalS3, 10), workspaceDbBytesCacheTTL); sErr != nil {
				s.logger.WithError(ctx, sErr).WithFields(map[string]interface{}{
					"workspace_id": ent.WorkspaceID,
				}).Warn("Failed to cache workspace S3 byte usage")
			}
		}
	}
	return nil
}
