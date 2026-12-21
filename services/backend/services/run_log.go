package services

import (
	"context"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// ListRuns returns one page of the workspace run log, newest first, and the total run count.
func (s *service) ListRuns(ctx context.Context, workspaceID string, f models.RunLogFilter) ([]models.RunLogEntry, int, error) {
	return s.repo.ListRuns(ctx, workspaceID, f)
}
