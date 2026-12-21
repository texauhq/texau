package derived

import (
	"context"
	"fmt"

	pkgformula "github.com/texauhq/texau-v3-workflows/pkg/formula"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/data"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/redis"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

// Engine handles derived-type columns (computed from other columns)
type Engine struct {
	dataManager  data.Manager
	cacheManager redis.CacheManager
	logger       *clients.Logger
}

// NewEngine creates a new derived engine
func NewEngine(dataManager data.Manager, cacheManager redis.CacheManager, logger *clients.Logger) *Engine {
	return &Engine{
		dataManager:  dataManager,
		cacheManager: cacheManager,
		logger:       logger,
	}
}

// Execute runs the derived column logic
func (e *Engine) Execute(ctx context.Context, req *utils.ExecutionRequest) (*utils.ExecutionResult, error) {
	// Get formula from ColumnConfig
	formula := ""
	var dependsOn []string

	if req.Node.ColumnConfig != nil {
		formula = req.Node.ColumnConfig.Formula
	}
	if req.Node.RunSettings != nil {
		dependsOn = req.Node.RunSettings.DependsOn
	}

	e.logger.WithFields(ctx, map[string]any{
		"column":       req.Node.ID,
		"dependencies": dependsOn,
		"formula":      formula,
	}).Info("Executing derived column")

	// Check if formula is provided
	if formula == "" {
		e.logger.WithFields(ctx, map[string]any{
			"column": req.Node.ID,
		}).Warn("Derived column has no formula defined")
		return utils.NewFailedResult(fmt.Errorf("derived column must have a formula")), nil
	}

	// Build values and metadata maps from CellData cache for formula evaluation
	// The formula uses {{columnID}} syntax to reference column values
	values := make(map[string]any)
	cellMeta := make(map[string]pkgformula.CellMeta)

	// Get all column values from CellData (cache)
	if req.CellData != nil {
		for columnID, cellData := range req.CellData {
			if cellData != nil {
				values[columnID] = cellData.Value
				meta := pkgformula.CellMeta{Status: cellData.ProcessingStatus}
				if cellData.UserErrorMessage != nil && *cellData.UserErrorMessage != "" {
					meta.Error = *cellData.UserErrorMessage
				} else if cellData.ErrorMessage != nil {
					meta.Error = *cellData.ErrorMessage
				}
				if cellData.WaterfallSuccessfulProviderID != nil {
					meta.Provider = *cellData.WaterfallSuccessfulProviderID
				}
				cellMeta[columnID] = meta
			}
		}
	}

	e.logger.WithFields(ctx, map[string]any{
		"available_columns": len(values),
		"formula":           formula,
	}).Debug("Evaluating derived column formula")

	// Create formula evaluator with values from cache and lookup/row context
	dm := utils.DataManagerInterface(e.dataManager)
	if dm == nil && req.DataManager != nil {
		dm = req.DataManager
	}
	columnNames := make(map[string]string, len(req.JobColumns))
	for id, col := range req.JobColumns {
		if col != nil && col.DisplayName != "" {
			columnNames[id] = col.DisplayName
		}
	}
	evaluator := NewFormulaEvaluatorWithContext(values, FormulaContext{
		ColumnNames: columnNames,
		Ctx:         ctx,
		TableID:     req.TableID,
		RowID:       req.RowId,
		DataManager: dm,
		CellMeta:    cellMeta,
	})
	if sc, ok := dm.(SuppressionChecker); ok {
		evaluator.SetSuppressionChecker(req.WorkspaceID, sc.IsSuppressed)
	}
	if grp, ok := dm.(GroupRankProvider); ok {
		evaluator.SetGroupRankLookup(func(lctx context.Context, groupColID, groupVal, sortColID, sortVal, order string) (int, error) {
			return grp.RankByGroup(lctx, req.TableID, groupColID, groupVal, sortColID, sortVal, req.RowId, order)
		})
	}

	// Evaluate the formula with panic recovery so malformed formulas fail only this cell
	result, err := func() (res any, evalErr error) {
		defer func() {
			if r := recover(); r != nil {
				evalErr = fmt.Errorf("formula evaluation panicked: %v", r)
			}
		}()
		return evaluator.Evaluate(formula)
	}()
	if err != nil {
		e.logger.WithError(ctx, err).WithFields(map[string]any{
			"column":  req.Node.ID,
			"formula": formula,
		}).Error("Failed to evaluate formula")
		return utils.NewFailedResult(fmt.Errorf("formula evaluation failed: %w", err)), nil
	}

	e.logger.WithFields(ctx, map[string]any{
		"column": req.Node.ID,
		"result": result,
	}).Info("Derived column formula evaluated successfully")

	return utils.NewCompletedResult(
		result,
		map[string]any{
			"source":  "derived",
			"formula": formula,
		},
	), nil
}

// Validate checks if derived configuration is valid
func (e *Engine) Validate(node *entities.Node) error {
	if node.RunSettings == nil || len(node.RunSettings.DependsOn) == 0 {
		return fmt.Errorf("derived node must have at least one dependency")
	}
	return nil
}

// GetType returns the engine type
func (e *Engine) GetType() string {
	return "derived"
}
