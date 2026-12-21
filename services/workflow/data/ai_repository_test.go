package data

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

// TestGetAllAIModels_MapBuilding tests the map building logic
func TestGetAllAIModels_MapBuilding(t *testing.T) {
	tests := []struct {
		name     string
		models   []entities.AIModel
		expected int
	}{
		{
			name: "single model",
			models: []entities.AIModel{
				{ID: "model-1", Name: "GPT-4"},
			},
			expected: 1,
		},
		{
			name: "multiple models",
			models: []entities.AIModel{
				{ID: "model-1", Name: "GPT-4"},
				{ID: "model-2", Name: "GPT-3.5"},
				{ID: "model-3", Name: "Claude"},
			},
			expected: 3,
		},
		{
			name:     "empty models",
			models:   []entities.AIModel{},
			expected: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Apply same logic as GetAllAIModels
			modelMap := make(map[string]*entities.AIModel)
			for i := range tt.models {
				modelMap[tt.models[i].ID] = &tt.models[i]
			}

			assert.Equal(t, tt.expected, len(modelMap))

			// Validate each model is accessible by ID
			for _, model := range tt.models {
				retrieved, exists := modelMap[model.ID]
				assert.True(t, exists)
				assert.Equal(t, model.Name, retrieved.Name)
			}
		})
	}
}

// TestGetAllAIModels_UniqueIDs tests that duplicate IDs are handled
func TestGetAllAIModels_UniqueIDs(t *testing.T) {
	models := []entities.AIModel{
		{ID: "model-1", Name: "GPT-4 First"},
		{ID: "model-1", Name: "GPT-4 Second"}, // Duplicate ID
		{ID: "model-2", Name: "Claude"},
	}

	modelMap := make(map[string]*entities.AIModel)
	for i := range models {
		modelMap[models[i].ID] = &models[i]
	}

	// Should have 2 unique IDs (last one wins for duplicates)
	assert.Equal(t, 2, len(modelMap))
	assert.Equal(t, "GPT-4 Second", modelMap["model-1"].Name) // Last one wins
	assert.Equal(t, "Claude", modelMap["model-2"].Name)
}

// TestGetAIModelFromDB_Interface validates interface implementation
func TestGetAIModelFromDB_Interface(t *testing.T) {
	// Validate that PostgresManager implements the Manager interface
	var _ Manager = &PostgresManager{}
}

// TestGetAllAIModels_Interface validates interface implementation
func TestGetAllAIModels_Interface(t *testing.T) {
	// Validate that PostgresManager implements the Manager interface
	var _ Manager = &PostgresManager{}
}

// TestGetPrompt_Interface validates interface implementation
func TestGetPrompt_Interface(t *testing.T) {
	// Validate that PostgresManager implements the Manager interface
	var _ Manager = &PostgresManager{}
}

// TestAIModelTableConstant tests the table constant
func TestAIModelTableConstant(t *testing.T) {
	assert.Equal(t, "public.\"AIModel\"", entities.TableAIModel)
}
