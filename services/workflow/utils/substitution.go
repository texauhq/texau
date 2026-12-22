package utils

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"gorm.io/gorm"
)

const (
	// InputMappingModeColumnID treats InputMapping values as column IDs (processor).
	InputMappingModeColumnID = "columnId"
	// InputMappingModeDirect treats InputMapping values as literal values (datasource).
	InputMappingModeDirect = "direct"

	// InputTypeDirect is the input_parameter_schema "input_type" value declaring that a
	// parameter is supplied as a literal rather than a column reference.
	InputTypeDirect = "direct"
)

// DirectInputFields returns the names of the parameters in an action's input parameter
// schema that carry a literal value instead of a column reference. A parameter qualifies
// when it declares input_type: "direct", or when its type is select/dynamic_select (which
// have always carried direct values).
func DirectInputFields(schemaJSON string) map[string]bool {
	directFields := make(map[string]bool)
	if schemaJSON == "" {
		return directFields
	}

	var inputParams []map[string]interface{}
	if err := json.Unmarshal([]byte(schemaJSON), &inputParams); err != nil {
		return directFields
	}

	for _, param := range inputParams {
		paramName, _ := param["name"].(string)
		if paramName == "" {
			continue
		}
		if inputType, ok := param["input_type"].(string); ok && inputType == InputTypeDirect {
			directFields[paramName] = true
			continue
		}
		paramType, _ := param["type"].(string)
		if paramType == "select" || paramType == "multi_select" || paramType == "dynamic_select" {
			directFields[paramName] = true
		}
	}

	return directFields
}

// TemplateDirectInputFields returns the parameters that declare input_type: "direct" and are
// not select/dynamic_select. Only these accept column placeholders mixed into their value.
func TemplateDirectInputFields(schemaJSON string) map[string]bool {
	out := make(map[string]bool)
	var params []map[string]interface{}
	if schemaJSON == "" || json.Unmarshal([]byte(schemaJSON), &params) != nil {
		return out
	}
	for _, p := range params {
		name, _ := p["name"].(string)
		it, _ := p["input_type"].(string)
		t, _ := p["type"].(string)
		if name != "" && it == InputTypeDirect && t != "select" && t != "multi_select" && t != "dynamic_select" {
			out[name] = true
		}
	}
	return out
}

// BuildFieldInputMappingModes returns per-field substitution mode overrides for an action's
// input parameter schema: direct-value fields resolve as literals, every other parameter
// keeps the caller's default mode.
func BuildFieldInputMappingModes(schemaJSON string) map[string]string {
	directFields := DirectInputFields(schemaJSON)
	fieldModes := make(map[string]string, len(directFields))
	for paramName := range directFields {
		fieldModes[paramName] = InputMappingModeDirect
	}
	return fieldModes
}

// InputParameter represents a parameter definition from an action's inputParameterSchema.
type InputParameter struct {
	Name         string      `json:"name"`
	Type         string      `json:"type,omitempty"`
	Optional     bool        `json:"optional,omitempty"`
	InputType    string      `json:"input_type,omitempty"`
	Depends      []string    `json:"depends,omitempty"`
	DefaultValue interface{} `json:"defaultValue,omitempty"`
}

// ApplyInputDefaults returns a copy of inputMapping populated with default values from schema
// for any parameter missing (or nil/empty string) in inputMapping.
func ApplyInputDefaults(inputMapping map[string]interface{}, schema []InputParameter) map[string]interface{} {
	out := make(map[string]interface{}, len(inputMapping)+len(schema))
	for k, v := range inputMapping {
		out[k] = v
	}
	for _, param := range schema {
		if param.Name == "" || param.DefaultValue == nil {
			continue
		}
		if s, ok := param.DefaultValue.(string); ok && strings.TrimSpace(s) == "" {
			continue
		}
		existing, exists := out[param.Name]
		if !exists || existing == nil || existing == "" {
			out[param.Name] = param.DefaultValue
		}
	}
	return out
}

// SubstitutionOptions configures template substitution and optional validation.
type SubstitutionOptions struct {
	InputMappingMode             string            // Default mode for all fields
	FieldInputMappingMode        map[string]string // Per-field mode override (field name -> mode)
	TemplateDirectFields         map[string]bool   // Direct fields whose value may embed {{<columnUUID>}} placeholders
	TransformMap                 map[string][]interface{}
	Validator                    func(varName, value string, found bool) []string
	VariableTypes                map[string]string      // Map of variable name -> type (number, boolean)
	OptionalFields               map[string]bool        // Map of optional parameter names
	DefaultValues                map[string]interface{} // Fallback default values for unmapped optional inputs
	SplitOnCommaFields           map[string]bool        // Map of parameter names whose comma-separated values split into array elements
	DisableColumnMappingFallback bool                   // Action inputs must come from InputMapping/CellData/Defaults, never unrelated ColumnMapping keys
	AllowColumnMappingFallback   bool                   // Allows ColumnMapping fallback even when InputMapping is non-nil (e.g., AI user prompts)
}

// SubstitutionResult holds the result of substitution (allReplaced and validation errors).
type SubstitutionResult struct {
	AllReplaced      bool
	ValidationErrors []string
}

var templateVarRe = regexp.MustCompile(`\{\{([^}]+)\}\}`)

// crossTableCacheKey builds a composite key for caching cross-table cell lookups.
func crossTableCacheKey(tableInstanceID, columnID string, rowIndex int) string {
	return fmt.Sprintf("xt:%s:%s:%d", tableInstanceID, columnID, rowIndex)
}

// CrossTableRef represents a parsed cross-table reference from input_mapping or output_mapping.
type CrossTableRef struct {
	TableInstanceID string
	ColumnID        string
}

// ParseCrossTableRef attempts to parse a JSON string as a cross-table reference.
// Returns the ref and true if successful, zero value and false otherwise.
func ParseCrossTableRef(raw string) (CrossTableRef, bool) {
	if len(raw) == 0 || raw[0] != '{' {
		return CrossTableRef{}, false
	}
	var ref CrossTableRef
	if err := json.Unmarshal([]byte(raw), &struct {
		TableInstanceID *string `json:"tableInstanceId"`
		ColumnID        *string `json:"columnId"`
	}{&ref.TableInstanceID, &ref.ColumnID}); err != nil || ref.TableInstanceID == "" {
		return CrossTableRef{}, false
	}
	return ref, true
}

// FormatScalarValue formats scalar values (string, bool, integers, floats) as strings,
// formatting whole floats without scientific notation. Non-scalar or nil values return ("", false).
func FormatScalarValue(v interface{}) (string, bool) {
	if v == nil {
		return "", false
	}
	switch val := v.(type) {
	case string:
		return val, true
	case bool:
		return strconv.FormatBool(val), true
	case int:
		return strconv.Itoa(val), true
	case int8:
		return strconv.FormatInt(int64(val), 10), true
	case int16:
		return strconv.FormatInt(int64(val), 10), true
	case int32:
		return strconv.FormatInt(int64(val), 10), true
	case int64:
		return strconv.FormatInt(val, 10), true
	case uint:
		return strconv.FormatUint(uint64(val), 10), true
	case uint8:
		return strconv.FormatUint(uint64(val), 10), true
	case uint16:
		return strconv.FormatUint(uint64(val), 10), true
	case uint32:
		return strconv.FormatUint(uint64(val), 10), true
	case uint64:
		return strconv.FormatUint(val, 10), true
	case float64:
		if val == 0 {
			return "0", true
		}
		return strconv.FormatFloat(val, 'f', -1, 64), true
	case float32:
		if val == 0 {
			return "0", true
		}
		return strconv.FormatFloat(float64(val), 'f', -1, 32), true
	default:
		return "", false
	}
}

func formatSubstitutionValue(v interface{}) (string, bool) {
	if str, ok := FormatScalarValue(v); ok {
		return str, true
	}
	if v == nil {
		return "", false
	}
	if rawBytes, ok := v.([]byte); ok {
		return string(rawBytes), true
	}
	// Objects and arrays (JSON column values, including nested typed slices like [][]interface{})
	// go out as JSON, not Go's %v map[...]/[[...]] syntax.
	kind := reflect.ValueOf(v).Kind()
	if kind == reflect.Map || kind == reflect.Slice || kind == reflect.Array {
		if b, err := json.Marshal(v); err == nil {
			return string(b), true
		}
	}
	return fmt.Sprintf("%v", v), true
}

func resolveDefaultValue(varName string, opts SubstitutionOptions) (string, bool) {
	if opts.DefaultValues == nil {
		return "", false
	}
	defVal, ok := opts.DefaultValues[varName]
	if !ok || defVal == nil {
		return "", false
	}
	str, ok := formatSubstitutionValue(defVal)
	if !ok || str == "" {
		return "", false
	}
	return str, true
}

// ExpandDirectTemplate replaces {{<columnUUID>}} / {{<columnUUID>?}} placeholders in a direct
// value with this row's cell values; other {{...}} text stays verbatim. hasColumnRef reports
// whether the value had any column placeholder (if not, expanded is raw and the caller keeps
// its literal handling). ok is false when a required cell is empty or a cell read failed.
func ExpandDirectTemplate(raw string, req *ExecutionRequest) (expanded string, hasColumnRef bool, ok bool) {
	failed := false
	expanded = templateVarRe.ReplaceAllStringFunc(raw, func(m string) string {
		name := strings.TrimSpace(templateVarRe.FindStringSubmatch(m)[1])
		optional := strings.HasSuffix(name, "?")
		name = strings.TrimSpace(strings.TrimSuffix(name, "?"))
		if _, err := uuid.Parse(name); err != nil {
			return m
		}
		hasColumnRef = true
		v, found, err := resolveColumnPlaceholder(name, req)
		if err != nil || (!found && !optional) {
			failed = true
		}
		return v
	})
	return expanded, hasColumnRef, !failed
}

// resolveColumnPlaceholder reads the cell of column colID for the current row, from CellData or
// lazily via DataManager (caching the cell, even when its value is nil). A missing cell is
// (value "", ok false, nil); any other read failure is returned as an error. The
// DataManager already logs read failures.
func resolveColumnPlaceholder(colID string, req *ExecutionRequest) (string, bool, error) {
	if req == nil {
		return "", false, nil
	}
	cell, ok := req.CellData[colID]
	if !ok {
		if req.DataManager == nil || req.RowId == "" {
			return "", false, nil
		}
		ctx := context.Background()
		if req.Ctx != nil {
			ctx = req.Ctx
		}
		var cellErr error
		cell, cellErr = req.DataManager.GetCell(ctx, req.RowId, colID)
		if cellErr != nil {
			if errors.Is(cellErr, gorm.ErrRecordNotFound) {
				return "", false, nil
			}
			return "", false, fmt.Errorf("read cell %s: %w", colID, cellErr)
		}
		if cell == nil {
			return "", false, nil
		}
		if req.CellData == nil {
			req.CellData = make(map[string]*entities.CellData)
		}
		req.CellData[colID] = cell
	}
	if cell == nil {
		return "", false, nil
	}
	v, found := formatSubstitutionValue(cell.Value)
	return v, found, nil
}

// resolveValue returns the string value for varName from req using the given opts.
func resolveValue(varName string, req *ExecutionRequest, opts SubstitutionOptions) (value string, found bool) {
	value, found = resolveValueRaw(varName, req, opts)
	if found && opts.VariableTypes[strings.TrimSpace(varName)] == variableTypeEmail {
		value = firstEmailItem(value)
	}
	return value, found
}

// variableTypeEmail marks a string input with dataSemanticType "email" (see BuildVariableTypesFromSchema).
const variableTypeEmail = "email"

// firstEmailItem returns the first non-empty string of a JSON array value (a list cell such as
// all emails found for a person); any other value is returned unchanged.
func firstEmailItem(v string) string {
	t := strings.TrimSpace(v)
	if !strings.HasPrefix(t, "[") {
		return v
	}
	var arr []interface{}
	if err := json.Unmarshal([]byte(t), &arr); err != nil {
		return v
	}
	for _, it := range arr {
		if s, ok := it.(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return v
}

func resolveValueRaw(varName string, req *ExecutionRequest, opts SubstitutionOptions) (value string, found bool) {
	trimmed := strings.TrimSpace(varName)
	if req == nil {
		return resolveDefaultValue(trimmed, opts)
	}

	// Determine mode: check per-field first, then fall back to global mode
	mode := opts.InputMappingMode // Start with global default (e.g., ColumnID)
	if opts.FieldInputMappingMode != nil {
		if fieldMode, exists := opts.FieldInputMappingMode[trimmed]; exists {
			mode = fieldMode // Override with specific field mode if present (e.g., Direct)
		}
	}

	stringify := func(v interface{}) (string, bool) {
		return formatSubstitutionValue(v)
	}

	// InputMapping: columnId = treat as column ID, direct = use as value
	if req.Node != nil && req.Node.ColumnConfig != nil && req.Node.ColumnConfig.InputMapping != nil {
		if raw, exists := req.Node.ColumnConfig.InputMapping[trimmed]; exists {
			if mode == InputMappingModeDirect {
				if raw == "" {
					if defVal, ok := resolveDefaultValue(trimmed, opts); ok {
						return defVal, true
					}
				}
				// Integration direct inputs (per-field direct override only) may mix text with
				// column placeholders {{<columnUUID>}} / {{<columnUUID>?}}. Expand those from this
				// row's cells; any other {{...}} text stays verbatim. A required placeholder with
				// no value leaves the field unresolved, like a missing column.
				if opts.TemplateDirectFields[trimmed] && strings.Contains(raw, "{{") {
					if expanded, hasCol, ok := ExpandDirectTemplate(raw, req); hasCol {
						if !ok {
							return "", false
						}
						return expanded, true
					}
				}
				// If a direct/select/dynamic_select param holds a column UUID (e.g. a template
				// mapped a column to a direct field), read that column's cell value from CellData
				// or lazily via DataManager. External non-column UUID literals are preserved intact.
				if _, err := uuid.Parse(raw); err == nil {
					if req.CellData != nil {
						if cellData, ok := req.CellData[raw]; ok {
							if cellData == nil {
								return "", false
							}
							return stringify(cellData.Value)
						}
					}
					if req.DataManager != nil && req.RowId != "" {
						ctx := context.Background()
						if req.Ctx != nil {
							ctx = req.Ctx
						}
						cellData, cellErr := req.DataManager.GetCell(ctx, req.RowId, raw)
						if cellErr != nil && !errors.Is(cellErr, gorm.ErrRecordNotFound) {
							// A database failure must not send the column UUID to the provider as a literal.
							return "", false
						}
						if cellErr == nil && cellData != nil {
							if req.CellData == nil {
								req.CellData = make(map[string]*entities.CellData)
							}
							req.CellData[raw] = cellData
							return stringify(cellData.Value)
						}
					}
					if req.LRUCacheManager != nil && req.JobID != "" {
						if jobCache, ok := req.LRUCacheManager.GetJobCache(req.JobID); ok && jobCache != nil && jobCache.Columns != nil {
							if _, isTableCol := jobCache.Columns[raw]; isTableCol {
								return "", false
							}
						}
					}
				}
				return stringify(raw)
			}
			// Deprecated legacy positional cross-table ref fallback (retained alongside keyed LOOKUP() formulas).
			// FlexibleStringMap preserves objects as JSON strings, e.g. raw = `{"tableInstanceId":"tbl-uuid","columnId":"col-uuid"}`
			if ref, ok := ParseCrossTableRef(raw); ok {
				cacheKey := crossTableCacheKey(ref.TableInstanceID, ref.ColumnID, req.RowIndex)
				// Check cache first
				if req.CellData != nil {
					if cached, hit := req.CellData[cacheKey]; hit && cached != nil {
						return stringify(cached.Value)
					}
				}
				// The lookup is limited to the workspace of the table being run (req.TableID);
				// without it the reference cannot be scoped, so it is not read.
				if req.DataManager != nil && req.TableID != "" {
					ctx := context.Background()
					if req.Ctx != nil {
						ctx = req.Ctx
					}
					cell, cellErr := req.DataManager.GetCellByTableAndColumn(ctx, req.TableID, ref.TableInstanceID, ref.ColumnID, req.RowIndex)
					if cellErr == nil && cell != nil {
						// Cache the result for subsequent lookups within this row
						if req.CellData == nil {
							req.CellData = make(map[string]*entities.CellData)
						}
						req.CellData[cacheKey] = cell
						return stringify(cell.Value)
					}
				}
				return "", false
			}
			// columnId mode: raw is same-table column ID
			if req.CellData != nil {
				if cellData, ok := req.CellData[raw]; ok && cellData != nil {
					return stringify(cellData.Value)
				}
			}
		}
	}
	// Fallback: ColumnMapping -> CellData for Direct-mode callers (datasource/choices),
	// when no explicit InputMapping is configured, or when explicitly allowed (e.g., AI user prompts),
	// unless DisableColumnMappingFallback is set.
	allowColumnMappingFallback := !opts.DisableColumnMappingFallback &&
		(opts.AllowColumnMappingFallback || opts.InputMappingMode == InputMappingModeDirect || req.Node == nil || req.Node.ColumnConfig == nil || req.Node.ColumnConfig.InputMapping == nil)
	if allowColumnMappingFallback && req.ColumnMapping != nil && req.CellData != nil {
		if colID, ok := req.ColumnMapping[trimmed]; ok {
			if cellData, ok := req.CellData[colID]; ok && cellData != nil {
				return stringify(cellData.Value)
			}
		}
	}

	// Processor-only: varName as UUID in CellData
	if mode == InputMappingModeColumnID && req.CellData != nil {
		if cellData, ok := req.CellData[trimmed]; ok && cellData != nil {
			return stringify(cellData.Value)
		}
	}

	// Fallback: If not in CellData but we have DataManager, fetch from DB
	// This handles cases where dependencies weren't preloaded
	if trimmed != "" && mode == InputMappingModeColumnID && req.DataManager != nil && req.RowId != "" {
		// First resolve the column ID from InputMapping
		var colID string
		if req.Node != nil && req.Node.ColumnConfig != nil && req.Node.ColumnConfig.InputMapping != nil {
			if raw, exists := req.Node.ColumnConfig.InputMapping[trimmed]; exists {
				colID = fmt.Sprintf("%v", raw)
			}
		}
		if colID != "" {
			ctx := context.Background()
			cellData, err := req.DataManager.GetCell(ctx, req.RowId, colID)
			if err == nil && cellData != nil && cellData.Value != nil {
				// Cache it in CellData for future lookups
				if req.CellData == nil {
					req.CellData = make(map[string]*entities.CellData)
				}
				req.CellData[colID] = cellData
				return formatSubstitutionValue(cellData.Value)
			}
		}
	}

	return resolveDefaultValue(trimmed, opts)
}

// PruneNilAndEmpty recursively removes nil/empty values from maps and arrays.
// Omitted values include: nil, empty string, "<nil>", "null", and empty maps/arrays after pruning.
func PruneNilAndEmpty(data interface{}) interface{} {
	shouldOmit := func(v interface{}) bool {
		switch val := v.(type) {
		case nil:
			return true
		case string:
			return val == "" || val == "<nil>" || strings.EqualFold(val, "null")
		case map[string]interface{}:
			return len(val) == 0
		case []interface{}:
			return len(val) == 0
		default:
			return false
		}
	}

	switch v := data.(type) {
	case map[string]interface{}:
		result := make(map[string]interface{}, len(v))
		for key, value := range v {
			cleaned := PruneNilAndEmpty(value)
			if shouldOmit(cleaned) {
				continue
			}
			result[key] = cleaned
		}
		if len(result) == 0 {
			return nil
		}
		return result

	case []interface{}:
		result := make([]interface{}, 0, len(v))
		for _, value := range v {
			cleaned := PruneNilAndEmpty(value)
			if shouldOmit(cleaned) {
				continue
			}
			result = append(result, cleaned)
		}
		if len(result) == 0 {
			return nil
		}
		return result

	case string:
		if shouldOmit(v) {
			return nil
		}
		return v

	default:
		if data == nil {
			return nil
		}
		return data
	}
}

func hasUnreplacedOptionalPlaceholders(substituted string, optionalFields map[string]bool) bool {
	if optionalFields == nil || !strings.Contains(substituted, "{{") {
		return false
	}
	matches := templateVarRe.FindAllStringSubmatch(substituted, -1)
	for _, m := range matches {
		if len(m) >= 2 {
			varName := strings.TrimSpace(m[1])
			if optionalFields[varName] {
				return true
			}
		}
	}
	return false
}

// checkSingleVariable checks if the string is exactly one variable like "{{varName}}"
// Returns varName and true if it is, empty string and false otherwise.
func checkSingleVariable(s string) (string, bool) {
	trimmed := strings.TrimSpace(s)
	// Must start with {{ and end with }}
	if !strings.HasPrefix(trimmed, "{{") || !strings.HasSuffix(trimmed, "}}") {
		return "", false
	}
	// Content inside must not contain other {{ or }}, and must not be empty after trimming.
	inner := trimmed[2 : len(trimmed)-2]
	if strings.Contains(inner, "{{") || strings.Contains(inner, "}}") {
		return "", false
	}
	name := strings.TrimSpace(inner)
	if name == "" {
		return "", false
	}
	return name, true
}

// tryConvertType attempts to convert the string value to the type defined in opts.VariableTypes
func tryConvertType(varName, value string, opts SubstitutionOptions) interface{} {
	typeName := ""
	ok := false
	if opts.VariableTypes != nil {
		typeName, ok = opts.VariableTypes[varName]
	}
	if !ok && opts.DefaultValues != nil {
		switch opts.DefaultValues[varName].(type) {
		case int, int64, float64, float32:
			typeName = "number"
			ok = true
		case bool:
			typeName = "boolean"
			ok = true
		}
	}
	if !ok {
		return value
	}

	switch typeName {
	case "number":
		if num, err := json.Number(value).Float64(); err == nil {
			return num
		}
	case "boolean":
		if strings.ToLower(value) == "true" {
			return true
		}
		if strings.ToLower(value) == "false" {
			return false
		}
	case "object":
		var obj map[string]interface{}
		if err := json.Unmarshal([]byte(value), &obj); err == nil {
			return obj
		}
	case "array", "array2d":
		// A JSON array is sent as is. Plain text becomes one item, or one row with one
		// cell for a list of rows.
		var arr []interface{}
		if err := json.Unmarshal([]byte(value), &arr); err == nil {
			return arr
		}
		if typeName == "array2d" {
			return []interface{}{[]interface{}{value}}
		}
		return []interface{}{value}
	}

	return value
}

// SubstituteString replaces {{variable}} in template with values from req. Returns substituted string and result.
func SubstituteString(template string, req *ExecutionRequest, opts SubstitutionOptions) (string, SubstitutionResult) {
	out, res, _ := substituteStringWithTransform(template, req, opts, nil)
	return out, res
}

// SubstituteEndpointString replaces {{variable}} placeholders in an endpoint template, passing each
// resolved value through transform before substitution (e.g., path-traversal validation and url.PathEscape).
func SubstituteEndpointString(
	template string,
	req *ExecutionRequest,
	opts SubstitutionOptions,
	transform func(varName, value string) (string, error),
) (string, SubstitutionResult, error) {
	return substituteStringWithTransform(template, req, opts, transform)
}

func substituteStringWithTransform(
	template string,
	req *ExecutionRequest,
	opts SubstitutionOptions,
	transform func(varName, value string) (string, error),
) (string, SubstitutionResult, error) {
	var result SubstitutionResult
	result.AllReplaced = true
	matches := templateVarRe.FindAllStringSubmatch(template, -1)
	for _, match := range matches {
		if len(match) < 2 {
			continue
		}
		varName := strings.TrimSpace(match[1])
		isOptional := strings.HasSuffix(varName, "?")
		if isOptional {
			varName = strings.TrimSpace(strings.TrimSuffix(varName, "?"))
		}
		value, found := resolveValue(varName, req, opts)
		if opts.Validator != nil {
			errs := opts.Validator(varName, value, found)
			result.ValidationErrors = append(result.ValidationErrors, errs...)
		}
		if found {
			// Apply transforms after validation so validation runs on the raw input value
			if opts.TransformMap != nil {
				if transforms := opts.TransformMap[varName]; len(transforms) > 0 {
					value = ApplyTransforms(value, transforms)
				}
			}
			if transform != nil {
				var err error
				value, err = transform(varName, value)
				if err != nil {
					return "", result, err
				}
			}
			template = strings.ReplaceAll(template, match[0], value)
		} else if isOptional {
			// Intentionally leave AllReplaced = true: the placeholder is fully resolved,
			// just with an empty value. Callers must not treat AllReplaced as a signal
			// that the prompt contains useful data for every variable.
			template = strings.ReplaceAll(template, match[0], "")
		} else {
			result.AllReplaced = false
		}
	}
	if strings.Contains(template, "{{") {
		result.AllReplaced = false
	}
	return template, result, nil
}

// ResolveInputsForSchema resolves values for all schema parameters using existing substitution resolution logic.
// This is used by cross-field validations (for example: depends-based conditional requirements).
func ResolveInputsForSchema(schema *ValidationSchema, req *ExecutionRequest, opts SubstitutionOptions) map[string]ResolvedInputValue {
	if schema == nil || schema.params == nil {
		return nil
	}

	resolved := make(map[string]ResolvedInputValue, len(schema.params))
	for paramName := range schema.params {
		value, found := resolveValue(paramName, req, opts)
		resolved[paramName] = ResolvedInputValue{Value: value, Found: found}
	}

	return resolved
}

// SubstituteMap recursively substitutes templates in a map. Aggregates validation errors and applies optional-field skip rules.
func SubstituteMap(m map[string]interface{}, req *ExecutionRequest, opts SubstitutionOptions) (map[string]interface{}, SubstitutionResult) {
	var result SubstitutionResult
	result.AllReplaced = true
	out := make(map[string]interface{})
	for k, v := range m {
		switch val := v.(type) {
		case string:
			// Check if this is a single variable replacement eligible for type conversion
			if varName, isSingle := checkSingleVariable(val); isSingle {
				substituted, res := SubstituteString(val, req, opts)
				result.ValidationErrors = append(result.ValidationErrors, res.ValidationErrors...)
				if !res.AllReplaced {
					result.AllReplaced = false
				}

				// Handle optional fields logic
				if opts.OptionalFields != nil {
					if hasUnreplacedOptionalPlaceholders(substituted, opts.OptionalFields) {
						continue
					}
					if opts.OptionalFields[k] && (substituted == "" || substituted == "null") {
						continue
					}
				} else if !res.AllReplaced {
					continue
				}

				// If successfully substituted, try to convert type
				if res.AllReplaced {
					out[k] = tryConvertType(varName, substituted, opts)
				} else {
					out[k] = substituted
				}
				continue
			}

			// Normal string substitution (mixed text or multiple variables)
			substituted, res := SubstituteString(val, req, opts)
			result.ValidationErrors = append(result.ValidationErrors, res.ValidationErrors...)
			if !res.AllReplaced {
				result.AllReplaced = false
			}
			if opts.OptionalFields != nil {
				if hasUnreplacedOptionalPlaceholders(substituted, opts.OptionalFields) {
					continue
				}
				if opts.OptionalFields[k] && (substituted == "" || substituted == "null") {
					continue
				}
			} else if !res.AllReplaced {
				continue
			}
			out[k] = substituted
		case map[string]interface{}:
			nested, res := SubstituteMap(val, req, opts)
			result.ValidationErrors = append(result.ValidationErrors, res.ValidationErrors...)
			if !res.AllReplaced {
				result.AllReplaced = false
			}
			if opts.OptionalFields != nil {
				out[k] = nested
			} else if len(nested) > 0 {
				out[k] = nested
			}
		case []interface{}:
			nested, res := SubstituteArray(val, req, opts)
			result.ValidationErrors = append(result.ValidationErrors, res.ValidationErrors...)
			if !res.AllReplaced {
				result.AllReplaced = false
			}
			if opts.OptionalFields != nil {
				out[k] = nested
			} else if k == "content" && len(opts.SplitOnCommaFields) > 0 {
				out[k] = nested
			} else if len(nested) > 0 {
				out[k] = nested
			}
		default:
			if v == nil && opts.OptionalFields != nil && opts.OptionalFields[k] {
				continue
			}
			out[k] = v
		}
	}
	return out, result
}

// SubstituteArray recursively substitutes templates in an array. Aggregates validation errors and applies optional-field skip rules.
func SubstituteArray(arr []interface{}, req *ExecutionRequest, opts SubstitutionOptions) ([]interface{}, SubstitutionResult) {
	var result SubstitutionResult
	result.AllReplaced = true
	out := make([]interface{}, 0, len(arr))
	for _, v := range arr {
		switch val := v.(type) {
		case string:
			// Check if this is a single variable replacement eligible for type conversion
			if varName, isSingle := checkSingleVariable(val); isSingle {
				substituted, res := SubstituteString(val, req, opts)
				result.ValidationErrors = append(result.ValidationErrors, res.ValidationErrors...)
				if !res.AllReplaced {
					result.AllReplaced = false
				}

				if opts.OptionalFields != nil {
					if hasUnreplacedOptionalPlaceholders(substituted, opts.OptionalFields) {
						continue
					}
				} else if !res.AllReplaced {
					continue
				}

				// If successfully substituted, split comma-separated values or try to convert type
				if res.AllReplaced {
					lookupName := strings.TrimSpace(strings.TrimSuffix(varName, "?"))
					if opts.SplitOnCommaFields[lookupName] {
						out = append(out, SplitMultiValueInput(substituted)...)
					} else {
						out = append(out, tryConvertType(varName, substituted, opts))
					}
				} else {
					out = append(out, substituted)
				}
				continue
			}

			substituted, res := SubstituteString(val, req, opts)
			result.ValidationErrors = append(result.ValidationErrors, res.ValidationErrors...)
			if !res.AllReplaced {
				result.AllReplaced = false
			}
			if opts.OptionalFields != nil {
				if hasUnreplacedOptionalPlaceholders(substituted, opts.OptionalFields) {
					continue
				}
			} else if !res.AllReplaced {
				continue
			}
			out = append(out, substituted)
		case map[string]interface{}:
			nested, res := SubstituteMap(val, req, opts)
			result.ValidationErrors = append(result.ValidationErrors, res.ValidationErrors...)
			if !res.AllReplaced {
				result.AllReplaced = false
			}
			if opts.OptionalFields != nil {
				out = append(out, nested)
			} else if len(nested) > 0 {
				out = append(out, nested)
			}
		case []interface{}:
			nested, res := SubstituteArray(val, req, opts)
			result.ValidationErrors = append(result.ValidationErrors, res.ValidationErrors...)
			if !res.AllReplaced {
				result.AllReplaced = false
			}
			if opts.OptionalFields != nil {
				out = append(out, nested)
			} else if len(nested) > 0 {
				out = append(out, nested)
			}
		default:
			out = append(out, v)
		}
	}
	return out, result
}

// SplitMultiValueInput splits a multi-value input string into elements.
// JSON string arrays (used by multi_select to preserve embedded commas) are decoded
// verbatim; plain strings fall back to comma splitting.
func SplitMultiValueInput(s string) []interface{} {
	trimmed := strings.TrimSpace(s)
	if strings.HasPrefix(trimmed, "[") {
		var items []string
		if err := json.Unmarshal([]byte(trimmed), &items); err == nil {
			out := make([]interface{}, 0, len(items))
			for _, item := range items {
				if val := strings.TrimSpace(item); val != "" {
					out = append(out, val)
				}
			}
			return out
		}
	}
	return splitCommaValues(s)
}

func splitCommaValues(s string) []interface{} {
	parts := strings.Split(s, ",")
	out := make([]interface{}, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

// BuildTransformMapFromSchema parses InputParameterSchema JSON and returns a map of param name -> transform list.
// Used by datasource to build TransformMap from actionRegistry.InputParameterSchema.
// If logger is provided, logs errors when JSON unmarshal fails.
func BuildTransformMapFromSchema(schemaJSON string, logger *clients.Logger, ctx context.Context) map[string][]interface{} {
	if schemaJSON == "" {
		return nil
	}
	var inputSchemas []map[string]interface{}
	if err := json.Unmarshal([]byte(schemaJSON), &inputSchemas); err != nil {
		if logger != nil && ctx != nil {
			logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"schema_json": schemaJSON,
			}).Warn("Failed to parse input parameter schema for transforms")
		}
		return nil
	}
	out := make(map[string][]interface{})
	for _, schema := range inputSchemas {
		name, _ := schema["name"].(string)
		transforms, _ := schema["transform"].([]interface{})
		if name != "" && len(transforms) > 0 {
			out[name] = transforms
		}
	}
	return out
}

// BuildVariableTypesFromSchema parses InputParameterSchema JSON and returns a map of param name -> type (number, boolean).
// Used by datasource to build SubstitutionOptions.VariableTypes from actionRegistry.InputParameterSchema.
func BuildVariableTypesFromSchema(schemaJSON string, logger *clients.Logger, ctx context.Context) map[string]string {
	if schemaJSON == "" {
		return nil
	}
	var inputSchemas []map[string]interface{}
	if err := json.Unmarshal([]byte(schemaJSON), &inputSchemas); err != nil {
		if logger != nil && ctx != nil {
			logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"schema_json": schemaJSON,
			}).Warn("Failed to parse input parameter schema for types")
		}
		return nil
	}
	out := make(map[string]string)
	for _, schema := range inputSchemas {
		name, _ := schema["name"].(string)
		dataType, _ := schema["type"].(string)
		if name == "" || dataType == "" {
			continue
		}
		switch dataType {
		case "number", "boolean", "object":
			out[name] = dataType

		case "string":
			if sem, _ := schema["dataSemanticType"].(string); sem == variableTypeEmail {
				out[name] = variableTypeEmail
			}

		case "array":
			// array_depth 2 marks a list of rows (Google Sheets "values").
			if d, ok := schema["array_depth"].(float64); ok && d == 2 {
				out[name] = "array2d"
			} else {
				out[name] = "array"
			}

		case "select":
			// Only coerce when the choice explicitly declares a "type" field: "number" or "boolean".
			// No implicit fallback — if type is absent or "string", leave as string (no entry).
			if choices, ok := schema["choices"].([]interface{}); ok && len(choices) > 0 {
				if first, ok := choices[0].(map[string]interface{}); ok {
					if explicit, ok := first["type"].(string); ok && (explicit == "number" || explicit == "boolean") {
						out[name] = explicit
					}
				}
			}

		case "dynamic_select":
			// Only coerce when selectConfig explicitly declares valueType: "number" or "boolean".
			// No implicit default — absent or "string" valueType means leave as string (no entry).
			if sc, ok := schema["selectConfig"].(map[string]interface{}); ok {
				if vt, ok := sc["valueType"].(string); ok && (vt == "number" || vt == "boolean") {
					out[name] = vt
				}
			}
		}
	}
	return out
}

// BuildInputDefaultsFromSchema parses InputParameterSchema JSON and returns a map of
// optional parameter name -> defaultValue for unconditional optional parameters.
// Required parameters and depends-gated parameters are excluded so validation and
// conditional payload pruning keep working as expected.
func BuildInputDefaultsFromSchema(schemaJSON string, logger *clients.Logger, ctx context.Context) map[string]interface{} {
	if schemaJSON == "" {
		return nil
	}
	var inputSchemas []map[string]interface{}
	if err := json.Unmarshal([]byte(schemaJSON), &inputSchemas); err != nil {
		if logger != nil && ctx != nil {
			logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"schema_json": schemaJSON,
			}).Warn("Failed to parse input parameter schema for default values")
		}
		return nil
	}
	out := make(map[string]interface{})
	for _, schema := range inputSchemas {
		name, _ := schema["name"].(string)
		if name == "" {
			continue
		}
		optional, _ := schema["optional"].(bool)
		if !optional {
			continue
		}
		if len(parseDepends(schema["depends"])) > 0 {
			continue
		}
		defVal, exists := schema["defaultValue"]
		if !exists || defVal == nil {
			continue
		}
		if strVal, ok := defVal.(string); ok && strings.TrimSpace(strVal) == "" {
			continue
		}
		out[name] = defVal
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// PruneRequestBody removes nil, empty values, empty maps/slices, and AI ARK-style
// filter wrapper objects whose "content" array reduces to empty/nil.
func PruneRequestBody(data interface{}, pruneContentWrappers bool) interface{} {
	switch v := data.(type) {
	case map[string]interface{}:
		_, hasMode := v["mode"]
		_, hasSources := v["sources"]
		contentVal, hasContent := v["content"]
		_, contentIsSlice := contentVal.([]interface{})
		isContentWrapper := pruneContentWrappers && hasContent && (contentIsSlice || hasMode || hasSources)

		result := make(map[string]interface{}, len(v))
		for key, value := range v {
			cleaned := PruneRequestBody(value, pruneContentWrappers)
			if cleaned == nil {
				continue
			}
			result[key] = cleaned
		}
		if isContentWrapper {
			if _, ok := result["content"]; !ok {
				return nil
			}
		}
		if len(result) == 0 {
			return nil
		}
		return result

	case []interface{}:
		result := make([]interface{}, 0, len(v))
		for _, value := range v {
			cleaned := PruneRequestBody(value, pruneContentWrappers)
			if cleaned == nil {
				continue
			}
			result = append(result, cleaned)
		}
		if len(result) == 0 {
			return nil
		}
		return result

	default:
		return PruneNilAndEmpty(data)
	}
}

// CheckCrossTableOutputRefs checks every cross-table reference in outputMapping with checker
// for the table being run (sourceTableID). Plain column ids are not references and are not
// checked here. It returns the first failure; a nil checker fails when a reference exists.
func CheckCrossTableOutputRefs(ctx context.Context, checker CrossTableTargetChecker, sourceTableID string, outputMapping map[string]string) error {
	keys := make([]string, 0, len(outputMapping))
	for k := range outputMapping {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		ref, ok := ParseCrossTableRef(outputMapping[key])
		if !ok {
			continue
		}
		if checker == nil {
			return fmt.Errorf("output %q: cross-table reference cannot be checked", key)
		}
		if err := checker.CheckCrossTableTarget(ctx, sourceTableID, ref.TableInstanceID, ref.ColumnID); err != nil {
			return fmt.Errorf("output %q: %w", key, err)
		}
	}
	return nil
}
