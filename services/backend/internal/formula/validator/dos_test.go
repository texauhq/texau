package validator

import (
	"strings"
	"testing"
)

func TestValidate_DeepNestingReturnsError(t *testing.T) {
	for _, f := range []string{
		strings.Repeat("(", 4000) + "1" + strings.Repeat(")", 4000),
		strings.Repeat("-", 4000) + "1",
		strings.Repeat("IF(true,", 1000) + "1",
		strings.Repeat("1+", 6000) + "1",
	} {
		if New(nil).Validate(f).Valid {
			t.Fatalf("hostile formula accepted: %.20s", f)
		}
	}
	if !New(nil).Validate("(1+2)*3").Valid {
		t.Fatal("normal formula rejected")
	}
}
