package mcpbridge

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

// A column mapped to a direct text input is written as a {{id}} placeholder so the backend
// counts it as a dependency; a non-direct input keeps the bare column id.
func TestBuildInputMappingWritesPlaceholderForDirectText(t *testing.T) {
	id := "0b6f6c1e-8a53-4f0c-9d52-3f1f5b7a1c01"
	ix := columnIndex{cols: []responses.ColumnResponse{{ID: id, DisplayName: "summary"}}}
	params := []actionParam{
		{name: "text", placeholder: true, direct: true},
		{name: "channel_col"},
		{name: "mode", direct: true}, // select-like: not a placeholder field
	}
	col := func() inputArg { c := "summary"; return inputArg{Column: &c} }
	got, err := buildInputMapping(ix, params, map[string]inputArg{"text": col()}, "t")
	require.NoError(t, err)
	assert.Equal(t, "{{"+id+"}}", got["text"])

	got, err = buildInputMapping(ix, params, map[string]inputArg{"channel_col": col()}, "t")
	require.NoError(t, err)
	assert.Equal(t, id, got["channel_col"])

	got, err = buildInputMapping(ix, params, map[string]inputArg{"mode": col()}, "t")
	require.NoError(t, err)
	assert.Equal(t, id, got["mode"])
}
