package utils

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"sort"
)

// JobFingerprintParams contains parameters for generating a job fingerprint
type JobFingerprintParams struct {
	OrgID          string                 `json:"orgId"`
	WorkspaceID    string                 `json:"workspaceId"`
	TableID        string                 `json:"tableId"`
	TargetType     string                 `json:"targetType"`
	TargetColumns  []string               `json:"targetColumns,omitempty"`
	TargetRows     []string               `json:"targetRows,omitempty"`
	AdditionalData map[string]interface{} `json:"additionalData,omitempty"`
}

// stableStringify converts any value to a stable string representation with sorted keys
func stableStringify(input interface{}) string {
	if input == nil {
		return "null"
	}

	switch v := input.(type) {
	case map[string]interface{}:
		// Sort keys for stable output
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)

		// Build stable JSON string
		entries := make([]string, 0, len(keys))
		for _, k := range keys {
			keyJSON, _ := json.Marshal(k)
			valStr := stableStringify(v[k])
			entries = append(entries, fmt.Sprintf("%s:%s", keyJSON, valStr))
		}
		return "{" + joinStrings(entries, ",") + "}"

	case []interface{}:
		// Stringify each element
		elements := make([]string, len(v))
		for i, elem := range v {
			elements[i] = stableStringify(elem)
		}
		return "[" + joinStrings(elements, ",") + "]"

	case []string:
		// Convert to []interface{} and stringify
		arr := make([]interface{}, len(v))
		for i, s := range v {
			arr[i] = s
		}
		return stableStringify(arr)

	default:
		// For all other types, use JSON marshaling
		b, _ := json.Marshal(v)
		return string(b)
	}
}

// joinStrings joins strings with a separator
func joinStrings(strs []string, sep string) string {
	if len(strs) == 0 {
		return ""
	}
	result := strs[0]
	for i := 1; i < len(strs); i++ {
		result += sep + strs[i]
	}
	return result
}

// GenerateJobFingerprint generates a deterministic fingerprint for a job request
// Returns SHA-256 hash fingerprint
func GenerateJobFingerprint(params JobFingerprintParams) string {
	// Sort columns and rows for consistency
	targetColumns := make([]string, len(params.TargetColumns))
	copy(targetColumns, params.TargetColumns)
	sort.Strings(targetColumns)

	targetRows := make([]string, len(params.TargetRows))
	copy(targetRows, params.TargetRows)
	sort.Strings(targetRows)

	// Build fingerprint data
	fingerprintData := map[string]interface{}{
		"orgId":         params.OrgID,
		"tableId":       params.TableID,
		"targetType":    params.TargetType,
		"targetColumns": targetColumns,
		"targetRows":    targetRows,
	}

	// Merge additional data
	if params.AdditionalData != nil {
		for k, v := range params.AdditionalData {
			fingerprintData[k] = v
		}
	}

	// Create canonical string representation
	canonicalData := stableStringify(fingerprintData)

	// Compute SHA-256 hash
	h := sha256.New()
	h.Write([]byte(canonicalData))
	return fmt.Sprintf("%x", h.Sum(nil))
}
