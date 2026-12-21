package validator

import pkgvalidator "github.com/texauhq/texau-v3-workflows/pkg/formula/validator"

type Validator = pkgvalidator.Validator
type ValidationResult = pkgvalidator.ValidationResult
type ValidationError = pkgvalidator.ValidationError
type FunctionSignature = pkgvalidator.FunctionSignature
type OperatorTypeRequirement = pkgvalidator.OperatorTypeRequirement
type PrefixOperatorTypeRequirement = pkgvalidator.PrefixOperatorTypeRequirement

var (
	AllowedFunctions               = pkgvalidator.AllowedFunctions
	FunctionTypeRequirements       = pkgvalidator.FunctionTypeRequirements
	OperatorTypeRequirements       = pkgvalidator.OperatorTypeRequirements
	PrefixOperatorTypeRequirements = pkgvalidator.PrefixOperatorTypeRequirements
)

func New(allowedColumnIDs []string) *Validator {
	return pkgvalidator.New(allowedColumnIDs)
}

func NewWithMetadata(columnMetadata map[string]string) *Validator {
	return pkgvalidator.NewWithMetadata(columnMetadata)
}

func IsFunctionAllowed(name string) bool {
	return pkgvalidator.IsFunctionAllowed(name)
}

func GetFunctionSignature(name string) (*FunctionSignature, bool) {
	return pkgvalidator.GetFunctionSignature(name)
}

func GetFunctionTypeRequirements(funcName string) ([]string, bool) {
	return pkgvalidator.GetFunctionTypeRequirements(funcName)
}

func GetOperatorTypeRequirements(operator string) (OperatorTypeRequirement, bool) {
	return pkgvalidator.GetOperatorTypeRequirements(operator)
}

func GetPrefixOperatorTypeRequirements(operator string) (PrefixOperatorTypeRequirement, bool) {
	return pkgvalidator.GetPrefixOperatorTypeRequirements(operator)
}

func IsTypeCompatible(actualType, expectedType string) bool {
	return pkgvalidator.IsTypeCompatible(actualType, expectedType)
}
