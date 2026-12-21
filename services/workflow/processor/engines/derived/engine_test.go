package derived

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/mocks"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

func TestDerivedEngine_NewEngine(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	mockDataManager := mocks.NewMockDataManager(t)
	mockCacheManager := mocks.NewMockRedisCacheManager(t)

	engine := NewEngine(mockDataManager, mockCacheManager, logger)

	assert.NotNil(t, engine)
	assert.NotNil(t, engine.dataManager)
	assert.NotNil(t, engine.cacheManager)
	assert.NotNil(t, engine.logger)
	assert.Equal(t, "derived", engine.GetType())
}

func TestDerivedEngine_GetType(t *testing.T) {
	engine := &Engine{}
	assert.Equal(t, "derived", engine.GetType())
}

func TestDerivedEngine_Execute_SimpleFormula(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	mockDataManager := mocks.NewMockDataManager(t)
	mockCacheManager := mocks.NewMockRedisCacheManager(t)

	engine := NewEngine(mockDataManager, mockCacheManager, logger)
	ctx := context.Background()

	cellData := map[string]*entities.CellData{
		"col-1": {Value: 10},
		"col-2": {Value: 20},
	}

	req := &utils.ExecutionRequest{
		Node: &entities.Node{
			ID:   "derived-col",
			Type: "derived",
			ColumnConfig: &entities.ColumnConfig{
				Formula: "{{col-1}} + {{col-2}}",
			},
			RunSettings: &entities.RunSettings{
				DependsOn: []string{"col-1", "col-2"},
			},
		},
		RowId:    "row-1",
		CellData: cellData,
	}

	result, err := engine.Execute(ctx, req)

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, entities.CellStatusCompleted, result.Status)
	assert.Equal(t, float64(30), result.Value)
	assert.Equal(t, "derived", result.Metadata["source"])
	assert.Equal(t, "{{col-1}} + {{col-2}}", result.Metadata["formula"])
}

func TestDerivedEngine_Execute_StringConcatenation(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	mockDataManager := mocks.NewMockDataManager(t)
	mockCacheManager := mocks.NewMockRedisCacheManager(t)

	engine := NewEngine(mockDataManager, mockCacheManager, logger)
	ctx := context.Background()

	cellData := map[string]*entities.CellData{
		"first_name": {Value: "John"},
		"last_name":  {Value: "Doe"},
	}

	req := &utils.ExecutionRequest{
		Node: &entities.Node{
			ID:   "full_name",
			Type: "derived",
			ColumnConfig: &entities.ColumnConfig{
				Formula: "{{first_name}} {{last_name}}",
			},
			RunSettings: &entities.RunSettings{
				DependsOn: []string{"first_name", "last_name"},
			},
		},
		RowId:    "row-1",
		CellData: cellData,
	}

	result, err := engine.Execute(ctx, req)

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, entities.CellStatusCompleted, result.Status)
	assert.Equal(t, "John Doe", result.Value)
}

func TestDerivedEngine_Execute_NoFormula(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	mockDataManager := mocks.NewMockDataManager(t)
	mockCacheManager := mocks.NewMockRedisCacheManager(t)

	engine := NewEngine(mockDataManager, mockCacheManager, logger)
	ctx := context.Background()

	req := &utils.ExecutionRequest{
		Node: &entities.Node{
			ID:           "derived-col",
			Type:         "derived",
			ColumnConfig: nil, // No config
			RunSettings: &entities.RunSettings{
				DependsOn: []string{"col-1"},
			},
		},
		RowId:    "row-1",
		CellData: map[string]*entities.CellData{},
	}

	result, err := engine.Execute(ctx, req)

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, entities.CellStatusFailed, result.Status)
	assert.NotNil(t, result.Error)
	assert.Contains(t, result.Error.Error(), "must have a formula")
}

func TestDerivedEngine_Execute_EmptyFormula(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	mockDataManager := mocks.NewMockDataManager(t)
	mockCacheManager := mocks.NewMockRedisCacheManager(t)

	engine := NewEngine(mockDataManager, mockCacheManager, logger)
	ctx := context.Background()

	req := &utils.ExecutionRequest{
		Node: &entities.Node{
			ID:   "derived-col",
			Type: "derived",
			ColumnConfig: &entities.ColumnConfig{
				Formula: "", // Empty formula
			},
			RunSettings: &entities.RunSettings{
				DependsOn: []string{"col-1"},
			},
		},
		RowId:    "row-1",
		CellData: map[string]*entities.CellData{},
	}

	result, err := engine.Execute(ctx, req)

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, entities.CellStatusFailed, result.Status)
	assert.NotNil(t, result.Error)
}

func TestDerivedEngine_Execute_FormulaEvaluationError(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	mockDataManager := mocks.NewMockDataManager(t)
	mockCacheManager := mocks.NewMockRedisCacheManager(t)

	engine := NewEngine(mockDataManager, mockCacheManager, logger)
	ctx := context.Background()

	cellData := map[string]*entities.CellData{
		"col-1": {Value: "not a number"},
	}

	req := &utils.ExecutionRequest{
		Node: &entities.Node{
			ID:   "derived-col",
			Type: "derived",
			ColumnConfig: &entities.ColumnConfig{
				Formula: "{{col-1}} + 10", // Can't add string and number
			},
			RunSettings: &entities.RunSettings{
				DependsOn: []string{"col-1"},
			},
		},
		RowId:    "row-1",
		CellData: cellData,
	}

	result, err := engine.Execute(ctx, req)

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, entities.CellStatusFailed, result.Status)
	assert.NotNil(t, result.Error)
	assert.Contains(t, result.Error.Error(), "formula evaluation failed")
}

func TestDerivedEngine_Execute_WithNilCellData(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	mockDataManager := mocks.NewMockDataManager(t)
	mockCacheManager := mocks.NewMockRedisCacheManager(t)

	engine := NewEngine(mockDataManager, mockCacheManager, logger)
	ctx := context.Background()

	req := &utils.ExecutionRequest{
		Node: &entities.Node{
			ID:   "derived-col",
			Type: "derived",
			ColumnConfig: &entities.ColumnConfig{
				Formula: "100",
			},
			RunSettings: &entities.RunSettings{
				DependsOn: []string{},
			},
		},
		RowId:    "row-1",
		CellData: nil, // No cell data
	}

	result, err := engine.Execute(ctx, req)

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, entities.CellStatusCompleted, result.Status)
	// Unified pkg/formula returns numeric literals as float64
	assert.Equal(t, float64(100), result.Value)
}

func TestDerivedEngine_Execute_ComplexFormula(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	mockDataManager := mocks.NewMockDataManager(t)
	mockCacheManager := mocks.NewMockRedisCacheManager(t)

	engine := NewEngine(mockDataManager, mockCacheManager, logger)
	ctx := context.Background()

	cellData := map[string]*entities.CellData{
		"quantity": {Value: 5},
		"price":    {Value: 10.50},
		"tax_rate": {Value: 0.08},
	}

	req := &utils.ExecutionRequest{
		Node: &entities.Node{
			ID:   "total",
			Type: "derived",
			ColumnConfig: &entities.ColumnConfig{
				Formula: "({{quantity}} * {{price}}) * (1 + {{tax_rate}})",
			},
			RunSettings: &entities.RunSettings{
				DependsOn: []string{"quantity", "price", "tax_rate"},
			},
		},
		RowId:    "row-1",
		CellData: cellData,
	}

	result, err := engine.Execute(ctx, req)

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, entities.CellStatusCompleted, result.Status)
	// 5 * 10.5 * 1.08 = 56.7
	assert.InDelta(t, 56.7, result.Value, 0.01)
}

func TestDerivedEngine_Validate_WithDependencies(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	engine := NewEngine(nil, nil, logger)

	node := &entities.Node{
		ID:   "derived-col",
		Type: "derived",
		RunSettings: &entities.RunSettings{
			DependsOn: []string{"col-1", "col-2"},
		},
	}

	err := engine.Validate(node)
	assert.NoError(t, err)
}

func TestDerivedEngine_Validate_NoDependencies(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	engine := NewEngine(nil, nil, logger)

	node := &entities.Node{
		ID:          "derived-col",
		Type:        "derived",
		RunSettings: nil,
	}

	err := engine.Validate(node)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "must have at least one dependency")
}

func TestDerivedEngine_Validate_EmptyDependencies(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	engine := NewEngine(nil, nil, logger)

	node := &entities.Node{
		ID:   "derived-col",
		Type: "derived",
		RunSettings: &entities.RunSettings{
			DependsOn: []string{}, // Empty dependencies
		},
	}

	err := engine.Validate(node)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "must have at least one dependency")
}

func TestDerivedEngine_Execute_WithNilCellDataEntries(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	mockDataManager := mocks.NewMockDataManager(t)
	mockCacheManager := mocks.NewMockRedisCacheManager(t)

	engine := NewEngine(mockDataManager, mockCacheManager, logger)
	ctx := context.Background()

	cellData := map[string]*entities.CellData{
		"col-1": nil, // Nil entry
		"col-2": {Value: 20},
	}

	req := &utils.ExecutionRequest{
		Node: &entities.Node{
			ID:   "derived-col",
			Type: "derived",
			ColumnConfig: &entities.ColumnConfig{
				Formula: "{{col-2}} * 2",
			},
			RunSettings: &entities.RunSettings{
				DependsOn: []string{"col-2"},
			},
		},
		RowId:    "row-1",
		CellData: cellData,
	}

	result, err := engine.Execute(ctx, req)

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, entities.CellStatusCompleted, result.Status)
	assert.Equal(t, float64(40), result.Value)
}
