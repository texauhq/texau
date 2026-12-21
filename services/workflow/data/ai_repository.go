package data

import (
	"context"
	"fmt"

	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// GetAIModelFromDB retrieves an AIModel from the database
func (m *PostgresManager) GetAIModelFromDB(ctx context.Context, modelID string) (*entities.AIModel, error) {
	var model entities.AIModel

	result := m.DB.WithContext(ctx).
		Table(entities.TableAIModel).
		Where("id = ? AND \"isActive\" = true", modelID).
		First(&model)

	if result.Error != nil {
		m.Logger.WithError(ctx, result.Error).WithFields(map[string]interface{}{
			"model_id": modelID,
		}).Error("Failed to get AI model from DB")
		return nil, fmt.Errorf("failed to get AI model: %w", result.Error)
	}

	return &model, nil
}

// GetAllAIModels retrieves all active AI models from the database for cache preloading
func (m *PostgresManager) GetAllAIModels(ctx context.Context) (map[string]*entities.AIModel, error) {
	var models []entities.AIModel

	result := m.DB.WithContext(ctx).
		Table(entities.TableAIModel).
		Where("\"isActive\" = true").
		Find(&models)

	if result.Error != nil {
		m.Logger.WithError(ctx, result.Error).Error("Failed to get all AI models from DB")
		return nil, fmt.Errorf("failed to get all AI models: %w", result.Error)
	}

	modelMap := make(map[string]*entities.AIModel)
	for i := range models {
		modelMap[models[i].ID] = &models[i]
	}

	m.Logger.WithFields(ctx, map[string]interface{}{
		"count": len(modelMap),
	}).Debug("Retrieved all AI models from DB")

	return modelMap, nil
}

// GetPrompt retrieves a Prompt from the database by ID
func (m *PostgresManager) GetPrompt(ctx context.Context, promptID string) (*entities.Prompt, error) {
	var prompt entities.Prompt

	result := m.DB.WithContext(ctx).
		Where("id = ?", promptID).
		First(&prompt)

	if result.Error != nil {
		m.Logger.WithError(ctx, result.Error).WithFields(map[string]interface{}{
			"prompt_id": promptID,
		}).Error("Failed to get prompt from DB")
		return nil, fmt.Errorf("failed to get prompt: %w", result.Error)
	}

	m.Logger.WithFields(ctx, map[string]interface{}{
		"prompt_id":   promptID,
		"prompt_name": prompt.Name,
	}).Debug("Retrieved prompt from DB")

	return &prompt, nil
}
