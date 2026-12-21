package scheduler

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/utils"
)

type FilterOperator = utils.FilterOperator
type ConditionOperator = utils.ConditionOperator
type FilterCondition = utils.FilterCondition
type FilterGroup = utils.FilterGroup
type AdvancedFilter = utils.AdvancedFilter

const (
	FilterOperatorAnd FilterOperator = "and"
	FilterOperatorOr  FilterOperator = "or"
)

const (
	ConditionOpEquals         ConditionOperator = "is"
	ConditionOpNotEquals      ConditionOperator = "is_not"
	ConditionOpContains       ConditionOperator = "contains"
	ConditionOpNotContains    ConditionOperator = "not_contains"
	ConditionOpStartsWith     ConditionOperator = "starts_with"
	ConditionOpEndsWith       ConditionOperator = "ends_with"
	ConditionOpIsEmpty        ConditionOperator = "is_empty"
	ConditionOpIsNotEmpty     ConditionOperator = "is_not_empty"
	ConditionOpIsAnyOf        ConditionOperator = "is_any_of"
	ConditionOpIsNoneOf       ConditionOperator = "is_none_of"
	ConditionOpGreaterThan    ConditionOperator = "greater_than"
	ConditionOpLessThan       ConditionOperator = "less_than"
	ConditionOpGreaterOrEqual ConditionOperator = "greater_or_equal"
	ConditionOpLessOrEqual    ConditionOperator = "less_or_equal"
	ConditionOpBetween        ConditionOperator = "between"
	ConditionOpDateIs         ConditionOperator = "when"
	ConditionOpDateBefore     ConditionOperator = "before"
	ConditionOpDateAfter      ConditionOperator = "after"
	// ConditionOpFailed matches cells whose last run failed. It ignores the value.
	ConditionOpFailed ConditionOperator = "failed"
)

// FilterEvaluator evaluates filters against table rows
type FilterEvaluator struct {
	repo   data.RepositoryManager
	logger *clients.Logger
}

// NewFilterEvaluator creates a new filter evaluator
func NewFilterEvaluator(repo data.RepositoryManager, logger *clients.Logger) *FilterEvaluator {
	return &FilterEvaluator{
		repo:   repo,
		logger: logger,
	}
}

func ParseAdvancedFilter(filterData any) (*AdvancedFilter, error) {
	return utils.ParseAdvancedFilter(filterData)
}

// EvaluateFilter evaluates the filter and returns matching row IDs
func (fe *FilterEvaluator) EvaluateFilter(ctx context.Context, tableID string, workspaceID string, filter *AdvancedFilter) ([]string, error) {
	if filter == nil || (len(filter.Conditions) == 0 && len(filter.Groups) == 0) {
		// No filter, return all rows
		rows, err := fe.repo.GetAllTableRows(ctx, tableID, workspaceID)
		if err != nil {
			return nil, fmt.Errorf("failed to get all table rows: %w", err)
		}
		rowIDs := make([]string, len(rows))
		for i, row := range rows {
			rowIDs[i] = row.ID
		}
		return rowIDs, nil
	}

	// Extract all column IDs from the filter (conditions + nested groups)
	columnIDs := fe.extractColumnIDs(filter)

	fe.logger.WithFields(ctx, map[string]interface{}{
		"table_id":   tableID,
		"column_ids": columnIDs,
	}).Debug("Starting filter evaluation")

	if err := utils.ValidateAdvancedFilter(filter); err != nil {
		return nil, err
	}

	rows, err := fe.repo.GetAllTableRows(ctx, tableID, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("failed to get all table rows: %w", err)
	}
	cells, err := fe.repo.GetCellsByColumnIDs(ctx, tableID, workspaceID, columnIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to get cells for filter evaluation: %w", err)
	}
	columnMap := make(map[string]*models.TableColumn, len(columnIDs))
	columnTypes := make(map[string]string, len(columnIDs))
	for _, colID := range columnIDs {
		col, err := fe.repo.GetColumnByTableIDAndColumnID(ctx, tableID, colID)
		if err != nil {
			return nil, fmt.Errorf("failed to get filter column %q: %w", colID, err)
		}
		columnMap[colID] = col
		if col != nil {
			columnTypes[colID] = col.DataType
		}
	}
	if err := utils.ValidateAdvancedFilterForColumns(filter, columnTypes); err != nil {
		return nil, err
	}
	rowCellMap := make(map[string]map[string]*models.CellData)
	for i := range cells {
		cell := &cells[i]
		if rowCellMap[cell.RowID] == nil {
			rowCellMap[cell.RowID] = make(map[string]*models.CellData)
		}
		rowCellMap[cell.RowID][cell.ColumnID] = cell
	}

	// Evaluate filter for each row
	var matchingRowIDs []string
	for _, row := range rows {
		cellMap := rowCellMap[row.ID]
		if cellMap == nil {
			cellMap = make(map[string]*models.CellData)
		}

		matches := fe.evaluateFilterGroup(ctx, filter.Operator, filter.Conditions, filter.Groups, cellMap, columnMap)

		if matches {
			matchingRowIDs = append(matchingRowIDs, row.ID)
		}
	}

	fe.logger.WithFields(ctx, map[string]interface{}{
		"table_id":      tableID,
		"total_rows":    len(rows),
		"matching_rows": len(matchingRowIDs),
	}).Info("Filter evaluation completed")

	return matchingRowIDs, nil
}

// extractColumnIDs extracts all unique column IDs from the filter
func (fe *FilterEvaluator) extractColumnIDs(filter *AdvancedFilter) []string {
	columnIDSet := make(map[string]bool)

	// Extract from root conditions
	for _, cond := range filter.Conditions {
		if cond.ColumnID != "" {
			columnIDSet[cond.ColumnID] = true
		}
	}

	// Extract from groups recursively
	fe.extractColumnIDsFromGroups(filter.Groups, columnIDSet)

	// Convert to slice
	columnIDs := make([]string, 0, len(columnIDSet))
	for id := range columnIDSet {
		columnIDs = append(columnIDs, id)
	}
	return columnIDs
}

// extractColumnIDsFromGroups recursively extracts column IDs from filter groups
func (fe *FilterEvaluator) extractColumnIDsFromGroups(groups []FilterGroup, columnIDSet map[string]bool) {
	for _, group := range groups {
		for _, cond := range group.Conditions {
			if cond.ColumnID != "" {
				columnIDSet[cond.ColumnID] = true
			}
		}
		// Recurse into nested groups
		fe.extractColumnIDsFromGroups(group.Groups, columnIDSet)
	}
}

// evaluateFilterGroup evaluates a group of conditions
func (fe *FilterEvaluator) evaluateFilterGroup(
	ctx context.Context,
	operator FilterOperator,
	conditions []FilterCondition,
	groups []FilterGroup,
	cellMap map[string]*models.CellData,
	columnMap map[string]*models.TableColumn,
) bool {
	if len(conditions) == 0 && len(groups) == 0 {
		return true // Empty filter matches all
	}

	var results []bool

	// Evaluate individual conditions
	for _, cond := range conditions {
		result := fe.evaluateCondition(ctx, cond, cellMap, columnMap)
		results = append(results, result)
	}

	// Evaluate nested groups
	for _, group := range groups {
		groupOp := group.Operator
		if groupOp == "" {
			groupOp = FilterOperatorAnd
		}
		result := fe.evaluateFilterGroup(ctx, groupOp, group.Conditions, group.Groups, cellMap, columnMap)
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

// evaluateCondition evaluates a single condition against a row
func (fe *FilterEvaluator) evaluateCondition(
	ctx context.Context,
	cond FilterCondition,
	cellMap map[string]*models.CellData,
	columnMap map[string]*models.TableColumn,
) bool {
	cell := cellMap[cond.ColumnID]
	column := columnMap[cond.ColumnID]

	// failed reads the cell status, not its value
	if cond.Operator == ConditionOpFailed {
		return cell != nil && cell.ProcessingStatus == "failed"
	}

	// Get cell value
	var cellValue interface{}
	if cell != nil {
		cellValue = fe.getCellValue(cell, column)
	}

	columnType := ""
	if column != nil {
		columnType = column.DataType
	}
	if matches, handled, err := utils.MatchFilterComparison(cellValue, cond, columnType); handled {
		return err == nil && matches
	}
	if cond.Operator == ConditionOpIsAnyOf || cond.Operator == ConditionOpIsNoneOf {
		cond.Values = cond.ListValues()
	}
	return fe.compareValues(cond.Operator, cellValue, cond.Value, cond.Values)
}

// getCellValue extracts the appropriate value from a cell based on column type
// Returns the actual value (not pointer) for easier comparison
func (fe *FilterEvaluator) getCellValue(cell *models.CellData, column *models.TableColumn) interface{} {
	if cell == nil {
		return nil
	}

	// Determine which value field to use based on column data type
	dataType := "text"
	if column != nil {
		dataType = column.DataType
	}

	switch dataType {
	case "number", "integer", "decimal", "float":
		if cell.ValueNumber != nil {
			return cell.ValueNumber
		}
		// Fallback to text if number is nil
		if cell.ValueText != nil {
			return *cell.ValueText
		}
		return nil

	case "boolean", "bool":
		if cell.ValueBoolean != nil {
			return *cell.ValueBoolean
		}
		return nil

	case "date", "datetime", "timestamp":
		if cell.ValueDate != nil {
			return *cell.ValueDate
		}
		return nil

	case "json", "object", "array":
		if cell.ValueJson != nil {
			return cell.ValueJson
		}
		return nil

	default:
		// Default to text
		if cell.ValueText != nil {
			return *cell.ValueText
		}
		// Try other fields as fallback
		if cell.ValueNumber != nil {
			return cell.ValueNumber
		}
		if cell.ValueBoolean != nil {
			return *cell.ValueBoolean
		}
		if cell.ValueDate != nil {
			return *cell.ValueDate
		}
		if cell.ValueJson != nil {
			return cell.ValueJson
		}
		return nil
	}
}

// compareValues compares the cell value against the condition value
func (fe *FilterEvaluator) compareValues(op ConditionOperator, cellValue, condValue interface{}, condValues []interface{}) bool {
	switch op {
	case ConditionOpEquals, ConditionOpDateIs:
		return fe.equals(cellValue, condValue)

	case ConditionOpNotEquals:
		return !fe.equals(cellValue, condValue)

	case ConditionOpContains:
		return fe.contains(cellValue, condValue)

	case ConditionOpNotContains:
		return !fe.contains(cellValue, condValue)

	case ConditionOpStartsWith:
		return fe.startsWith(cellValue, condValue)

	case ConditionOpEndsWith:
		return fe.endsWith(cellValue, condValue)

	case ConditionOpIsEmpty:
		return fe.isEmpty(cellValue)

	case ConditionOpIsNotEmpty:
		return !fe.isEmpty(cellValue)

	case ConditionOpIsAnyOf:
		return fe.isAnyOf(cellValue, condValues)

	case ConditionOpIsNoneOf:
		return len(condValues) > 0 && !fe.isAnyOf(cellValue, condValues)

	case ConditionOpDateBefore:
		return fe.compareDates(cellValue, condValue) < 0

	case ConditionOpDateAfter:
		return fe.compareDates(cellValue, condValue) > 0

	default:
		return false
	}
}

// Helper functions for comparisons

func (fe *FilterEvaluator) equals(a, b interface{}) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}

	// Try numeric comparison first (both must be numeric)
	aNum, aIsNum := fe.toFloat64(a)
	bNum, bIsNum := fe.toFloat64(b)
	if aIsNum && bIsNum {
		return aNum == bNum
	}

	// Try boolean comparison
	aBool, aIsBool := a.(bool)
	bBool, bIsBool := b.(bool)
	if aIsBool && bIsBool {
		return aBool == bBool
	}

	// Try time comparison
	aTime := fe.toTime(a)
	bTime := fe.toTime(b)
	if aTime != nil && bTime != nil {
		return aTime.Equal(*bTime)
	}

	// Fall back to string comparison for same types or mixed types
	return strings.EqualFold(fmt.Sprintf("%v", a), fmt.Sprintf("%v", b))
}

func (fe *FilterEvaluator) contains(a, b interface{}) bool {
	if a == nil || b == nil {
		return false
	}
	aStr := strings.ToLower(fmt.Sprintf("%v", a))
	bStr := strings.ToLower(fmt.Sprintf("%v", b))
	return strings.Contains(aStr, bStr)
}

func (fe *FilterEvaluator) startsWith(a, b interface{}) bool {
	if a == nil || b == nil {
		return false
	}
	aStr := strings.ToLower(fmt.Sprintf("%v", a))
	bStr := strings.ToLower(fmt.Sprintf("%v", b))
	return strings.HasPrefix(aStr, bStr)
}

func (fe *FilterEvaluator) endsWith(a, b interface{}) bool {
	if a == nil || b == nil {
		return false
	}
	aStr := strings.ToLower(fmt.Sprintf("%v", a))
	bStr := strings.ToLower(fmt.Sprintf("%v", b))
	return strings.HasSuffix(aStr, bStr)
}

func (fe *FilterEvaluator) isEmpty(a interface{}) bool {
	if a == nil {
		return true
	}
	switch v := a.(type) {
	case string:
		return v == ""
	case *string:
		return v == nil || *v == ""
	case []interface{}:
		return len(v) == 0
	default:
		return fmt.Sprintf("%v", a) == "" || fmt.Sprintf("%v", a) == "<nil>"
	}
}

func (fe *FilterEvaluator) isAnyOf(a interface{}, values []interface{}) bool {
	for _, v := range values {
		if fe.equals(a, v) {
			return true
		}
	}
	return false
}

func (fe *FilterEvaluator) compareDates(a, b interface{}) int {
	aTime := fe.toTime(a)
	bTime := fe.toTime(b)

	if aTime == nil && bTime == nil {
		return 0
	}
	if aTime == nil {
		return -1
	}
	if bTime == nil {
		return 1
	}

	if aTime.Before(*bTime) {
		return -1
	} else if aTime.After(*bTime) {
		return 1
	}
	return 0
}

func (fe *FilterEvaluator) toFloat64(v interface{}) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case int32:
		return float64(n), true
	case int16:
		return float64(n), true
	case int8:
		return float64(n), true
	case uint:
		return float64(n), true
	case uint64:
		return float64(n), true
	case uint32:
		return float64(n), true
	case uint16:
		return float64(n), true
	case uint8:
		return float64(n), true
	case string:
		var f float64
		_, err := fmt.Sscanf(n, "%f", &f)
		return f, err == nil
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	default:
		return 0, false
	}
}

func (fe *FilterEvaluator) toTime(v interface{}) *time.Time {
	switch t := v.(type) {
	case time.Time:
		return &t
	case *time.Time:
		return t
	case string:
		// Try common date formats
		formats := []string{
			time.RFC3339,
			"2006-01-02T15:04:05Z",
			"2006-01-02",
			"01/02/2006",
			"02-01-2006",
		}
		for _, f := range formats {
			if parsed, err := time.Parse(f, t); err == nil {
				return &parsed
			}
		}
	}
	return nil
}

// EvaluateFilterForRow evaluates an AdvancedFilter against a single row's cell data
// This is a standalone function that doesn't require database access
// cellDataMap: map[columnID]cellValue - the values of cells in the row
// columnTypeMap: map[columnID]dataType - optional type info for type-aware comparison
func EvaluateFilterForRow(filter *AdvancedFilter, cellDataMap map[string]interface{}, columnTypeMap map[string]string) bool {
	if err := utils.ValidateAdvancedFilterForColumns(filter, columnTypeMap); err != nil {
		return false
	}
	if filter == nil || (len(filter.Conditions) == 0 && len(filter.Groups) == 0) {
		return true // Empty filter matches all
	}

	operator := filter.Operator
	if operator == "" {
		operator = FilterOperatorAnd
	}

	return evaluateFilterGroupForRow(operator, filter.Conditions, filter.Groups, cellDataMap, columnTypeMap)
}

// evaluateFilterGroupForRow evaluates a group of conditions for a single row
func evaluateFilterGroupForRow(
	operator FilterOperator,
	conditions []FilterCondition,
	groups []FilterGroup,
	cellDataMap map[string]interface{},
	columnTypeMap map[string]string,
) bool {
	if len(conditions) == 0 && len(groups) == 0 {
		return true // Empty filter matches all
	}

	var results []bool

	// Evaluate individual conditions
	for _, cond := range conditions {
		result := evaluateConditionForRow(cond, cellDataMap, columnTypeMap)
		results = append(results, result)
	}

	// Evaluate nested groups
	for _, group := range groups {
		groupOp := group.Operator
		if groupOp == "" {
			groupOp = FilterOperatorAnd
		}
		result := evaluateFilterGroupForRow(groupOp, group.Conditions, group.Groups, cellDataMap, columnTypeMap)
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

// evaluateConditionForRow evaluates a single condition against cell data
func evaluateConditionForRow(
	cond FilterCondition,
	cellDataMap map[string]interface{},
	columnTypeMap map[string]string,
) bool {
	cellValue := cellDataMap[cond.ColumnID]
	if matches, handled, err := utils.MatchFilterComparison(cellValue, cond, columnTypeMap[cond.ColumnID]); handled {
		return err == nil && matches
	}
	if cond.Operator == ConditionOpIsAnyOf || cond.Operator == ConditionOpIsNoneOf {
		cond.Values = cond.ListValues()
	}
	return compareValuesForRow(cond.Operator, cellValue, cond.Value, cond.Values)
}

// compareValuesForRow compares cell value against condition value
func compareValuesForRow(op ConditionOperator, cellValue, condValue interface{}, condValues []interface{}) bool {
	switch op {
	case ConditionOpEquals, ConditionOpDateIs:
		return equalsForRow(cellValue, condValue)

	case ConditionOpNotEquals:
		return !equalsForRow(cellValue, condValue)

	case ConditionOpContains:
		return containsForRow(cellValue, condValue)

	case ConditionOpNotContains:
		return !containsForRow(cellValue, condValue)

	case ConditionOpStartsWith:
		return startsWithForRow(cellValue, condValue)

	case ConditionOpEndsWith:
		return endsWithForRow(cellValue, condValue)

	case ConditionOpIsEmpty:
		return isEmptyForRow(cellValue)

	case ConditionOpIsNotEmpty:
		return !isEmptyForRow(cellValue)

	case ConditionOpIsAnyOf:
		return isAnyOfForRow(cellValue, condValues)

	case ConditionOpIsNoneOf:
		return len(condValues) > 0 && !isAnyOfForRow(cellValue, condValues)

	case ConditionOpDateBefore:
		return compareDatesForRow(cellValue, condValue) < 0

	case ConditionOpDateAfter:
		return compareDatesForRow(cellValue, condValue) > 0

	default:
		return false
	}
}

// Helper functions for row-level comparison

func equalsForRow(a, b interface{}) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}

	// Try numeric comparison first
	aNum, aIsNum := toFloat64ForRow(a)
	bNum, bIsNum := toFloat64ForRow(b)
	if aIsNum && bIsNum {
		return aNum == bNum
	}

	// Try boolean comparison
	aBool, aIsBool := a.(bool)
	bBool, bIsBool := b.(bool)
	if aIsBool && bIsBool {
		return aBool == bBool
	}

	// Try time comparison
	aTime := toTimeForRow(a)
	bTime := toTimeForRow(b)
	if aTime != nil && bTime != nil {
		return aTime.Equal(*bTime)
	}

	// Fall back to string comparison
	return strings.EqualFold(fmt.Sprintf("%v", a), fmt.Sprintf("%v", b))
}

func containsForRow(a, b interface{}) bool {
	if a == nil || b == nil {
		return false
	}
	aStr := strings.ToLower(fmt.Sprintf("%v", a))
	bStr := strings.ToLower(fmt.Sprintf("%v", b))
	return strings.Contains(aStr, bStr)
}

func startsWithForRow(a, b interface{}) bool {
	if a == nil || b == nil {
		return false
	}
	aStr := strings.ToLower(fmt.Sprintf("%v", a))
	bStr := strings.ToLower(fmt.Sprintf("%v", b))
	return strings.HasPrefix(aStr, bStr)
}

func endsWithForRow(a, b interface{}) bool {
	if a == nil || b == nil {
		return false
	}
	aStr := strings.ToLower(fmt.Sprintf("%v", a))
	bStr := strings.ToLower(fmt.Sprintf("%v", b))
	return strings.HasSuffix(aStr, bStr)
}

func isEmptyForRow(a interface{}) bool {
	if a == nil {
		return true
	}
	switch v := a.(type) {
	case string:
		return v == ""
	case *string:
		return v == nil || *v == ""
	case []interface{}:
		return len(v) == 0
	default:
		return fmt.Sprintf("%v", a) == "" || fmt.Sprintf("%v", a) == "<nil>"
	}
}

func isAnyOfForRow(a interface{}, values []interface{}) bool {
	for _, v := range values {
		if equalsForRow(a, v) {
			return true
		}
	}
	return false
}

func compareForRow(a, b interface{}) int {
	if a == nil && b == nil {
		return 0
	}
	if a == nil {
		return -1
	}
	if b == nil {
		return 1
	}

	// Try numeric comparison
	aNum, aOk := toFloat64ForRow(a)
	bNum, bOk := toFloat64ForRow(b)
	if aOk && bOk {
		if aNum < bNum {
			return -1
		} else if aNum > bNum {
			return 1
		}
		return 0
	}

	// Fall back to string comparison
	aStr := fmt.Sprintf("%v", a)
	bStr := fmt.Sprintf("%v", b)
	return strings.Compare(aStr, bStr)
}

func compareDatesForRow(a, b interface{}) int {
	aTime := toTimeForRow(a)
	bTime := toTimeForRow(b)

	if aTime == nil && bTime == nil {
		return 0
	}
	if aTime == nil {
		return -1
	}
	if bTime == nil {
		return 1
	}

	if aTime.Before(*bTime) {
		return -1
	} else if aTime.After(*bTime) {
		return 1
	}
	return 0
}

func toFloat64ForRow(v interface{}) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case int32:
		return float64(n), true
	case int16:
		return float64(n), true
	case int8:
		return float64(n), true
	case uint:
		return float64(n), true
	case uint64:
		return float64(n), true
	case uint32:
		return float64(n), true
	case uint16:
		return float64(n), true
	case uint8:
		return float64(n), true
	case string:
		var f float64
		_, err := fmt.Sscanf(n, "%f", &f)
		return f, err == nil
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	default:
		return 0, false
	}
}

func toTimeForRow(v interface{}) *time.Time {
	switch t := v.(type) {
	case time.Time:
		return &t
	case *time.Time:
		return t
	case string:
		// Try common date formats
		formats := []string{
			time.RFC3339,
			"2006-01-02T15:04:05Z",
			"2006-01-02",
			"01/02/2006",
			"02-01-2006",
		}
		for _, f := range formats {
			if parsed, err := time.Parse(f, t); err == nil {
				return &parsed
			}
		}
	}
	return nil
}
