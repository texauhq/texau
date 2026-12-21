package engines

import (
	"context"

	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

// ColumnEngine defines the interface for all column execution engines
// Each engine handles a specific node type (static, processor, derived, out, response)
type ColumnEngine interface {
	// Execute runs the column logic for a single cell
	Execute(ctx context.Context, req *utils.ExecutionRequest) (*utils.ExecutionResult, error)

	// Validate checks if the column configuration is valid
	Validate(node *entities.Node) error

	// GetType returns the engine type
	GetType() string
}
