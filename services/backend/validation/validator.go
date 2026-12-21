package validation

// validator implements Validator interface
type validator struct{}

// NewValidator creates a single validator instance
func NewValidator() Validator {
	return &validator{}
}
