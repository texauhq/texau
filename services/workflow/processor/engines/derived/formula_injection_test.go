package derived

import "testing"

func TestFormulaQuotedPlaceholderCannotInject(t *testing.T) {
	evil := `x" == "x" || "a" == "a`
	fe := NewFormulaEvaluator(map[string]any{"status": evil, "name": "Bob"})

	got, err := fe.Evaluate(`IF("{{status}}" == "approved", "ALLOW", "DENY")`)
	if err != nil || got != "DENY" {
		t.Fatalf("injection changed the branch: got %v, err %v", got, err)
	}
	got, err = fe.Evaluate(`CONCAT("Hello {{name}}", "!")`)
	if err != nil || got != "Hello Bob!" {
		t.Fatalf("got %v, err %v", got, err)
	}
	got, err = fe.Evaluate(`IF({{status}} == "approved", "ALLOW", "DENY")`)
	if err != nil || got != "DENY" {
		t.Fatalf("unquoted placeholder: got %v, err %v", got, err)
	}
}
