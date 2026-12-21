package data

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"gorm.io/gorm"
)

// ==================== WEBHOOK OPERATIONS ====================

// GetWebhooksByWorkspace retrieves webhooks for a workspace with pagination and optional filters
// CountWebhooksByWorkspace returns the total number of webhooks configured in a workspace.
func (m *postgresRepositoryManager) CountWebhooksByWorkspace(ctx context.Context, workspaceID string) (int64, error) {
	var total int64
	if err := m.getDB(ctx).Model(&models.WebhookConfig{}).
		Where("\"workspaceId\" = ?", workspaceID).
		Count(&total).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to count webhooks by workspace")
		return 0, fmt.Errorf("failed to count webhooks by workspace: %w", err)
	}
	return total, nil
}

func (m *postgresRepositoryManager) GetWebhooksByWorkspace(ctx context.Context, workspaceID string, page int, limit int, tableInstanceID string, webhookType models.WebhookDirection) ([]models.WebhookConfig, int, error) {
	var webhooks []models.WebhookConfig
	var total int64

	offset := (page - 1) * limit

	// Build base query
	query := m.db.WithContext(ctx).Model(&models.WebhookConfig{}).Where("\"workspaceId\" = ?", workspaceID)

	// Apply optional filters
	if tableInstanceID != "" {
		query = query.Where("\"tableInstanceId\" = ?", tableInstanceID)
	}
	if webhookType != "" {
		query = query.Where("type = ?", webhookType)
	}

	// Get total count
	if err := query.Count(&total).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to count webhooks")
		return nil, 0, fmt.Errorf("failed to count webhooks: %w", err)
	}

	// Get paginated webhooks with relations
	if err := m.db.WithContext(ctx).
		Preload("TableInstance").
		Preload("Column").
		Where("\"workspaceId\" = ?", workspaceID).
		Scopes(func(db *gorm.DB) *gorm.DB {
			if tableInstanceID != "" {
				db = db.Where("\"tableInstanceId\" = ?", tableInstanceID)
			}
			if webhookType != "" {
				db = db.Where("type = ?", webhookType)
			}
			return db
		}).
		Order("\"createdAt\" DESC").
		Offset(offset).
		Limit(limit).
		Find(&webhooks).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get webhooks")
		return nil, 0, fmt.Errorf("failed to get webhooks: %w", err)
	}

	return webhooks, int(total), nil
}

// GetWebhookByID retrieves a single webhook by ID within a workspace
func (m *postgresRepositoryManager) GetWebhookByID(ctx context.Context, workspaceID string, webhookID string) (*models.WebhookConfig, error) {
	var webhook models.WebhookConfig

	if err := m.db.WithContext(ctx).
		Preload("TableInstance").
		Preload("Column").
		Where("id = ? AND \"workspaceId\" = ?", webhookID, workspaceID).
		First(&webhook).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("webhook not found")
		}
		m.logger.WithError(ctx, err).Error("Failed to get webhook by ID")
		return nil, fmt.Errorf("failed to get webhook: %w", err)
	}

	return &webhook, nil
}

// CreateWebhookConfig creates a new webhook configuration
func (m *postgresRepositoryManager) CreateWebhookConfig(ctx context.Context, webhook *models.WebhookConfig) error {
	if err := m.getDB(ctx).Create(webhook).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to create webhook config")
		return fmt.Errorf("failed to create webhook config: %w", err)
	}
	return nil
}

// UpdateWebhookConfig updates an existing webhook configuration
func (m *postgresRepositoryManager) UpdateWebhookConfig(ctx context.Context, webhookID string, workspaceID string, updates map[string]interface{}) (*models.WebhookConfig, error) {
	var webhook models.WebhookConfig
	if err := m.getDB(ctx).
		Where("id = ? AND \"workspaceId\" = ?", webhookID, workspaceID).
		First(&webhook).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("webhook not found")
		}
		m.logger.WithError(ctx, err).Error("Failed to find webhook for update")
		return nil, fmt.Errorf("failed to find webhook: %w", err)
	}

	if err := m.getDB(ctx).Model(&webhook).Updates(updates).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to update webhook config")
		return nil, fmt.Errorf("failed to update webhook config: %w", err)
	}

	return &webhook, nil
}

// GetWebhookByColumnID retrieves a webhook by its associated column ID
func (m *postgresRepositoryManager) GetWebhookByColumnID(ctx context.Context, columnID string) (*models.WebhookConfig, error) {
	var webhook models.WebhookConfig

	if err := m.db.WithContext(ctx).
		Preload("TableInstance").
		Preload("Column").
		Where("\"columnId\" = ?", columnID).
		First(&webhook).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil // No webhook found for this column
		}
		m.logger.WithError(ctx, err).Error("Failed to get webhook by column ID")
		return nil, fmt.Errorf("failed to get webhook by column ID: %w", err)
	}

	return &webhook, nil
}

// GetWebhooksByTableID retrieves all webhook configurations for a specific table
func (m *postgresRepositoryManager) GetWebhooksByTableID(ctx context.Context, tableInstanceID string) ([]models.WebhookConfig, error) {
	var webhooks []models.WebhookConfig

	if err := m.db.WithContext(ctx).
		Where("\"tableInstanceId\" = ?", tableInstanceID).
		Find(&webhooks).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get webhooks by table ID")
		return nil, fmt.Errorf("failed to get webhooks by table ID: %w", err)
	}

	return webhooks, nil
}

// DeleteWebhookConfig deletes a webhook configuration by ID
func (m *postgresRepositoryManager) DeleteWebhookConfig(ctx context.Context, webhookID string, workspaceID string) error {
	// Verify the webhook exists and belongs to the workspace
	var webhook models.WebhookConfig
	if err := m.db.WithContext(ctx).
		Where("id = ? AND \"workspaceId\" = ?", webhookID, workspaceID).
		First(&webhook).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return fmt.Errorf("webhook not found")
		}
		m.logger.WithError(ctx, err).Error("Failed to find webhook for deletion")
		return fmt.Errorf("failed to find webhook: %w", err)
	}

	// Delete the webhook (cascade will handle WebhookEvent deletion)
	if err := m.db.WithContext(ctx).Delete(&webhook).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to delete webhook config")
		return fmt.Errorf("failed to delete webhook config: %w", err)
	}

	return nil
}

// ==================== WEBHOOK EVENT OPERATIONS ====================

// GetWebhookStatusByTableIDs checks which tables have webhook configurations (batch operation)
func (m *postgresRepositoryManager) GetWebhookStatusByTableIDs(ctx context.Context, tableInstanceIDs []string) (map[string]bool, error) {
	if len(tableInstanceIDs) == 0 {
		return make(map[string]bool), nil
	}

	// Query to get distinct table IDs that have webhooks
	var results []struct {
		TableInstanceID string `gorm:"column:tableInstanceId"`
	}

	if err := m.db.WithContext(ctx).
		Model(&models.WebhookConfig{}).
		Select("DISTINCT \"tableInstanceId\"").
		Where("\"tableInstanceId\" IN ?", tableInstanceIDs).
		Find(&results).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get webhook status by table IDs")
		return nil, fmt.Errorf("failed to get webhook status: %w", err)
	}

	// Build map with results
	statusMap := make(map[string]bool, len(tableInstanceIDs))
	for _, id := range tableInstanceIDs {
		statusMap[id] = false
	}
	for _, result := range results {
		statusMap[result.TableInstanceID] = true
	}

	return statusMap, nil
}

// GetWebhookEventsByWebhookID retrieves webhook events for a specific webhook with pagination
func (m *postgresRepositoryManager) GetWebhookEventsByWebhookID(ctx context.Context, webhookID string, page int, limit int, status models.WebhookEventStatus) ([]models.WebhookEvent, int, error) {
	var events []models.WebhookEvent
	var total int64

	offset := (page - 1) * limit

	// Build base query
	query := m.db.WithContext(ctx).Model(&models.WebhookEvent{}).Where("\"webhookConfigId\" = ?", webhookID)

	// Apply optional status filter
	if status != "" {
		query = query.Where("status = ?", status)
	}

	// Get total count using the base query
	countQuery := query.Session(&gorm.Session{})
	if err := countQuery.Count(&total).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to count webhook events")
		return nil, 0, fmt.Errorf("failed to count webhook events: %w", err)
	}

	// Get paginated events using the same base query
	fetchQuery := query.Session(&gorm.Session{}).
		Order("\"createdAt\" DESC").
		Offset(offset).
		Limit(limit)

	if err := fetchQuery.Find(&events).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get webhook events")
		return nil, 0, fmt.Errorf("failed to get webhook events: %w", err)
	}

	return events, int(total), nil
}

// GetWebhookConfigByIDUnscoped retrieves a webhook config by ID without workspace scoping.
// Used by the public ingest endpoint, which only knows the endpoint ID. Returns nil, nil when not found.
func (m *postgresRepositoryManager) GetWebhookConfigByIDUnscoped(ctx context.Context, webhookID string) (*models.WebhookConfig, error) {
	var webhook models.WebhookConfig
	if err := m.getDB(ctx).Where("id = ?", webhookID).First(&webhook).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		m.logger.WithError(ctx, err).Error("Failed to get webhook config by ID")
		return nil, fmt.Errorf("failed to get webhook config: %w", err)
	}
	return &webhook, nil
}

// ErrWebhookDestinationInactive means the endpoint or its destination can no longer accept events.
var ErrWebhookDestinationInactive = errors.New("webhook destination is inactive")

// CreateWebhookEvent stores a received event only while its destination is live.
func (m *postgresRepositoryManager) CreateWebhookEvent(ctx context.Context, event *models.WebhookEvent) error {
	return m.WithTransaction(ctx, func(txCtx context.Context) error {
		db := m.getDB(txCtx)
		var tableID string
		result := db.Raw(`SELECT t.id FROM "TableInstance" t JOIN "WebhookConfig" w
			ON w."tableInstanceId" = t.id AND w."workspaceId" = t."workspaceId"
			WHERE w.id = ? AND w."isActive" = true AND t."deletedAt" IS NULL FOR SHARE OF t, w`, event.WebhookConfigID).
			Scan(&tableID)
		if result.Error != nil {
			return fmt.Errorf("load webhook destination: %w", result.Error)
		}
		if result.RowsAffected == 0 {
			return ErrWebhookDestinationInactive
		}
		if err := db.Create(event).Error; err != nil {
			m.logger.WithError(ctx, err).Error("Failed to create webhook event")
			return fmt.Errorf("failed to create webhook event: %w", err)
		}
		return nil
	})
}

// GetWebhookEventByID retrieves a webhook event by ID. Returns nil, nil when not found.
func (m *postgresRepositoryManager) GetWebhookEventByID(ctx context.Context, eventID string) (*models.WebhookEvent, error) {
	var event models.WebhookEvent
	if err := m.db.WithContext(ctx).Where("id = ?", eventID).First(&event).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		m.logger.WithError(ctx, err).Error("Failed to get webhook event by ID")
		return nil, fmt.Errorf("failed to get webhook event: %w", err)
	}
	return &event, nil
}

// UpdateWebhookEventStatus sets the status (and error message) of a webhook event
func (m *postgresRepositoryManager) UpdateWebhookEventStatus(ctx context.Context, eventID string, status models.WebhookEventStatus, errorMessage *string) error {
	if err := m.getDB(ctx).Model(&models.WebhookEvent{}).
		Where("id = ?", eventID).
		Updates(map[string]interface{}{
			"status":       status,
			"errorMessage": errorMessage,
			"updatedAt":    time.Now(),
		}).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to update webhook event status")
		return fmt.Errorf("failed to update webhook event status: %w", err)
	}
	return nil
}
