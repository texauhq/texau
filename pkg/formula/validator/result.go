package validator

// ValidationResult represents the result of formula validation
type ValidationResult struct {
	Valid  bool
	Errors []ValidationError
}

// ValidationError represents a single validation error
type ValidationError struct {
	Type     string // "syntax", "function", "column", "type"
	Message  string
	Line     int
	Column   int
	Position int
}

// NewValidationResult creates a new validation result
func NewValidationResult() *ValidationResult {
	return &ValidationResult{
		Valid:  true,
		Errors: []ValidationError{},
	}
}

// AddError adds an error to the validation result
func (vr *ValidationResult) AddError(errType, message string, line, column, position int) {
	vr.Valid = false
	vr.Errors = append(vr.Errors, ValidationError{
		Type:     errType,
		Message:  message,
		Line:     line,
		Column:   column,
		Position: position,
	})
}

// AddSyntaxError adds a syntax error
func (vr *ValidationResult) AddSyntaxError(message string, line, column, position int) {
	vr.AddError("syntax", message, line, column, position)
}

// AddFunctionError adds a function error
func (vr *ValidationResult) AddFunctionError(message string, line, column, position int) {
	vr.AddError("function", message, line, column, position)
}

// AddColumnError adds a column reference error
func (vr *ValidationResult) AddColumnError(message string, line, column, position int) {
	vr.AddError("column", message, line, column, position)
}

// AddTypeError adds a type error
func (vr *ValidationResult) AddTypeError(message string, line, column, position int) {
	vr.AddError("type", message, line, column, position)
}
