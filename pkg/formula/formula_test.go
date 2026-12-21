package formula

import (
	"math"
	"strings"
	"testing"

	"github.com/texauhq/texau-v3-workflows/pkg/formula/validator"
)

func TestEvaluateCondition_NumericComparisonAndBooleanOps(t *testing.T) {
	ctx := &EvalContext{
		Values: map[string]any{
			"score": 75.0,
			"email": "alice@example.com",
			"tier":  "enterprise",
		},
	}

	cases := []struct {
		name string
		cond string
		want bool
	}{
		{"gt numeric", "{{score}} > 50", true},
		{"lt numeric false", "{{score}} < 50", false},
		{"ge numeric", "{{score}} >= 75", true},
		{"AND keyword", "{{score}} > 50 AND {{email}} != null", true},
		{"OR keyword", "{{score}} < 50 OR {{tier}} == \"enterprise\"", true},
		{"&& operator", "{{score}} > 50 && {{email}} != ''", true},
		{"|| operator", "{{score}} < 50 || {{tier}} == 'enterprise'", true},
		{"single equals alias", "{{tier}} = 'enterprise'", true},
		{"parentheses precedence", "({{score}} < 50 OR {{tier}} == 'enterprise') AND {{email}} != null", true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := EvaluateCondition(tc.cond, ctx)
			if err != nil {
				t.Fatalf("EvaluateCondition(%q) unexpected error: %v", tc.cond, err)
			}
			if got != tc.want {
				t.Fatalf("EvaluateCondition(%q) = %v, want %v", tc.cond, got, tc.want)
			}
		})
	}
}

func TestEvaluateCondition_LogicalAliasesBeforeParenthesis(t *testing.T) {
	ctx := &EvalContext{Values: map[string]any{"latest_company": "Stripe", "recorded_company": "Acme", "latest_title": "CEO", "recorded_title": "CEO"}}
	condition := `IF((LOWER({{latest_company}}) != LOWER({{recorded_company}})) OR (LOWER({{latest_title}}) != LOWER({{recorded_title}})), TRUE, FALSE)`
	if result := validator.NewWithMetadata(map[string]string{"latest_company": "text", "recorded_company": "text", "latest_title": "text", "recorded_title": "text"}).Validate(condition); !result.Valid {
		t.Fatalf("validator rejected job-change formula: %+v", result.Errors)
	}
	for _, want := range []bool{true, false} {
		if !want {
			ctx.Values["recorded_company"] = "Stripe"
		}
		got, err := EvaluateCondition(condition, ctx)
		if err != nil || got != want {
			t.Fatalf("EvaluateCondition(%q) = %v, %v; want %v", condition, got, err, want)
		}
	}
}

func TestEvaluate_LogicalFunctionsAndQuotedText(t *testing.T) {
	got, err := Evaluate(`OR(TRUE, AND(FALSE, TRUE))`, &EvalContext{})
	if err != nil || got != true {
		t.Fatalf("logical function result = %v, %v; want true", got, err)
	}
	got, err = Evaluate(`LOWER("A OR (B)")`, &EvalContext{})
	if err != nil || got != "a or (b)" {
		t.Fatalf("quoted text result = %v, %v; want %q", got, err, "a or (b)")
	}
	conditionResult, err := EvaluateCondition(`FALSE or (TRUE and FALSE)`, &EvalContext{})
	if err != nil || conditionResult {
		t.Fatalf("lowercase aliases with precedence = %v, %v; want false", conditionResult, err)
	}
}

func TestIsStringTemplate_DetectsComparisonOperators(t *testing.T) {
	cases := []struct {
		formula    string
		isTemplate bool
	}{
		{"Hello {{name}}", true},
		{"{{score}} > 50", false},
		{"{{score}} < 50", false},
		{"{{a}} && {{b}}", false},
		{"{{a}} || {{b}}", false},
		{"{{a}} AND {{b}}", false},
		{"{{a}} OR {{b}}", false},
		{"COALESCE({{a}}, \"fallback\")", false},
	}

	for _, tc := range cases {
		if got := IsStringTemplate(tc.formula); got != tc.isTemplate {
			t.Errorf("IsStringTemplate(%q) = %v, want %v", tc.formula, got, tc.isTemplate)
		}
	}
}

func TestCoalesce_VariadicArity(t *testing.T) {
	v := validator.NewWithMetadata(map[string]string{"a": "text", "b": "text"})
	if res := v.Validate("COALESCE({{a}})"); !res.Valid {
		t.Fatalf("expected COALESCE with 1 arg to be valid, got errors: %+v", res.Errors)
	}
	if res := v.Validate("COALESCE({{a}}, {{b}}, \"fallback\")"); !res.Valid {
		t.Fatalf("expected COALESCE with 3 args to be valid, got errors: %+v", res.Errors)
	}
	if res := v.Validate("COALESCE()"); res.Valid {
		t.Fatalf("expected COALESCE with 0 args to be invalid")
	}

	ctx := &EvalContext{
		Values: map[string]any{
			"a": nil,
			"b": "",
			"c": "winner",
		},
	}
	got, err := Evaluate(`COALESCE({{a}}, {{b}}, {{c}}, "last")`, ctx)
	if err != nil {
		t.Fatalf("Evaluate COALESCE error: %v", err)
	}
	if got != "winner" {
		t.Fatalf("COALESCE = %v, want %q", got, "winner")
	}

	gotSingle, err := Evaluate(`COALESCE("only")`, ctx)
	if err != nil {
		t.Fatalf("Evaluate single-arg COALESCE error: %v", err)
	}
	if gotSingle != "only" {
		t.Fatalf("single-arg COALESCE = %v, want %q", gotSingle, "only")
	}
}

func TestCellMetadataFunctions_StatusErrorProvider(t *testing.T) {
	ctx := &EvalContext{
		Values: map[string]any{
			"enrich": "alice@acme.com",
		},
		CellMeta: map[string]CellMeta{
			"enrich": {
				Status:   "completed",
				Error:    "",
				Provider: "apollo",
			},
			"verify": {
				Status:   "failed",
				Error:    "rate limit exceeded",
				Provider: "zerobounce",
			},
		},
	}

	if got, err := Evaluate(`STATUS({{enrich}})`, ctx); err != nil || got != "completed" {
		t.Fatalf("STATUS(enrich) = %v, %v; want completed", got, err)
	}
	if got, err := Evaluate(`ERROR({{verify}})`, ctx); err != nil || got != "rate limit exceeded" {
		t.Fatalf("ERROR(verify) = %v, %v; want 'rate limit exceeded'", got, err)
	}
	if got, err := Evaluate(`PROVIDER({{enrich}})`, ctx); err != nil || got != "apollo" {
		t.Fatalf("PROVIDER(enrich) = %v, %v; want apollo", got, err)
	}
	if ok, err := EvaluateCondition(`STATUS({{enrich}}) == "completed" AND PROVIDER({{enrich}}) == "apollo"`, ctx); err != nil || !ok {
		t.Fatalf("RunCondition with STATUS/PROVIDER = %v, %v; want true", ok, err)
	}
}

func TestGTMStdlibFunctions(t *testing.T) {
	ctx := &EvalContext{
		Values: map[string]any{
			"website": "https://www.AcmeCorp.com/pricing?utm_source=google&ref=123",
			"email":   "Alice.Smith@Sub.Example.CO.UK",
			"bio":     "Reach out to alice+sales@acmecorp.io for demos.",
			"name":    "  alice   marie  smith ",
			"jsonCol": `{"company":{"size":250}}`,
		},
	}

	cases := []struct {
		expr string
		want any
	}{
		{`DOMAIN({{website}})`, "acmecorp.com"},
		{`DOMAIN({{email}})`, "sub.example.co.uk"},
		{`CLEAN_URL({{website}})`, "https://www.acmecorp.com/pricing?ref=123"},
		{`EXTRACT_EMAIL({{bio}})`, "alice+sales@acmecorp.io"},
		{`SLUGIFY("Hello, World! 2026")`, "hello-world-2026"},
		{`TITLE_CASE("hello world from gtm")`, "Hello World From Gtm"},
		{`FIRST_NAME({{name}})`, "alice"},
		{`LAST_NAME({{name}})`, "smith"},
		{`IS_VALID_EMAIL("alice@acmecorp.io")`, true},
		{`IS_VALID_EMAIL("not-an-email")`, false},
		{`REGEX_EXTRACT("Order #48291 confirmed", "#([0-9]+)")`, "48291"},
		{`JSON_GET({{jsonCol}}, "company.size")`, float64(250)},
	}

	for _, tc := range cases {
		t.Run(tc.expr, func(t *testing.T) {
			got, err := Evaluate(tc.expr, ctx)
			if err != nil {
				t.Fatalf("Evaluate(%s) error: %v", tc.expr, err)
			}
			if got != tc.want {
				t.Fatalf("Evaluate(%s) = %#v (%T), want %#v (%T)", tc.expr, got, got, tc.want, tc.want)
			}
		})
	}
}

func TestParseProgram_RejectsTrailingTokens(t *testing.T) {
	ctx := &EvalContext{Values: map[string]any{"email": "a@b.com", "a": 60.0, "b": 2.0}}
	for _, badExpr := range []string{`{{a}} == 1 {{b}} == 2`, `{{a}} > 50 bad`, `1 + 2 3`} {
		if _, err := Evaluate(badExpr, ctx); err == nil {
			t.Errorf("Evaluate(%q) expected syntax error, got nil", badExpr)
		}
	}
	for _, badCond := range []string{`{{email}} "test"`, `{{a}} == 1 {{b}} == 2`, `{{a}} > 50 bad`} {
		if _, err := EvaluateCondition(badCond, ctx); err == nil {
			t.Errorf("EvaluateCondition(%q) expected syntax error, got nil", badCond)
		}
	}
}

func TestIsStringTemplate_EdgeCases(t *testing.T) {
	cases := []struct {
		formula    string
		isTemplate bool
	}{
		{"Hello ({{name}})", true},
		{"({{a}}) * 2", false},
		{"Item {{a}} - (sale)", true},
	}
	for _, tc := range cases {
		if got := IsStringTemplate(tc.formula); got != tc.isTemplate {
			t.Errorf("IsStringTemplate(%q) = %v, want %v", tc.formula, got, tc.isTemplate)
		}
	}
}

func TestValidator_OperatorsAndCoalesceReturnType(t *testing.T) {
	v := validator.NewWithMetadata(map[string]string{"a": "number", "b": "boolean", "c": "text"})
	for _, expr := range []string{
		`{{a}} > 10 AND {{b}}`,
		`{{b}} OR !{{b}}`,
		`{{c}} = "ok"`,
		`{{c}} & "!"`,
		`AND({{b}})`,
		`OR({{b}})`,
		`COALESCE({{a}}, 0) + 1`,
		`COALESCE(null, {{a}}, 0) + 1`,
		`{{a}} > 10 and {{b}}`,
		`{{b}} or !{{b}}`,
	} {
		if res := v.Validate(expr); !res.Valid {
			t.Errorf("expected %q to be valid, got errors: %+v", expr, res.Errors)
		}
	}
	if res := v.Validate(`{{b}} and {{c}}`); res.Valid {
		t.Errorf("expected lowercase 'and' with text operand to fail type validation")
	}
}

func TestCurrencyParsingAndLargeFloatToString(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want float64
	}{
		{"-$1,200.50", -1200.50},
		{"$-1,200.50", -1200.50},
		{"$ 79.99", 79.99},
		{"-$ 1,200.50", -1200.50},
	} {
		got, ok := ToFloat64(tc.in)
		if !ok || got != tc.want {
			t.Errorf("ToFloat64(%q) = (%v, %v), want (%v, true)", tc.in, got, ok, tc.want)
		}
	}
	if s := ToString(1e20); s != "100000000000000000000" {
		t.Errorf("ToString(1e20) = %q, want 100000000000000000000", s)
	}
}

func TestEvaluate_ReplaceSizeCap(t *testing.T) {
	ctx := &EvalContext{
		Values: map[string]any{
			"seed":  strings.Repeat("a", 16),
			"large": strings.Repeat("b", 300*1024),
			"small": "hello",
			"giant": strings.Repeat("x", MaxFormulaStringBytes+10),
		},
	}

	// 16 * 8^6 = 4 MiB > 1 MiB (MaxFormulaStringBytes)
	nested := `REPLACE(REPLACE(REPLACE(REPLACE(REPLACE(REPLACE({{seed}}, "a", "aaaaaaaa"), "a", "aaaaaaaa"), "a", "aaaaaaaa"), "a", "aaaaaaaa"), "a", "aaaaaaaa"), "a", "aaaaaaaa")`
	if _, err := Evaluate(nested, ctx); err == nil {
		t.Fatalf("expected nested REPLACE exceeding %d bytes to return an error", MaxFormulaStringBytes)
	}

	// Empty oldStr expansion: 300 KiB -> 300 KiB + 300K*4 = ~1.5 MiB > 1 MiB
	if _, err := Evaluate(`REPLACE({{large}}, "", "xxxx")`, ctx); err == nil {
		t.Fatalf("expected REPLACE with empty oldStr exceeding %d bytes to return an error", MaxFormulaStringBytes)
	}

	// Zero matches should not error even when replacement is huge
	got, err := Evaluate(`REPLACE({{small}}, "z", {{giant}})`, ctx)
	if err != nil {
		t.Fatalf("unexpected error for zero-match REPLACE: %v", err)
	}
	if got != "hello" {
		t.Fatalf("REPLACE zero-match = %q, want %q", got, "hello")
	}

	// Single match with oversized replacement must error
	if _, err := Evaluate(`REPLACE({{small}}, "h", {{giant}})`, ctx); err == nil {
		t.Fatalf("expected REPLACE with oversized replacement to return an error")
	}

	// Within limit (16 * 8^5 = 512 KiB < 1 MiB) should succeed
	within := `REPLACE(REPLACE(REPLACE(REPLACE(REPLACE({{seed}}, "a", "aaaaaaaa"), "a", "aaaaaaaa"), "a", "aaaaaaaa"), "a", "aaaaaaaa"), "a", "aaaaaaaa")`
	res, err := Evaluate(within, ctx)
	if err != nil {
		t.Fatalf("unexpected error for REPLACE within limit: %v", err)
	}
	if s, ok := res.(string); !ok || len(s) != 512*1024 {
		t.Fatalf("expected 512 KiB string, got %T len=%d", res, len(s))
	}
}

func TestEvaluate_ConcatAndTemplateSizeCap(t *testing.T) {
	half := strings.Repeat("a", MaxFormulaStringBytes/2)
	ctx := &EvalContext{
		Values: map[string]any{
			"half": half,
			"name": "world",
		},
	}

	// CONCAT / CONCATENATE exceeding 1 MiB
	for _, expr := range []string{
		`CONCAT({{half}}, {{half}}, "x")`,
		`CONCATENATE({{half}}, {{half}}, "x")`,
		`{{half}} & {{half}} & "x"`,
	} {
		if _, err := Evaluate(expr, ctx); err == nil {
			t.Fatalf("expected %q exceeding %d bytes to return an error", expr, MaxFormulaStringBytes)
		}
	}

	// Exact 1 MiB boundary succeeds
	got, err := Evaluate(`CONCAT({{half}}, {{half}})`, ctx)
	if err != nil {
		t.Fatalf("unexpected error at exact MaxFormulaStringBytes: %v", err)
	}
	if s, ok := got.(string); !ok || len(s) != MaxFormulaStringBytes {
		t.Fatalf("CONCAT exact boundary len = %d, want %d", len(s), MaxFormulaStringBytes)
	}

	// Template interpolation (top-level template and string literal in expression) exceeding 1 MiB
	if _, err := Evaluate(`{{half}}-{{half}}`, ctx); err == nil {
		t.Fatalf("expected oversized top-level template interpolation to return an error")
	}
	if _, err := Evaluate(`UPPER("{{half}}-{{half}}")`, ctx); err == nil {
		t.Fatalf("expected oversized string literal template interpolation to return an error")
	}

	// Normal template still works
	tmplRes, err := Evaluate(`Hello {{name}}!`, ctx)
	if err != nil || tmplRes != "Hello world!" {
		t.Fatalf("normal template = (%v, %v), want (%q, nil)", tmplRes, err, "Hello world!")
	}
}

func TestEvaluate_SubstringIntegerOverflow(t *testing.T) {
	s := strings.Repeat("x", 2048)
	ctx := &EvalContext{
		Values: map[string]any{
			"s":            s,
			"maxMinus500":  math.MaxInt - 500,
			"maxMinus1024": math.MaxInt - 1024,
		},
	}

	// Must not panic on start=1024, length=math.MaxInt-500 or math.MaxInt-1024
	for _, key := range []string{"maxMinus500", "maxMinus1024"} {
		got, err := Evaluate(`SUBSTRING({{s}}, 1024, {{`+key+`}})`, ctx)
		if err != nil {
			t.Fatalf("SUBSTRING with %s unexpected error: %v", key, err)
		}
		if got != s[1024:] {
			t.Fatalf("SUBSTRING with %s len = %d, want %d", key, len(ToString(got)), len(s[1024:]))
		}
	}

	// Literal huge length in formula
	got, err := Evaluate(`SUBSTRING({{s}}, 1024, 9223372036854774784)`, ctx)
	if err != nil {
		t.Fatalf("SUBSTRING literal huge length unexpected error: %v", err)
	}
	if got != s[1024:] {
		t.Fatalf("SUBSTRING literal huge length len = %d, want %d", len(ToString(got)), len(s[1024:]))
	}

	// Normal SUBSTRING edge cases
	if got, err := Evaluate(`SUBSTRING("hello world", -2, 5)`, ctx); err != nil || got != "hello" {
		t.Fatalf("SUBSTRING negative start = (%v, %v), want hello", got, err)
	}
	if got, err := Evaluate(`SUBSTRING("hello", 10, 5)`, ctx); err != nil || got != "" {
		t.Fatalf("SUBSTRING start >= len = (%v, %v), want empty", got, err)
	}
	if got, err := Evaluate(`SUBSTRING("hello", 1, 0)`, ctx); err != nil || got != "" {
		t.Fatalf("SUBSTRING zero length = (%v, %v), want empty", got, err)
	}
}

func TestQA06SignedOperand(t *testing.T) {
	ctx := &EvalContext{Values: map[string]any{"employees": float64(150)}}
	for _, tc := range []struct {
		expr string
		want any
	}{
		{"{{employees}}* -1", float64(-150)},
		{"{{employees}}*-1", float64(-150)},
		{"({{employees}} + 2) * (-1)", float64(-152)},
		{"{{employees}} / -2", float64(-75)},
		{"ID-{{employees}}", "ID-150"},
		{"8 / 2 * -3", float64(-12)},
		{"8 * -3 / 2", float64(-12)},
		{`CONCAT("A * -B ", {{employees}})`, "A * -B 150"},
	} {
		got, err := Evaluate(tc.expr, ctx)
		if err != nil || got != tc.want {
			t.Errorf("Evaluate(%q) = %#v, %v; want %#v", tc.expr, got, err, tc.want)
		}
	}
	v := validator.NewWithMetadata(map[string]string{"employees": "number"})
	for _, expr := range []string{"{{employees}} * -1", `CONCAT("ID-", {{employees}})`} {
		if result := v.Validate(expr); !result.Valid {
			t.Errorf("Validate(%q) = %v", expr, result.Errors)
		}
	}
	if _, err := Evaluate("{{employees}} *", ctx); err == nil {
		t.Error("missing operand was accepted")
	}
}
