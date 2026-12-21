package data

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"gorm.io/gorm"
)

// ==================== INTEGRATION PACKAGE OPERATIONS ====================

// GetActionPackageByKey retrieves an ActionPackage by its package key
func (m *postgresRepositoryManager) GetActionPackageByKey(ctx context.Context, packageKey string) (*models.ActionPackage, error) {
	if packageKey == "" {
		return nil, fmt.Errorf("package key cannot be empty")
	}

	var pkg models.ActionPackage
	if err := m.getDB(ctx).Where("\"packageKey\" = ?", packageKey).First(&pkg).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("package not found: %s", packageKey)
		}
		m.logger.WithError(ctx, err).Error("Failed to get action package by key")
		return nil, fmt.Errorf("failed to get action package: %w", err)
	}

	return &pkg, nil
}

// GetPackagesWithAuthConfig retrieves all ActionPackages that have auth configuration
// This returns any package that can be connected (OAuth or API key)
func (m *postgresRepositoryManager) GetPackagesWithAuthConfig(ctx context.Context) ([]models.ActionPackage, error) {
	var packages []models.ActionPackage

	// Get all active packages where authConfig is not empty/null
	if err := m.getDB(ctx).
		Where("\"isActive\" = ?", true).
		Where("\"authConfig\" IS NOT NULL").
		Where("\"authConfig\" != '{}'::jsonb").
		Order("\"displayName\" ASC").
		Find(&packages).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get packages with auth config")
		return nil, fmt.Errorf("failed to get integration providers: %w", err)
	}

	return packages, nil
}

// GetActionsByPackageID retrieves all actions for a given package ID
func (m *postgresRepositoryManager) GetActionsByPackageID(ctx context.Context, packageID string) ([]models.ActionRegistry, error) {
	if packageID == "" {
		return nil, fmt.Errorf("package ID cannot be empty")
	}

	var actions []models.ActionRegistry
	if err := m.getDB(ctx).
		Where("\"packageId\" = ?", packageID).
		Where("\"isActive\" = ?", true).
		Order("\"displayName\" ASC").
		Find(&actions).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get actions by package ID")
		return nil, fmt.Errorf("failed to get actions: %w", err)
	}

	return actions, nil
}

// ==================== WORKSPACE INTEGRATION CONNECTION OPERATIONS ====================

// GetWorkspaceIntegrationConnection retrieves a connection for a workspace and package
func (m *postgresRepositoryManager) GetWorkspaceIntegrationConnection(ctx context.Context, workspaceID string, packageID string) (*models.WorkspaceApiKey, error) {
	if workspaceID == "" || packageID == "" {
		return nil, fmt.Errorf("workspace ID and package ID are required")
	}

	var apiKey models.WorkspaceApiKey
	if err := m.getDB(ctx).
		Preload("Package").
		Where("\"workspaceId\" = ?", workspaceID).
		Where("\"packageId\" = ?", packageID).
		First(&apiKey).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil // Not found is not an error
		}
		m.logger.WithError(ctx, err).Error("Failed to get workspace integration connection")
		return nil, fmt.Errorf("failed to get integration connection: %w", err)
	}

	return &apiKey, nil
}

// GetWorkspaceIntegrationConnections retrieves all integration connections for a workspace
// If packageID is provided, filters to that specific package
func (m *postgresRepositoryManager) GetWorkspaceIntegrationConnections(ctx context.Context, workspaceID string, packageID string) ([]models.WorkspaceApiKey, error) {
	if workspaceID == "" {
		return nil, fmt.Errorf("workspace ID cannot be empty")
	}

	query := m.getDB(ctx).
		Preload("Package").
		Where("\"workspaceId\" = ?", workspaceID)

	// If packageID is provided, filter by it
	if packageID != "" {
		query = query.Where("\"packageId\" = ?", packageID)
	}

	var apiKeys []models.WorkspaceApiKey
	if err := query.
		Order("\"createdAt\" DESC").
		Find(&apiKeys).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get workspace integration connections")
		return nil, fmt.Errorf("failed to get integration connections: %w", err)
	}

	return apiKeys, nil
}

// CreateWorkspaceApiKey creates a new workspace API key
func (m *postgresRepositoryManager) CreateWorkspaceApiKey(ctx context.Context, apiKey *models.WorkspaceApiKey) error {
	if apiKey == nil {
		return fmt.Errorf("API key cannot be nil")
	}

	if err := m.getDB(ctx).Create(apiKey).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to create workspace API key")
		return fmt.Errorf("failed to create workspace API key: %w", err)
	}

	return nil
}

// UpdateWorkspaceApiKey updates a workspace API key
func (m *postgresRepositoryManager) UpdateWorkspaceApiKey(ctx context.Context, id string, updates map[string]interface{}) error {
	if id == "" {
		return fmt.Errorf("API key ID cannot be empty")
	}

	if err := m.getDB(ctx).
		Model(&models.WorkspaceApiKey{}).
		Where("id = ?", id).
		Updates(updates).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to update workspace API key")
		return fmt.Errorf("failed to update workspace API key: %w", err)
	}

	return nil
}

// DeleteWorkspaceApiKey deletes a workspace API key
func (m *postgresRepositoryManager) DeleteWorkspaceApiKey(ctx context.Context, id string) error {
	if id == "" {
		return fmt.Errorf("API key ID cannot be empty")
	}

	if err := m.getDB(ctx).
		Where("id = ?", id).
		Delete(&models.WorkspaceApiKey{}).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to delete workspace API key")
		return fmt.Errorf("failed to delete workspace API key: %w", err)
	}

	return nil
}

// GetWorkspaceApiKeyByID retrieves a workspace API key by ID
func (m *postgresRepositoryManager) GetWorkspaceApiKeyByID(ctx context.Context, id string) (*models.WorkspaceApiKey, error) {
	if id == "" {
		return nil, fmt.Errorf("API key ID cannot be empty")
	}

	var apiKey models.WorkspaceApiKey
	if err := m.getDB(ctx).
		Preload("Package").
		Where("id = ?", id).
		First(&apiKey).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("API key not found")
		}
		m.logger.WithError(ctx, err).Error("Failed to get workspace API key by ID")
		return nil, fmt.Errorf("failed to get API key: %w", err)
	}

	return &apiKey, nil
}

// GetVerifiedRichAPIWorkspaceKeyID is the DB fallback for the shared
// "richapi:verified:{workspaceID}" Redis flag: returns the WorkspaceApiKey ID for the
// workspace's active, verified RichAPI connection, or gorm.ErrRecordNotFound if the
// workspace has never connected. RichAPI never notifies us of connection changes, so
// this DB row (not a webhook) is the only source of truth once the Redis cache misses.
func (m *postgresRepositoryManager) GetVerifiedRichAPIWorkspaceKeyID(ctx context.Context, workspaceID string) (string, error) {
	var apiKey models.WorkspaceApiKey
	err := m.getDB(ctx).
		Joins(`JOIN "ActionPackage" ON "ActionPackage".id = "OrganizationApiKey"."packageId"`).
		Where(`"OrganizationApiKey"."workspaceId" = ?`, workspaceID).
		Where(`"ActionPackage"."packageKey" = ?`, "richapi").
		Where(`"OrganizationApiKey"."isActive" = ?`, true).
		Where(`"OrganizationApiKey"."verificationStatus" = ?`, models.VerificationStatusVerified).
		First(&apiKey).Error
	if err != nil {
		return "", err
	}
	return apiKey.ID, nil
}

// GetWorkspaceApiKeyByIDAndWorkspace retrieves a workspace API key by ID and workspace ID.
// The error wraps gorm.ErrRecordNotFound when the workspace has no such key.
func (m *postgresRepositoryManager) GetWorkspaceApiKeyByIDAndWorkspace(ctx context.Context, id string, workspaceID string) (*models.WorkspaceApiKey, error) {
	if id == "" || workspaceID == "" {
		return nil, fmt.Errorf("API key ID and workspace ID are required")
	}
	// Postgres reports an id that is no UUID as a query error; no row can have it.
	if _, err := uuid.Parse(id); err != nil {
		return nil, fmt.Errorf("API key not found in workspace: %w", gorm.ErrRecordNotFound)
	}

	var apiKey models.WorkspaceApiKey
	if err := m.getDB(ctx).
		Preload("Package").
		Where("id = ?", id).
		Where("\"workspaceId\" = ?", workspaceID).
		First(&apiKey).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("API key not found in workspace: %w", err)
		}
		m.logger.WithError(ctx, err).Error("Failed to get workspace API key")
		return nil, fmt.Errorf("failed to get API key: %w", err)
	}

	return &apiKey, nil
}

// GetKeyDependents returns the display names of live columns in the workspace whose
// accountId is keyID, and the names of live schedules on the tables holding those columns.
func (m *postgresRepositoryManager) GetKeyDependents(ctx context.Context, workspaceID, keyID string) ([]string, []string, error) {
	columns := []string{}
	if err := m.getDB(ctx).Raw(`
		SELECT DISTINCT tc."displayName" FROM "TableColumn" tc
		JOIN "TableInstance" ti ON ti.id = tc."tableInstanceId"
		WHERE ti."workspaceId" = ? AND tc."accountId" = ?
		  AND tc."deletedAt" IS NULL AND ti."deletedAt" IS NULL
		ORDER BY tc."displayName"`, workspaceID, keyID).Scan(&columns).Error; err != nil {
		return nil, nil, fmt.Errorf("failed to list key columns: %w", err)
	}

	schedules := []string{}
	if err := m.getDB(ctx).Raw(`
		SELECT DISTINCT sj.name FROM "ScheduledJob" sj
		WHERE sj."workspaceId" = ? AND sj."deletedAt" IS NULL
		  AND sj."tableInstanceId" IN (
		    SELECT tc."tableInstanceId" FROM "TableColumn" tc
		    WHERE tc."accountId" = ? AND tc."deletedAt" IS NULL)
		ORDER BY sj.name`, workspaceID, keyID).Scan(&schedules).Error; err != nil {
		return nil, nil, fmt.Errorf("failed to list key schedules: %w", err)
	}
	return columns, schedules, nil
}
