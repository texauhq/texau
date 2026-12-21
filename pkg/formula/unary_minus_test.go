package formula

import (
	"strings"
	"testing"

	"github.com/texauhq/texau-v3-workflows/pkg/formula/validator"
)

func TestUnaryMinusOnColumnReference(t *testing.T) {
	cases := []struct {
		name string
		val  any
		want any
	}{
		{"positive", 150.0, -150.0},
		{"negative", -3.0, 3.0},
		{"numeric string", "150", -150.0},
		{"empty cell nil", nil, nil},
		{"empty cell string", "", nil},
		{"whitespace cell", "  ", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Evaluate(`-{{Num}}`, &EvalContext{Values: map[string]any{"Num": tc.val}})
			if err != nil || got != tc.want {
				t.Fatalf("got %#v, %v; want %#v", got, err, tc.want)
			}
		})
	}
	// Text cells keep the old template meaning, so "- {{name}}" bullets still work.
	if got, err := Evaluate(`- {{Num}}`, &EvalContext{Values: map[string]any{"Num": "abc"}}); err != nil || got != "- abc" {
		t.Fatalf("got %#v, %v; want \"- abc\"", got, err)
	}
	if _, err := Evaluate(`-{{Num}} * 2`, &EvalContext{Values: map[string]any{"Num": "abc"}}); err == nil {
		t.Fatal("non-numeric operand inside arithmetic must be an error")
	}
}

func TestNonNumberErrorNamesColumn(t *testing.T) {
	ctx := &EvalContext{
		Values:      map[string]any{"c1": "abc"},
		ColumnNames: map[string]string{"c1": "TextNum"},
	}
	_, err := Evaluate(`{{c1}} + 1`, ctx)
	if err == nil || !strings.Contains(err.Error(), "'TextNum'") || !strings.Contains(err.Error(), "not a number") {
		t.Fatalf("got %v", err)
	}
	_, err = Evaluate(`-{{c1}} * 2`, ctx)
	if err == nil || !strings.Contains(err.Error(), "'TextNum'") {
		t.Fatalf("got %v", err)
	}
	// A long cell value is clipped, not copied whole into every row's error.
	ctx.Values["c1"] = strings.Repeat("é", 5000)
	_, err = Evaluate(`{{c1}} + 1`, ctx)
	if err == nil || len(err.Error()) > 300 || !strings.Contains(err.Error(), "...") {
		t.Fatalf("long value not clipped: %d bytes", len(err.Error()))
	}
}

func TestValidatorUsesDisplayNames(t *testing.T) {
	v := validator.NewWithMetadata(map[string]string{"01a27dcc": "text"})
	v.SetDisplayNames(map[string]string{"01a27dcc": "TextNum"})
	res := v.Validate(`{{01a27dcc}} + 1`)
	if res.Valid {
		t.Fatal("expected type error")
	}
	for _, e := range res.Errors {
		if strings.Contains(e.Message, "01a27dcc") || !strings.Contains(e.Message, "'TextNum'") {
			t.Fatalf("message should use display name: %s", e.Message)
		}
	}
}
