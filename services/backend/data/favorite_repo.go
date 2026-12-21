package data

import (
	"context"
	"fmt"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// CreateFavorite creates a new favorite
func (m *postgresRepositoryManager) CreateFavorite(ctx context.Context, favorite *models.Favorite) error {
	if err := m.getDB(ctx).Create(favorite).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to create favorite")
		return fmt.Errorf("failed to create favorite: %w", err)
	}
	return nil
}

// DeleteFavorite deletes a favorite
func (m *postgresRepositoryManager) DeleteFavorite(ctx context.Context, userID string, workspaceID string, itemType models.FavoriteItemType, itemID string) error {
	result := m.getDB(ctx).
		Where("\"userId\" = ? AND \"workspaceId\" = ? AND \"itemType\" = ? AND \"itemId\" = ?",
			userID, workspaceID, itemType, itemID).
		Delete(&models.Favorite{})

	if result.Error != nil {
		m.logger.WithError(ctx, result.Error).Error("Failed to delete favorite")
		return fmt.Errorf("failed to delete favorite: %w", result.Error)
	}

	return nil
}

// CheckIsFavorite checks if an item is favorited by a user in a workspace
func (m *postgresRepositoryManager) CheckIsFavorite(ctx context.Context, userID string, workspaceID string, itemType models.FavoriteItemType, itemID string) (bool, error) {
	var count int64
	err := m.getDB(ctx).
		Model(&models.Favorite{}).
		Where("\"userId\" = ? AND \"workspaceId\" = ? AND \"itemType\" = ? AND \"itemId\" = ?",
			userID, workspaceID, itemType, itemID).
		Count(&count).Error

	if err != nil {
		m.logger.WithError(ctx, err).Error("Failed to check favorite status")
		return false, fmt.Errorf("failed to check favorite status: %w", err)
	}

	return count > 0, nil
}

// GetFavoritesByItemIDs checks favorite status for multiple items at once
// Returns a map of itemID -> isFavorite
func (m *postgresRepositoryManager) GetFavoritesByItemIDs(ctx context.Context, userID string, workspaceID string, itemType models.FavoriteItemType, itemIDs []string) (map[string]bool, error) {
	if len(itemIDs) == 0 {
		return make(map[string]bool), nil
	}

	// Query returns itemId as an array directly from database
	var favoriteItemIDs []string
	err := m.getDB(ctx).
		Model(&models.Favorite{}).
		Where("\"userId\" = ? AND \"workspaceId\" = ? AND \"itemType\" = ? AND \"itemId\" IN ?",
			userID, workspaceID, itemType, itemIDs).
		Pluck("\"itemId\"", &favoriteItemIDs).Error

	if err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get favorites by item IDs")
		return nil, fmt.Errorf("failed to get favorites by item IDs: %w", err)
	}

	// Build map
	result := make(map[string]bool)
	for _, itemID := range favoriteItemIDs {
		result[itemID] = true
	}

	// Set false for items not found
	for _, itemID := range itemIDs {
		if _, exists := result[itemID]; !exists {
			result[itemID] = false
		}
	}

	return result, nil
}

// GetFavoriteItemIDs gets all item IDs of a specific type that are favorited by a user in a workspace
func (m *postgresRepositoryManager) GetFavoriteItemIDs(ctx context.Context, userID string, workspaceID string, itemType models.FavoriteItemType) ([]string, error) {
	var itemIDs []string
	err := m.getDB(ctx).
		Model(&models.Favorite{}).
		Where("\"userId\" = ? AND \"workspaceId\" = ? AND \"itemType\" = ?", userID, workspaceID, itemType).
		Pluck("\"itemId\"", &itemIDs).Error

	if err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get favorite item IDs")
		return nil, fmt.Errorf("failed to get favorite item IDs: %w", err)
	}

	return itemIDs, nil
}
