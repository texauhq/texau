package prerequisites

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/texauhq/texau-v3-workflows/pkg/formula"
	formulalexer "github.com/texauhq/texau-v3-workflows/pkg/formula/lexer"
	formulaparser "github.com/texauhq/texau-v3-workflows/pkg/formula/parser"
)

// Evaluator handles condition evaluation for RunConditions
// It supports conditions like: "{{email}} != null && {{email}} != ”"
type Evaluator struct {
	workspaceID        string
	suppressionChecker func(ctx context.Context, workspaceID, kind, value string) (bool, error)
	groupRankLookup    func(ctx context.Context, groupColID, groupVal, sortColID, sortVal, order string) (int, error)
}

// NewEvaluator creates a new Evaluator instance
func NewEvaluator() *Evaluator {
	return &Evaluator{}
}

// SetSuppressionChecker configures the callback used when RunConditions references IS_SUPPRESSED.
func (e *Evaluator) SetSuppressionChecker(workspaceID string, fn func(ctx context.Context, workspaceID, kind, value string) (bool, error)) {
	e.workspaceID = workspaceID
	e.suppressionChecker = fn
}

// SetGroupRankLookup configures the callback used when RunConditions references RANK_BY_GROUP.
func (e *Evaluator) SetGroupRankLookup(fn func(ctx context.Context, groupColID, groupVal, sortColID, sortVal, order string) (int, error)) {
	e.groupRankLookup = fn
}

// EvaluateOptions supplies per-call context and dependencies without mutating Evaluator.
type EvaluateOptions struct {
	WorkspaceID        string
	TableInstanceID    string
	RowID              string
	SuppressionChecker func(ctx context.Context, workspaceID, kind, value string) (bool, error)
	GroupRankLookup    func(ctx context.Context, groupColID, groupVal, sortColID, sortVal, order string) (int, error)
}

// EvaluateCondition evaluates a condition string against provided data
// Condition format: "{{columnID}} operator value [&& {{columnID}} operator value]"
// Returns true if condition is met, false otherwise
func (e *Evaluator) EvaluateCondition(condition string, data map[string]any) (bool, error) {
	return e.EvaluateConditionWithContext(condition, &formula.EvalContext{Values: data})
}

// EvaluateConditionWithContext evaluates a RunConditions expression with cell metadata and lookup context.
func (e *Evaluator) EvaluateConditionWithContext(condition string, evalCtx *formula.EvalContext) (bool, error) {
	return e.EvaluateConditionWithContextAndOptions(context.Background(), condition, evalCtx, nil)
}

// EvaluateConditionWithOptions evaluates a condition string using per-call options.
func (e *Evaluator) EvaluateConditionWithOptions(ctx context.Context, condition string, data map[string]any, opts *EvaluateOptions) (bool, error) {
	return e.EvaluateConditionWithContextAndOptions(ctx, condition, &formula.EvalContext{Values: data}, opts)
}

// EvaluateConditionWithContextAndOptions evaluates a RunConditions expression with full cell metadata and per-call suppression/rank options.
func (e *Evaluator) EvaluateConditionWithContextAndOptions(ctx context.Context, condition string, evalCtx *formula.EvalContext, opts *EvaluateOptions) (result bool, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			result = false
			err = fmt.Errorf("condition evaluation panicked (%T)", recovered)
		}
	}()

	if strings.TrimSpace(condition) == "" {
		return true, nil
	}
	if len(condition) > MaxConditionLength {
		return false, fmt.Errorf("condition is longer than %d characters", MaxConditionLength)
	}
	var values map[string]any
	if evalCtx != nil {
		values = evalCtx.Values
	}
	resolved, err := e.resolveFunctionCalls(ctx, condition, values, opts, false)
	if err != nil {
		return false, err
	}
	if strings.EqualFold(strings.TrimSpace(resolved), "true") {
		return true, nil
	}
	if strings.EqualFold(strings.TrimSpace(resolved), "false") {
		return false, nil
	}
	if resolved != condition {
		if ok, handled, litErr := evalResolvedComparison(resolved); handled {
			return ok, litErr
		}
	}
	return formula.EvaluateCondition(resolved, evalCtx)
}

func (e *Evaluator) resolveFunctionCalls(ctx context.Context, condition string, data map[string]any, opts *EvaluateOptions, validateOnly bool) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	wsID := e.workspaceID
	supFn := e.suppressionChecker
	rankFn := e.groupRankLookup
	if opts != nil {
		if opts.WorkspaceID != "" {
			wsID = opts.WorkspaceID
		}
		if opts.SuppressionChecker != nil {
			supFn = opts.SuppressionChecker
		}
		if opts.GroupRankLookup != nil {
			rankFn = opts.GroupRankLookup
		}
	}

	out := condition
	for _, fnName := range []string{"IS_SUPPRESSED", "RANK_BY_GROUP"} {
		for {
			upper := strings.ToUpper(out)
			idx := strings.Index(upper, fnName+"(")
			if idx < 0 {
				break
			}
			argsStart := idx + len(fnName) + 1
			end := findClosingParen(out, argsStart)
			if end < 0 {
				return "", fmt.Errorf("unclosed %s( in condition", fnName)
			}
			rawArgs := splitFunctionArgs(out[argsStart:end])
			var repl string
			if fnName == "IS_SUPPRESSED" {
				if len(rawArgs) < 1 || strings.TrimSpace(rawArgs[0]) == "" {
					return "", fmt.Errorf("IS_SUPPRESSED requires at least 1 argument")
				}
				var sup bool
				if !validateOnly {
					if supFn == nil {
						return "", fmt.Errorf("IS_SUPPRESSED requires suppression checker")
					}
					val := resolveCondArg(rawArgs[0], data)
					kind := "email"
					if len(rawArgs) >= 2 {
						if k := strings.ToLower(strings.TrimSpace(resolveCondArg(rawArgs[1], data))); k != "" {
							kind = k
						}
					}
					var err error
					sup, err = supFn(ctx, wsID, kind, val)
					if err != nil {
						return "", err
					}
				}
				// Handle leading !IS_SUPPRESSED(...), ! IS_SUPPRESSED(...), or !(IS_SUPPRESSED(...))
				replaceStart := idx
				replaceEnd := end + 1
				negated := false
				if before := strings.TrimRight(out[:idx], " \t"); strings.HasSuffix(before, "!") {
					replaceStart = len(before) - 1
					negated = true
				} else if strings.HasSuffix(before, "!(") && replaceEnd < len(out) {
					after := strings.TrimLeft(out[replaceEnd:], " \t")
					if strings.HasPrefix(after, ")") {
						replaceStart = len(before) - 2
						replaceEnd = len(out) - len(after) + 1
						negated = true
					}
				}
				if negated {
					sup = !sup
				}
				repl = strconv.FormatBool(sup)
				out = out[:replaceStart] + repl + out[replaceEnd:]
				continue
			}

			if len(rawArgs) < 2 {
				return "", fmt.Errorf("RANK_BY_GROUP requires at least 2 arguments")
			}
			if validateOnly {
				repl = "1"
			} else {
				if rankFn == nil {
					return "", fmt.Errorf("RANK_BY_GROUP requires group rank lookup")
				}
				groupCol := extractCondColRef(rawArgs[0])
				sortCol := extractCondColRef(rawArgs[1])
				groupVal := resolveCondArg(rawArgs[0], data)
				sortVal := resolveCondArg(rawArgs[1], data)
				order := "asc"
				if len(rawArgs) >= 3 {
					if o := strings.ToLower(strings.TrimSpace(resolveCondArg(rawArgs[2], data))); o == "desc" {
						order = "desc"
					}
				}
				rnk, err := rankFn(ctx, groupCol, groupVal, sortCol, sortVal, order)
				if err != nil {
					return "", err
				}
				repl = strconv.Itoa(rnk)
			}
			out = out[:idx] + repl + out[end+1:]
		}
	}
	return out, nil
}

func findClosingParen(s string, argsStart int) int {
	depth := 1
	var quote byte
	for i := argsStart; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == '\\' && i+1 < len(s) {
				i++
				continue
			}
			if c == quote {
				quote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
			continue
		}
		switch c {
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

func splitFunctionArgs(s string) []string {
	var args []string
	var cur strings.Builder
	var quote byte
	depth := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			cur.WriteByte(c)
			if c == '\\' && i+1 < len(s) {
				i++
				cur.WriteByte(s[i])
				continue
			}
			if c == quote {
				quote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
			cur.WriteByte(c)
			continue
		}
		if c == '(' {
			depth++
		} else if c == ')' && depth > 0 {
			depth--
		} else if c == ',' && depth == 0 {
			args = append(args, strings.TrimSpace(cur.String()))
			cur.Reset()
			continue
		}
		cur.WriteByte(c)
	}
	if cur.Len() > 0 || len(args) > 0 {
		args = append(args, strings.TrimSpace(cur.String()))
	}
	return args
}

func extractCondColRef(arg string) string {
	s := strings.TrimSpace(arg)
	if strings.HasPrefix(s, "{{") && strings.HasSuffix(s, "}}") {
		return strings.TrimSpace(s[2 : len(s)-2])
	}
	return ""
}

func resolveCondArg(arg string, data map[string]any) string {
	s := strings.TrimSpace(arg)
	if col := extractCondColRef(s); col != "" {
		if data != nil {
			if v, ok := data[col]; ok && v != nil {
				return fmt.Sprintf("%v", v)
			}
		}
		return ""
	}
	return strings.Trim(s, `"'`)
}

func evalResolvedComparison(expr string) (bool, bool, error) {
	if strings.Contains(expr, "{{") || strings.Contains(expr, "&&") || strings.Contains(expr, "||") {
		return false, false, nil
	}
	for _, op := range []string{"==", "!=", ">=", "<=", ">", "<"} {
		if idx := strings.Index(expr, op); idx > 0 {
			lhs := strings.TrimSpace(expr[:idx])
			rhs := strings.TrimSpace(expr[idx+len(op):])
			lNum, lErr := strconv.ParseFloat(lhs, 64)
			rNum, rErr := strconv.ParseFloat(rhs, 64)
			if lErr == nil && rErr == nil {
				switch op {
				case "==":
					return lNum == rNum, true, nil
				case "!=":
					return lNum != rNum, true, nil
				case ">":
					return lNum > rNum, true, nil
				case ">=":
					return lNum >= rNum, true, nil
				case "<":
					return lNum < rNum, true, nil
				case "<=":
					return lNum <= rNum, true, nil
				}
			}
			lhs = strings.Trim(lhs, `"'`)
			rhs = strings.Trim(rhs, `"'`)
			switch op {
			case "==":
				return strings.EqualFold(lhs, rhs), true, nil
			case "!=":
				return !strings.EqualFold(lhs, rhs), true, nil
			}
			return false, false, nil
		}
	}
	return false, false, nil
}

// Token types for lexer
type TokenType int

const (
	TokenColumn TokenType = iota
	TokenOperator
	TokenValue
	TokenLogical
	TokenLeftParen
	TokenRightParen
)

// Token represents a lexical token
type Token struct {
	Type     TokenType
	Value    string
	IsNumber bool
}

// Expression represents a parsed expression
type Expression interface {
	Evaluate(data map[string]any) (bool, error)
}

// ColumnExpression represents a column reference like {{email}}
type ColumnExpression struct {
	ColumnID string
}

// ComparisonExpression represents a comparison like {{email}} != null
type ComparisonExpression struct {
	Left     Expression
	Operator string
	Right    Expression
}

// LogicalExpression represents a logical operation like expr1 && expr2
type LogicalExpression struct {
	Left     Expression
	Operator string // "&&" or "||"
	Right    Expression
}

// LiteralExpression represents a literal value like null, ”, "value"
type LiteralExpression struct {
	Value any
}

// Evaluate evaluates a column expression
func (e *ColumnExpression) Evaluate(data map[string]any) (bool, error) {
	// This shouldn't be called directly, only as part of comparison
	return false, fmt.Errorf("column expression cannot be evaluated alone")
}

// Evaluate evaluates a comparison expression
func (e *ComparisonExpression) Evaluate(data map[string]any) (bool, error) {
	// Get left value
	leftVal, err := e.getExpressionValue(e.Left, data)
	if err != nil {
		return false, err
	}

	// Get right value
	rightVal, err := e.getExpressionValue(e.Right, data)
	if err != nil {
		return false, err
	}

	// Perform comparison
	switch e.Operator {
	case "!=":
		return !e.isEqual(leftVal, rightVal), nil
	case "==":
		return e.isEqual(leftVal, rightVal), nil
	case ">":
		return e.isGreater(leftVal, rightVal)
	case "<":
		return e.isLess(leftVal, rightVal)
	case ">=":
		return e.isGreaterOrEqual(leftVal, rightVal)
	case "<=":
		return e.isLessOrEqual(leftVal, rightVal)
	default:
		return false, fmt.Errorf("unsupported operator: %s", e.Operator)
	}
}

// getExpressionValue extracts the actual value from an expression
func (e *ComparisonExpression) getExpressionValue(expr Expression, data map[string]any) (any, error) {
	switch v := expr.(type) {
	case *ColumnExpression:
		// Get value from data map
		val, exists := data[v.ColumnID]
		if !exists {
			return nil, nil // Column doesn't exist, treat as null
		}
		return val, nil
	case *LiteralExpression:
		return v.Value, nil
	default:
		return nil, fmt.Errorf("unsupported expression type in comparison")
	}
}

// isEqual checks if two values are equal
func (e *ComparisonExpression) isEqual(left, right any) bool {
	// Handle null comparisons
	if left == nil && right == nil {
		return true
	}
	if left == nil || right == nil {
		return false
	}

	// Handle string comparisons
	leftStr, leftIsStr := left.(string)
	rightStr, rightIsStr := right.(string)
	if leftIsStr && rightIsStr {
		return leftStr == rightStr
	}

	// Handle numeric comparisons
	leftNum, leftIsNum := toFloat64(left)
	rightNum, rightIsNum := toFloat64(right)
	if leftIsNum && rightIsNum {
		return leftNum == rightNum
	}

	// Handle boolean comparisons
	leftBool, leftIsBool := left.(bool)
	rightBool, rightIsBool := right.(bool)
	if leftIsBool && rightIsBool {
		return leftBool == rightBool
	}

	// Default: compare as strings
	return fmt.Sprint(left) == fmt.Sprint(right)
}

// isGreater checks if left > right
func (e *ComparisonExpression) isGreater(left, right any) (bool, error) {
	leftNum, leftOk := toFloat64(left)
	rightNum, rightOk := toFloat64(right)
	if !leftOk || !rightOk {
		return false, fmt.Errorf("cannot compare non-numeric values with >")
	}
	return leftNum > rightNum, nil
}

// isLess checks if left < right
func (e *ComparisonExpression) isLess(left, right any) (bool, error) {
	leftNum, leftOk := toFloat64(left)
	rightNum, rightOk := toFloat64(right)
	if !leftOk || !rightOk {
		return false, fmt.Errorf("cannot compare non-numeric values with <")
	}
	return leftNum < rightNum, nil
}

// isGreaterOrEqual checks if left >= right
func (e *ComparisonExpression) isGreaterOrEqual(left, right any) (bool, error) {
	leftNum, leftOk := toFloat64(left)
	rightNum, rightOk := toFloat64(right)
	if !leftOk || !rightOk {
		return false, fmt.Errorf("cannot compare non-numeric values with >=")
	}
	return leftNum >= rightNum, nil
}

// isLessOrEqual checks if left <= right
func (e *ComparisonExpression) isLessOrEqual(left, right any) (bool, error) {
	leftNum, leftOk := toFloat64(left)
	rightNum, rightOk := toFloat64(right)
	if !leftOk || !rightOk {
		return false, fmt.Errorf("cannot compare non-numeric values with <=")
	}
	return leftNum <= rightNum, nil
}

// toFloat64 converts various numeric types to float64
func toFloat64(val any) (float64, bool) {
	switch v := val.(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int:
		return float64(v), true
	case int32:
		return float64(v), true
	case int64:
		return float64(v), true
	default:
		return 0, false
	}
}

// Evaluate evaluates a logical expression
func (e *LogicalExpression) Evaluate(data map[string]any) (bool, error) {
	leftResult, err := e.Left.Evaluate(data)
	if err != nil {
		return false, err
	}

	// Short-circuit evaluation
	if e.Operator == "&&" && !leftResult {
		return false, nil
	}
	if e.Operator == "||" && leftResult {
		return true, nil
	}

	rightResult, err := e.Right.Evaluate(data)
	if err != nil {
		return false, err
	}

	switch e.Operator {
	case "&&":
		return leftResult && rightResult, nil
	case "||":
		return leftResult || rightResult, nil
	default:
		return false, fmt.Errorf("unsupported logical operator: %s", e.Operator)
	}
}

// Evaluate evaluates a literal expression
func (e *LiteralExpression) Evaluate(data map[string]any) (bool, error) {
	if b, ok := e.Value.(bool); ok {
		return b, nil
	}
	// Non-boolean literals shouldn't be called directly, only as part of comparison
	return false, fmt.Errorf("literal expression cannot be evaluated alone")
}

// MaxConditionLength bounds a run condition so tokenizing and parsing stay cheap and shallow.
const MaxConditionLength = 4096

// ValidateCondition validates a condition string without evaluating it
func (e *Evaluator) ValidateCondition(condition string) error {
	if strings.TrimSpace(condition) == "" {
		return nil
	}
	if len(condition) > MaxConditionLength {
		return fmt.Errorf("condition is longer than %d characters", MaxConditionLength)
	}

	resolved, err := e.resolveFunctionCalls(context.Background(), condition, nil, nil, true)
	if err != nil {
		return fmt.Errorf("invalid condition syntax: %w", err)
	}

	l := formulalexer.New(resolved)
	p := formulaparser.New(l)
	p.ParseProgram()
	if errs := p.Errors(); len(errs) > 0 {
		return fmt.Errorf("invalid condition syntax: %s", strings.Join(errs, "; "))
	}

	return nil
}
