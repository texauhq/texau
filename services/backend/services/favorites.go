package services

import (
	"context"
	"fmt"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

// ToggleFavorite toggles favorite status for any item type
// Returns true if favorited, false if unfavorited
func (s *service) ToggleFavorite(ctx context.Context, userID string, workspaceID string, itemType models.FavoriteItemType, itemID string) (bool, error) {
	// Validate item exists based on type
	var err error
	switch itemType {
	case models.FavoriteItemTypeTableTemplate:
		var template *models.TableTemplate
		template, err = s.repo.GetTemplateByID(ctx, itemID)
		if err != nil {
			return false, fmt.Errorf("template not found: %w", err)
		}
		if !isTemplateVisibleToWorkspace(template, workspaceID) {
			return false, backenderr.NewNotFoundError("template not found")
		}
	case models.FavoriteItemTypePrompt:
		_, err = s.repo.GetPromptByID(ctx, workspaceID, s.config.TexauWorkspaceID, itemID)
		if err != nil {
			return false, fmt.Errorf("prompt not found: %w", err)
		}
	case models.FavoriteItemTypeTableInstance:
		_, err = s.repo.GetTableByID(ctx, itemID, workspaceID)
		if err != nil {
			return false, fmt.Errorf("table not found: %w", err)
		}
	case models.FavoriteItemTypeWorkbook:
		_, err = s.repo.GetWorkbookByID(ctx, itemID, workspaceID)
		if err != nil {
			return false, fmt.Errorf("workbook not found: %w", err)
		}
	case models.FavoriteItemTypeWaterfallTemplate:
		return false, fmt.Errorf("waterfall template favorites not yet implemented")
	default:
		return false, fmt.Errorf("invalid item type: %s", itemType)
	}

	// Check current status and toggle
	isFavorite, err := s.repo.CheckIsFavorite(ctx, userID, workspaceID, itemType, itemID)
	if err != nil {
		return false, err
	}

	if isFavorite {
		// Unfavorite
		err = s.repo.DeleteFavorite(ctx, userID, workspaceID, itemType, itemID)
		return false, err
	}

	// Favorite
	now := time.Now()
	favorite := &models.Favorite{
		UserID:      userID,
		WorkspaceID: workspaceID,
		ItemType:    itemType,
		ItemID:      itemID,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	err = s.repo.CreateFavorite(ctx, favorite)
	return true, err
}

// CheckIsFavorite checks if an item is favorited by the user
func (s *service) CheckIsFavorite(ctx context.Context, userID string, workspaceID string, itemType models.FavoriteItemType, itemID string) (bool, error) {
	return s.repo.CheckIsFavorite(ctx, userID, workspaceID, itemType, itemID)
}
