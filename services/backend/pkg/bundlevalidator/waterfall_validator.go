package bundlevalidator

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

const (
	// MaxWaterfallActions is the maximum number of provider actions allowed in a waterfall sequence.
	MaxWaterfallActions = 15

	maxConditionLength = 512
	maxConditionDepth  = 5
)

var safeColumnIdentRegex = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{0,63}$`)

var forbiddenConditionIdents = map[string]bool{
	"select":      true,
	"drop":        true,
	"delete":      true,
	"insert":      true,
	"update":      true,
	"alter":       true,
	"create":      true,
	"truncate":    true,
	"union":       true,
	"exec":        true,
	"execute":     true,
	"eval":        true,
	"function":    true,
	"require":     true,
	"import":      true,
	"process":     true,
	"global":      true,
	"window":      true,
	"document":    true,
	"__proto__":   true,
	"constructor": true,
	"prototype":   true,
}

var validConditionOperators = map[string]bool{
	"==":           true,
	"=":            true,
	"!=":           true,
	"<>":           true,
	">":            true,
	">=":           true,
	"<":            true,
	"<=":           true,
	"equals":       true,
	"not_equals":   true,
	"eq":           true,
	"neq":          true,
	"ne":           true,
	"gt":           true,
	"gte":          true,
	"lt":           true,
	"lte":          true,
	"contains":     true,
	"not_contains": true,
	"starts_with":  true,
	"ends_with":    true,
	"in":           true,
	"not_in":       true,
	"is_null":      true,
	"is_not_null":  true,
	"is_empty":     true,
	"is_not_empty": true,
	"exists":       true,
	"not_exists":   true,
}

var allowedConditionConfigKeys = map[string]bool{
	"field":          true,
	"column":         true,
	"operator":       true,
	"value":          true,
	"values":         true,
	"logic":          true,
	"combinator":     true,
	"conditions":     true,
	"rules":          true,
	"run_condition":  true,
	"condition":      true,
	"expression":     true,
	"negate":         true,
	"not":            true,
	"case_sensitive": true,
	"caseSensitive":  true,
}

// ValidateWaterfall validates a WaterfallSpec against schema, sequence bounds,
// output-field cross-reference, condition allowlist, and verifier rules.
func ValidateWaterfall(wf *WaterfallSpec, bundleActions map[string]*ActionSpec, opts Options) Result {
	res := NewResult()
	if wf == nil {
		res.AddError("", "waterfall_nil", "waterfall spec must not be nil")
		return res
	}

	validateKeyField(&res, "templateKey", wf.TemplateKey, "missing_template_key", "template_key_too_long", "invalid_template_key", opts)
	validateWaterfallMetadata(&res, wf)

	resolvedActions := validateWaterfallSequence(&res, wf, bundleActions, opts)
	validateWaterfallOutputFields(&res, wf, resolvedActions)
	validateWaterfallRunSettings(&res, wf.RunSettings)
	if len(wf.ConditionConfig) > 0 {
		validateConditionConfig(&res, "conditionConfig", wf.ConditionConfig, 0)
	}
	if len(wf.ValidationConfig) > 0 {
		validateWaterfallValidationConfig(&res, wf.ValidationConfig, bundleActions, opts)
	}

	if len(wf.AggregatedInputMapping) > 0 {
		scanMapForLiteralSecrets(&res, "aggregatedInputMapping", wf.AggregatedInputMapping)
	}
	if len(wf.AggregatedOutputMapping) > 0 {
		scanMapForLiteralSecrets(&res, "aggregatedOutputMapping", wf.AggregatedOutputMapping)
	}
	if len(wf.AdditionalSettings) > 0 {
		scanMapForLiteralSecrets(&res, "additionalSettings", wf.AdditionalSettings)
	}

	return res
}

func validateWaterfallMetadata(res *Result, wf *WaterfallSpec) {
	if strings.TrimSpace(wf.TemplateName) == "" {
		res.AddError("templateName", "missing_template_name", "templateName is required")
	} else {
		if len(wf.TemplateName) > 255 {
			res.AddError("templateName", "template_name_too_long", "templateName must be 255 characters or less")
		}
		res.Add(ValidateMetadataText("templateName", wf.TemplateName)...)
		validateNoPromptInjection(res, "templateName", wf.TemplateName)
	}

	if wf.Description != "" {
		res.Add(ValidateMetadataText("description", wf.Description)...)
		validateNoPromptInjection(res, "description", wf.Description)
	}
	if wf.UseCase != "" {
		res.Add(ValidateMetadataText("useCase", wf.UseCase)...)
		validateNoPromptInjection(res, "useCase", wf.UseCase)
	}
	if wf.Category != "" {
		res.Add(ValidateMetadataText("category", wf.Category)...)
	}
	for i, tag := range wf.Tags {
		path := fmt.Sprintf("tags[%d]", i)
		if strings.TrimSpace(tag) == "" {
			res.AddError(path, "invalid_tag", "tag must not be empty")
			continue
		}
		res.Add(ValidateMetadataText(path, tag)...)
	}

	if wf.Version < 0 {
		res.AddError("version", "invalid_version", "version must be >= 1")
	}
	if wf.CreditCostEstimate != nil && *wf.CreditCostEstimate < 0 {
		res.AddError("creditCostEstimate", "invalid_credit_cost_estimate", "creditCostEstimate must be >= 0")
	}
	if wf.MaxProvidersToTry != nil && (*wf.MaxProvidersToTry < 1 || *wf.MaxProvidersToTry > MaxWaterfallActions) {
		res.AddError("maxProvidersToTry", "invalid_max_providers_to_try", fmt.Sprintf("maxProvidersToTry must be between 1 and %d", MaxWaterfallActions))
	}
}

func validateWaterfallSequence(
	res *Result,
	wf *WaterfallSpec,
	bundleActions map[string]*ActionSpec,
	opts Options,
) map[string]*ActionSpec {
	resolved := make(map[string]*ActionSpec, len(wf.ActionSequence))

	if len(wf.ActionSequence) == 0 {
		res.AddError("actionSequence", "empty_action_sequence", "actionSequence must contain at least 1 actionKey")
		return resolved
	}
	if len(wf.ActionSequence) > MaxWaterfallActions {
		res.AddError("actionSequence", "action_sequence_too_long", fmt.Sprintf("actionSequence must contain at most %d actions (got %d)", MaxWaterfallActions, len(wf.ActionSequence)))
	}
	if len(wf.ActionSequence) == 1 {
		res.AddWarning("actionSequence", "single_action_waterfall", "waterfall contains only 1 action and provides no fallback")
	}
	if wf.StopOnFirstSuccess != nil && !*wf.StopOnFirstSuccess && len(wf.ActionSequence) > 3 {
		res.AddWarning("stopOnFirstSuccess", "stop_on_first_success_false_many_actions", fmt.Sprintf("stopOnFirstSuccess is false with %d actions; every provider will execute on every row", len(wf.ActionSequence)))
	}

	seen := make(map[string]bool, len(wf.ActionSequence))
	for i, rawKey := range wf.ActionSequence {
		path := fmt.Sprintf("actionSequence[%d]", i)
		key := strings.TrimSpace(rawKey)
		if key == "" {
			res.AddError(path, "empty_action_key", "actionSequence entry must not be empty")
			continue
		}
		if seen[key] {
			res.AddError(path, "duplicate_action_in_sequence", fmt.Sprintf("duplicate actionKey %q in actionSequence", key))
			continue
		}
		seen[key] = true

		act := resolveActionSpec(key, bundleActions, opts.Lookup)
		if act == nil {
			res.AddError(path, "unknown_action_key", fmt.Sprintf("actionKey %q is not defined in this bundle or lookup", key))
			continue
		}
		resolved[key] = act
	}

	return resolved
}

func resolveActionSpec(key string, bundleActions map[string]*ActionSpec, lookup Lookup) *ActionSpec {
	if bundleActions != nil {
		if act, ok := bundleActions[key]; ok && act != nil {
			return act
		}
	}
	if lookup != nil {
		if act, ok := lookup.ActionByKey(key); ok && act != nil {
			return act
		}
	}
	return nil
}

func validateWaterfallOutputFields(res *Result, wf *WaterfallSpec, resolvedActions map[string]*ActionSpec) {
	if len(wf.ActionSequence) == 0 {
		return
	}

	seen := make(map[string]bool, len(wf.ActionSequence))
	for _, rawKey := range wf.ActionSequence {
		key := strings.TrimSpace(rawKey)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true

		fieldPath := fmt.Sprintf("actionOutputFields.%s", key)
		rawVal, exists := wf.ActionOutputFields[key]
		if !exists || rawVal == nil {
			res.AddError(fieldPath, "missing_action_output_field", fmt.Sprintf("actionOutputFields must specify an output field for actionKey %q", key))
			continue
		}

		fieldNames, ok := extractOutputFieldNames(rawVal)
		if !ok || len(fieldNames) == 0 {
			res.AddError(fieldPath, "invalid_action_output_field", fmt.Sprintf("actionOutputFields.%s must be a non-empty output field name or list of field names", key))
			continue
		}

		act := resolvedActions[key]
		if act == nil {
			continue
		}
		declaredOutputs := actionOutputFieldSet(act)
		for _, fieldName := range fieldNames {
			if !declaredOutputs[fieldName] {
				res.AddError(fieldPath, "unknown_action_output_field", fmt.Sprintf("output field %q is not declared in outputParameterSchema of action %q", fieldName, key))
			}
		}
	}

	if len(wf.ActionOutputFields) > 0 {
		scanMapForLiteralSecrets(res, "actionOutputFields", wf.ActionOutputFields)
	}
}

func extractOutputFieldNames(raw any) ([]string, bool) {
	switch v := raw.(type) {
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			return nil, false
		}
		return []string{trimmed}, true
	case []string:
		out := make([]string, 0, len(v))
		for _, s := range v {
			trimmed := strings.TrimSpace(s)
			if trimmed == "" {
				return nil, false
			}
			out = append(out, trimmed)
		}
		return out, len(out) > 0
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			s, ok := item.(string)
			if !ok || strings.TrimSpace(s) == "" {
				return nil, false
			}
			out = append(out, strings.TrimSpace(s))
		}
		return out, len(out) > 0
	default:
		return nil, false
	}
}

func actionOutputFieldSet(act *ActionSpec) map[string]bool {
	out := make(map[string]bool, len(act.OutputParameterSchema))
	for _, p := range act.OutputParameterSchema {
		if name, ok := p["name"].(string); ok && strings.TrimSpace(name) != "" {
			out[strings.TrimSpace(name)] = true
		}
	}
	return out
}

func validateWaterfallRunSettings(res *Result, runSettings map[string]any) {
	if len(runSettings) == 0 {
		return
	}

	if rawCond, exists := runSettings["run_condition"]; exists && rawCond != nil {
		condStr, ok := rawCond.(string)
		if !ok {
			res.AddError("runSettings.run_condition", "unsafe_run_condition", "runSettings.run_condition must be a string expression")
		} else if strings.TrimSpace(condStr) != "" {
			if err := parseConditionExpression(condStr); err != nil {
				res.AddError("runSettings.run_condition", "unsafe_run_condition", fmt.Sprintf("invalid or unsafe runSettings.run_condition: %v", err))
			}
		}
	}

	if rawConds, exists := runSettings["run_conditions"]; exists && rawConds != nil {
		if m, ok := rawConds.(map[string]any); ok {
			validateConditionConfig(res, "runSettings.run_conditions", m, 0)
		} else {
			res.AddError("runSettings.run_conditions", "unsafe_condition_config", "runSettings.run_conditions must be an object")
		}
	}

	scanMapForLiteralSecrets(res, "runSettings", runSettings)
}

func validateConditionConfig(res *Result, path string, cfg map[string]any, depth int) {
	if depth > maxConditionDepth {
		res.AddError(path, "unsafe_condition_config", fmt.Sprintf("%s exceeds maximum nesting depth of %d", path, maxConditionDepth))
		return
	}

	for k, v := range cfg {
		if !allowedConditionConfigKeys[k] {
			res.AddError(path+"."+k, "unsafe_condition_config", fmt.Sprintf("disallowed key %q in conditionConfig", k))
			continue
		}

		entryPath := path + "." + k
		switch k {
		case "field", "column":
			s, ok := v.(string)
			if !ok || !isSafeColumnRef(s) {
				res.AddError(entryPath, "unsafe_condition_config", fmt.Sprintf("%s must be a safe column reference", entryPath))
			}
		case "operator":
			s, ok := v.(string)
			if !ok || !validConditionOperators[strings.ToLower(strings.TrimSpace(s))] {
				res.AddError(entryPath, "unsafe_condition_config", fmt.Sprintf("%s %q is not an allowed condition operator", entryPath, s))
			}
		case "logic", "combinator":
			s, ok := v.(string)
			upper := strings.ToUpper(strings.TrimSpace(s))
			if !ok || (upper != "AND" && upper != "OR") {
				res.AddError(entryPath, "unsafe_condition_config", fmt.Sprintf("%s must be 'AND' or 'OR'", entryPath))
			}
		case "run_condition", "condition", "expression":
			s, ok := v.(string)
			if !ok {
				res.AddError(entryPath, "unsafe_condition_config", fmt.Sprintf("%s must be a string expression", entryPath))
			} else if strings.TrimSpace(s) != "" {
				if err := parseConditionExpression(s); err != nil {
					res.AddError(entryPath, "unsafe_condition_config", fmt.Sprintf("invalid or unsafe condition expression: %v", err))
				}
			}
		case "conditions", "rules":
			items, ok := toMapSlice(v)
			if !ok {
				res.AddError(entryPath, "unsafe_condition_config", fmt.Sprintf("%s must be an array of condition objects", entryPath))
			} else {
				for i, item := range items {
					validateConditionConfig(res, fmt.Sprintf("%s[%d]", entryPath, i), item, depth+1)
				}
			}
		case "negate", "not", "case_sensitive", "caseSensitive":
			if _, ok := v.(bool); !ok {
				res.AddError(entryPath, "unsafe_condition_config", fmt.Sprintf("%s must be a boolean", entryPath))
			}
		case "value", "values":
			validateConditionLiteralValue(res, entryPath, v)
		}
	}

	scanMapForLiteralSecrets(res, path, cfg)
}

func validateConditionLiteralValue(res *Result, path string, val any) {
	if val == nil {
		return
	}
	switch v := val.(type) {
	case string:
		res.Add(ValidateMetadataText(path, v)...)
	case bool, int, int32, int64, float32, float64:
		// safe primitive
	case []string:
		for i, s := range v {
			res.Add(ValidateMetadataText(fmt.Sprintf("%s[%d]", path, i), s)...)
		}
	case []any:
		for i, item := range v {
			switch iv := item.(type) {
			case nil, bool, int, int32, int64, float32, float64:
				// safe
			case string:
				res.Add(ValidateMetadataText(fmt.Sprintf("%s[%d]", path, i), iv)...)
			default:
				res.AddError(fmt.Sprintf("%s[%d]", path, i), "unsafe_condition_config", "condition values must be primitive literals")
			}
		}
	default:
		res.AddError(path, "unsafe_condition_config", "condition value must be a primitive literal or array of literals")
	}
}

func validateWaterfallValidationConfig(
	res *Result,
	cfg map[string]any,
	bundleActions map[string]*ActionSpec,
	opts Options,
) {
	scanMapForLiteralSecrets(res, "validationConfig", cfg)

	enabled, _ := cfg["enabled"].(bool)
	if !enabled {
		return
	}

	providerKey := firstNonEmptyString(cfg, "provider_key", "providerKey")
	verifierActionKey := firstNonEmptyString(cfg, "verifier_action_key", "verifierActionKey", "action_key", "actionKey")

	if providerKey == "" && verifierActionKey == "" {
		res.AddError("validationConfig", "missing_validation_provider", "validationConfig requires a valid provider_key or verifier action key when enabled is true")
		return
	}

	if providerKey != "" {
		if len(providerKey) > 100 || (!kebabKeyRegex.MatchString(providerKey) && (!opts.AllowLegacyKeys || !legacyKeyRegex.MatchString(providerKey))) {
			res.AddError("validationConfig.provider_key", "invalid_validation_provider", fmt.Sprintf("validationConfig.provider_key %q must be a valid key", providerKey))
		}
	}

	if verifierActionKey != "" {
		if resolveActionSpec(verifierActionKey, bundleActions, opts.Lookup) == nil {
			res.AddError("validationConfig.verifier_action_key", "unknown_verifier_action", fmt.Sprintf("verifier action %q is not defined in this bundle or lookup", verifierActionKey))
		}
	}
}

func firstNonEmptyString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := m[k].(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

func isSafeColumnRef(raw string) bool {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "{{") && strings.HasSuffix(s, "}}") {
		s = strings.TrimSpace(s[2 : len(s)-2])
	}
	if !safeColumnIdentRegex.MatchString(s) {
		return false
	}
	return !forbiddenConditionIdents[strings.ToLower(s)]
}

// --- Strict allowlist recursive-descent parser for run_condition expressions ---

type condTokKind int

const (
	tokEOF condTokKind = iota
	tokLParen
	tokRParen
	tokComma
	tokColRef
	tokIdent
	tokString
	tokNumber
	tokOp
)

type condToken struct {
	kind condTokKind
	val  string
}

func tokenizeCondition(expr string) ([]condToken, error) {
	if len(expr) > maxConditionLength {
		return nil, fmt.Errorf("expression exceeds maximum length of %d characters", maxConditionLength)
	}
	for _, r := range expr {
		if isBidiControlRune(r) || isUnsafeControlRune(r) {
			return nil, fmt.Errorf("expression contains disallowed control or bidi characters")
		}
	}

	var tokens []condToken
	i := 0
	n := len(expr)

	for i < n {
		c := expr[i]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			i++
			continue
		}

		// Block SQL comments and statement terminators explicitly.
		if c == ';' || c == '`' || c == '$' || c == '\\' {
			return nil, fmt.Errorf("disallowed character %q in condition expression", c)
		}
		if c == '-' && i+1 < n && expr[i+1] == '-' {
			return nil, fmt.Errorf("SQL comment '--' is not allowed in condition expression")
		}
		if c == '/' && i+1 < n && (expr[i+1] == '*' || expr[i+1] == '/') {
			return nil, fmt.Errorf("comment syntax is not allowed in condition expression")
		}

		switch c {
		case '(':
			tokens = append(tokens, condToken{kind: tokLParen, val: "("})
			i++
		case ')':
			tokens = append(tokens, condToken{kind: tokRParen, val: ")"})
			i++
		case ',':
			tokens = append(tokens, condToken{kind: tokComma, val: ","})
			i++
		case '{':
			if i+1 >= n || expr[i+1] != '{' {
				return nil, fmt.Errorf("unexpected '{' in condition expression")
			}
			end := strings.Index(expr[i+2:], "}}")
			if end < 0 {
				return nil, fmt.Errorf("unclosed '{{' column reference")
			}
			inner := strings.TrimSpace(expr[i+2 : i+2+end])
			if !safeColumnIdentRegex.MatchString(inner) || forbiddenConditionIdents[strings.ToLower(inner)] {
				return nil, fmt.Errorf("invalid column reference %q", inner)
			}
			tokens = append(tokens, condToken{kind: tokColRef, val: inner})
			i += 2 + end + 2
		case '\'', '"':
			quote := c
			i++
			start := i
			closed := false
			for i < n {
				if expr[i] == quote {
					closed = true
					break
				}
				if expr[i] == '\\' {
					return nil, fmt.Errorf("escape sequences are not allowed in condition string literals")
				}
				i++
			}
			if !closed {
				return nil, fmt.Errorf("unterminated string literal in condition expression")
			}
			tokens = append(tokens, condToken{kind: tokString, val: expr[start:i]})
			i++
		case '=', '!', '<', '>':
			if i+1 < n {
				two := expr[i : i+2]
				if two == "==" || two == "!=" || two == "<>" || two == "<=" || two == ">=" {
					tokens = append(tokens, condToken{kind: tokOp, val: two})
					i += 2
					continue
				}
			}
			if c == '!' {
				return nil, fmt.Errorf("unexpected '!' operator; use 'NOT' or '!='")
			}
			tokens = append(tokens, condToken{kind: tokOp, val: string(c)})
			i++
		default:
			if c == '-' || (c >= '0' && c <= '9') {
				start := i
				if c == '-' {
					i++
					if i >= n || expr[i] < '0' || expr[i] > '9' {
						return nil, fmt.Errorf("unexpected '-' in condition expression")
					}
				}
				hasDot := false
				for i < n && ((expr[i] >= '0' && expr[i] <= '9') || (expr[i] == '.' && !hasDot)) {
					if expr[i] == '.' {
						hasDot = true
					}
					i++
				}
				tokens = append(tokens, condToken{kind: tokNumber, val: expr[start:i]})
				continue
			}
			if unicode.IsLetter(rune(c)) || c == '_' {
				start := i
				for i < n && (unicode.IsLetter(rune(expr[i])) || unicode.IsDigit(rune(expr[i])) || expr[i] == '_' || expr[i] == '.' || expr[i] == '-') {
					i++
				}
				tokens = append(tokens, condToken{kind: tokIdent, val: expr[start:i]})
				continue
			}
			return nil, fmt.Errorf("unexpected character %q in condition expression", c)
		}
	}

	tokens = append(tokens, condToken{kind: tokEOF})
	return tokens, nil
}

type condParser struct {
	tokens []condToken
	pos    int
	depth  int
}

func parseConditionExpression(expr string) error {
	tokens, err := tokenizeCondition(strings.TrimSpace(expr))
	if err != nil {
		return err
	}
	p := &condParser{tokens: tokens}
	if err := p.parseOr(); err != nil {
		return err
	}
	if p.peek().kind != tokEOF {
		return fmt.Errorf("unexpected token %q", p.peek().val)
	}
	return nil
}

func (p *condParser) peek() condToken {
	if p.pos >= len(p.tokens) {
		return condToken{kind: tokEOF}
	}
	return p.tokens[p.pos]
}

func (p *condParser) next() condToken {
	tok := p.peek()
	if p.pos < len(p.tokens) {
		p.pos++
	}
	return tok
}

func (p *condParser) matchKeyword(kw string) bool {
	tok := p.peek()
	if tok.kind == tokIdent && strings.EqualFold(tok.val, kw) {
		p.next()
		return true
	}
	return false
}

func (p *condParser) parseOr() error {
	if err := p.parseAnd(); err != nil {
		return err
	}
	for p.matchKeyword("OR") {
		if err := p.parseAnd(); err != nil {
			return err
		}
	}
	return nil
}

func (p *condParser) parseAnd() error {
	if err := p.parseNot(); err != nil {
		return err
	}
	for p.matchKeyword("AND") {
		if err := p.parseNot(); err != nil {
			return err
		}
	}
	return nil
}

func (p *condParser) parseNot() error {
	if p.matchKeyword("NOT") {
		p.depth++
		if p.depth > maxConditionDepth {
			return fmt.Errorf("condition nesting depth exceeds %d", maxConditionDepth)
		}
		err := p.parseNot()
		p.depth--
		return err
	}
	return p.parsePrimary()
}

func (p *condParser) parsePrimary() error {
	if p.peek().kind == tokLParen {
		p.next()
		p.depth++
		if p.depth > maxConditionDepth {
			return fmt.Errorf("condition nesting depth exceeds %d", maxConditionDepth)
		}
		if err := p.parseOr(); err != nil {
			return err
		}
		p.depth--
		if p.peek().kind != tokRParen {
			return fmt.Errorf("expected closing ')'")
		}
		p.next()
		return nil
	}
	return p.parseComparison()
}

func (p *condParser) parseComparison() error {
	lhs := p.next()
	switch lhs.kind {
	case tokColRef:
		// already validated in tokenizer
	case tokIdent:
		if !safeColumnIdentRegex.MatchString(lhs.val) || forbiddenConditionIdents[strings.ToLower(lhs.val)] {
			return fmt.Errorf("disallowed identifier %q in condition", lhs.val)
		}
	default:
		return fmt.Errorf("expected column reference, got %q", lhs.val)
	}

	// Unary: IS [NOT] (NULL | EMPTY)
	if p.matchKeyword("IS") {
		p.matchKeyword("NOT")
		if p.matchKeyword("NULL") || p.matchKeyword("EMPTY") {
			return nil
		}
		return fmt.Errorf("expected NULL or EMPTY after IS")
	}

	// Optional NOT before IN / CONTAINS / STARTS_WITH / ENDS_WITH
	negated := p.matchKeyword("NOT")

	if p.matchKeyword("IN") {
		if p.peek().kind != tokLParen {
			return fmt.Errorf("expected '(' after IN")
		}
		p.next()
		if err := p.parseLiteral(); err != nil {
			return err
		}
		for p.peek().kind == tokComma {
			p.next()
			if err := p.parseLiteral(); err != nil {
				return err
			}
		}
		if p.peek().kind != tokRParen {
			return fmt.Errorf("expected ')' to close IN list")
		}
		p.next()
		return nil
	}

	if p.matchKeyword("CONTAINS") || p.matchKeyword("STARTS_WITH") || p.matchKeyword("ENDS_WITH") {
		return p.parseLiteral()
	}

	if negated {
		return fmt.Errorf("unexpected NOT before %q", p.peek().val)
	}

	if p.peek().kind == tokOp {
		p.next()
		return p.parseLiteral()
	}

	return fmt.Errorf("expected comparison operator after %q, got %q", lhs.val, p.peek().val)
}

func (p *condParser) parseLiteral() error {
	tok := p.next()
	switch tok.kind {
	case tokString, tokNumber:
		return nil
	case tokIdent:
		upper := strings.ToUpper(tok.val)
		if upper == "TRUE" || upper == "FALSE" || upper == "NULL" {
			return nil
		}
		return fmt.Errorf("expected literal value, got identifier %q", tok.val)
	default:
		return fmt.Errorf("expected literal value, got %q", tok.val)
	}
}
