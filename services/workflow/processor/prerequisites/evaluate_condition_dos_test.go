package prerequisites

import (
	"strings"
	"testing"
	"time"
)

func TestTokenize_RejectsOversizedAndStaysLinear(t *testing.T) {
	e := NewEvaluator()
	if err := e.ValidateCondition(strings.Repeat("(", MaxConditionLength+1)); err == nil {
		t.Fatal("oversized condition accepted")
	}
	start := time.Now()
	_ = e.ValidateCondition(strings.Repeat("(", MaxConditionLength))
	if d := time.Since(start); d > 200*time.Millisecond {
		t.Fatalf("tokenize too slow: %v", d)
	}
	if err := e.ValidateCondition("{{a}} == 'x' && {{b}} != null"); err != nil {
		t.Fatal(err)
	}
}
