package requests

// ValidateFormulaRequest represents the request to validate a formula
type ValidateFormulaRequest struct {
	Formula string `json:"formula" binding:"required"`
	TableID string `json:"table_id" binding:"required"`
}
