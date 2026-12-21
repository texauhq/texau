package data

import (
	"context"
	"fmt"
	"strings"

	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// GetTableColumns retrieves all columns for a table instance, ordered by columnOrder
func (m *PostgresManager) GetTableColumns(ctx context.Context, tableInstanceID string) ([]*entities.TableColumn, error) {
	// Start tracing span
	spanCtx, span := m.startDataOperationSpan(ctx, "get_table_columns")
	defer m.endSpan(span)
	ctx = spanCtx

	m.setSpanAttribute(span, "db.table_instance_id", tableInstanceID)

	var columns []*entities.TableColumn
	err := m.DB.WithContext(ctx).
		Where("\"tableInstanceId\" = ?", tableInstanceID).
		Where("\"deletedAt\" IS NULL").
		Order("\"columnOrder\" ASC").
		Find(&columns).Error

	if err != nil {
		m.Logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"table_instance_id": tableInstanceID,
		}).Error("Failed to get TableColumns")
		m.setSpanError(span, err)
		return nil, fmt.Errorf("failed to get table_columns: %w", err)
	}

	m.setSpanAttribute(span, "db.column_count", len(columns))

	m.Logger.WithFields(ctx, map[string]interface{}{
		"table_instance_id": tableInstanceID,
		"column_count":      len(columns),
	}).Debug("Retrieved TableColumns")

	return columns, nil
}

// GetTableInstance fetches a partial TableInstance row, selecting only the given fields.
// Pass fields containing "columnMapping" and/or "workspaceId" as needed.
// The caller is responsible for parsing any JSON fields in the returned data.
func (m *PostgresManager) GetTableInstance(ctx context.Context, tableInstanceID string, fields []string) (*entities.TableInstanceData, error) {
	var result struct {
		ColumnMapping string `gorm:"column:columnMapping"`
		WorkspaceID   string `gorm:"column:workspaceId"`
		Name          string `gorm:"column:name"`
	}

	quotedFields := make([]string, len(fields))
	for i, f := range fields {
		quotedFields[i] = `"` + f + `"`
	}

	err := m.DB.WithContext(ctx).
		Table("public.\"TableInstance\"").
		Select(strings.Join(quotedFields, ", ")).
		Where("id = ?", tableInstanceID).
		First(&result).Error

	if err != nil {
		m.Logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"table_instance_id": tableInstanceID,
		}).Error("Failed to get TableInstance")
		return nil, fmt.Errorf("failed to get table_instance: %w", err)
	}

	m.Logger.WithFields(ctx, map[string]interface{}{
		"table_instance_id": tableInstanceID,
		"workspace_id":      result.WorkspaceID,
	}).Debug("Retrieved TableInstance")

	return &entities.TableInstanceData{
		ColumnMappingJSON: result.ColumnMapping,
		WorkspaceID:       result.WorkspaceID,
		Name:              result.Name,
	}, nil
}

// UpdateDatasourceOffset patches the live config only when its current cursor matches expected.
func (m *PostgresManager) UpdateDatasourceOffset(ctx context.Context, columnID, expected, next string) (bool, error) {
	result := m.DB.WithContext(ctx).Exec(`
		UPDATE "TableColumn"
		SET "datasourceConfig" = jsonb_set(COALESCE("datasourceConfig", '{}'::jsonb), '{current_offset}', to_jsonb(?::text), true)
		WHERE id = ? AND "deletedAt" IS NULL
		  AND COALESCE("datasourceConfig"->>'current_offset', '') = ?
	`, next, columnID, expected)
	if result.Error != nil {
		return false, fmt.Errorf("failed to advance datasource offset: %w", result.Error)
	}
	return result.RowsAffected > 0, nil
}

// MarkColumnActionUsageIncremented atomically sets actionUsageIncremented=true on the column
// and increments usageCount on the ActionRegistry row — only if not already incremented.
func (m *PostgresManager) MarkColumnActionUsageIncremented(ctx context.Context, columnID string, actionID string) error {
	// Mark the column first — WHERE guards against double-increment
	result := m.DB.WithContext(ctx).Exec(`
		UPDATE "TableColumn"
		SET "actionUsageIncremented" = true
		WHERE "id" = ? AND "actionUsageIncremented" = false
	`, columnID)
	if result.Error != nil {
		m.Logger.WithError(ctx, result.Error).WithFields(map[string]interface{}{
			"column_id": columnID,
			"action_id": actionID,
		}).Error("Failed to mark column actionUsageIncremented")
		return fmt.Errorf("failed to mark column action usage incremented: %w", result.Error)
	}

	// Only increment ActionRegistry if the column was actually flipped (first time)
	if result.RowsAffected == 0 {
		return nil
	}

	if err := m.DB.WithContext(ctx).Exec(`
		UPDATE "ActionRegistry"
		SET "usageCount" = "usageCount" + 1
		WHERE "id" = ?
	`, actionID).Error; err != nil {
		m.Logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"column_id": columnID,
			"action_id": actionID,
		}).Error("Failed to increment ActionRegistry usageCount")
		return fmt.Errorf("failed to increment action usage count: %w", err)
	}

	m.Logger.WithFields(ctx, map[string]interface{}{
		"column_id": columnID,
		"action_id": actionID,
	}).Info("Incremented ActionRegistry usageCount for column first run")

	return nil
}

// DB access methods for CacheManager (implements redis.PostgresDataAccess interface)

// GetActionRegistryFromDB retrieves ActionRegistry directly from DB
func (m *PostgresManager) GetActionRegistryFromDB(ctx context.Context, actionID string) (*entities.ActionRegistry, error) {
	var action entities.ActionRegistry
	err := m.DB.WithContext(ctx).Where("id = ?", actionID).First(&action).Error
	if err != nil {
		return nil, fmt.Errorf("failed to get action_registry: %w", err)
	}
	return &action, nil
}

// GetActionPackageFromDB retrieves ActionPackage directly from DB
func (m *PostgresManager) GetActionPackageFromDB(ctx context.Context, packageID string) (*entities.ActionPackage, error) {
	var pkg entities.ActionPackage
	err := m.DB.WithContext(ctx).Where("id = ?", packageID).First(&pkg).Error
	if err != nil {
		return nil, fmt.Errorf("failed to get action_package: %w", err)
	}
	return &pkg, nil
}

// GetWaterfallTemplateFromDB retrieves WaterfallTemplate directly from DB
func (m *PostgresManager) GetWaterfallTemplateFromDB(ctx context.Context, waterfallID string) (*entities.WaterfallTemplate, error) {
	var waterfall entities.WaterfallTemplate
	err := m.DB.WithContext(ctx).Where("id = ?", waterfallID).First(&waterfall).Error
	if err != nil {
		return nil, fmt.Errorf("failed to get waterfall_template: %w", err)
	}
	return &waterfall, nil
}

// GetOrganizationApiKeyFromDB retrieves an active TexAu provider key directly from DB.
func (m *PostgresManager) GetOrganizationApiKeyFromDB(ctx context.Context, organizationID, workspaceID, packageID string) (*entities.OrganizationApiKey, error) {
	var apiKey entities.OrganizationApiKey
	query := m.DB.WithContext(ctx).
		Where("\"organizationId\" = ? AND \"packageId\" = ?", organizationID, packageID).
		Where(`"isActive" AND "isTexauProvider"`)
	if workspaceID != "" {
		query = query.Where("\"workspaceId\" = ?", workspaceID)
	} else {
		query = query.Where("\"workspaceId\" IS NULL")
	}
	err := query.First(&apiKey).Error
	if err != nil {
		return nil, fmt.Errorf("failed to get organization_api_key: %w", err)
	}
	return &apiKey, nil
}

// GetActiveRichAPIWorkspaceKey returns the connect-only account even if its key failed verification.
func (m *PostgresManager) GetActiveRichAPIWorkspaceKey(ctx context.Context, workspaceID string) (*entities.OrganizationApiKey, error) {
	var apiKey entities.OrganizationApiKey
	err := m.DB.WithContext(ctx).
		Joins(`JOIN public."ActionPackage" ON public."ActionPackage".id = public."OrganizationApiKey"."packageId"`).
		Where(`public."OrganizationApiKey"."workspaceId" = ?`, workspaceID).
		Where(`public."ActionPackage"."packageKey" = ?`, "richapi").
		Where(`public."OrganizationApiKey"."isActive" = ?`, true).
		First(&apiKey).Error
	if err != nil {
		return nil, err
	}
	return &apiKey, nil
}

// GetVerifiedRichAPIWorkspaceKeyID is the DB fallback for the workspace's verified RichAPI flag.
func (m *PostgresManager) GetVerifiedRichAPIWorkspaceKeyID(ctx context.Context, workspaceID string) (string, error) {
	key, err := m.GetVerifiedWorkspaceAPIKeyByPackageKey(ctx, workspaceID, "richapi")
	if err != nil {
		return "", err
	}
	return key.ID, nil
}

// GetVerifiedWorkspaceAPIKeyByPackageKey returns the workspace's active, verified
// OrganizationApiKey for the given ActionPackage.packageKey (e.g. "openrouter", "openai").
func (m *PostgresManager) GetVerifiedWorkspaceAPIKeyByPackageKey(ctx context.Context, workspaceID, packageKey string) (*entities.OrganizationApiKey, error) {
	if workspaceID == "" || packageKey == "" {
		return nil, fmt.Errorf("workspaceID and packageKey are required")
	}
	var apiKey entities.OrganizationApiKey
	err := m.DB.WithContext(ctx).
		Joins(`JOIN public."ActionPackage" ON public."ActionPackage".id = public."OrganizationApiKey"."packageId"`).
		Where(`public."OrganizationApiKey"."workspaceId" = ?`, workspaceID).
		Where(`public."ActionPackage"."packageKey" = ?`, packageKey).
		Where(`public."OrganizationApiKey"."isActive" = ?`, true).
		Where(`public."OrganizationApiKey"."verificationStatus" = ?`, "verified").
		First(&apiKey).Error
	if err != nil {
		return nil, err
	}
	return &apiKey, nil
}

// GetOrganizationApiKeyByID retrieves OrganizationApiKey by its ID
func (m *PostgresManager) GetOrganizationApiKeyByID(ctx context.Context, id string) (*entities.OrganizationApiKey, error) {
	var apiKey entities.OrganizationApiKey
	err := m.DB.WithContext(ctx).Where("id = ?", id).First(&apiKey).Error
	if err != nil {
		return nil, fmt.Errorf("failed to get organization_api_key by id: %w", err)
	}
	return &apiKey, nil
}

// GetAllActionRegistries retrieves all ActionRegistries from DB (for preloading)
// Returns a map with ID as key
func (m *PostgresManager) GetAllActionRegistries(ctx context.Context) (map[string]*entities.ActionRegistry, error) {
	var actions []entities.ActionRegistry
	err := m.DB.WithContext(ctx).Find(&actions).Error
	if err != nil {
		return nil, err
	}

	// Build map with ID as key
	result := make(map[string]*entities.ActionRegistry)
	for i := range actions {
		result[actions[i].ID] = &actions[i]
	}
	return result, nil
}

// GetAllActionPackages retrieves all ActionPackages from DB (for preloading)
// Returns a map with ID as key
func (m *PostgresManager) GetAllActionPackages(ctx context.Context) (map[string]*entities.ActionPackage, error) {
	var packages []entities.ActionPackage
	err := m.DB.WithContext(ctx).Find(&packages).Error
	if err != nil {
		return nil, err
	}

	// Build map with ID as key
	result := make(map[string]*entities.ActionPackage)
	for i := range packages {
		result[packages[i].ID] = &packages[i]
	}
	return result, nil
}

// GetAllWaterfallTemplates retrieves all WaterfallTemplates from DB (for preloading)
// Returns a map with ID as key
func (m *PostgresManager) GetAllWaterfallTemplates(ctx context.Context) (map[string]*entities.WaterfallTemplate, error) {
	var templates []entities.WaterfallTemplate
	err := m.DB.WithContext(ctx).Find(&templates).Error
	if err != nil {
		return nil, err
	}

	// Build map with ID as key
	result := make(map[string]*entities.WaterfallTemplate)
	for i := range templates {
		result[templates[i].ID] = &templates[i]
	}
	return result, nil
}

func organizationApiKeyCompositeKey(apiKey entities.OrganizationApiKey) string {
	wsID := ""
	if apiKey.WorkspaceID != nil {
		wsID = *apiKey.WorkspaceID
	}
	return fmt.Sprintf("%s-%s-%s", apiKey.OrganizationID, wsID, apiKey.PackageID)
}

// GetAllOrganizationApiKeys retrieves all OrganizationApiKeys from DB (for preloading)
// Returns a map with key format "orgId-workspaceId-packageId" pointing to the first matching entity
func (m *PostgresManager) GetAllOrganizationApiKeys(ctx context.Context) (map[string]*entities.OrganizationApiKey, error) {
	var apiKeys []entities.OrganizationApiKey
	err := m.DB.WithContext(ctx).Find(&apiKeys).Error
	if err != nil {
		return nil, err
	}

	// Build map with composite key "orgId-workspaceId-packageId"
	result := make(map[string]*entities.OrganizationApiKey)
	for i := range apiKeys {
		key := organizationApiKeyCompositeKey(apiKeys[i])
		// Only store the first occurrence for each orgId-workspaceId-packageId combination
		if _, exists := result[key]; !exists {
			result[key] = &apiKeys[i]
		}
	}
	return result, nil
}
