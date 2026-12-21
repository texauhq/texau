package utils

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestParseAdvancedFilter_Bounds(t *testing.T) {
	deep := `{"conditions":[]}`
	for range 20 {
		deep = `{"groups":[` + deep + `]}`
	}
	if _, err := ParseAdvancedFilter(deep); err == nil {
		t.Fatal("deep filter accepted")
	}
	vals, _ := json.Marshal(make([]int, 201))
	if _, err := ParseAdvancedFilter(`{"conditions":[{"columnId":"a","operator":"is_any_of","values":` + string(vals) + `}]}`); err == nil {
		t.Fatal("201 values accepted")
	}
	many := strings.Repeat(`{"columnId":"a","operator":"is_empty"},`, 51)
	if _, err := ParseAdvancedFilter(`{"conditions":[` + strings.TrimSuffix(many, ",") + `]}`); err == nil {
		t.Fatal("51 conditions accepted")
	}
	if _, err := ParseAdvancedFilter(`{"conditions":[{"columnId":"a","operator":"is_empty"}],"groups":[{"operator":"or","conditions":[{"columnId":"b","operator":"is_empty"}]}]}`); err != nil {
		t.Fatal(err)
	}
}
