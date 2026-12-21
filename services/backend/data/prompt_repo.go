package data

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"gorm.io/gorm"
)

// ==================== AI MODEL OPERATIONS ====================

// GetAIModelByID retrieves an AI model by ID
func (m *postgresRepositoryManager) GetAIModelByID(ctx context.Context, modelID string) (*models.AIModel, error) {
	var model models.AIModel

	if err := m.db.WithContext(ctx).
		Where("id = ? AND \"isActive\" = ?", modelID, true).
		First(&model).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("AI model not found")
		}
		m.logger.WithError(ctx, err).Error("Failed to get AI model by ID")
		return nil, fmt.Errorf("failed to get AI model: %w", err)
	}

	return &model, nil
}

// GetAllActiveAIModels retrieves all active AI models
func (m *postgresRepositoryManager) GetAllActiveAIModels(ctx context.Context) ([]models.AIModel, error) {
	var aiModels []models.AIModel

	if err := m.db.WithContext(ctx).
		Where("\"isActive\" = ?", true).
		Order("name ASC").
		Find(&aiModels).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get all active AI models")
		return nil, fmt.Errorf("failed to get AI models: %w", err)
	}

	return aiModels, nil
}

// ==================== PROMPT OPERATIONS ====================

// GetPromptsByWorkspace retrieves prompts for a workspace with pagination and filters
// Includes system prompts (workspaceId = texauWorkspaceID AND source = 'system') and workspace-specific prompts
func (m *postgresRepositoryManager) GetPromptsByWorkspace(ctx context.Context, workspaceID string, texauWorkspaceID string, page int, limit int, search string, source models.PromptSource, tags []string, isPublic *bool, modelID string) ([]models.Prompt, int, error) {
	var prompts []models.Prompt
	var total int64

	offset := (page - 1) * limit

	// Build base query - include workspace prompts OR system prompts from texauWorkspaceID
	var baseWhere string
	var baseArgs []interface{}

	if texauWorkspaceID != "" {
		// Include both workspace-specific prompts AND system prompts from TEXAU_WORKSPACE_ID
		baseWhere = "(\"workspaceId\" = ? OR (\"workspaceId\" = ? AND source = ?)) AND \"deletedAt\" IS NULL"
		baseArgs = []interface{}{workspaceID, texauWorkspaceID, models.PromptSourceSystem}
	} else {
		// Fallback: only workspace prompts if texauWorkspaceID is not configured
		baseWhere = "\"workspaceId\" = ? AND \"deletedAt\" IS NULL"
		baseArgs = []interface{}{workspaceID}
	}

	// Build count query
	query := m.db.WithContext(ctx).Model(&models.Prompt{}).Where(baseWhere, baseArgs...)

	// Apply optional filters
	if search != "" {
		searchLower := strings.ToLower(strings.TrimSpace(search))
		if searchLower != "" {
			searchPattern := "%" + searchLower + "%"
			escapedSearch := regexp.QuoteMeta(searchLower)

			// Handle singular/plural forms
			var regexPattern string
			if strings.HasSuffix(searchLower, "s") && len(searchLower) > 1 {
				singular := strings.TrimSuffix(searchLower, "s")
				escapedSingular := regexp.QuoteMeta(singular)
				regexPattern = fmt.Sprintf("\\m(%s|%ss?)\\M", escapedSingular, escapedSingular)
			} else {
				regexPattern = fmt.Sprintf("\\m(%s|%ss?)\\M", escapedSearch, escapedSearch)
			}

			// Fuzzy search for queries with 3+ characters
			if len(searchLower) >= 3 {
				query = query.Where(
					"LOWER(name) ILIKE ? OR LOWER(description) ILIKE ? OR "+
						"LOWER(name) ~* ? OR LOWER(description) ~* ? OR "+
						"word_similarity(?, LOWER(name)) > 0.3 OR word_similarity(?, LOWER(description)) > 0.3 OR "+
						"similarity(LOWER(name), ?) > 0.3 OR similarity(LOWER(description), ?) > 0.3",
					searchPattern, searchPattern,
					regexPattern, regexPattern,
					searchLower, searchLower,
					searchLower, searchLower,
				)
			} else {
				// For short queries, use only exact and regex matching
				query = query.Where(
					"LOWER(name) ILIKE ? OR LOWER(description) ILIKE ? OR "+
						"LOWER(name) ~* ? OR LOWER(description) ~* ?",
					searchPattern, searchPattern,
					regexPattern, regexPattern,
				)
			}
		}
	}
	if source != "" {
		query = query.Where("source = ?", source)
	}
	if len(tags) > 0 {
		// PostgreSQL array overlap operator with parameterized query
		query = query.Where("tags && ?", models.StringArray(tags))
	}
	if isPublic != nil {
		query = query.Where("\"isPublic\" = ?", *isPublic)
	}
	if modelID != "" {
		query = query.Where("\"modelId\" = ?", modelID)
	}

	// Get total count
	if err := query.Count(&total).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to count prompts")
		return nil, 0, fmt.Errorf("failed to count prompts: %w", err)
	}

	// Get paginated prompts with relations
	fetchQuery := m.db.WithContext(ctx).
		Preload("Model").
		Where(baseWhere, baseArgs...)

	// Apply the same filters to fetch query
	if search != "" {
		searchLower := strings.ToLower(strings.TrimSpace(search))
		if searchLower != "" {
			searchPattern := "%" + searchLower + "%"
			escapedSearch := regexp.QuoteMeta(searchLower)

			// Handle singular/plural forms
			var regexPattern string
			if strings.HasSuffix(searchLower, "s") && len(searchLower) > 1 {
				singular := strings.TrimSuffix(searchLower, "s")
				escapedSingular := regexp.QuoteMeta(singular)
				regexPattern = fmt.Sprintf("\\m(%s|%ss?)\\M", escapedSingular, escapedSingular)
			} else {
				regexPattern = fmt.Sprintf("\\m(%s|%ss?)\\M", escapedSearch, escapedSearch)
			}

			// Fuzzy search for queries with 3+ characters
			if len(searchLower) >= 3 {
				fetchQuery = fetchQuery.Where(
					"LOWER(name) ILIKE ? OR LOWER(description) ILIKE ? OR "+
						"LOWER(name) ~* ? OR LOWER(description) ~* ? OR "+
						"word_similarity(?, LOWER(name)) > 0.3 OR word_similarity(?, LOWER(description)) > 0.3 OR "+
						"similarity(LOWER(name), ?) > 0.3 OR similarity(LOWER(description), ?) > 0.3",
					searchPattern, searchPattern,
					regexPattern, regexPattern,
					searchLower, searchLower,
					searchLower, searchLower,
				)
			} else {
				// For short queries, use only exact and regex matching
				fetchQuery = fetchQuery.Where(
					"LOWER(name) ILIKE ? OR LOWER(description) ILIKE ? OR "+
						"LOWER(name) ~* ? OR LOWER(description) ~* ?",
					searchPattern, searchPattern,
					regexPattern, regexPattern,
				)
			}
		}
	}
	if source != "" {
		fetchQuery = fetchQuery.Where("source = ?", source)
	}
	if len(tags) > 0 {
		// PostgreSQL array overlap operator with parameterized query
		fetchQuery = fetchQuery.Where("tags && ?", models.StringArray(tags))
	}
	if isPublic != nil {
		fetchQuery = fetchQuery.Where("\"isPublic\" = ?", *isPublic)
	}
	if modelID != "" {
		fetchQuery = fetchQuery.Where("\"modelId\" = ?", modelID)
	}

	// Apply relevance-based sorting if search is present (3+ chars)
	if search != "" {
		searchLower := strings.ToLower(strings.TrimSpace(search))
		if searchLower != "" && len(searchLower) >= 3 {
			// Sort by relevance: use GREATEST of word_similarity and similarity across name and description
			fetchQuery = fetchQuery.Order(gorm.Expr(
				"GREATEST("+
					"word_similarity(?, LOWER(name)), word_similarity(?, LOWER(description)), "+
					"similarity(LOWER(name), ?), similarity(LOWER(description), ?)"+
					") DESC",
				searchLower, searchLower,
				searchLower, searchLower,
			))
		}
	}

	if err := fetchQuery.
		Order("\"createdAt\" DESC").
		Offset(offset).
		Limit(limit).
		Find(&prompts).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get prompts")
		return nil, 0, fmt.Errorf("failed to get prompts: %w", err)
	}

	return prompts, int(total), nil
}

// GetPromptByID retrieves a single prompt by ID within a workspace
// Also returns system prompts (workspaceId = texauWorkspaceID AND source = 'system') or (workspaceId IS NULL)
func (m *postgresRepositoryManager) GetPromptByID(ctx context.Context, workspaceID string, texauWorkspaceID string, promptID string) (*models.Prompt, error) {
	var prompt models.Prompt

	// Build query to include workspace prompts, system prompts from texauWorkspaceID, or legacy NULL workspace prompts
	var whereClause string
	var whereArgs []interface{}

	if texauWorkspaceID != "" {
		whereClause = "id = ? AND (\"workspaceId\" = ? OR (\"workspaceId\" = ? AND source = ?) OR \"workspaceId\" IS NULL) AND \"deletedAt\" IS NULL"
		whereArgs = []interface{}{promptID, workspaceID, texauWorkspaceID, models.PromptSourceSystem}
	} else {
		whereClause = "id = ? AND (\"workspaceId\" = ? OR \"workspaceId\" IS NULL) AND \"deletedAt\" IS NULL"
		whereArgs = []interface{}{promptID, workspaceID}
	}

	if err := m.db.WithContext(ctx).
		Preload("Model").
		Preload("CreatedBy").
		Preload("UpdatedBy").
		Where(whereClause, whereArgs...).
		First(&prompt).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("prompt not found")
		}
		m.logger.WithError(ctx, err).Error("Failed to get prompt by ID")
		return nil, fmt.Errorf("failed to get prompt: %w", err)
	}

	return &prompt, nil
}

// promptVisibleToWorkspace loads a prompt only when the workspace may use it: one of its own,
// a legacy prompt without a workspace, or a system prompt. Template validation uses it
// because it does not know the platform workspace id GetPromptByID needs.
func (m *postgresRepositoryManager) promptVisibleToWorkspace(ctx context.Context, workspaceID string, promptID string) (*models.Prompt, error) {
	var prompt models.Prompt
	if err := m.db.WithContext(ctx).
		Where("id = ? AND (\"workspaceId\" = ? OR \"workspaceId\" IS NULL OR source = ?) AND \"deletedAt\" IS NULL", promptID, workspaceID, models.PromptSourceSystem).
		First(&prompt).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("prompt not found")
		}
		m.logger.WithError(ctx, err).Error("Failed to get prompt visible to workspace")
		return nil, fmt.Errorf("failed to get prompt: %w", err)
	}
	return &prompt, nil
}

// CreatePrompt creates a new prompt
func (m *postgresRepositoryManager) CreatePrompt(ctx context.Context, prompt *models.Prompt) error {
	if err := m.db.WithContext(ctx).Create(prompt).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to create prompt")
		return fmt.Errorf("failed to create prompt: %w", err)
	}
	return nil
}

// UpdatePrompt updates an existing prompt
// Only prompts owned by the workspace can be updated (not system prompts)
func (m *postgresRepositoryManager) UpdatePrompt(ctx context.Context, promptID string, workspaceID string, updates map[string]interface{}) (*models.Prompt, error) {
	// First verify the prompt exists and belongs to the workspace (not a system prompt)
	var prompt models.Prompt
	if err := m.db.WithContext(ctx).
		Where("id = ? AND \"workspaceId\" = ? AND \"deletedAt\" IS NULL", promptID, workspaceID).
		First(&prompt).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			// Check if it's a system prompt
			var systemPrompt models.Prompt
			if sysErr := m.db.WithContext(ctx).
				Where("id = ? AND \"workspaceId\" IS NULL AND \"deletedAt\" IS NULL", promptID).
				First(&systemPrompt).Error; sysErr == nil {
				return nil, fmt.Errorf("cannot modify system prompt")
			}
			return nil, fmt.Errorf("prompt not found")
		}
		m.logger.WithError(ctx, err).Error("Failed to find prompt for update")
		return nil, fmt.Errorf("failed to find prompt: %w", err)
	}

	// Apply updates
	if err := m.db.WithContext(ctx).
		Model(&prompt).
		Updates(updates).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to update prompt")
		return nil, fmt.Errorf("failed to update prompt: %w", err)
	}

	// Fetch updated prompt with relations
	if err := m.db.WithContext(ctx).
		Preload("Model").
		Preload("CreatedBy").
		Preload("UpdatedBy").
		Where("id = ?", promptID).
		First(&prompt).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to fetch updated prompt")
		return nil, fmt.Errorf("failed to fetch updated prompt: %w", err)
	}

	return &prompt, nil
}

// DeletePrompt soft deletes a prompt by setting deletedAt
// Only prompts owned by the workspace can be deleted (not system prompts)
func (m *postgresRepositoryManager) DeletePrompt(ctx context.Context, promptID string, workspaceID string) error {
	// Verify prompt exists and belongs to workspace (not a system prompt)
	var prompt models.Prompt
	if err := m.db.WithContext(ctx).
		Where("id = ? AND \"workspaceId\" = ? AND \"deletedAt\" IS NULL", promptID, workspaceID).
		First(&prompt).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			// Check if it's a system prompt
			var systemPrompt models.Prompt
			if sysErr := m.db.WithContext(ctx).
				Where("id = ? AND \"workspaceId\" IS NULL AND \"deletedAt\" IS NULL", promptID).
				First(&systemPrompt).Error; sysErr == nil {
				return fmt.Errorf("cannot delete system prompt")
			}
			return fmt.Errorf("prompt not found")
		}
		m.logger.WithError(ctx, err).Error("Failed to find prompt for deletion")
		return fmt.Errorf("failed to find prompt: %w", err)
	}

	// Soft delete by setting deletedAt
	now := time.Now()
	if err := m.db.WithContext(ctx).
		Model(&prompt).
		Update("deletedAt", now).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to delete prompt")
		return fmt.Errorf("failed to delete prompt: %w", err)
	}

	return nil
}

// CheckPromptNameExists checks if a prompt with the given name already exists in the workspace
func (m *postgresRepositoryManager) CheckPromptNameExists(ctx context.Context, workspaceID string, name string, excludeID string) (bool, error) {
	var count int64

	query := m.db.WithContext(ctx).
		Model(&models.Prompt{}).
		Where("\"workspaceId\" = ? AND name = ? AND \"deletedAt\" IS NULL", workspaceID, name)

	if excludeID != "" {
		query = query.Where("id != ?", excludeID)
	}

	if err := query.Count(&count).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to check prompt name exists")
		return false, fmt.Errorf("failed to check prompt name: %w", err)
	}

	return count > 0, nil
}

// IncrementPromptUsageCount increments the usage count of a prompt
func (m *postgresRepositoryManager) IncrementPromptUsageCount(ctx context.Context, promptID string) error {
	if err := m.db.WithContext(ctx).
		Model(&models.Prompt{}).
		Where("id = ? AND \"deletedAt\" IS NULL", promptID).
		UpdateColumn("usageCount", gorm.Expr("\"usageCount\" + 1")).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to increment prompt usage count")
		return fmt.Errorf("failed to increment prompt usage count: %w", err)
	}
	return nil
}
