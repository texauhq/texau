package derived

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	pkgformula "github.com/texauhq/texau-v3-workflows/pkg/formula"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

const (
	maxFormulaStringLen = 1 << 20 // 1 MiB
)

// FormulaContext carries optional table/row/data context needed by lookup and row functions.
type FormulaContext struct {
	Ctx         context.Context
	TableID     string
	RowID       string
	DataManager utils.DataManagerInterface
	CellMeta    map[string]pkgformula.CellMeta
	ColumnNames map[string]string // column ID -> display name, for error messages
}

// FormulaEvaluator evaluates formulas with support for functions like IF, CONCAT, LOWER, LOOKUP, etc.
// SuppressionChecker checks whether a value is in the workspace SuppressionList.
type SuppressionChecker interface {
	IsSuppressed(ctx context.Context, workspaceID, kind, value string) (bool, error)
}

// GroupRankProvider computes 1-based rank of a row within a group.
type GroupRankProvider interface {
	RankByGroup(ctx context.Context, tableID, groupColID, groupVal, sortColID, sortVal, rowID, order string) (int, error)
}

type FormulaEvaluator struct {
	values             map[string]any
	cellMeta           map[string]pkgformula.CellMeta
	columnNames        map[string]string
	ctx                context.Context
	tableID            string
	rowID              string
	workspaceID        string
	rawFormula         string
	dataManager        utils.DataManagerInterface
	groupRankLookup    func(ctx context.Context, groupColID, groupVal, sortColID, sortVal, order string) (int, error)
	suppressionChecker func(ctx context.Context, workspaceID, kind, value string) (bool, error)
}

// SetGroupRankLookup configures the callback used by RANK_BY_GROUP.
func (fe *FormulaEvaluator) SetGroupRankLookup(fn func(ctx context.Context, groupColID, groupVal, sortColID, sortVal, order string) (int, error)) {
	fe.groupRankLookup = fn
}

// SetSuppressionChecker configures the callback used by IS_SUPPRESSED.
func (fe *FormulaEvaluator) SetSuppressionChecker(workspaceID string, fn func(ctx context.Context, workspaceID, kind, value string) (bool, error)) {
	fe.workspaceID = workspaceID
	fe.suppressionChecker = fn
}

// NewFormulaEvaluator creates a new formula evaluator with the given values
func NewFormulaEvaluator(values map[string]any) *FormulaEvaluator {
	return &FormulaEvaluator{
		values: values,
	}
}

// NewFormulaEvaluatorWithContext creates a formula evaluator with row, table, and lookup data context.
func NewFormulaEvaluatorWithContext(values map[string]any, fc FormulaContext) *FormulaEvaluator {
	return &FormulaEvaluator{
		values:      values,
		cellMeta:    fc.CellMeta,
		columnNames: fc.ColumnNames,
		ctx:         fc.Ctx,
		tableID:     fc.TableID,
		rowID:       fc.RowID,
		dataManager: fc.DataManager,
	}
}

func (fe *FormulaEvaluator) lookupCtx() context.Context {
	if fe.ctx != nil {
		return fe.ctx
	}
	return context.Background()
}

// Evaluate evaluates a formula and returns the result
func (fe *FormulaEvaluator) Evaluate(formula string) (result any, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			result = nil
			err = fmt.Errorf("formula evaluation panicked (%T)", recovered)
		}
	}()

	if formula == "" {
		return "", nil
	}
	if fe.rawFormula == "" {
		fe.rawFormula = formula
	}

	evalCtx := &pkgformula.EvalContext{
		Values:         fe.values,
		CellMeta:       fe.cellMeta,
		ColumnNames:    fe.columnNames,
		RowID:          fe.rowID,
		LookupFunc:     fe.pkgLookupFunc,
		MaxStringBytes: maxFormulaStringLen,
	}
	res, err := pkgformula.Evaluate(formula, evalCtx)
	if err != nil {
		return nil, err
	}
	if resultStr, ok := res.(string); ok && len(resultStr) > maxFormulaStringLen {
		return nil, fmt.Errorf("formula result exceeds maximum string length (%d bytes)", maxFormulaStringLen)
	}
	if res == nil && strings.Contains(formula, "}}.") {
		return "", nil
	}
	return res, nil
}

func (fe *FormulaEvaluator) pkgLookupFunc(name string, args []any) (any, error) {
	switch name {
	case "IS_SUPPRESSED":
		if len(args) < 1 || len(args) > 2 {
			return nil, fmt.Errorf("IS_SUPPRESSED requires 1 or 2 arguments, got %d", len(args))
		}
		if fe.suppressionChecker == nil {
			return nil, fmt.Errorf("IS_SUPPRESSED requires suppression checker (data manager unavailable)")
		}
		if args[0] == nil {
			return false, nil
		}
		kind := "email"
		if len(args) == 2 && args[1] != nil {
			if k := strings.ToLower(strings.TrimSpace(pkgformula.ToString(args[1]))); k != "" && k != "null" {
				kind = k
			}
		}
		return fe.suppressionChecker(fe.lookupCtx(), fe.workspaceID, kind, pkgformula.ToString(args[0]))
	case "RANK_BY_GROUP":
		if len(args) < 2 || len(args) > 3 {
			return nil, fmt.Errorf("RANK_BY_GROUP requires 2 or 3 arguments, got %d", len(args))
		}
		if fe.groupRankLookup == nil {
			return nil, fmt.Errorf("RANK_BY_GROUP requires group rank lookup (data manager unavailable)")
		}
		order := "asc"
		if len(args) == 3 && args[2] != nil {
			if s := strings.ToLower(strings.TrimSpace(pkgformula.ToString(args[2]))); s == "desc" {
				order = "desc"
			}
		}
		groupColID, sortColID := extractRankByGroupColRefs(fe.rawFormula)
		return fe.groupRankLookup(fe.lookupCtx(), groupColID, pkgformula.ToString(args[0]), sortColID, pkgformula.ToString(args[1]), order)
	}
	if fe.dataManager == nil {
		return nil, fmt.Errorf("%s requires a data manager", name)
	}
	if len(args) < 3 {
		return nil, fmt.Errorf("%s function requires at least 3 arguments, got %d", name, len(args))
	}
	targetTableID := strings.TrimSpace(pkgformula.ToString(args[0]))
	matchColumnID := strings.TrimSpace(pkgformula.ToString(args[1]))
	if targetTableID == "" || matchColumnID == "" {
		return nil, fmt.Errorf("%s requires non-empty targetTableId and matchColumnId", name)
	}
	var searchValue string
	if args[2] != nil {
		if s := pkgformula.ToString(args[2]); s != "null" {
			searchValue = s
		}
	}

	switch name {
	case "LOOKUP":
		if len(args) != 4 {
			return nil, fmt.Errorf("LOOKUP function requires 4 arguments, got %d", len(args))
		}
		returnColumnID := strings.TrimSpace(pkgformula.ToString(args[3]))
		if returnColumnID == "" {
			return nil, fmt.Errorf("LOOKUP requires non-empty returnColumnId")
		}
		cell, err := fe.dataManager.LookupCellByKey(fe.lookupCtx(), fe.tableID, targetTableID, matchColumnID, searchValue, returnColumnID)
		if err != nil {
			return nil, err
		}
		if cell == nil {
			return nil, nil
		}
		return cell.Value, nil
	case "LOOKUP_COUNT":
		count, err := fe.dataManager.LookupCountByKey(fe.lookupCtx(), fe.tableID, targetTableID, matchColumnID, searchValue)
		if err != nil {
			return nil, err
		}
		return float64(count), nil
	case "LOOKUP_ROW_ID":
		cell, err := fe.dataManager.LookupCellByKey(fe.lookupCtx(), fe.tableID, targetTableID, matchColumnID, searchValue, "")
		if err != nil {
			return nil, err
		}
		if cell == nil || cell.RowID == "" {
			return nil, nil
		}
		return cell.RowID, nil
	default:
		return nil, fmt.Errorf("unsupported lookup function: %s", name)
	}
}

// valueToFormulaString converts a value to its string representation for use in formulas
func (fe *FormulaEvaluator) valueToFormulaString(value any) string {
	if value == nil {
		return "null"
	}

	switch v := value.(type) {
	case string:
		return escapeFormulaString(v)
	case bool:
		if v {
			return "TRUE"
		}
		return "FALSE"
	case int, int32, int64, float32, float64:
		return fmt.Sprintf("%v", v)
	default:
		// For other types, convert to escaped formula string literal
		return escapeFormulaString(fmt.Sprintf("%v", v))
	}
}

func escapeFormulaString(s string) string {
	return `"` + escapeFormulaStringContent(s) + `"`
}

// escapeFormulaStringContent escapes s for use inside a double-quoted formula literal.
func escapeFormulaStringContent(s string) string {
	escaped := strings.ReplaceAll(s, `\`, `\\`)
	return strings.ReplaceAll(escaped, `"`, `\"`)
}

type stringScanState struct {
	inString   bool
	escapeNext bool
}

// step advances the string literal state for ch and reports whether ch is inside (or delimits) a string.
func (s *stringScanState) step(ch byte) bool {
	if s.escapeNext {
		s.escapeNext = false
		return true
	}
	if s.inString && ch == '\\' {
		s.escapeNext = true
		return true
	}
	if ch == '"' {
		s.inString = !s.inString
		return true
	}
	return s.inString
}

// findMatchingParen finds the index of the matching closing parenthesis
func (fe *FormulaEvaluator) findMatchingParen(s string) int {
	depth := 1
	var strState stringScanState

	for i := 0; i < len(s); i++ {
		if strState.step(s[i]) {
			continue
		}
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func extractRankByGroupColRefs(raw string) (string, string) {
	upper := strings.ToUpper(raw)
	idx := strings.Index(upper, "RANK_BY_GROUP(")
	if idx < 0 {
		return "", ""
	}
	rest := raw[idx+len("RANK_BY_GROUP("):]
	depth := 1
	end := -1
	for i := 0; i < len(rest); i++ {
		switch rest[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				end = i
			}
		}
		if end >= 0 {
			break
		}
	}
	if end < 0 {
		return "", ""
	}
	parts := strings.Split(rest[:end], ",")
	var gCol, sCol string
	if len(parts) >= 1 {
		gCol = extractSingleColumnRef(parts[0])
	}
	if len(parts) >= 2 {
		sCol = extractSingleColumnRef(parts[1])
	}
	return gCol, sCol
}

func extractSingleColumnRef(expr string) string {
	trimmed := strings.TrimSpace(expr)
	if strings.HasPrefix(trimmed, "{{") && strings.HasSuffix(trimmed, "}}") && strings.Count(trimmed, "{{") == 1 {
		return strings.TrimSpace(trimmed[2 : len(trimmed)-2])
	}
	return ""
}

// parseNumber parses a string as a number (int or float).
// It trims surrounding whitespace and tolerates an optional leading currency symbol ($)
// and US-style thousands commas (e.g. "$79.99", "$2,500.50", "-1,200").
func parseNumber(s string) (float64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("empty string")
	}

	cleaned, err := normalizeNumericString(s)
	if err != nil {
		return 0, fmt.Errorf("invalid number: %s", s)
	}

	// Try parsing as integer first
	if intVal, err := parseInt(cleaned); err == nil {
		return float64(intVal), nil
	}

	// Try parsing as float
	if floatVal, err := parseFloat(cleaned); err == nil {
		return floatVal, nil
	}

	return 0, fmt.Errorf("invalid number: %s", s)
}

func normalizeNumericString(s string) (string, error) {
	sign := ""
	if s[0] == '-' || s[0] == '+' {
		sign = s[:1]
		s = s[1:]
	}

	if len(s) > 0 && s[0] == '$' {
		s = strings.TrimSpace(s[1:])
		if sign == "" && len(s) > 0 && (s[0] == '-' || s[0] == '+') {
			sign = s[:1]
			s = s[1:]
		}
	}

	if s == "" {
		return "", fmt.Errorf("empty numeric body")
	}

	if strings.Contains(s, ",") {
		intPart, fracPart, hasDot := strings.Cut(s, ".")
		if hasDot && strings.Contains(fracPart, ",") {
			return "", fmt.Errorf("comma in fractional part")
		}
		if !isValidThousandsGroup(intPart) {
			return "", fmt.Errorf("invalid thousands grouping")
		}
		intPart = strings.ReplaceAll(intPart, ",", "")
		if hasDot {
			s = intPart + "." + fracPart
		} else {
			s = intPart
		}
	}

	hasDigit := false
	for i := 0; i < len(s); i++ {
		if s[i] >= '0' && s[i] <= '9' {
			hasDigit = true
			break
		}
	}
	if !hasDigit {
		return "", fmt.Errorf("no digits")
	}

	return sign + s, nil
}

func isValidThousandsGroup(intPart string) bool {
	if intPart == "" {
		return false
	}
	parts := strings.Split(intPart, ",")
	if len(parts[0]) < 1 || len(parts[0]) > 3 || !isASCIIDigits(parts[0]) {
		return false
	}
	for _, p := range parts[1:] {
		if len(p) != 3 || !isASCIIDigits(p) {
			return false
		}
	}
	return true
}

func isASCIIDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return len(s) > 0
}

// parseInt parses a string as an integer
func parseInt(s string) (int64, error) {
	var result int64
	var sign int64 = 1

	if len(s) == 0 {
		return 0, fmt.Errorf("empty string")
	}

	start := 0
	switch s[0] {
	case '-':
		sign = -1
		start = 1
	case '+':
		start = 1
	}

	if start >= len(s) {
		return 0, fmt.Errorf("invalid number")
	}

	for i := start; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, fmt.Errorf("invalid integer")
		}
		result = result*10 + int64(s[i]-'0')
	}

	return result * sign, nil
}

// parseFloat parses a string as a float
func parseFloat(s string) (float64, error) {
	if len(s) == 0 {
		return 0, fmt.Errorf("empty string")
	}

	start := 0
	if s[0] == '-' || s[0] == '+' {
		start = 1
	}

	if start >= len(s) {
		return 0, fmt.Errorf("invalid number")
	}

	var decimal bool
	var hasDigit bool
	for i := start; i < len(s); i++ {
		if s[i] == '.' {
			if decimal {
				return 0, fmt.Errorf("multiple decimal points")
			}
			decimal = true
			continue
		}
		if s[i] < '0' || s[i] > '9' {
			return 0, fmt.Errorf("invalid float")
		}
		hasDigit = true
	}

	if !hasDigit {
		return 0, fmt.Errorf("invalid float")
	}

	return strconv.ParseFloat(s, 64)
}
