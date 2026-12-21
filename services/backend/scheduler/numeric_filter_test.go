package scheduler

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestQA02NumericFilter(t *testing.T) {
	filter, err := ParseFilter(`{"advancedFilter":{"groups":[{"operator":"or","conditions":[{"columnId":"employees","operator":"greater_than","value":"100"}]}]}}`)
	require.NoError(t, err)
	numberText := "5000"
	var missing *string
	for _, tc := range []struct {
		value any
		want  bool
	}{
		{150, true}, {20, false}, {&numberText, true}, {100, false}, {nil, false},
		{100.125, true}, {-0.5, false}, {0, false}, {missing, false},
		{"100 people", false},
	} {
		require.Equal(t, tc.want, EvaluateFilterForRow(filter.AdvancedFilter, map[string]any{"employees": tc.value}, nil), "%#v", tc.value)
	}
}
