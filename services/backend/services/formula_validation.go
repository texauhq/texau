package services

import (
	"context"
	"fmt"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	formulaValidator "github.com/texauhq/texau-v3-workflows/services/backend/internal/formula/validator"
)

// ValidateFormula validates a formula for a given table
func (s *service) ValidateFormula(ctx context.Context, tableID string, workspaceID string, formula string) (*responses.FormulaValidationResponse, error) {
	// Fetch all columns for the table (with workspace validation via JOIN)
	columns, err := s.repo.GetAllTableColumns(ctx, tableID, workspaceID, nil)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get table columns for formula validation")
		return nil, fmt.Errorf("failed to get table columns: %w", err)
	}

	// Extract column metadata (ID -> DataType)
	columnMetadata := make(map[string]string)
	displayNames := make(map[string]string)
	for _, col := range columns {
		// Use empty string as default if DataType is not set
		dataType := col.DataType
		if dataType == "" {
			dataType = "text" // Default to text if not specified
		}
		columnMetadata[col.ID] = dataType
		displayNames[col.ID] = col.DisplayName
	}

	// Create validator with column metadata
	validator := formulaValidator.NewWithMetadata(columnMetadata)
	validator.SetDisplayNames(displayNames)

	// Validate formula
	validationResult := validator.Validate(formula)

	// Convert to response format
	response := &responses.FormulaValidationResponse{
		Valid:  validationResult.Valid,
		Errors: make([]responses.ValidationError, len(validationResult.Errors)),
	}

	for i, err := range validationResult.Errors {
		response.Errors[i] = responses.ValidationError{
			Type:     err.Type,
			Message:  err.Message,
			Line:     err.Line,
			Column:   err.Column,
			Position: err.Position,
		}
	}

	return response, nil
}
