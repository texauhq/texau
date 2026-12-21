package data

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProcessorConfigKeepsExpandResults(t *testing.T) {
	off := false
	actionID := "action-1"
	cfg := &ColumnConfig{ActionID: &actionID, ExpandResults: &off}

	single, err := buildProcessorConfig(cfg, "col", nil, "", nil, false)
	require.NoError(t, err)
	assert.Equal(t, false, single["expand_results"])

	multi := buildMultiOutputParentProcessorConfig(cfg, "col", map[string]string{}, nil, "", nil)
	assert.Equal(t, false, multi["expand_results"])

	cfg.ExpandResults = nil
	multi = buildMultiOutputParentProcessorConfig(cfg, "col", map[string]string{}, nil, "", nil)
	assert.NotContains(t, multi, "expand_results")
}
