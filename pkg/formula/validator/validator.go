package validator

import (
	"fmt"
	"strings"

	"github.com/texauhq/texau-v3-workflows/pkg/formula/lexer"
	"github.com/texauhq/texau-v3-workflows/pkg/formula/parser"
)

// ColumnMetadata stores column ID and DataType
type ColumnMetadata struct {
	ID       string
	DataType string // "text", "number", "boolean", "date", "json"
}

// Validator validates formulas using lexer and parser
type Validator struct {
	columnMetadata map[string]string // columnID -> dataType
	displayNames   map[string]string // columnID -> display name, for error messages only
}

// SetDisplayNames makes error messages show column names instead of IDs.
func (v *Validator) SetDisplayNames(names map[string]string) { v.displayNames = names }

func (v *Validator) label(id string) string {
	if n := v.displayNames[id]; n != "" {
		return n
	}
	return id
}

// New creates a new validator with column IDs only (backward compatibility)
func New(allowedColumnIDs []string) *Validator {
	columnMap := make(map[string]string)
	for _, id := range allowedColumnIDs {
		columnMap[id] = "" // Empty dataType means type validation will be skipped
	}
	return &Validator{
		columnMetadata: columnMap,
	}
}

// NewWithMetadata creates a new validator with column metadata (ID + DataType)
func NewWithMetadata(columnMetadata map[string]string) *Validator {
	return &Validator{
		columnMetadata: columnMetadata,
	}
}

// getColumnDataType retrieves the data type for a column ID
func (v *Validator) getColumnDataType(columnID string) (string, bool) {
	dataType, exists := v.columnMetadata[columnID]
	return dataType, exists
}

// hasColumnMetadata checks if we have type information for columns
func (v *Validator) hasColumnMetadata() bool {
	if len(v.columnMetadata) == 0 {
		return false
	}
	// Check if at least one column has a non-empty dataType
	for _, dataType := range v.columnMetadata {
		if dataType != "" {
			return true
		}
	}
	return false
}

// MaxFormulaLength is the longest formula Validate accepts; it also bounds AST depth for left-nested chains.
const MaxFormulaLength = 10_000

// Validate validates a formula string
func (v *Validator) Validate(formula string) *ValidationResult {
	result := NewValidationResult()

	if len(formula) > MaxFormulaLength {
		result.AddSyntaxError(fmt.Sprintf("formula is longer than %d characters", MaxFormulaLength), 1, 0, 0)
		return result
	}

	// Step 1: Lexical analysis
	l := lexer.New(formula)
	for {
		tok := l.NextToken()
		if tok.Type == lexer.EOF {
			break
		}
		if tok.Type == lexer.ILLEGAL {
			result.AddSyntaxError(
				fmt.Sprintf("illegal character: %q", tok.Literal),
				tok.Line,
				tok.Column,
				tok.Position,
			)
		}
	}

	// If we have lexical errors, return early
	if !result.Valid {
		return result
	}

	// Step 2: Parsing - reuse the same lexer
	l.Reset()
	p := parser.New(l)
	program := p.ParseProgram()

	for _, e := range p.SyntaxErrors() {
		result.AddSyntaxError(e.Message, e.Token.Line, e.Token.Column, e.Token.Position)
	}

	// If we have parsing errors, return early
	if !result.Valid {
		return result
	}

	// Step 3: Validate AST
	v.validateAST(program, result)

	return result
}

// validateAST validates the AST nodes
func (v *Validator) validateAST(program *parser.Program, result *ValidationResult) {
	for _, expr := range program.Expressions {
		v.validateExpression(expr, result)
	}
}

// validateExpression validates an expression node
func (v *Validator) validateExpression(expr parser.Expression, result *ValidationResult) {
	switch e := expr.(type) {
	case *parser.Identifier:
		if e.IsColumnReference {
			v.validateColumnReference(e, result)
		} else {
			// Non-column identifiers that appear standalone are undefined variables
			// (function names are validated as part of CallExpression)
			tok := e.GetToken()
			result.AddSyntaxError(
				fmt.Sprintf("Undefined identifier: %s", e.Value),
				tok.Line,
				tok.Column,
				tok.Position,
			)
		}
	case *parser.CallExpression:
		v.validateFunctionCall(e, result)
	case *parser.InfixExpression:
		v.validateInfixExpression(e, result)
	case *parser.PrefixExpression:
		v.validatePrefixExpression(e, result)
	case *parser.IfExpression:
		v.validateIfExpression(e, result)
	case *parser.DotExpression:
		v.validateDotExpression(e, result)
	}
}

// validateColumnReference validates a column reference
func (v *Validator) validateColumnReference(ident *parser.Identifier, result *ValidationResult) {
	columnID := ident.Value
	_, exists := v.columnMetadata[columnID]
	if !exists {
		tok := ident.GetToken()
		result.AddColumnError(
			fmt.Sprintf("Column '%s' not found in table", v.label(columnID)),
			tok.Line,
			tok.Column,
			tok.Position,
		)
	}
}

// validateFunctionCall validates a function call
func (v *Validator) validateFunctionCall(call *parser.CallExpression, result *ValidationResult) {
	// Get function name
	funcIdent, ok := call.Function.(*parser.Identifier)
	if !ok {
		tok := call.GetToken()
		result.AddFunctionError(
			"Invalid function call syntax",
			tok.Line,
			tok.Column,
			tok.Position,
		)
		return
	}

	funcName := strings.ToUpper(funcIdent.Value)

	// Check if function is allowed
	sig, ok := GetFunctionSignature(funcName)
	if !ok {
		tok := call.GetToken()
		result.AddFunctionError(
			fmt.Sprintf("Unknown function: %s", funcName),
			tok.Line,
			tok.Column,
			tok.Position,
		)
		return
	}

	// Validate argument count
	argCount := len(call.Arguments)
	if sig.MinArgs > 0 && argCount < sig.MinArgs {
		tok := call.GetToken()
		result.AddFunctionError(
			fmt.Sprintf("Function %s requires at least %d arguments, got %d", funcName, sig.MinArgs, argCount),
			tok.Line,
			tok.Column,
			tok.Position,
		)
	}
	if sig.MaxArgs >= 0 && argCount > sig.MaxArgs {
		tok := call.GetToken()
		result.AddFunctionError(
			fmt.Sprintf("Function %s accepts at most %d arguments, got %d", funcName, sig.MaxArgs, argCount),
			tok.Line,
			tok.Column,
			tok.Position,
		)
	}

	// Validate arguments recursively
	for _, arg := range call.Arguments {
		v.validateExpression(arg, result)
	}

	// Type validation (only if we have column metadata)
	if v.hasColumnMetadata() {
		v.validateFunctionCallTypes(call, funcName, result)
	}
}

// validateFunctionCallTypes validates that function arguments match expected types
func (v *Validator) validateFunctionCallTypes(call *parser.CallExpression, funcName string, result *ValidationResult) {
	reqs, ok := GetFunctionTypeRequirements(funcName)
	if !ok {
		// No type requirements defined for this function, skip type validation
		return
	}

	argCount := len(call.Arguments)
	if argCount == 0 {
		return
	}

	// Handle variable arguments (e.g., MIN, MAX, CONCAT with "*" suffix)
	for i, arg := range call.Arguments {
		argType := v.getExpressionType(arg)

		// Skip validation if type is unknown (e.g., column without metadata)
		if argType == "unknown" {
			continue
		}

		// Determine expected type for this argument position
		var expectedType string
		if i < len(reqs) {
			expectedType = reqs[i]
		} else if len(reqs) > 0 {
			// For variable args, use the last requirement
			expectedType = reqs[len(reqs)-1]
		} else {
			continue
		}

		// Handle variable arguments with "*" suffix (all must match)
		if len(expectedType) > 0 && expectedType[len(expectedType)-1] == '*' {
			baseType := expectedType[:len(expectedType)-1]
			if !IsTypeCompatible(argType, baseType) {
				argTok := arg.GetToken()
				result.AddTypeError(
					fmt.Sprintf("Function %s requires %s type for all arguments, but argument %d is %s type", funcName, baseType, i+1, argType),
					argTok.Line,
					argTok.Column,
					argTok.Position,
				)
			}
		} else {
			// Check type compatibility
			if !IsTypeCompatible(argType, expectedType) {
				argTok := arg.GetToken()
				// Generate helpful error message
				var typeDesc string
				if ident, ok := arg.(*parser.Identifier); ok && ident.IsColumnReference {
					dataType, _ := v.getColumnDataType(ident.Value)
					typeDesc = fmt.Sprintf("column '%s' (type: %s)", v.label(ident.Value), dataType)
				} else {
					typeDesc = fmt.Sprintf("type %s", argType)
				}

				result.AddTypeError(
					fmt.Sprintf("Function %s requires %s type for argument %d, but got %s", funcName, expectedType, i+1, typeDesc),
					argTok.Line,
					argTok.Column,
					argTok.Position,
				)
			}
		}
	}
}

// validateInfixExpression validates an infix expression
func (v *Validator) validateInfixExpression(expr *parser.InfixExpression, result *ValidationResult) {
	v.validateExpression(expr.Left, result)
	v.validateExpression(expr.Right, result)

	// Type validation (only if we have column metadata)
	if v.hasColumnMetadata() {
		v.validateInfixExpressionTypes(expr, result)
	}

	// Semantic validation for comparison operators (always runs)
	v.validateSemanticComparison(expr, result)
}

// validateInfixExpressionTypes validates that operator operands match expected types
func (v *Validator) validateInfixExpressionTypes(expr *parser.InfixExpression, result *ValidationResult) {
	req, ok := GetOperatorTypeRequirements(strings.ToUpper(expr.Operator))
	if !ok {
		// No type requirements defined for this operator, skip type validation
		return
	}

	leftType := v.getExpressionType(expr.Left)
	rightType := v.getExpressionType(expr.Right)

	// Skip validation if types are unknown
	if leftType == "unknown" || rightType == "unknown" {
		return
	}

	// Check left operand type
	if !IsTypeCompatible(leftType, req.LeftType) {
		leftTok := expr.Left.GetToken()
		var typeDesc string
		if ident, ok := expr.Left.(*parser.Identifier); ok && ident.IsColumnReference {
			dataType, _ := v.getColumnDataType(ident.Value)
			typeDesc = fmt.Sprintf("column '%s' (type: %s)", v.label(ident.Value), dataType)
		} else {
			typeDesc = fmt.Sprintf("type %s", leftType)
		}
		result.AddTypeError(
			fmt.Sprintf("Operator %s requires %s type for left operand, but got %s", expr.Operator, req.LeftType, typeDesc),
			leftTok.Line,
			leftTok.Column,
			leftTok.Position,
		)
	}

	// Check right operand type
	if !IsTypeCompatible(rightType, req.RightType) {
		rightTok := expr.Right.GetToken()
		var typeDesc string
		if ident, ok := expr.Right.(*parser.Identifier); ok && ident.IsColumnReference {
			dataType, _ := v.getColumnDataType(ident.Value)
			typeDesc = fmt.Sprintf("column '%s' (type: %s)", v.label(ident.Value), dataType)
		} else {
			typeDesc = fmt.Sprintf("type %s", rightType)
		}
		result.AddTypeError(
			fmt.Sprintf("Operator %s requires %s type for right operand, but got %s", expr.Operator, req.RightType, typeDesc),
			rightTok.Line,
			rightTok.Column,
			rightTok.Position,
		)
	}

	// For comparison operators with union types (number|text), ensure both operands are the same type
	if req.LeftType == "number|text" && req.RightType == "number|text" {
		if leftType != rightType {
			rightTok := expr.Right.GetToken()
			result.AddTypeError(
				fmt.Sprintf("Operator %s requires both operands to be the same type, but got %s and %s", expr.Operator, leftType, rightType),
				rightTok.Line,
				rightTok.Column,
				rightTok.Position,
			)
		}
	}
}

// validateSemanticComparison performs semantic validation for comparison operators
// This catches cases where types are incompatible even when column metadata is incomplete
func (v *Validator) validateSemanticComparison(expr *parser.InfixExpression, result *ValidationResult) {
	// Only validate comparison operators
	comparisonOps := map[string]bool{">": true, "<": true, ">=": true, "<=": true}
	if !comparisonOps[expr.Operator] {
		return
	}

	// Check if we have a column reference compared with a literal
	leftIsColumn := v.isColumnReference(expr.Left)
	rightIsColumn := v.isColumnReference(expr.Right)
	leftIsStringLiteral := v.isStringLiteral(expr.Left)
	rightIsStringLiteral := v.isStringLiteral(expr.Right)
	leftIsNumberLiteral := v.isNumberLiteral(expr.Left)
	rightIsNumberLiteral := v.isNumberLiteral(expr.Right)

	// Case 1: Column compared with string literal
	if leftIsColumn && rightIsStringLiteral {
		columnType := v.getColumnTypeFromExpr(expr.Left)
		if columnType == "number" {
			rightTok := expr.Right.GetToken()
			result.AddTypeError(
				fmt.Sprintf("Cannot compare number column with text value using '%s' operator", expr.Operator),
				rightTok.Line,
				rightTok.Column,
				rightTok.Position,
			)
		}
	}

	// Case 2: String literal compared with column
	if rightIsColumn && leftIsStringLiteral {
		columnType := v.getColumnTypeFromExpr(expr.Right)
		if columnType == "number" {
			leftTok := expr.Left.GetToken()
			result.AddTypeError(
				fmt.Sprintf("Cannot compare text value with number column using '%s' operator", expr.Operator),
				leftTok.Line,
				leftTok.Column,
				leftTok.Position,
			)
		}
	}

	// Case 3: Column compared with number literal
	if leftIsColumn && rightIsNumberLiteral {
		columnType := v.getColumnTypeFromExpr(expr.Left)
		if columnType == "text" {
			rightTok := expr.Right.GetToken()
			result.AddTypeError(
				fmt.Sprintf("Cannot compare text column with number value using '%s' operator", expr.Operator),
				rightTok.Line,
				rightTok.Column,
				rightTok.Position,
			)
		}
	}

	// Case 4: Number literal compared with column
	if rightIsColumn && leftIsNumberLiteral {
		columnType := v.getColumnTypeFromExpr(expr.Right)
		if columnType == "text" {
			leftTok := expr.Left.GetToken()
			result.AddTypeError(
				fmt.Sprintf("Cannot compare number value with text column using '%s' operator", expr.Operator),
				leftTok.Line,
				leftTok.Column,
				leftTok.Position,
			)
		}
	}
}

// isColumnReference checks if an expression is a column reference
func (v *Validator) isColumnReference(expr parser.Expression) bool {
	if ident, ok := expr.(*parser.Identifier); ok {
		return ident.IsColumnReference
	}
	return false
}

// isStringLiteral checks if an expression is a string literal
func (v *Validator) isStringLiteral(expr parser.Expression) bool {
	_, ok := expr.(*parser.StringLiteral)
	return ok
}

// isNumberLiteral checks if an expression is a number literal (int or float)
func (v *Validator) isNumberLiteral(expr parser.Expression) bool {
	if _, ok := expr.(*parser.IntegerLiteral); ok {
		return true
	}
	if _, ok := expr.(*parser.FloatLiteral); ok {
		return true
	}
	return false
}

// getColumnTypeFromExpr extracts the column type from an expression
func (v *Validator) getColumnTypeFromExpr(expr parser.Expression) string {
	if ident, ok := expr.(*parser.Identifier); ok && ident.IsColumnReference {
		dataType, exists := v.getColumnDataType(ident.Value)
		if exists && dataType != "" {
			return dataType
		}
	}
	return "unknown"
}

// validatePrefixExpression validates a prefix expression
func (v *Validator) validatePrefixExpression(expr *parser.PrefixExpression, result *ValidationResult) {
	v.validateExpression(expr.Right, result)

	// Type validation (only if we have column metadata)
	if v.hasColumnMetadata() {
		v.validatePrefixExpressionTypes(expr, result)
	}
}

// validatePrefixExpressionTypes validates that prefix operator operand matches expected type
func (v *Validator) validatePrefixExpressionTypes(expr *parser.PrefixExpression, result *ValidationResult) {
	req, ok := GetPrefixOperatorTypeRequirements(expr.Operator)
	if !ok {
		// No type requirements defined for this operator, skip type validation
		return
	}

	operandType := v.getExpressionType(expr.Right)

	// Skip validation if type is unknown
	if operandType == "unknown" {
		return
	}

	// Check operand type
	if !IsTypeCompatible(operandType, req.OperandType) {
		rightTok := expr.Right.GetToken()
		var typeDesc string
		if ident, ok := expr.Right.(*parser.Identifier); ok && ident.IsColumnReference {
			dataType, _ := v.getColumnDataType(ident.Value)
			typeDesc = fmt.Sprintf("column '%s' (type: %s)", v.label(ident.Value), dataType)
		} else {
			typeDesc = fmt.Sprintf("type %s", operandType)
		}
		result.AddTypeError(
			fmt.Sprintf("Operator %s requires %s type, but got %s", expr.Operator, req.OperandType, typeDesc),
			rightTok.Line,
			rightTok.Column,
			rightTok.Position,
		)
	}
}

// validateIfExpression validates an if expression
func (v *Validator) validateIfExpression(expr *parser.IfExpression, result *ValidationResult) {
	v.validateExpression(expr.Condition, result)
	v.validateExpression(expr.Consequence, result)
	if expr.Alternative != nil {
		v.validateExpression(expr.Alternative, result)
	}

	// Type validation (only if we have column metadata)
	if v.hasColumnMetadata() {
		v.validateIfExpressionTypes(expr, result)
	}
}

// validateIfExpressionTypes validates that IF expression condition is boolean
func (v *Validator) validateIfExpressionTypes(expr *parser.IfExpression, result *ValidationResult) {
	conditionType := v.getExpressionType(expr.Condition)

	// Skip validation if type is unknown
	if conditionType == "unknown" {
		return
	}

	// IF condition must be boolean
	if conditionType != "boolean" {
		condTok := expr.Condition.GetToken()
		var typeDesc string
		if ident, ok := expr.Condition.(*parser.Identifier); ok && ident.IsColumnReference {
			dataType, _ := v.getColumnDataType(ident.Value)
			typeDesc = fmt.Sprintf("column '%s' (type: %s)", v.label(ident.Value), dataType)
		} else {
			typeDesc = fmt.Sprintf("type %s", conditionType)
		}
		result.AddTypeError(
			fmt.Sprintf("IF expression condition must be boolean type, but got %s", typeDesc),
			condTok.Line,
			condTok.Column,
			condTok.Position,
		)
	}
}

// validateDotExpression validates a dot expression (property access)
func (v *Validator) validateDotExpression(expr *parser.DotExpression, result *ValidationResult) {
	// Validate the left side (the object being accessed)
	v.validateExpression(expr.Left, result)

	// Don't validate property names if they are simple identifiers
	// Property names are just field names, not variables that need to be defined
	// We only validate if property is a complex expression (not a simple identifier)
	if _, ok := expr.Property.(*parser.Identifier); !ok {
		v.validateExpression(expr.Property, result)
	}
}

// getExpressionType infers the data type of an expression
func (v *Validator) getExpressionType(expr parser.Expression) string {
	switch e := expr.(type) {
	case *parser.IntegerLiteral:
		return "number"
	case *parser.FloatLiteral:
		return "number"
	case *parser.StringLiteral:
		return "text"
	case *parser.BooleanLiteral:
		return "boolean"
	case *parser.NullLiteral:
		return "null"
	case *parser.Identifier:
		if e.IsColumnReference {
			dataType, exists := v.getColumnDataType(e.Value)
			if exists && dataType != "" {
				return dataType
			}
			// If column exists but no dataType, return "unknown" to skip type validation
			return "unknown"
		}
		// Regular identifier (function name, etc.) - return unknown
		return "unknown"
	case *parser.CallExpression:
		return v.getFunctionReturnType(e)
	case *parser.InfixExpression:
		return v.getOperatorReturnType(e.Operator)
	case *parser.PrefixExpression:
		return v.getPrefixOperatorReturnType(e.Operator)
	case *parser.IfExpression:
		// IF returns the type of the consequence (or alternative)
		if e.Consequence != nil {
			return v.getExpressionType(e.Consequence)
		}
		return "unknown"
	case *parser.DotExpression:
		// Dot expressions typically return "json" or "unknown"
		return "unknown"
	default:
		return "unknown"
	}
}

// getFunctionReturnType returns the return type of a function call
func (v *Validator) getFunctionReturnType(call *parser.CallExpression) string {
	funcIdent, ok := call.Function.(*parser.Identifier)
	if !ok {
		return "unknown"
	}

	funcName := strings.ToUpper(funcIdent.Value)

	// Map function names to their return types
	switch funcName {
	// Math functions return number
	case "ABS", "MIN", "MAX", "ROUND", "FLOOR", "CEIL":
		return "number"

	// String functions return text
	case "UPPER", "LOWER", "TRIM", "CONCAT", "CONCATENATE", "REPLACE", "SUBSTRING", "AFTER",
		"STATUS", "ERROR", "PROVIDER",
		"DOMAIN", "EXTRACT_DOMAIN", "CLEAN_URL", "EXTRACT_EMAIL",
		"SLUGIFY", "TITLE_CASE", "FIRST_NAME", "LAST_NAME", "REGEX_EXTRACT":
		return "text"

	// Length and lookup count functions return number
	case "LEN", "LENGTH", "LOOKUP_COUNT":
		return "number"

	// Row ID lookup functions return text
	case "LOOKUP_ROW_ID", "ROW_ID":
		return "text"

	// Logical functions return boolean
	case "AND", "OR", "NOT", "IS_VALID_EMAIL":
		return "boolean"

	// Contains/Includes return boolean
	case "INCLUDES", "CONTAINS":
		return "boolean"

	// IF / COALESCE return the type of their first value argument
	case "IF":
		if len(call.Arguments) >= 2 {
			return v.getExpressionType(call.Arguments[1])
		}
		return "unknown"

	case "COALESCE":
		inferred := ""
		for _, arg := range call.Arguments {
			t := v.getExpressionType(arg)
			if t == "null" {
				continue
			}
			if t == "unknown" {
				return "unknown"
			}
			if inferred == "" {
				inferred = t
			} else if inferred != t {
				return "unknown"
			}
		}
		if inferred != "" {
			return inferred
		}
		return "unknown"

	default:
		return "unknown"
	}
}

// getOperatorReturnType returns the return type of an infix operator
func (v *Validator) getOperatorReturnType(operator string) string {
	req, ok := GetOperatorTypeRequirements(strings.ToUpper(operator))
	if ok {
		return req.ReturnType
	}
	return "unknown"
}

// getPrefixOperatorReturnType returns the return type of a prefix operator
func (v *Validator) getPrefixOperatorReturnType(operator string) string {
	req, ok := GetPrefixOperatorTypeRequirements(operator)
	if ok {
		return req.ReturnType
	}
	return "unknown"
}
