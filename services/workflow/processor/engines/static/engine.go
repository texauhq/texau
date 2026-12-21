package static

import (
	"context"

	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/data"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/redis"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

// Engine handles data_source-type columns
type Engine struct {
	dataManager  data.Manager
	cacheManager redis.CacheManager
	logger       *clients.Logger
}

// NewEngine creates a new static engine
func NewEngine(dataManager data.Manager, cacheManager redis.CacheManager, logger *clients.Logger) *Engine {
	return &Engine{
		dataManager:  dataManager,
		cacheManager: cacheManager,
		logger:       logger,
	}
}

// Execute runs the static logic
// Static columns are input columns - they get their values from CellData
// The row_executor already checks DB before calling the engine, so if we're here,
// it means the cell either doesn't exist or is not completed yet.
// For static columns, we check CellData from the request (which has already been loaded)
func (e *Engine) Execute(ctx context.Context, req *utils.ExecutionRequest) (*utils.ExecutionResult, error) {
	e.logger.WithFields(ctx, map[string]any{
		"column_id": req.Node.ID,
		"row_id":    req.RowId,
	}).Debug("Executing static column")

	// Check if this is a child column (has parent_column_id set)
	// If yes, skip execution as parent has already populated the value
	if req.Node.ParentColumnID != nil && *req.Node.ParentColumnID != "" {
		e.logger.WithFields(ctx, map[string]any{
			"column_id":        req.Node.ID,
			"parent_column_id": *req.Node.ParentColumnID,
			"row_id":           req.RowId,
		}).Debug("Skipping static column execution - values already populated by parent column")

		// Retrieve the value from CellData (parent updated the cache after bulk insert)
		var value any
		if req.CellData != nil {
			if cellData, exists := req.CellData[req.Node.ID]; exists && cellData != nil {
				value = cellData.Value
				e.logger.WithFields(ctx, map[string]any{
					"column_id":        req.Node.ID,
					"parent_column_id": *req.Node.ParentColumnID,
					"row_id":           req.RowId,
				}).Debug("Retrieved child column value from cache (populated by parent)")
			}
		}

		// Return completed result with the pre-populated value
		// Note: If value is nil, it means parent extraction failed for this field
		return utils.NewCompletedResult(
			value,
			map[string]any{
				"source":           "static",
				"populated_by":     "parent_column",
				"parent_column_id": *req.Node.ParentColumnID,
			},
		), nil
	}

	// Check if value exists in CellData (provided by row_executor)
	var value any
	var foundInCellData bool
	if req.CellData != nil {
		if cellData, exists := req.CellData[req.Node.ID]; exists && cellData != nil {
			value = cellData.Value
			foundInCellData = true
			e.logger.WithFields(ctx, map[string]any{
				"column_id": req.Node.ID,
				"row_id":    req.RowId,
				"value":     value,
			}).Debug("Retrieved static column value from CellData")
		}
	}

	// If still no value, check database as fallback
	if !foundInCellData {
		cellData, err := e.dataManager.GetCell(ctx, req.RowId, req.Node.ID)
		if err == nil && cellData != nil {
			value = cellData.Value
			e.logger.WithFields(ctx, map[string]any{
				"column_id": req.Node.ID,
				"row_id":    req.RowId,
				"value":     value,
			}).Debug("Retrieved static column value from database")
		}
	}

	// Always return completed for static columns (even if value is nil/empty or not found)
	// Static columns are input fields and should never block workflow execution
	return utils.NewCompletedResult(
		value,
		map[string]any{
			"source": "static",
		},
	), nil
}

// GetType returns the engine type
func (e *Engine) GetType() string {
	return "static"
}

// Validate validates the node configuration for static columns
func (e *Engine) Validate(node *entities.Node) error {
	// Static columns should be marked as input columns
	if !node.IsInput {
		e.logger.Warn(context.Background(), map[string]any{
			"column_id": node.ID,
			"type":      node.Type,
		}, "Static column should have is_input=true")
	}

	// Static columns don't need any ColumnConfig
	// They are simple input fields, no validation needed
	return nil
}
