package services

import (
	"context"
	"net/http"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

// ListTrash returns the workspace's workbooks and tables that can still be restored.
func (s *service) ListTrash(ctx context.Context, workspaceID string) ([]models.TrashItem, error) {
	return s.repo.ListTrash(ctx, workspaceID, time.Now().Add(-data.TrashRetention))
}

// RestoreWorkbook brings back a deleted workbook and the tables deleted with it.
func (s *service) RestoreWorkbook(ctx context.Context, workspaceID, workbookID string) (*models.Workbook, error) {
	// Restored tables count against the plan: there must be room for all of them.
	n, err := s.repo.CountWorkbookTablesToRestore(ctx, workbookID, workspaceID, time.Now().Add(-data.TrashRetention))
	if err != nil {
		return nil, err
	}
	if err := s.checkTableCapacity(ctx, workspaceID, n); err != nil {
		return nil, backendErrors.NewDomainError(backendErrors.CodeQuotaExceeded, err.Error(), http.StatusForbidden, nil)
	}
	if err := s.repo.RestoreWorkbook(ctx, workbookID, workspaceID, time.Now().Add(-data.TrashRetention)); err != nil {
		return nil, err
	}
	return s.repo.GetWorkbookByID(ctx, workbookID, workspaceID)
}
