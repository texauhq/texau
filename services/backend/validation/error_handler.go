package validation

import (
	"fmt"
	"strings"

	"github.com/gin-gonic/gin/binding"
	v "github.com/go-playground/validator/v10"
	"github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

// HandleValidationError transforms Gin validation errors into user-friendly DomainErrors
// This converts raw validation errors like "Key: 'CreateTableRowRequest.Count' Error:Field validation for 'Count' failed on the 'max' tag"
// into clean, readable messages like "Count must be at most 1000"
func HandleValidationError(err error) *errors.DomainError {
	if err == nil {
		return nil
	}

	// Check if it's a validator.ValidationErrors type
	if validationErrs, ok := err.(v.ValidationErrors); ok {
		// Get the first validation error
		if len(validationErrs) > 0 {
			firstErr := validationErrs[0]
			message := formatValidationError(firstErr)
			return errors.NewValidationError(message, nil)
		}
	}

	// If type assertion failed, parse the raw error string
	// The validator library returns errors like:
	// "Key: 'GeneratePromptRequest.Description' Error:Field validation for 'Description' failed on the 'max' tag"
	rawMsg := err.Error()

	if strings.Contains(rawMsg, "Field validation") {
		return parseRawValidationMessage(rawMsg)
	}

	// Handle other binding errors (JSON parsing, type mismatch, etc.)
	message := rawMsg
	if strings.Contains(message, "cannot unmarshal") {
		message = "Invalid request format. Please check the data types in your request."
	} else if strings.Contains(message, "invalid character") {
		message = "Invalid JSON format. Please check your request syntax."
	} else if strings.Contains(message, "EOF") {
		message = "Request body is empty or incomplete."
	}

	return errors.NewValidationError(message, nil)
}

// formatValidationError converts a validator.FieldError into a user-friendly message
func formatValidationError(fe v.FieldError) string {
	fieldName := getFieldName(fe)

	switch fe.Tag() {
	case "required":
		return fmt.Sprintf("%s is required", fieldName)

	case "uuid":
		return fmt.Sprintf("%s must be a valid UUID", fieldName)

	case "min":
		// Special handling for numeric min
		if fe.Type().String() == "int" || fe.Type().String() == "float64" {
			return fmt.Sprintf("%s must be at least %s", fieldName, fe.Param())
		}
		return fmt.Sprintf("%s must have at least %s characters", fieldName, fe.Param())

	case "max":
		// Special handling for numeric max
		if fe.Type().String() == "int" || fe.Type().String() == "float64" {
			return fmt.Sprintf("%s must be at most %s", fieldName, fe.Param())
		}
		return fmt.Sprintf("%s must have at most %s characters", fieldName, fe.Param())

	case "email":
		return fmt.Sprintf("%s must be a valid email address", fieldName)

	case "url":
		return fmt.Sprintf("%s must be a valid URL", fieldName)

	case "oneof":
		options := strings.ReplaceAll(fe.Param(), " ", ", ")
		return fmt.Sprintf("%s must be one of: %s", fieldName, options)

	case "required_if":
		return fmt.Sprintf("%s is required when certain conditions are met", fieldName)

	case "len":
		return fmt.Sprintf("%s must be exactly %s characters", fieldName, fe.Param())

	case "eq":
		return fmt.Sprintf("%s must equal %s", fieldName, fe.Param())

	case "ne":
		return fmt.Sprintf("%s must not equal %s", fieldName, fe.Param())

	case "gt":
		return fmt.Sprintf("%s must be greater than %s", fieldName, fe.Param())

	case "gte":
		return fmt.Sprintf("%s must be greater than or equal to %s", fieldName, fe.Param())

	case "lt":
		return fmt.Sprintf("%s must be less than %s", fieldName, fe.Param())

	case "lte":
		return fmt.Sprintf("%s must be less than or equal to %s", fieldName, fe.Param())

	default:
		// Fallback for unknown validation tags
		return fmt.Sprintf("%s failed validation (%s)", fieldName, fe.Tag())
	}
}

func getFieldName(fe v.FieldError) string {
	return splitCamelCase(fe.Field())
}

// splitCamelCase converts PascalCase/camelCase to readable format
// "WorkspaceID" -> "Workspace ID"
// "tableName" -> "table Name"
func splitCamelCase(s string) string {
	if s == "" {
		return s
	}

	var result []rune
	for i, r := range s {
		if i > 0 && isUpperCase(r) && !isUpperCase(rune(s[i-1])) {
			result = append(result, ' ')
		}
		result = append(result, r)
	}

	return string(result)
}

// isUpperCase checks if a rune is an uppercase letter
func isUpperCase(r rune) bool {
	return r >= 'A' && r <= 'Z'
}

// RegisterCustomValidators registers any custom validation tags with Gin
// Call this during application initialization
func RegisterCustomValidators() {
	if val, ok := binding.Validator.Engine().(*v.Validate); ok {
		// Register custom validators here if needed
		_ = val
		// Example:
		// val.RegisterValidation("custom_tag", customValidationFunc)
	}
}

// parseRawValidationMessage extracts user-friendly message from raw validation error strings
// Input: "Key: 'GeneratePromptRequest.Description' Error:Field validation for 'Description' failed on the 'max' tag"
// Output: User-friendly DomainError
func parseRawValidationMessage(rawMsg string) *errors.DomainError {
	// Extract field name
	var fieldName string
	if idx := strings.Index(rawMsg, "Field validation for '"); idx != -1 {
		start := idx + len("Field validation for '")
		if end := strings.Index(rawMsg[start:], "'"); end != -1 {
			fieldName = rawMsg[start : start+end]
		}
	}

	// Extract validation tag
	var tag string
	if idx := strings.Index(rawMsg, "failed on the '"); idx != -1 {
		start := idx + len("failed on the '")
		if end := strings.Index(rawMsg[start:], "'"); end != -1 {
			tag = rawMsg[start : start+end]
		}
	}

	// Generate user-friendly message
	var message string
	if fieldName != "" && tag != "" {
		readableFieldName := splitCamelCase(fieldName)
		switch tag {
		case "required":
			message = fmt.Sprintf("%s is required", readableFieldName)
		case "min":
			message = fmt.Sprintf("%s must have at least 10 characters", readableFieldName)
		case "max":
			message = fmt.Sprintf("%s must have at most 1000 characters", readableFieldName)
		case "uuid":
			message = fmt.Sprintf("%s must be a valid UUID", readableFieldName)
		case "email":
			message = fmt.Sprintf("%s must be a valid email address", readableFieldName)
		case "url":
			message = fmt.Sprintf("%s must be a valid URL", readableFieldName)
		case "oneof":
			message = fmt.Sprintf("%s has an invalid value", readableFieldName)
		default:
			message = fmt.Sprintf("%s validation failed", readableFieldName)
		}
	} else {
		message = "Request validation failed. Please check your input."
	}

	return errors.NewValidationError(message, nil)
}
