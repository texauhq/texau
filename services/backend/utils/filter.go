package utils

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// Filter type definitions
type FilterOperator string

const (
	FilterOperatorAnd FilterOperator = "and"
	FilterOperatorOr  FilterOperator = "or"
)

type ConditionOperator string

const (
	ConditionOpEquals      ConditionOperator = "is"
	ConditionOpNotEquals   ConditionOperator = "is_not"
	ConditionOpContains    ConditionOperator = "contains"
	ConditionOpNotContains ConditionOperator = "not_contains"
	ConditionOpStartsWith  ConditionOperator = "starts_with"
	ConditionOpEndsWith    ConditionOperator = "ends_with"
	ConditionOpIsEmpty     ConditionOperator = "is_empty"
	ConditionOpIsNotEmpty  ConditionOperator = "is_not_empty"
	ConditionOpIsAnyOf     ConditionOperator = "is_any_of"
	ConditionOpIsNoneOf    ConditionOperator = "is_none_of"
	// ConditionOpFailed matches cells whose last run failed. It ignores the value.
	ConditionOpFailed ConditionOperator = "failed"
)

type FilterCondition struct {
	ColumnID string            `json:"columnId"`
	Operator ConditionOperator `json:"operator"`
	Value    interface{}       `json:"value,omitempty"`
	Values   []interface{}     `json:"values,omitempty"`
}

// ListValues returns canonical list operands, including saved filters that used value.
func (c FilterCondition) ListValues() []any {
	values := c.Values
	if values == nil {
		switch v := c.Value.(type) {
		case []any:
			values = v
		case string:
			for _, part := range strings.Split(v, ",") {
				if part = strings.TrimSpace(part); part != "" {
					values = append(values, part)
				}
			}
		}
	}
	for _, v := range values {
		if s, ok := v.(string); ok {
			if strings.TrimSpace(s) != "" {
				return values
			}
		} else if v != nil {
			return values
		}
	}
	return nil
}

type FilterGroup struct {
	Operator   FilterOperator    `json:"operator"`
	Conditions []FilterCondition `json:"conditions,omitempty"`
	Groups     []FilterGroup     `json:"groups,omitempty"`
}

type AdvancedFilter struct {
	Conditions []FilterCondition `json:"conditions,omitempty"`
	Groups     []FilterGroup     `json:"groups,omitempty"`
	Operator   FilterOperator    `json:"operator,omitempty"`
}

// ParseAdvancedFilter parses filter data from various formats into AdvancedFilter struct
func ParseAdvancedFilter(filterData interface{}) (*AdvancedFilter, error) {
	if filterData == nil {
		return nil, nil
	}

	var filterBytes []byte
	switch v := filterData.(type) {
	case []byte:
		filterBytes = v
	case string:
		filterBytes = []byte(v)
	case map[string]interface{}:
		var err error
		filterBytes, err = json.Marshal(v)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal filter: %w", err)
		}
	default:
		return nil, fmt.Errorf("unsupported filter type: %T", filterData)
	}

	var filter AdvancedFilter
	if err := json.Unmarshal(filterBytes, &filter); err != nil {
		return nil, fmt.Errorf("failed to parse filter: %w", err)
	}

	if err := ValidateAdvancedFilter(&filter); err != nil {
		return nil, err
	}

	// Set default operator
	if filter.Operator == "" {
		filter.Operator = FilterOperatorAnd
	}

	return &filter, nil
}

// Filter bounds keep one request from fanning out into unbounded per-row work.
const (
	maxFilterDepth      = 8
	maxFilterConditions = 50
	maxFilterValues     = 200
)

// ValidateAdvancedFilter validates the stored filter before any rows are selected.
func ValidateAdvancedFilter(f *AdvancedFilter) error {
	return ValidateAdvancedFilterForColumns(f, nil)
}

// ValidateAdvancedFilterForColumns also checks the operands that depend on a column's data type.
func ValidateAdvancedFilterForColumns(f *AdvancedFilter, columnTypes map[string]string) error {
	if f == nil {
		return nil
	}
	if op := strings.ToLower(string(f.Operator)); op != "" && op != "and" && op != "or" {
		return fmt.Errorf("unsupported filter group operator %q", f.Operator)
	}
	total := 0
	var conds func(cs []FilterCondition) error
	var groups func(gs []FilterGroup, depth int) error
	conds = func(cs []FilterCondition) error {
		total += len(cs)
		if total > maxFilterConditions {
			return fmt.Errorf("filter has more than %d conditions", maxFilterConditions)
		}
		for _, c := range cs {
			if c.ColumnID == "" {
				return fmt.Errorf("filter condition needs a column")
			}
			if len(c.Values) > maxFilterValues {
				return fmt.Errorf("filter condition has more than %d values", maxFilterValues)
			}
			switch c.Operator {
			case ConditionOpIsAnyOf, ConditionOpIsNoneOf:
				values := c.ListValues()
				if len(values) == 0 {
					return fmt.Errorf("%s on column %q needs a value", c.Operator, c.ColumnID)
				}
				if len(values) > maxFilterValues {
					return fmt.Errorf("filter condition has more than %d values", maxFilterValues)
				}
				for _, value := range values {
					switch reflect.ValueOf(value).Kind() {
					case reflect.Invalid, reflect.String, reflect.Bool,
						reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
						reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
						reflect.Float32, reflect.Float64:
					default:
						return fmt.Errorf("%s on column %q requires scalar values", c.Operator, c.ColumnID)
					}
				}
			case ConditionOpEquals, ConditionOpNotEquals, ConditionOpContains, ConditionOpNotContains,
				ConditionOpStartsWith, ConditionOpEndsWith, ConditionOpIsEmpty, ConditionOpIsNotEmpty,
				ConditionOpFailed, "when", "before", "after",
				"greater_than", "greater_or_equal", "less_than", "less_or_equal", "between":
			default:
				return fmt.Errorf("unsupported filter operator %q", c.Operator)
			}
			if _, _, err := MatchFilterComparison(nil, c, columnTypes[c.ColumnID]); err != nil {
				return fmt.Errorf("filter on column %q: %w", c.ColumnID, err)
			}
		}
		return nil
	}
	groups = func(gs []FilterGroup, depth int) error {
		if len(gs) == 0 {
			return nil
		}
		if depth > maxFilterDepth {
			return fmt.Errorf("filter is nested deeper than %d levels", maxFilterDepth)
		}
		for _, g := range gs {
			if op := strings.ToLower(string(g.Operator)); op != "" && op != "and" && op != "or" {
				return fmt.Errorf("unsupported filter group operator %q", g.Operator)
			}
			if len(g.Conditions) == 0 && len(g.Groups) == 0 {
				return fmt.Errorf("nested filter group needs a condition")
			}
			if err := conds(g.Conditions); err != nil {
				return err
			}
			if err := groups(g.Groups, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	if err := conds(f.Conditions); err != nil {
		return err
	}
	return groups(f.Groups, 1)
}

// EvaluateFilter evaluates the filter and returns matching row IDs
// Note: This implementation performs in-memory evaluation for complex filters with nested groups.
// For very large tables (>100k rows with complex filters), consider optimizing by:
// 1. Pushing simple conditions to database WHERE clauses
// 2. Implementing streaming/chunked evaluation for rows
// 3. Adding database-level filter indexes
// The current approach trades memory for flexibility in supporting complex nested filter logic.
func EvaluateFilter(ctx context.Context, tableID string, workspaceID string, filter *AdvancedFilter, repo data.RepositoryManager, logger *clients.Logger) ([]string, error) {
	if filter == nil || (len(filter.Conditions) == 0 && len(filter.Groups) == 0) {
		// No filter, return all rows
		rows, err := repo.GetAllTableRows(ctx, tableID, workspaceID)
		if err != nil {
			return nil, fmt.Errorf("failed to get all table rows: %w", err)
		}
		rowIDs := make([]string, len(rows))
		for i, row := range rows {
			rowIDs[i] = row.ID
		}
		return rowIDs, nil
	}

	if err := ValidateAdvancedFilter(filter); err != nil {
		return nil, err
	}

	// Extract all column IDs from the filter
	columnIDs := extractColumnIDs(filter)

	logger.WithFields(ctx, map[string]interface{}{
		"table_id":   tableID,
		"column_ids": columnIDs,
	}).Debug("Starting filter evaluation")

	columns, err := repo.GetAllTableColumns(ctx, tableID, workspaceID, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to get filter column types: %w", err)
	}
	columnTypes := make(map[string]string, len(columns))
	for _, col := range columns {
		columnTypes[col.ID] = col.DataType
	}
	if err := ValidateAdvancedFilterForColumns(filter, columnTypes); err != nil {
		return nil, err
	}

	// Fetch cells for all columns in a single batch query
	rowCellMap := make(map[string]map[string]*models.CellData)
	// Rows without any filter-column cells still need to be evaluated for blank filters.
	allRows, err := repo.GetAllTableRows(ctx, tableID, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("failed to get all table rows: %w", err)
	}

	// Use batch method to fetch all cells at once
	cells, err := repo.GetCellsByColumnIDs(ctx, tableID, workspaceID, columnIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to get cells for filter evaluation: %w", err)
	}

	for i := range cells {
		cell := &cells[i]

		if rowCellMap[cell.RowID] == nil {
			rowCellMap[cell.RowID] = make(map[string]*models.CellData)
		}
		rowCellMap[cell.RowID][cell.ColumnID] = cell
	}

	// Evaluate filter for each row
	matchingRowIDs := make([]string, 0)
	for _, row := range allRows {
		cellMap := rowCellMap[row.ID]
		if cellMap == nil {
			cellMap = make(map[string]*models.CellData)
		}

		matches := evaluateFilterGroup(ctx, filter.Operator, filter.Conditions, filter.Groups, cellMap, columnTypes, logger)

		if matches {
			matchingRowIDs = append(matchingRowIDs, row.ID)
		}
	}

	logger.WithFields(ctx, map[string]interface{}{
		"table_id":      tableID,
		"total_rows":    len(allRows),
		"matching_rows": len(matchingRowIDs),
	}).Info("Filter evaluation completed")

	return matchingRowIDs, nil
}

// extractColumnIDs extracts all unique column IDs from the filter
func extractColumnIDs(filter *AdvancedFilter) []string {
	columnIDSet := make(map[string]bool)

	// Extract from root conditions
	for _, cond := range filter.Conditions {
		if cond.ColumnID != "" {
			columnIDSet[cond.ColumnID] = true
		}
	}

	// Extract from groups recursively
	extractColumnIDsFromGroups(filter.Groups, columnIDSet)

	// Convert to slice
	columnIDs := make([]string, 0, len(columnIDSet))
	for id := range columnIDSet {
		columnIDs = append(columnIDs, id)
	}
	return columnIDs
}

// extractColumnIDsFromGroups recursively extracts column IDs from filter groups
func extractColumnIDsFromGroups(groups []FilterGroup, columnIDSet map[string]bool) {
	for _, group := range groups {
		for _, cond := range group.Conditions {
			if cond.ColumnID != "" {
				columnIDSet[cond.ColumnID] = true
			}
		}
		// Recurse into nested groups
		extractColumnIDsFromGroups(group.Groups, columnIDSet)
	}
}

// evaluateFilterGroup evaluates a group of conditions
func evaluateFilterGroup(
	ctx context.Context,
	operator FilterOperator,
	conditions []FilterCondition,
	groups []FilterGroup,
	cellMap map[string]*models.CellData,
	columnTypes map[string]string,
	logger *clients.Logger,
) bool {
	if len(conditions) == 0 && len(groups) == 0 {
		return true // Empty filter matches all
	}

	var results []bool

	// Evaluate individual conditions
	for _, cond := range conditions {
		result := evaluateCondition(ctx, cond, cellMap, columnTypes[cond.ColumnID], logger)
		results = append(results, result)
	}

	// Evaluate nested groups
	for _, group := range groups {
		groupOp := group.Operator
		if groupOp == "" {
			groupOp = FilterOperatorAnd
		}
		result := evaluateFilterGroup(ctx, groupOp, group.Conditions, group.Groups, cellMap, columnTypes, logger)
		results = append(results, result)
	}

	// Combine results based on operator
	if len(results) == 0 {
		return true
	}

	if strings.EqualFold(string(operator), string(FilterOperatorOr)) {
		for _, r := range results {
			if r {
				return true
			}
		}
		return false
	}

	// Default to AND
	for _, r := range results {
		if !r {
			return false
		}
	}
	return true
}

// EvaluateCondition evaluates a single condition against a row
func EvaluateCondition(
	ctx context.Context,
	cond FilterCondition,
	cellMap map[string]*models.CellData,
	logger *clients.Logger,
) bool {
	return evaluateCondition(ctx, cond, cellMap, "", logger)
}

func evaluateCondition(
	ctx context.Context,
	cond FilterCondition,
	cellMap map[string]*models.CellData,
	columnType string,
	logger *clients.Logger,
) bool {
	cell, hasCellData := cellMap[cond.ColumnID]

	// Extract cell value
	var cellValue interface{}
	if hasCellData {
		cellValue = extractCellValue(cell)
	}

	// Handle status and empty/not empty checks
	switch cond.Operator {
	case ConditionOpFailed:
		return hasCellData && cell.ProcessingStatus == "failed"
	case ConditionOpIsEmpty:
		return IsEmptyValue(cellValue)
	case ConditionOpIsNotEmpty:
		return !IsEmptyValue(cellValue)
	}

	if matches, handled, err := MatchFilterComparison(cellValue, cond, columnType); handled {
		return err == nil && matches
	}
	switch cond.Operator {
	case "when", "before", "after":
		left, leftOK := filterDate(cellValue)
		right, rightOK := filterDate(cond.Value)
		if !leftOK || !rightOK {
			return false
		}
		if cond.Operator == "before" {
			return left.Before(right)
		}
		if cond.Operator == "after" {
			return left.After(right)
		}
		return left.Equal(right)
	}

	// For other operators, convert values to strings for comparison
	cellStr := fmt.Sprintf("%v", cellValue)
	condStr := fmt.Sprintf("%v", cond.Value)

	switch cond.Operator {
	case ConditionOpEquals:
		return cellStr == condStr
	case ConditionOpNotEquals:
		return cellStr != condStr
	case ConditionOpContains:
		return strings.Contains(strings.ToLower(cellStr), strings.ToLower(condStr))
	case ConditionOpNotContains:
		return !strings.Contains(strings.ToLower(cellStr), strings.ToLower(condStr))
	case ConditionOpStartsWith:
		return strings.HasPrefix(strings.ToLower(cellStr), strings.ToLower(condStr))
	case ConditionOpEndsWith:
		return strings.HasSuffix(strings.ToLower(cellStr), strings.ToLower(condStr))
	case ConditionOpIsAnyOf, ConditionOpIsNoneOf:
		values := cond.ListValues()
		for _, v := range values {
			if cellStr == fmt.Sprintf("%v", v) {
				return cond.Operator == ConditionOpIsAnyOf
			}
		}
		return len(values) > 0 && cond.Operator == ConditionOpIsNoneOf
	default:
		logger.WithFields(ctx, map[string]interface{}{
			"operator": cond.Operator,
		}).Warn("Unsupported filter operator")
		return false
	}
}

// IsEmptyValue reports whether a cell value counts as empty for is_empty / is_not_empty:
// nil, blank text, or an empty JSON array/object. A missing cell extracts to nil.
func IsEmptyValue(v interface{}) bool {
	switch t := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(t) == ""
	case []interface{}:
		return len(t) == 0
	case map[string]interface{}:
		return len(t) == 0
	}
	return false
}

// extractCellValue extracts the value from a cell based on its type
func extractCellValue(cell *models.CellData) interface{} {
	if cell.ValueText != nil {
		return *cell.ValueText
	}
	if cell.ValueBoolean != nil {
		return *cell.ValueBoolean
	}
	if cell.ValueDate != nil {
		return *cell.ValueDate
	}
	if v := nonNilInterface(cell.ValueNumber); v != nil {
		return formatNumber(v)
	}
	if v := nonNilInterface(cell.ValueJson); v != nil {
		// Decode []byte JSON into structured value to avoid base64 in responses
		if pv, ok := v.(*interface{}); ok && pv != nil {
			v = *pv
		}
		if b, ok := v.([]byte); ok {
			var any interface{}
			if err := json.Unmarshal(b, &any); err == nil {
				return any
			}
		}
		return v
	}
	return nil
}

// nonNilInterface checks if an interface value is nil
func nonNilInterface(v interface{}) interface{} {
	if v == nil {
		return nil
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Ptr, reflect.Interface, reflect.Slice, reflect.Map:
		if rv.IsNil() {
			return nil
		}
	}
	return v
}

// formatNumber formats a number value for comparison
func formatNumber(v interface{}) interface{} {
	if v == nil {
		return nil
	}

	// Dereference any nested pointers to get to the actual value
	// This handles cases like *any -> *string -> "value"
	actualValue := v
	for {
		if ptr, ok := actualValue.(*any); ok && ptr != nil {
			actualValue = *ptr
			continue
		}
		if strPtr, ok := actualValue.(*string); ok && strPtr != nil {
			actualValue = *strPtr
			break
		}
		break
	}

	// Try to convert string representation to float64 for numeric operations
	switch val := actualValue.(type) {
	case string:
		// Return as-is for string comparison
		return val
	case float64, float32, int, int64, int32:
		return val
	default:
		// For other types, return as-is
		return val
	}
}
