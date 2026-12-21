package validator

import "testing"

func TestSyntaxErrorPosition(t *testing.T) {
	for _, formula := range []string{"1 +\n  )", "(1 \n  2", "1  \n  2"} {
		result := New(nil).Validate(formula)
		if len(result.Errors) == 0 {
			t.Fatalf("no syntax error for %q", formula)
		}
		e := result.Errors[0]
		if e.Line != 2 || e.Column != 3 || e.Position != 6 {
			t.Errorf("%q: %+v", formula, e)
		}
	}
}
