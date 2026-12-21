package entities

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFlexibleStringMap_UnmarshalJSON_OldFormat(t *testing.T) {
	// Old format: plain string column UUID
	input := `{"email": "col-uuid-123", "name": "col-uuid-456"}`
	var m FlexibleStringMap
	err := json.Unmarshal([]byte(input), &m)
	require.NoError(t, err)
	assert.Equal(t, "col-uuid-123", m["email"])
	assert.Equal(t, "col-uuid-456", m["name"])
}

func TestFlexibleStringMap_UnmarshalJSON_NewCrossTableFormat(t *testing.T) {
	// New format: cross-table reference object
	input := `{
		"email": {"tableInstanceId": "tbl-uuid-abc", "columnId": "col-uuid-456"},
		"name": "col-uuid-same-table"
	}`
	var m FlexibleStringMap
	err := json.Unmarshal([]byte(input), &m)
	require.NoError(t, err)

	// Cross-table ref should be serialized as a JSON string (key order may vary)
	assert.Contains(t, m["email"], `"tableInstanceId":"tbl-uuid-abc"`)
	assert.Contains(t, m["email"], `"columnId":"col-uuid-456"`)
	// Same-table ref stays as plain string
	assert.Equal(t, "col-uuid-same-table", m["name"])
}

func TestFlexibleStringMap_UnmarshalJSON_MixedTypes(t *testing.T) {
	input := `{
		"email": "col-uuid-123",
		"count": 42,
		"active": true,
		"ref": {"tableInstanceId": "tbl-1", "columnId": "col-2"},
		"empty": null
	}`
	var m FlexibleStringMap
	err := json.Unmarshal([]byte(input), &m)
	require.NoError(t, err)

	assert.Equal(t, "col-uuid-123", m["email"])
	assert.Equal(t, "42", m["count"])
	assert.Equal(t, "true", m["active"])
	assert.Equal(t, `{"columnId":"col-2","tableInstanceId":"tbl-1"}`, m["ref"])
	assert.Equal(t, "", m["empty"])
}

func TestFlexibleStringMap_UnmarshalJSON_Null(t *testing.T) {
	var m FlexibleStringMap
	err := json.Unmarshal([]byte("null"), &m)
	require.NoError(t, err)
	assert.Nil(t, m)
}

func TestFlexibleStringMap_UnmarshalJSON_FloatNumbers(t *testing.T) {
	input := `{"rate": 3.14, "count": 100}`
	var m FlexibleStringMap
	err := json.Unmarshal([]byte(input), &m)
	require.NoError(t, err)
	assert.Equal(t, "3.14", m["rate"])
	assert.Equal(t, "100", m["count"])
}

func TestFlexibleStringMap_RoundTrip_CrossTableRef(t *testing.T) {
	// Verify cross-table ref survives unmarshal → remarshal
	input := `{"email":{"tableInstanceId":"tbl-abc","columnId":"col-def"}}`
	var m FlexibleStringMap
	err := json.Unmarshal([]byte(input), &m)
	require.NoError(t, err)

	// The value is a JSON string - verify it can be parsed back
	var ref struct {
		TableInstanceID string `json:"tableInstanceId"`
		ColumnID        string `json:"columnId"`
	}
	err = json.Unmarshal([]byte(m["email"]), &ref)
	require.NoError(t, err)
	assert.Equal(t, "tbl-abc", ref.TableInstanceID)
	assert.Equal(t, "col-def", ref.ColumnID)
}

func TestColumnConfig_InputMapping_BothFormats(t *testing.T) {
	// Full ColumnConfig with mixed input_mapping formats
	configJSON := `{
		"action_id": "action-123",
		"input_mapping": {
			"email": "col-uuid-same-table",
			"phone": {"tableInstanceId": "tbl-other", "columnId": "col-phone"}
		},
		"output_mapping": {
			"result": "col-uuid-output",
			"extra": {"tableInstanceId": "tbl-target", "columnId": "col-extra-out"}
		}
	}`
	var cfg ColumnConfig
	err := json.Unmarshal([]byte(configJSON), &cfg)
	require.NoError(t, err)

	assert.Equal(t, "action-123", cfg.ActionID)

	// Input mapping
	assert.Equal(t, "col-uuid-same-table", cfg.InputMapping["email"])
	assert.Contains(t, cfg.InputMapping["phone"], "tableInstanceId")

	// Output mapping - also supports cross-table format
	assert.Equal(t, "col-uuid-output", cfg.OutputMapping["result"])
	assert.Contains(t, cfg.OutputMapping["extra"], "tableInstanceId")
}

func TestColumnConfig_NonObjectOutputColumnFormatIsZero(t *testing.T) {
	cases := []struct {
		name   string
		format string
	}{
		{name: "string text", format: `"text"`},
		{name: "empty array", format: `[]`},
		{name: "null", format: `null`},
		{name: "number", format: `1`},
		{name: "bool", format: `true`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := `{
				"prompt_config": {
					"model_id": "model-1",
					"user_prompt": "summarise the row",
					"output_column_format": ` + tc.format + `
				}
			}`
			var cfg ColumnConfig
			err := json.Unmarshal([]byte(raw), &cfg)
			require.NoError(t, err)
			require.NotNil(t, cfg.PromptConfig)
			assert.Equal(t, "summarise the row", cfg.PromptConfig.UserPrompt)
			format := cfg.PromptConfig.OutputColumnFormat
			if format != nil {
				assert.Equal(t, OutputColumnFormat{}, *format)
			}
		})
	}
}

func TestColumnConfig_ObjectOutputColumnFormatDecodesResponseFormat(t *testing.T) {
	raw := `{
		"prompt_config": {
			"model_id": "model-1",
			"user_prompt": "summarise the row",
			"output_column_format": {
				"response_format": {
					"type": "json_schema",
					"json_schema": {"name": "answer", "schema": {"type": "object"}}
				}
			}
		}
	}`
	var cfg ColumnConfig
	err := json.Unmarshal([]byte(raw), &cfg)
	require.NoError(t, err)
	require.NotNil(t, cfg.PromptConfig)
	require.NotNil(t, cfg.PromptConfig.OutputColumnFormat)
	require.NotNil(t, cfg.PromptConfig.OutputColumnFormat.ResponseFormat)
	assert.Equal(t, "json_schema", cfg.PromptConfig.OutputColumnFormat.ResponseFormat.Type)
	require.NotNil(t, cfg.PromptConfig.OutputColumnFormat.ResponseFormat.JSONSchema)
	assert.Equal(t, "answer", cfg.PromptConfig.OutputColumnFormat.ResponseFormat.JSONSchema.Name)
}

func TestEffectiveRateLimitPerMinute(t *testing.T) {
	for in, want := range map[int]int{0: 60, -5: 1, 1: 1, 100: 100, 600: 600, 9999: 600} {
		if got := (&HTTPEndpointConfig{RateLimitPerMinute: in}).EffectiveRateLimitPerMinute(); got != want {
			t.Errorf("in=%d got %d want %d", in, got, want)
		}
	}
	var nilCfg *HTTPEndpointConfig
	if nilCfg.EffectiveRateLimitPerMinute() != 60 {
		t.Error("nil should default to 60")
	}
}
