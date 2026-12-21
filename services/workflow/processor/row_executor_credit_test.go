package workflow

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseCreditsConsumed(t *testing.T) {
	tests := []struct {
		name     string
		metadata map[string]interface{}
		expected int
		ok       bool
	}{
		{
			name:     "nil metadata",
			metadata: nil,
			expected: 0,
			ok:       false,
		},
		{
			name:     "int credits",
			metadata: map[string]interface{}{"credits_consumed": 1200},
			expected: 1200,
			ok:       true,
		},
		{
			name:     "int64 credits",
			metadata: map[string]interface{}{"credits_consumed": int64(2500)},
			expected: 2500,
			ok:       true,
		},
		{
			name:     "float rounds down",
			metadata: map[string]interface{}{"credits_consumed": 1.4},
			expected: 1,
			ok:       true,
		},
		{
			name:     "float rounds up",
			metadata: map[string]interface{}{"credits_consumed": 1.5},
			expected: 2,
			ok:       true,
		},
		{
			name:     "unsupported type",
			metadata: map[string]interface{}{"credits_consumed": "100"},
			expected: 0,
			ok:       false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, ok := parseCreditsConsumed(tt.metadata)
			require.Equal(t, tt.ok, ok)
			require.Equal(t, tt.expected, result)
		})
	}
}
