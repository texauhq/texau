package static

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/mocks"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

// Basic tests

func TestEngine_GetType(t *testing.T) {
	engine := &Engine{}
	assert.Equal(t, "static", engine.GetType())
}

func TestEngine_Validate(t *testing.T) {
	engine := &Engine{}

	node := &entities.Node{
		ID:      "col1",
		Type:    "static",
		IsInput: true,
	}

	err := engine.Validate(node)
	assert.NoError(t, err)
}

// Comprehensive tests with mocks

func TestStaticEngine_Execute_WithValueInCellData(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	mockDataManager := mocks.NewMockDataManager(t)
	mockCacheManager := mocks.NewMockRedisCacheManager(t)

	engine := NewEngine(mockDataManager, mockCacheManager, logger)
	ctx := context.Background()

	cellData := map[string]*entities.CellData{
		"col-1": {
			RowID:    "row-1",
			ColumnID: "col-1",
			Value:    "test-value-123",
		},
	}

	req := &utils.ExecutionRequest{
		Node: &entities.Node{
			ID:   "col-1",
			Type: "static",
		},
		RowId:    "row-1",
		CellData: cellData,
	}

	result, err := engine.Execute(ctx, req)

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, entities.CellStatusCompleted, result.Status)
	assert.Equal(t, "test-value-123", result.Value)
	assert.NotNil(t, result.Metadata)
	assert.Equal(t, "static", result.Metadata["source"])
}

func TestStaticEngine_Execute_WithNilValue(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	mockDataManager := mocks.NewMockDataManager(t)
	mockCacheManager := mocks.NewMockRedisCacheManager(t)

	engine := NewEngine(mockDataManager, mockCacheManager, logger)
	ctx := context.Background()

	cellData := map[string]*entities.CellData{
		"col-1": {
			RowID:    "row-1",
			ColumnID: "col-1",
			Value:    nil,
		},
	}

	req := &utils.ExecutionRequest{
		Node: &entities.Node{
			ID:   "col-1",
			Type: "static",
		},
		RowId:    "row-1",
		CellData: cellData,
	}

	result, err := engine.Execute(ctx, req)

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, entities.CellStatusCompleted, result.Status)
	assert.Nil(t, result.Value)
}

func TestStaticEngine_Execute_FallbackToDatabase(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	mockDataManager := mocks.NewMockDataManager(t)
	mockCacheManager := mocks.NewMockRedisCacheManager(t)

	mockDataManager.On("GetCell", context.Background(), "row-1", "col-1").
		Return(&entities.CellData{
			RowID:    "row-1",
			ColumnID: "col-1",
			Value:    "value-from-db",
		}, nil)

	engine := NewEngine(mockDataManager, mockCacheManager, logger)
	ctx := context.Background()

	req := &utils.ExecutionRequest{
		Node: &entities.Node{
			ID:   "col-1",
			Type: "static",
		},
		RowId:    "row-1",
		CellData: nil,
	}

	result, err := engine.Execute(ctx, req)

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, entities.CellStatusCompleted, result.Status)
	assert.Equal(t, "value-from-db", result.Value)

	mockDataManager.AssertExpectations(t)
}

func TestStaticEngine_Execute_DatabaseError(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	mockDataManager := mocks.NewMockDataManager(t)
	mockCacheManager := mocks.NewMockRedisCacheManager(t)

	mockDataManager.On("GetCell", context.Background(), "row-1", "col-1").
		Return(nil, errors.New("database connection failed"))

	engine := NewEngine(mockDataManager, mockCacheManager, logger)
	ctx := context.Background()

	req := &utils.ExecutionRequest{
		Node: &entities.Node{
			ID:   "col-1",
			Type: "static",
		},
		RowId:    "row-1",
		CellData: nil,
	}

	result, err := engine.Execute(ctx, req)

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, entities.CellStatusCompleted, result.Status)
	assert.Nil(t, result.Value)

	mockDataManager.AssertExpectations(t)
}

func TestStaticEngine_Execute_ChildColumn_WithValue(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	mockDataManager := mocks.NewMockDataManager(t)
	mockCacheManager := mocks.NewMockRedisCacheManager(t)

	engine := NewEngine(mockDataManager, mockCacheManager, logger)
	ctx := context.Background()

	parentColumnID := "parent-col-1"
	cellData := map[string]*entities.CellData{
		"child-col-1": {
			RowID:    "row-1",
			ColumnID: "child-col-1",
			Value:    "child-value",
		},
	}

	req := &utils.ExecutionRequest{
		Node: &entities.Node{
			ID:             "child-col-1",
			Type:           "static",
			ParentColumnID: &parentColumnID,
		},
		RowId:    "row-1",
		CellData: cellData,
	}

	result, err := engine.Execute(ctx, req)

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, entities.CellStatusCompleted, result.Status)
	assert.Equal(t, "child-value", result.Value)
	assert.Equal(t, "parent_column", result.Metadata["populated_by"])
	assert.Equal(t, parentColumnID, result.Metadata["parent_column_id"])
}

func TestStaticEngine_Execute_ChildColumn_NoValue(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	mockDataManager := mocks.NewMockDataManager(t)
	mockCacheManager := mocks.NewMockRedisCacheManager(t)

	engine := NewEngine(mockDataManager, mockCacheManager, logger)
	ctx := context.Background()

	parentColumnID := "parent-col-1"
	cellData := map[string]*entities.CellData{}

	req := &utils.ExecutionRequest{
		Node: &entities.Node{
			ID:             "child-col-1",
			Type:           "static",
			ParentColumnID: &parentColumnID,
		},
		RowId:    "row-1",
		CellData: cellData,
	}

	result, err := engine.Execute(ctx, req)

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, entities.CellStatusCompleted, result.Status)
	assert.Nil(t, result.Value)
	assert.Equal(t, "parent_column", result.Metadata["populated_by"])
}

func TestStaticEngine_Execute_DifferentValueTypes(t *testing.T) {
	tests := []struct {
		name  string
		value interface{}
	}{
		{"string value", "hello world"},
		{"integer value", 42},
		{"float value", 3.14159},
		{"boolean true", true},
		{"boolean false", false},
		{"string array", []string{"a", "b", "c"}},
		{"int array", []int{1, 2, 3}},
		{"map", map[string]interface{}{"key": "value"}},
		{"empty string", ""},
		{"zero", 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
			mockDataManager := mocks.NewMockDataManager(t)
			mockCacheManager := mocks.NewMockRedisCacheManager(t)

			engine := NewEngine(mockDataManager, mockCacheManager, logger)
			ctx := context.Background()

			cellData := map[string]*entities.CellData{
				"col-1": {
					RowID:    "row-1",
					ColumnID: "col-1",
					Value:    tt.value,
				},
			}

			req := &utils.ExecutionRequest{
				Node: &entities.Node{
					ID:   "col-1",
					Type: "static",
				},
				RowId:    "row-1",
				CellData: cellData,
			}

			result, err := engine.Execute(ctx, req)

			assert.NoError(t, err)
			assert.NotNil(t, result)
			assert.Equal(t, entities.CellStatusCompleted, result.Status)
			assert.Equal(t, tt.value, result.Value)
		})
	}
}

func TestStaticEngine_NewEngine(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	mockDataManager := mocks.NewMockDataManager(t)
	mockCacheManager := mocks.NewMockRedisCacheManager(t)

	engine := NewEngine(mockDataManager, mockCacheManager, logger)

	assert.NotNil(t, engine)
	assert.NotNil(t, engine.dataManager)
	assert.NotNil(t, engine.cacheManager)
	assert.NotNil(t, engine.logger)
	assert.Equal(t, "static", engine.GetType())
}

func TestStaticEngine_Validate_InputColumn(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	engine := NewEngine(nil, nil, logger)

	node := &entities.Node{
		ID:      "col-1",
		Type:    "static",
		IsInput: true,
	}

	err := engine.Validate(node)
	assert.NoError(t, err)
}

func TestStaticEngine_Validate_NonInputColumn(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	engine := NewEngine(nil, nil, logger)

	node := &entities.Node{
		ID:      "col-1",
		Type:    "static",
		IsInput: false,
	}

	err := engine.Validate(node)
	assert.NoError(t, err)
}

func TestStaticEngine_Execute_EmptyCellDataMap(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	mockDataManager := mocks.NewMockDataManager(t)
	mockCacheManager := mocks.NewMockRedisCacheManager(t)

	mockDataManager.On("GetCell", context.Background(), "row-1", "col-1").
		Return(nil, nil)

	engine := NewEngine(mockDataManager, mockCacheManager, logger)
	ctx := context.Background()

	req := &utils.ExecutionRequest{
		Node: &entities.Node{
			ID:   "col-1",
			Type: "static",
		},
		RowId:    "row-1",
		CellData: map[string]*entities.CellData{},
	}

	result, err := engine.Execute(ctx, req)

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, entities.CellStatusCompleted, result.Status)
	assert.Nil(t, result.Value)

	mockDataManager.AssertExpectations(t)
}

func TestStaticEngine_Execute_NilCellDataEntry(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	mockDataManager := mocks.NewMockDataManager(t)
	mockCacheManager := mocks.NewMockRedisCacheManager(t)

	mockDataManager.On("GetCell", context.Background(), "row-1", "col-1").
		Return(nil, nil)

	engine := NewEngine(mockDataManager, mockCacheManager, logger)
	ctx := context.Background()

	cellData := map[string]*entities.CellData{
		"col-1": nil,
	}

	req := &utils.ExecutionRequest{
		Node: &entities.Node{
			ID:   "col-1",
			Type: "static",
		},
		RowId:    "row-1",
		CellData: cellData,
	}

	result, err := engine.Execute(ctx, req)

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, entities.CellStatusCompleted, result.Status)
	assert.Nil(t, result.Value)

	mockDataManager.AssertExpectations(t)
}
