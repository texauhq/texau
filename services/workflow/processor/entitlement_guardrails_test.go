package workflow

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMaxCellPayloadBytesForPlan(t *testing.T) {
	assert.Equal(t, 32*1024, MaxCellPayloadBytesForPlan("trial_plan", 0))
	assert.Equal(t, 64*1024, MaxCellPayloadBytesForPlan("platform_plan", 0))
	assert.Equal(t, 128*1024, MaxCellPayloadBytesForPlan("cloud_plan", 0))
	assert.Equal(t, 512*1024, MaxCellPayloadBytesForPlan("enterprise_plan", 0))
	assert.Equal(t, 0, MaxCellPayloadBytesForPlan("self_host_plan", 64*1024))
	assert.Equal(t, 99999, MaxCellPayloadBytesForPlan("platform_plan", 99999))
	assert.Equal(t, 0, MaxCellPayloadBytesForPlan("", 0))
	assert.Equal(t, 0, MaxCellPayloadBytesForPlan("legacy_growth", 0))
}

func TestCapCellPayload_AndCapTextPayload(t *testing.T) {
	small := `{"ok":true}`
	got, truncated := CapCellPayload(small, 64*1024)
	assert.False(t, truncated)
	assert.Equal(t, small, got)

	// Unlimited (maxBytes == 0) never truncates.
	huge := strings.Repeat("é", 40000)
	got, truncated = CapCellPayload(huge, 0)
	assert.False(t, truncated)
	assert.Equal(t, huge, got)

	// Oversized JSON payload returns valid UTF-8 JSON sentinel <= maxBytes.
	maxBytes := 2048
	got, truncated = CapCellPayload(huge, maxBytes)
	assert.True(t, truncated)
	assert.LessOrEqual(t, len(got), maxBytes)
	assert.True(t, utf8.ValidString(got))

	var parsed map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(got), &parsed))
	assert.Equal(t, true, parsed["_truncated"])
	assert.Equal(t, float64(len(huge)), parsed["_original_bytes"])

	// Plain text cap keeps valid UTF-8 and suffix.
	txt, txtTrunc := CapTextPayload(strings.Repeat("é", 100), 50)
	assert.True(t, txtTrunc)
	assert.LessOrEqual(t, len(txt), 50)
	assert.True(t, utf8.ValidString(txt))
}
