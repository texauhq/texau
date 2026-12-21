package formula

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/texauhq/texau-v3-workflows/pkg/formula/lexer"
	"github.com/texauhq/texau-v3-workflows/pkg/formula/parser"
	"github.com/texauhq/texau-v3-workflows/pkg/formula/validator"
)

const maxEvalDepth = 256

// MaxFormulaStringBytes caps string growth during formula evaluation (1 MiB) to prevent memory exhaustion.
const MaxFormulaStringBytes = 1 << 20

// CellMeta holds cell-level execution metadata exposed via STATUS(), ERROR(), and PROVIDER().
type CellMeta struct {
	Status   string
	Error    string
	Provider string
}

// EvalContext provides column values, cell metadata, and optional lookup callbacks.
type EvalContext struct {
	Values         map[string]any
	CellMeta       map[string]CellMeta
	RowID          string
	LookupFunc     func(name string, args []any) (any, error)
	MaxStringBytes int
	// ColumnNames maps column ID -> display name, used only to word error messages.
	ColumnNames map[string]string
}

func (ctx *EvalContext) maxStringBytes() int {
	if ctx != nil && ctx.MaxStringBytes > 0 {
		return ctx.MaxStringBytes
	}
	return MaxFormulaStringBytes
}

var (
	simplePropRe         = regexp.MustCompile(`^\{\{([^}]+)\}\}(?:\.([a-zA-Z_][a-zA-Z0-9_.]*))?$`)
	placeholderRe        = regexp.MustCompile(`\{\{([^}]+)\}\}`)
	unaryMinusRefRe      = regexp.MustCompile(`^-\s*\{\{[^}]+\}\}$`)
	templateWithDotRefRe = regexp.MustCompile(`\{\{([^}]+)\}\}(?:\.([a-zA-Z_][a-zA-Z0-9_.]*))?`)
)

// IsStringTemplate reports whether formula is a literal string template containing {{...}}
// rather than an expression or function call.
func IsStringTemplate(formula string) bool {
	trimmed := strings.TrimSpace(formula)
	if !strings.Contains(trimmed, "{{") {
		return false
	}

	if openParen := strings.Index(trimmed, "("); openParen > 0 {
		rawPrefix := trimmed[:openParen]
		funcName := strings.TrimSpace(rawPrefix)
		if funcName != "" && isIdentifierName(funcName) {
			hasSpaceBeforeParen := len(rawPrefix) != len(funcName)
			if validator.IsFunctionAllowed(strings.ToUpper(funcName)) || (!hasSpaceBeforeParen && strings.HasSuffix(trimmed, ")")) {
				return false
			}
		}
	}

	// Comparison and logical operators outside {{...}} always indicate an expression.
	alwaysExprOps := []string{"==", "!=", "<=", ">=", "<", ">", "&&", "||", "="}
	for _, op := range alwaysExprOps {
		if hasTokenOutsidePlaceholders(trimmed, op, false) {
			return false
		}
	}
	for _, kw := range []string{" AND ", " OR ", " and ", " or "} {
		if hasTokenOutsidePlaceholders(trimmed, kw, true) {
			return false
		}
	}

	if hasArithmeticOutsidePlaceholders(trimmed) {
		return false
	}

	// "-{{col}}" is numeric negation, not the text "-" followed by the cell value.
	if unaryMinusRefRe.MatchString(trimmed) {
		return false
	}

	return true
}

func isIdentifierName(s string) bool {
	for _, ch := range s {
		if (ch < 'A' || ch > 'Z') && (ch < 'a' || ch > 'z') && (ch < '0' || ch > '9') && ch != '_' {
			return false
		}
	}
	return true
}

func hasTokenOutsidePlaceholders(s, op string, caseInsensitive bool) bool {
	inPlaceholder := false
	depth := 0
	for i := 0; i < len(s); i++ {
		if i+1 < len(s) && s[i] == '{' && s[i+1] == '{' {
			inPlaceholder = true
			depth++
			i++
			continue
		}
		if i+1 < len(s) && s[i] == '}' && s[i+1] == '}' && depth > 0 {
			depth--
			if depth == 0 {
				inPlaceholder = false
			}
			i++
			continue
		}
		if !inPlaceholder && i+len(op) <= len(s) {
			sub := s[i : i+len(op)]
			if (caseInsensitive && strings.EqualFold(sub, op)) || (!caseInsensitive && sub == op) {
				return true
			}
		}
	}
	return false
}

func hasArithmeticOutsidePlaceholders(s string) bool {
	ops := map[byte]bool{'+': true, '-': true, '*': true, '/': true, '%': true, '^': true, '&': true}
	inPlaceholder := false
	depth := 0
	for i := 0; i < len(s); i++ {
		if i+1 < len(s) && s[i] == '{' && s[i+1] == '{' {
			inPlaceholder = true
			depth++
			i++
			continue
		}
		if i+1 < len(s) && s[i] == '}' && s[i+1] == '}' && depth > 0 {
			depth--
			if depth == 0 {
				inPlaceholder = false
			}
			i++
			continue
		}
		if !inPlaceholder && ops[s[i]] {
			left := strings.TrimSpace(s[:i])
			right := strings.TrimSpace(s[i+1:])
			leftExpr := isExprLeft(left) ||
				(s[i] == '&' && (strings.HasSuffix(left, "\"") || strings.HasSuffix(left, "'")))
			rightExpr := isExprRight(right) ||
				(s[i] == '&' && (strings.HasPrefix(right, "\"") || strings.HasPrefix(right, "'")))
			if leftExpr && (rightExpr || (right == "" && (s[i] == '*' || s[i] == '/'))) {
				return true
			}
		}
	}
	return false
}

func endsWithDigit(s string) bool {
	return len(s) > 0 && s[len(s)-1] >= '0' && s[len(s)-1] <= '9'
}

func startsWithDigit(s string) bool {
	return len(s) > 0 && s[0] >= '0' && s[0] <= '9'
}

func isExprLeft(s string) bool {
	if strings.HasSuffix(s, "}}") || endsWithDigit(s) || strings.Contains(s, "}}.") {
		return true
	}
	if strings.HasSuffix(s, ")") {
		if open := strings.LastIndexByte(s, '('); open >= 0 {
			inner := strings.TrimSpace(s[open+1 : len(s)-1])
			return strings.Contains(inner, "{{") || endsWithDigit(inner) || startsWithDigit(inner)
		}
	}
	return false
}

func isExprRight(s string) bool {
	for strings.HasPrefix(s, "(") || strings.HasPrefix(s, "-") {
		s = strings.TrimSpace(s[1:])
	}
	return strings.HasPrefix(s, "{{") || startsWithDigit(s)
}

// Evaluate parses and evaluates a formula expression or template against ctx.
func Evaluate(formula string, ctx *EvalContext) (any, error) {
	if formula == "" {
		return "", nil
	}
	if ctx == nil {
		ctx = &EvalContext{}
	}

	if m := simplePropRe.FindStringSubmatch(strings.TrimSpace(formula)); len(m) >= 2 {
		colKey := strings.TrimSpace(m[1])
		val := ctx.Values[colKey]
		if len(m) > 2 && m[2] != "" {
			return navigateProperty(val, m[2]), nil
		}
		return val, nil
	}

	if IsStringTemplate(formula) {
		return interpolateTemplate(formula, ctx)
	}

	l := lexer.New(formula)
	p := parser.New(l)
	prog := p.ParseProgram()
	if errs := p.Errors(); len(errs) > 0 {
		return nil, fmt.Errorf("parse error: %s", strings.Join(errs, "; "))
	}
	if len(prog.Expressions) == 0 {
		return "", nil
	}
	res, err := evalNode(prog.Expressions[0], ctx, 0)
	if err != nil && unaryMinusRefRe.MatchString(strings.TrimSpace(formula)) {
		// "- {{name}}" on a text cell keeps its old meaning: the text "- " plus the value.
		return interpolateTemplate(formula, ctx)
	}
	return res, err
}

// EvaluateCondition evaluates a RunConditions expression to a boolean.
func EvaluateCondition(condition string, ctx *EvalContext) (bool, error) {
	if strings.TrimSpace(condition) == "" {
		return true, nil
	}
	if ctx == nil {
		ctx = &EvalContext{}
	}
	l := lexer.New(condition)
	p := parser.New(l)
	prog := p.ParseProgram()
	if errs := p.Errors(); len(errs) > 0 {
		return false, fmt.Errorf("failed to parse condition: %s", strings.Join(errs, "; "))
	}
	if len(prog.Expressions) == 0 {
		return true, nil
	}
	val, err := evalNode(prog.Expressions[0], ctx, 0)
	if err != nil {
		return false, fmt.Errorf("failed to evaluate condition: %w", err)
	}
	return ToBool(val), nil
}

func interpolateTemplate(tmpl string, ctx *EvalContext) (string, error) {
	maxBytes := ctx.maxStringBytes()
	matches := templateWithDotRefRe.FindAllStringSubmatchIndex(tmpl, -1)
	if len(matches) == 0 {
		if len(tmpl) > maxBytes {
			return "", fmt.Errorf("template string exceeds maximum allowed size (%d bytes)", maxBytes)
		}
		return tmpl, nil
	}

	var b strings.Builder
	totalLen := 0
	lastIdx := 0

	appendChecked := func(part string) error {
		if len(part) > maxBytes-totalLen {
			return fmt.Errorf("template result exceeds maximum allowed size (%d bytes)", maxBytes)
		}
		totalLen += len(part)
		b.WriteString(part)
		return nil
	}

	for _, loc := range matches {
		if err := appendChecked(tmpl[lastIdx:loc[0]]); err != nil {
			return "", err
		}
		inner := strings.TrimSpace(tmpl[loc[2]:loc[3]])
		prop := ""
		if loc[4] >= 0 && loc[5] >= 0 {
			prop = tmpl[loc[4]:loc[5]]
		}
		var rep string
		if prop != "" {
			rep = ToString(navigateProperty(ctx.Values[inner], prop))
		} else if dot := strings.IndexByte(inner, '.'); dot > 0 {
			col := strings.TrimSpace(inner[:dot])
			p := strings.TrimSpace(inner[dot+1:])
			rep = ToString(navigateProperty(ctx.Values[col], p))
		} else {
			rep = ToString(ctx.Values[inner])
		}
		if err := appendChecked(rep); err != nil {
			return "", err
		}
		lastIdx = loc[1]
	}
	if err := appendChecked(tmpl[lastIdx:]); err != nil {
		return "", err
	}
	return b.String(), nil
}

func navigateProperty(val any, path string) any {
	if val == nil || path == "" {
		return val
	}
	cur := val
	if s, ok := cur.(string); ok {
		var parsed any
		if err := json.Unmarshal([]byte(s), &parsed); err != nil {
			return nil
		}
		cur = parsed
	}
	for _, seg := range strings.Split(path, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = m[seg]
	}
	return cur
}

func evalNode(node parser.Expression, ctx *EvalContext, depth int) (any, error) {
	if depth > maxEvalDepth {
		return nil, fmt.Errorf("formula exceeds maximum evaluation depth")
	}
	switch n := node.(type) {
	case *parser.IntegerLiteral:
		return float64(n.Value), nil
	case *parser.FloatLiteral:
		return n.Value, nil
	case *parser.StringLiteral:
		if strings.Contains(n.Value, "{{") {
			return interpolateTemplate(n.Value, ctx)
		}
		return n.Value, nil
	case *parser.BooleanLiteral:
		return n.Value, nil
	case *parser.NullLiteral:
		return nil, nil
	case *parser.Identifier:
		if n.IsColumnReference {
			key := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(n.Value, "{{"), "}}"))
			return ctx.Values[key], nil
		}
		if v, ok := ctx.Values[n.Value]; ok {
			return v, nil
		}
		return n.Value, nil
	case *parser.DotExpression:
		left, err := evalNode(n.Left, ctx, depth+1)
		if err != nil {
			return nil, err
		}
		propName := ""
		if propIdent, ok := n.Property.(*parser.Identifier); ok {
			propName = propIdent.Value
		} else {
			propName = n.Property.String()
		}
		return navigateProperty(left, propName), nil
	case *parser.PrefixExpression:
		right, err := evalNode(n.Right, ctx, depth+1)
		if err != nil {
			return nil, err
		}
		switch n.Operator {
		case "!":
			return !ToBool(right), nil
		case "-":
			if isBlank(right) {
				return nil, nil // empty in, empty out
			}
			num, ok := ToFloat64(right)
			if !ok {
				return nil, numericOperandError("unary '-'", n.Right, right, ctx)
			}
			return -num, nil
		default:
			return nil, fmt.Errorf("unsupported prefix operator: %s", n.Operator)
		}
	case *parser.InfixExpression:
		return evalInfix(n, ctx, depth+1)
	case *parser.IfExpression:
		cond, err := evalNode(n.Condition, ctx, depth+1)
		if err != nil {
			return nil, err
		}
		if ToBool(cond) {
			return evalNode(n.Consequence, ctx, depth+1)
		}
		if n.Alternative != nil {
			return evalNode(n.Alternative, ctx, depth+1)
		}
		return nil, nil
	case *parser.CallExpression:
		return evalCall(n, ctx, depth+1)
	default:
		return nil, fmt.Errorf("unsupported AST node %T", node)
	}
}

func evalInfix(n *parser.InfixExpression, ctx *EvalContext, depth int) (any, error) {
	op := strings.ToUpper(n.Operator)
	left, err := evalNode(n.Left, ctx, depth)
	if err != nil {
		return nil, err
	}
	if op == "&&" || op == "AND" {
		if !ToBool(left) {
			return false, nil
		}
		right, err := evalNode(n.Right, ctx, depth)
		if err != nil {
			return nil, err
		}
		return ToBool(right), nil
	}
	if op == "||" || op == "OR" {
		if ToBool(left) {
			return true, nil
		}
		right, err := evalNode(n.Right, ctx, depth)
		if err != nil {
			return nil, err
		}
		return ToBool(right), nil
	}

	right, err := evalNode(n.Right, ctx, depth)
	if err != nil {
		return nil, err
	}

	switch op {
	case "&":
		ls := ToString(left)
		rs := ToString(right)
		maxBytes := ctx.maxStringBytes()
		if len(ls) > maxBytes || len(rs) > maxBytes-len(ls) {
			return nil, fmt.Errorf("string concatenation exceeds maximum allowed size (%d bytes)", maxBytes)
		}
		return ls + rs, nil
	case "==", "=":
		return valuesEqual(left, right), nil
	case "!=":
		return !valuesEqual(left, right), nil
	case ">", "<", ">=", "<=":
		ln, lok := ToFloat64(left)
		rn, rok := ToFloat64(right)
		if !lok || !rok {
			ls, lsok := left.(string)
			rs, rsok := right.(string)
			if lsok && rsok {
				switch n.Operator {
				case ">":
					return ls > rs, nil
				case "<":
					return ls < rs, nil
				case ">=":
					return ls >= rs, nil
				case "<=":
					return ls <= rs, nil
				}
			}
			return false, nil
		}
		switch n.Operator {
		case ">":
			return ln > rn, nil
		case "<":
			return ln < rn, nil
		case ">=":
			return ln >= rn, nil
		case "<=":
			return ln <= rn, nil
		}
	case "+", "-", "*", "/", "%", "^":
		ln, lok := ToFloat64(left)
		rn, rok := ToFloat64(right)
		if !lok {
			return nil, numericOperandError("operator "+n.Operator, n.Left, left, ctx)
		}
		if !rok {
			return nil, numericOperandError("operator "+n.Operator, n.Right, right, ctx)
		}
		switch n.Operator {
		case "+":
			return ln + rn, nil
		case "-":
			return ln - rn, nil
		case "*":
			return ln * rn, nil
		case "/":
			if rn == 0 {
				return nil, fmt.Errorf("division by zero")
			}
			return ln / rn, nil
		case "%":
			if rn == 0 {
				return nil, fmt.Errorf("modulo by zero")
			}
			return math.Mod(ln, rn), nil
		case "^":
			return math.Pow(ln, rn), nil
		}
	}
	return nil, fmt.Errorf("unsupported operator: %s", n.Operator)
}

// numericOperandError words a non-numeric operand failure, naming the column
// (by display name when known) instead of a generic message.
func numericOperandError(what string, node parser.Expression, val any, ctx *EvalContext) error {
	if id, ok := node.(*parser.Identifier); ok && id.IsColumnReference {
		key := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(id.Value, "{{"), "}}"))
		name := key
		if n, ok := ctx.ColumnNames[key]; ok && n != "" {
			name = n
		}
		if isBlank(val) {
			return fmt.Errorf("column '%s' is empty; %s requires a number", name, what)
		}
		return fmt.Errorf("column '%s' is not a number (got %q); %s requires a number", name, clipForError(ToString(val)), what)
	}
	return fmt.Errorf("%s requires numeric operands", what)
}

// clipForError shortens a cell value quoted in an error: the message is stored on
// every failed row and logged, and a cell can hold a whole provider reply.
func clipForError(s string) string {
	const maxRunes = 60
	n := 0
	for i := range s {
		if n == maxRunes {
			return s[:i] + "..."
		}
		n++
	}
	return s
}

func evalCall(n *parser.CallExpression, ctx *EvalContext, depth int) (any, error) {
	funcIdent, ok := n.Function.(*parser.Identifier)
	if !ok {
		return nil, fmt.Errorf("invalid function call")
	}
	name := strings.ToUpper(funcIdent.Value)

	// Lazy / metadata-aware built-ins first.
	switch name {
	case "IF":
		if len(n.Arguments) != 3 {
			return nil, fmt.Errorf("IF requires 3 arguments")
		}
		cond, err := evalNode(n.Arguments[0], ctx, depth)
		if err != nil {
			return nil, err
		}
		if ToBool(cond) {
			return evalNode(n.Arguments[1], ctx, depth)
		}
		return evalNode(n.Arguments[2], ctx, depth)
	case "AND":
		if len(n.Arguments) < 1 {
			return nil, fmt.Errorf("AND requires at least 1 argument")
		}
		for _, arg := range n.Arguments {
			v, err := evalNode(arg, ctx, depth)
			if err != nil {
				return nil, err
			}
			if !ToBool(v) {
				return false, nil
			}
		}
		return true, nil
	case "OR":
		if len(n.Arguments) < 1 {
			return nil, fmt.Errorf("OR requires at least 1 argument")
		}
		for _, arg := range n.Arguments {
			v, err := evalNode(arg, ctx, depth)
			if err != nil {
				return nil, err
			}
			if ToBool(v) {
				return true, nil
			}
		}
		return false, nil
	case "NOT":
		if len(n.Arguments) != 1 {
			return nil, fmt.Errorf("NOT requires 1 argument")
		}
		v, err := evalNode(n.Arguments[0], ctx, depth)
		if err != nil {
			return nil, err
		}
		return !ToBool(v), nil
	case "COALESCE":
		if len(n.Arguments) == 0 {
			return nil, fmt.Errorf("COALESCE requires at least 1 argument")
		}
		for _, arg := range n.Arguments {
			v, err := evalNode(arg, ctx, depth)
			if err != nil {
				return nil, err
			}
			if !isNullValue(v) {
				return v, nil
			}
		}
		return nil, nil
	case "STATUS", "ERROR", "PROVIDER":
		if len(n.Arguments) != 1 {
			return nil, fmt.Errorf("%s requires 1 argument", name)
		}
		colKey := extractColumnKey(n.Arguments[0], ctx, depth)
		meta := ctx.CellMeta[colKey]
		switch name {
		case "STATUS":
			return meta.Status, nil
		case "ERROR":
			return meta.Error, nil
		case "PROVIDER":
			return meta.Provider, nil
		}
	}

	// Eagerly evaluate arguments for standard functions.
	args := make([]any, len(n.Arguments))
	for i, arg := range n.Arguments {
		v, err := evalNode(arg, ctx, depth)
		if err != nil {
			return nil, err
		}
		args[i] = v
	}

	if res, handled, err := evalGTMStdlib(name, args); handled {
		return res, err
	}

	switch name {
	case "CONCAT", "CONCATENATE":
		maxBytes := ctx.maxStringBytes()
		parts := make([]string, len(args))
		totalLen := 0
		for i, a := range args {
			s := ToString(a)
			if len(s) > maxBytes-totalLen {
				return nil, fmt.Errorf("%s result exceeds maximum allowed size (%d bytes)", name, maxBytes)
			}
			totalLen += len(s)
			parts[i] = s
		}
		var b strings.Builder
		b.Grow(totalLen)
		for _, s := range parts {
			b.WriteString(s)
		}
		return b.String(), nil
	case "LEN", "LENGTH":
		if len(args) != 1 {
			return nil, fmt.Errorf("%s requires 1 argument", name)
		}
		return float64(len([]rune(ToString(args[0])))), nil
	case "UPPER":
		if len(args) != 1 {
			return nil, fmt.Errorf("UPPER requires 1 argument")
		}
		return strings.ToUpper(ToString(args[0])), nil
	case "LOWER":
		if len(args) != 1 {
			return nil, fmt.Errorf("LOWER requires 1 argument")
		}
		return strings.ToLower(ToString(args[0])), nil
	case "TRIM":
		if len(args) != 1 {
			return nil, fmt.Errorf("TRIM requires 1 argument")
		}
		return strings.TrimSpace(ToString(args[0])), nil
	case "INCLUDES", "CONTAINS":
		if len(args) != 2 {
			return nil, fmt.Errorf("%s requires 2 arguments", name)
		}
		return strings.Contains(ToString(args[0]), ToString(args[1])), nil
	case "REPLACE":
		if len(args) != 3 {
			return nil, fmt.Errorf("REPLACE requires 3 arguments")
		}
		s, oldStr, newStr := ToString(args[0]), ToString(args[1]), ToString(args[2])
		if len(newStr) > len(oldStr) {
			maxBytes := ctx.maxStringBytes()
			if len(s) > maxBytes {
				return nil, fmt.Errorf("REPLACE result exceeds maximum allowed size (%d bytes)", maxBytes)
			}
			var count int
			if oldStr == "" {
				count = utf8.RuneCountInString(s) + 1
			} else {
				count = strings.Count(s, oldStr)
			}
			delta := len(newStr) - len(oldStr)
			if count > (maxBytes-len(s))/delta {
				return nil, fmt.Errorf("REPLACE result exceeds maximum allowed size (%d bytes)", maxBytes)
			}
		}
		return strings.ReplaceAll(s, oldStr, newStr), nil
	case "SPLIT":
		if len(args) != 3 {
			return nil, fmt.Errorf("SPLIT requires 3 arguments")
		}
		idxF, ok := ToFloat64(args[2])
		if !ok {
			return nil, fmt.Errorf("SPLIT index must be a number")
		}
		parts := strings.Split(ToString(args[0]), ToString(args[1]))
		idx := int(idxF)
		if idx < 0 || idx >= len(parts) {
			return "", nil
		}
		return parts[idx], nil
	case "SUBSTRING":
		if len(args) != 3 {
			return nil, fmt.Errorf("SUBSTRING requires 3 arguments")
		}
		runes := []rune(ToString(args[0]))
		startF, ok1 := ToFloat64(args[1])
		lengthF, ok2 := ToFloat64(args[2])
		if !ok1 || !ok2 {
			return nil, fmt.Errorf("SUBSTRING start and length must be numbers")
		}
		if math.IsNaN(startF) || math.IsNaN(lengthF) || lengthF <= 0 || startF >= float64(len(runes)) {
			return "", nil
		}
		start := 0
		if startF > 0 {
			start = int(startF)
		}
		if start < 0 || start >= len(runes) {
			return "", nil
		}
		remaining := len(runes) - start
		var length int
		if lengthF >= float64(remaining) {
			length = remaining
		} else {
			length = int(lengthF)
		}
		if length <= 0 {
			return "", nil
		}
		if length > len(runes)-start {
			length = len(runes) - start
		}
		return string(runes[start : start+length]), nil
	case "AFTER":
		if len(args) != 2 {
			return nil, fmt.Errorf("AFTER requires 2 arguments")
		}
		s, delim := ToString(args[0]), ToString(args[1])
		if idx := strings.Index(s, delim); idx >= 0 {
			return s[idx+len(delim):], nil
		}
		return "", nil
	case "ABS":
		if len(args) != 1 {
			return nil, fmt.Errorf("ABS requires 1 argument")
		}
		v, ok := ToFloat64(args[0])
		if !ok {
			return nil, fmt.Errorf("ABS requires numeric argument")
		}
		return math.Abs(v), nil
	case "MIN":
		if len(args) < 1 {
			return nil, fmt.Errorf("MIN requires at least 1 argument")
		}
		minVal, ok := ToFloat64(args[0])
		if !ok {
			return nil, fmt.Errorf("MIN requires numeric arguments")
		}
		for _, a := range args[1:] {
			v, ok := ToFloat64(a)
			if !ok {
				return nil, fmt.Errorf("MIN requires numeric arguments")
			}
			if v < minVal {
				minVal = v
			}
		}
		return minVal, nil
	case "MAX":
		if len(args) < 1 {
			return nil, fmt.Errorf("MAX requires at least 1 argument")
		}
		maxVal, ok := ToFloat64(args[0])
		if !ok {
			return nil, fmt.Errorf("MAX requires numeric arguments")
		}
		for _, a := range args[1:] {
			v, ok := ToFloat64(a)
			if !ok {
				return nil, fmt.Errorf("MAX requires numeric arguments")
			}
			if v > maxVal {
				maxVal = v
			}
		}
		return maxVal, nil
	case "ROUND":
		if len(args) < 1 || len(args) > 2 {
			return nil, fmt.Errorf("ROUND requires 1 or 2 arguments")
		}
		v, ok := ToFloat64(args[0])
		if !ok {
			return nil, fmt.Errorf("ROUND requires numeric argument")
		}
		places := 0
		if len(args) == 2 {
			p, ok := ToFloat64(args[1])
			if !ok {
				return nil, fmt.Errorf("ROUND places must be numeric")
			}
			places = int(p)
			if places < 0 {
				return nil, fmt.Errorf("ROUND decimal places must be non-negative")
			}
		}
		pow := math.Pow(10, float64(places))
		return math.Round(v*pow) / pow, nil
	case "FLOOR":
		if len(args) != 1 {
			return nil, fmt.Errorf("FLOOR requires 1 argument")
		}
		v, ok := ToFloat64(args[0])
		if !ok {
			return nil, fmt.Errorf("FLOOR requires numeric argument")
		}
		return math.Floor(v), nil
	case "CEIL":
		if len(args) != 1 {
			return nil, fmt.Errorf("CEIL requires 1 argument")
		}
		v, ok := ToFloat64(args[0])
		if !ok {
			return nil, fmt.Errorf("CEIL requires numeric argument")
		}
		return math.Ceil(v), nil
	case "ROW_ID":
		return ctx.RowID, nil
	case "LOOKUP", "LOOKUP_COUNT", "LOOKUP_ROW_ID", "IS_SUPPRESSED", "RANK_BY_GROUP":
		if ctx.LookupFunc != nil {
			return ctx.LookupFunc(name, args)
		}
		return nil, fmt.Errorf("%s requires lookup context", name)
	default:
		return nil, fmt.Errorf("unknown function: %s", name)
	}
}

func extractColumnKey(expr parser.Expression, ctx *EvalContext, depth int) string {
	switch e := expr.(type) {
	case *parser.Identifier:
		if e.IsColumnReference {
			return strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(e.Value, "{{"), "}}"))
		}
		return e.Value
	case *parser.StringLiteral:
		return e.Value
	default:
		v, _ := evalNode(expr, ctx, depth)
		return ToString(v)
	}
}

func isNullValue(v any) bool {
	if v == nil {
		return true
	}
	if s, ok := v.(string); ok {
		return s == "" || s == "null"
	}
	return false
}

// isBlank is isNullValue plus a string of only whitespace, which ToFloat64 also reads as no number.
func isBlank(v any) bool {
	s, ok := v.(string)
	return isNullValue(v) || (ok && strings.TrimSpace(s) == "")
}

func valuesEqual(left, right any) bool {
	if left == nil && right == nil {
		return true
	}
	if left == nil || right == nil {
		return false
	}
	if ls, lok := left.(string); lok {
		if rs, rok := right.(string); rok {
			return ls == rs
		}
	}
	if ln, lok := ToFloat64(left); lok {
		if rn, rok := ToFloat64(right); rok {
			return ln == rn
		}
	}
	if lb, lok := left.(bool); lok {
		if rb, rok := right.(bool); rok {
			return lb == rb
		}
	}
	return fmt.Sprint(left) == fmt.Sprint(right)
}

// ToBool coerces a value to a boolean.
func ToBool(v any) bool {
	if v == nil {
		return false
	}
	switch x := v.(type) {
	case bool:
		return x
	case string:
		s := strings.TrimSpace(strings.ToLower(x))
		return s != "" && s != "false" && s != "0" && s != "null"
	case float64:
		return x != 0
	case float32:
		return x != 0
	case int:
		return x != 0
	case int64:
		return x != 0
	default:
		return true
	}
}

// ToFloat64 converts numeric or numeric-string values to float64.
func ToFloat64(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int32:
		return float64(x), true
	case int64:
		return float64(x), true
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return 0, false
		}
		// Support currency-formatted strings like "$1,200.50", "-$1,200.50", "$-1,200.50", "$ 79.99"
		cleaned := s
		neg := false
		if strings.HasPrefix(cleaned, "-") {
			neg = true
			cleaned = strings.TrimSpace(cleaned[1:])
		}
		if strings.HasPrefix(cleaned, "$") {
			cleaned = strings.TrimSpace(cleaned[1:])
		}
		if strings.HasPrefix(cleaned, "-") && !neg {
			neg = true
			cleaned = strings.TrimSpace(cleaned[1:])
		}
		cleaned = strings.ReplaceAll(cleaned, ",", "")
		if neg {
			cleaned = "-" + cleaned
		}
		f, err := strconv.ParseFloat(cleaned, 64)
		return f, err == nil
	default:
		return 0, false
	}
}

// ToString converts a value to its string representation (nil -> "").
func ToString(v any) string {
	if v == nil {
		return ""
	}
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	default:
		return fmt.Sprint(x)
	}
}
