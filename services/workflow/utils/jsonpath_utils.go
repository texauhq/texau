package utils

import (
	"context"
	"strings"

	"github.com/ohler55/ojg/jp"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
)

// ExtractWithPositionPreservation extracts values from an array using JSONPath
// while preserving array positions. Missing fields return nil instead of being skipped.
//
// For example, given data [{age:11}, {}, {age:12}] and path "$[*].age":
//   - Standard JSONPath: [11, 12]
//   - This function:     [11, nil, 12]
//
// Parameters:
//   - data: the source data (expected to be []interface{} or map with array)
//   - jsonPath: the JSONPath expression (e.g., "$[*].age", "$.results[*].email")
//
// Returns a slice of interface{} with nil for missing fields, preserving positions.
func ExtractWithPositionPreservation(data interface{}, jsonPath string) ([]interface{}, error) {
	// Edge case: Empty or nil data
	if data == nil {
		return []interface{}{}, nil
	}

	// Edge case: Empty JSONPath
	if jsonPath == "" {
		return []interface{}{}, nil
	}

	// Check if position preservation is needed
	if !IsPositionPreservationNeeded(jsonPath) {
		return ExtractStandard(data, jsonPath)
	}

	// Parse the jsonPath to separate array path from field path
	basePath, fieldPath, err := SplitArrayPath(jsonPath)
	if err != nil {
		return nil, err
	}

	// Get the source array
	var sourceArray []interface{}
	if basePath == "$" || basePath == "" {
		// Root is the array
		sourceArray = ToInterfaceSlice(data)
		if sourceArray == nil {
			// Single object, use standard JSONPath
			return ExtractStandard(data, jsonPath)
		}
	} else {
		// Extract the base array using JSONPath
		path, err := jp.ParseString(basePath)
		if err != nil {
			return nil, err
		}
		results := path.Get(data)
		if len(results) == 0 {
			return []interface{}{}, nil
		}
		// When the path is a recursive descent (e.g. $..organicResults) applied to a
		// top-level array response (multiple pages), path.Get returns one sub-array
		// per page object. Concatenate ALL matched sub-arrays so that titles/URLs
		// from every page are included, not just page 1.
		if len(results) == 1 {
			sourceArray = ToInterfaceSlice(results[0])
			if sourceArray == nil {
				// Not an array, use standard extraction
				return ExtractStandard(data, jsonPath)
			}
		} else {
			// Multiple sub-arrays matched — flatten them into one source array.
			var combined []interface{}
			allAreArrays := true
			for _, r := range results {
				sub := ToInterfaceSlice(r)
				if sub == nil {
					allAreArrays = false
					break
				}
				combined = append(combined, sub...)
			}
			if !allAreArrays {
				// Mixed types — fall back to standard extraction
				return ExtractStandard(data, jsonPath)
			}
			sourceArray = combined
		}
	}

	// Edge case: Empty source array
	if len(sourceArray) == 0 {
		return []interface{}{}, nil
	}

	// If no field path, return the array elements directly
	if fieldPath == "" {
		return sourceArray, nil
	}

	// Extract field from each element, preserving positions
	result := make([]interface{}, len(sourceArray))
	fieldExpr := "$." + fieldPath
	if strings.HasPrefix(fieldPath, "[") || strings.HasPrefix(fieldPath, ".") {
		fieldExpr = "$" + fieldPath
	}
	fieldJP, err := jp.ParseString(fieldExpr)
	if err != nil {
		return nil, err
	}

	for i, element := range sourceArray {
		// Edge case: nil element in array
		if element == nil {
			result[i] = nil
			continue
		}

		values := fieldJP.Get(element)
		if len(values) > 0 {
			result[i] = values[0]
		} else {
			result[i] = nil // Preserve position with nil for missing field
		}
	}

	return result, nil
}

// ExtractSubarraySizes returns, for each element in a top-level array, the length of the
// sub-array matched by basePath inside that element.
//
// This is used to repeat page-level scalar values the correct number of times so they stay
// aligned with the flattened array rows.  For example, given a top-level array of 3 SERP
// page objects and basePath "$..organicResults", this returns [6, 10, 10] when page 1 has
// 6 organic results and pages 2 and 3 have 10 each.
//
// When basePath matches multiple sub-arrays within a single item, their lengths are summed
// to mirror the flattening behaviour of ExtractWithPositionPreservation.  If any match is
// not a slice, that item's size is set to 0 so the caller's sum-check will safely refuse
// to expand scalars rather than producing misaligned rows.
func ExtractSubarraySizes(topLevelArray []interface{}, basePath string) []int {
	sizes := make([]int, len(topLevelArray))
	for i, item := range topLevelArray {
		results, err := ExtractStandard(item, basePath)
		if err != nil || len(results) == 0 {
			sizes[i] = 0
			continue
		}
		// Sum every matched sub-array, mirroring the multi-array flattening in
		// ExtractWithPositionPreservation.  Fall back to 0 for this item if any
		// match is not an array to prevent silently misaligned scalar expansion.
		total := 0
		allArrays := true
		for _, r := range results {
			if sub := ToInterfaceSlice(r); sub != nil {
				total += len(sub)
			} else {
				allArrays = false
				break
			}
		}
		if allArrays {
			sizes[i] = total
		} else {
			sizes[i] = 0
		}
	}
	return sizes
}

// toInterfaceSlice converts various slice types to []interface{}
func ToInterfaceSlice(data interface{}) []interface{} {
	switch arr := data.(type) {
	case []interface{}:
		return arr
	case []map[string]interface{}:
		result := make([]interface{}, len(arr))
		for i, m := range arr {
			result[i] = m
		}
		return result
	default:
		return nil
	}
}

// SplitArrayPath separates a JSONPath into base array path and field path.
// Examples:
//   - "$[*].age"                   -> ("$", "age", nil)
//   - "$.results[*].email"         -> ("$.results", "email", nil)
//   - "$.data[*]['$is_duplicate']" -> ("$.data", "['$is_duplicate']", nil)
//   - "$..items[*].name"           -> ("$..items", "name", nil)
//   - "$[*].user.email"            -> ("$", "user.email", nil)
func SplitArrayPath(jsonPath string) (basePath, fieldPath string, err error) {
	// Find the LAST [*] pattern which indicates array iteration across nested arrays.
	if idx := strings.LastIndex(jsonPath, "[*]"); idx != -1 {
		basePath = jsonPath[:idx]
		rest := jsonPath[idx+3:]
		if strings.HasPrefix(rest, ".") && !strings.HasPrefix(rest, "..") {
			fieldPath = rest[1:]
		} else {
			fieldPath = rest
		}
		return basePath, fieldPath, nil
	}

	// Handle recursive descent patterns like $..age
	if strings.Contains(jsonPath, "..") {
		idx := strings.LastIndex(jsonPath, "..")
		if idx != -1 {
			basePath = jsonPath[:idx]
			fieldPath = jsonPath[idx+2:]
			return basePath, fieldPath, nil
		}
	}

	// No array pattern found, return as-is for standard extraction
	return jsonPath, "", nil
}

// extractStandard performs standard JSONPath extraction (fallback)
func ExtractStandard(data interface{}, jsonPath string) ([]interface{}, error) {
	path, err := jp.ParseString(jsonPath)
	if err != nil {
		return nil, err
	}
	return path.Get(data), nil
}

// GetValueAtIndex safely gets a value at a specific index from position-preserved results.
// Returns nil if index is out of bounds or if the value at that position is nil.
func GetValueAtIndex(results []interface{}, index int) interface{} {
	if results == nil || index < 0 || index >= len(results) {
		return nil
	}
	return results[index]
}

// IsPositionPreservationNeeded checks if the JSONPath requires position preservation.
// Returns false for simple paths like "$.email" that don't iterate arrays.
func IsPositionPreservationNeeded(jsonPath string) bool {
	return strings.Contains(jsonPath, "[*]") || strings.Contains(jsonPath, "..")
}

// ExtractValueWithJSONPath extracts a single value from an object using JSONPath.
// If the path doesn't start with $, it's normalized to "$." + path.
// Returns nil if the path is empty, invalid, or no value is found.
func ExtractValueWithJSONPath(obj interface{}, jsonPath string) interface{} {
	return ExtractValueWithJSONPathAndLogger(obj, jsonPath, nil, context.Background())
}

// ExtractValueWithJSONPathAndLogger extracts a single value from an object using JSONPath with logging support.
// If logger is nil, errors are silently ignored.
func ExtractValueWithJSONPathAndLogger(obj interface{}, jsonPath string, logger *clients.Logger, ctx context.Context) interface{} {
	if jsonPath == "" {
		return nil
	}

	// Normalize path: if it doesn't start with $, treat as "." + path
	normalizedPath := jsonPath
	if !strings.HasPrefix(jsonPath, "$") {
		normalizedPath = "$." + jsonPath
	}

	path, err := jp.ParseString(normalizedPath)
	if err != nil {
		if logger != nil {
			logger.WithFields(ctx, map[string]interface{}{
				"json_path":       jsonPath,
				"normalized_path": normalizedPath,
				"error":           err,
			}).Warn("Failed to parse JSONPath")
		}
		return nil
	}

	results := path.Get(obj)
	if len(results) == 0 {
		return nil
	}

	return results[0]
}

// ExtractOutputParamValues groups list fields by the record path used by scalar outputs.
// The boolean reports whether these results already have one value per parent row.
func ExtractOutputParamValues(data interface{}, path string, param map[string]interface{}, schema []map[string]interface{}) ([]interface{}, bool, error) {
	if !IsArrayParam(param) {
		values, err := ExtractWithPositionPreservation(data, path)
		return values, true, err
	}

	recordPath := ""
	topLevelRecords := ToInterfaceSlice(data)
	for _, sibling := range schema {
		if IsArrayParam(sibling) {
			continue
		}
		siblingPath := GetString(sibling, "outputPath")
		var candidate string
		if end := strings.LastIndex(siblingPath, "[*]"); end >= 0 {
			candidate = siblingPath[:end+3]
		} else if topLevelRecords != nil && strings.HasPrefix(siblingPath, "$..") {
			// A recursive scalar path on a root array is evaluated once per root item.
			candidate = "$.."
		}
		if len(candidate) > len(recordPath) && len(path) > len(candidate) && strings.HasPrefix(path, candidate) {
			recordPath = candidate
		}
	}
	if recordPath == "" {
		values, err := ExtractWithPositionPreservation(data, path)
		return values, false, err
	}

	records := topLevelRecords
	relativePath := strings.TrimPrefix(path, recordPath)
	if recordPath == "$.." {
		if !strings.HasPrefix(relativePath, "[") {
			relativePath = "." + relativePath
		}
	} else {
		var err error
		records, err = ExtractWithPositionPreservation(data, recordPath)
		if err != nil {
			return nil, true, err
		}
	}
	fieldPath := "$" + relativePath

	field, err := jp.ParseString(fieldPath)
	if err != nil {
		return nil, true, err
	}
	values := make([]interface{}, len(records))
	selectsMembers := strings.Contains(fieldPath, "[*]")
	for i, record := range records {
		list := field.Get(record)
		if len(list) == 1 && !selectsMembers {
			if nested := ToInterfaceSlice(list[0]); nested != nil || list[0] == nil {
				list = nested
			}
		}
		if list == nil {
			list = []interface{}{}
		}
		values[i] = list
	}
	return values, true, nil
}
