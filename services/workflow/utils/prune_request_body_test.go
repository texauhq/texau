package utils

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPruneRequestBody_DropsEmptyFilterWrappers(t *testing.T) {
	body := map[string]interface{}{
		"account": map[string]interface{}{
			"name":   map[string]interface{}{"any": map[string]interface{}{"include": map[string]interface{}{"mode": "SMART", "content": []interface{}{""}}}},
			"domain": map[string]interface{}{"any": map[string]interface{}{"include": []interface{}{"acme.com"}}},
		},
		"size": 10,
	}
	require.Equal(t, map[string]interface{}{
		"account": map[string]interface{}{
			"domain": map[string]interface{}{"any": map[string]interface{}{"include": []interface{}{"acme.com"}}},
		},
		"size": 10,
	}, PruneRequestBody(body, true))
}
