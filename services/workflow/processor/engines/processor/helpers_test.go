package processor

import (
	"context"
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/mocks"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

func TestIsEmptyValue(t *testing.T) {
	tests := []struct {
		name  string
		value interface{}
		want  bool
	}{
		{"nil", nil, true},
		{"empty string", "", true},
		{"non-empty string", "hello", false},
		{"whitespace string treated non-empty", " ", false},
		{"empty map", map[string]interface{}{}, true},
		{"non-empty map", map[string]interface{}{"k": "v"}, false},
		{"empty slice", []interface{}{}, true},
		{"non-empty slice", []interface{}{"a"}, false},
		{"int value is not empty", 0, false},
		{"bool value is not empty", false, false},
		{"float value is not empty", 0.0, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, isEmptyValue(tt.value))
		})
	}
}

func TestSearchNotFoundInValue(t *testing.T) {
	e := &Engine{}

	tests := []struct {
		name  string
		value interface{}
		want  bool
	}{
		{
			name:  "status 404 as float",
			value: map[string]interface{}{"status": float64(404)},
			want:  true,
		},
		{
			name:  "status 404 as int",
			value: map[string]interface{}{"status": 404},
			want:  true,
		},
		{
			name:  "status 404 as string",
			value: map[string]interface{}{"status": "404"},
			want:  true,
		},
		{
			name:  "status 200 not found",
			value: map[string]interface{}{"status": float64(200)},
			want:  false,
		},
		{
			name:  "not_found string value",
			value: map[string]interface{}{"message": "not_found"},
			want:  true,
		},
		{
			name:  "not found with space",
			value: map[string]interface{}{"err": "Not Found"},
			want:  true,
		},
		{
			name:  "nested map with 404 status",
			value: map[string]interface{}{"error": map[string]interface{}{"status": float64(404)}},
			want:  true,
		},
		{
			name:  "array containing a 404 entry",
			value: []interface{}{map[string]interface{}{"status": float64(200)}, map[string]interface{}{"status": float64(404)}},
			want:  true,
		},
		{
			name:  "plain success map",
			value: map[string]interface{}{"result": "ok", "data": "value"},
			want:  false,
		},
		{
			name:  "primitive string value not searched at root",
			value: "not found",
			want:  false,
		},
		{
			name:  "long string containing 'not found' beyond 100 chars is ignored",
			value: map[string]interface{}{"description": "this is a very long not found message that should be ignored because it exceeds the one hundred char safety limit for heuristic matching to avoid false positives"},
			want:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, e.searchNotFoundInValue(tt.value))
		})
	}
}

func TestIsNotFoundInResponseBody_DelegatesToSearch(t *testing.T) {
	e := &Engine{}

	require.True(t, e.isNotFoundInResponseBody(map[string]interface{}{"status": 404}))
	require.False(t, e.isNotFoundInResponseBody(map[string]interface{}{"data": "ok"}))
}

func TestEngine_UniqueStrings(t *testing.T) {
	e := &Engine{}

	tests := []struct {
		name  string
		input []string
		want  []string
	}{
		{"empty", []string{}, []string{}},
		{"no duplicates", []string{"a", "b", "c"}, []string{"a", "b", "c"}},
		{"duplicates removed preserving order", []string{"a", "b", "a", "c", "b"}, []string{"a", "b", "c"}},
		{"empty string treated as value", []string{"", "a", ""}, []string{"", "a"}},
		{"all duplicates collapses to single", []string{"x", "x", "x"}, []string{"x"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, e.uniqueStrings(tt.input))
		})
	}
}

func TestEngine_IsInList(t *testing.T) {
	e := &Engine{}

	tests := []struct {
		name string
		id   string
		list string
		want bool
	}{
		{"id present single", "abc", "abc", true},
		{"id present in CSV", "abc", "xyz,abc,def", true},
		{"id present with spaces", "abc", "xyz, abc , def", true},
		{"id absent", "zzz", "xyz,abc,def", false},
		{"empty list returns false", "abc", "", false},
		{"empty id returns false", "", "abc,def", false},
		{"case sensitive — ABC vs abc", "ABC", "abc", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, e.isInList(tt.id, tt.list))
		})
	}
}

// TestIsIPAllowed_AdditionalRanges extends the IPv4 coverage in http_endpoint_test.go
// with IPv6 and carrier-grade-NAT cases not exercised by the existing suite.
func TestIsIPAllowed_AdditionalRanges(t *testing.T) {
	tests := []struct {
		name string
		ip   string
		want bool
	}{
		{"CGNAT (100.64/10)", "100.64.0.1", false},
		{"IPv6 loopback", "::1", false},
		{"IPv6 link-local", "fe80::1", false},
		{"IPv6 unique-local (fc00::/7)", "fc00::1", false},
		{"public IPv6 (Google DNS)", "2001:4860:4860::8888", true},
		{"documentation range 203.0.113", "203.0.113.5", false},
		{"TEST-NET-1 (192.0.2/24)", "192.0.2.1", false},
		{"TEST-NET-3 (198.51.100/24)", "198.51.100.1", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ip := net.ParseIP(tt.ip)
			require.NotNil(t, ip, "test precondition: IP must parse")
			require.Equal(t, tt.want, isIPAllowed(ip))
		})
	}
}

func TestNestCallbackUnderKey(t *testing.T) {
	t.Run("nests callback JSON under key on existing map", func(t *testing.T) {
		a := []byte(`{"existing":"value"}`)
		b := []byte(`{"callback":"data"}`)

		result := nestCallbackUnderKey(a, b, "webhookResponse")

		require.JSONEq(t, `{"existing":"value","webhookResponse":{"callback":"data"}}`, string(result))
	})

	t.Run("creates fresh map when a is empty", func(t *testing.T) {
		result := nestCallbackUnderKey(nil, []byte(`{"x":1}`), "resp")
		require.JSONEq(t, `{"resp":{"x":1}}`, string(result))
	})

	t.Run("creates fresh map when a is invalid JSON", func(t *testing.T) {
		result := nestCallbackUnderKey([]byte("not json"), []byte(`{"x":1}`), "resp")
		require.JSONEq(t, `{"resp":{"x":1}}`, string(result))
	})

	t.Run("b overwrites same key in a", func(t *testing.T) {
		a := []byte(`{"resp":"stale"}`)
		b := []byte(`{"fresh":true}`)

		result := nestCallbackUnderKey(a, b, "resp")
		require.JSONEq(t, `{"resp":{"fresh":true}}`, string(result))
	})

	t.Run("b not valid JSON leaves a unchanged", func(t *testing.T) {
		a := []byte(`{"existing":"value"}`)
		b := []byte("not json")

		result := nestCallbackUnderKey(a, b, "resp")
		require.JSONEq(t, `{"existing":"value"}`, string(result))
	})

	t.Run("non-object JSON value b is still nested", func(t *testing.T) {
		result := nestCallbackUnderKey([]byte(`{}`), []byte(`"scalar"`), "k")
		require.JSONEq(t, `{"k":"scalar"}`, string(result))
	})
}

func TestEngine_ApplyParameterTransforms(t *testing.T) {
	e := &Engine{}

	t.Run("nil param returns value unchanged", func(t *testing.T) {
		out := e.applyParameterTransforms("hello", nil)
		require.Equal(t, "hello", out)
	})

	t.Run("no transforms returns value unchanged", func(t *testing.T) {
		param := map[string]interface{}{"other": "field"}
		out := e.applyParameterTransforms("hello", param)
		require.Equal(t, "hello", out)
	})

	t.Run("empty transforms array returns value unchanged", func(t *testing.T) {
		param := map[string]interface{}{"transform": []interface{}{}}
		out := e.applyParameterTransforms("hello", param)
		require.Equal(t, "hello", out)
	})
}

func TestIsProcessorMultiOutputRegistryAction(t *testing.T) {
	tests := []struct {
		name     string
		registry *entities.ActionRegistry
		want     bool
	}{
		{
			name:     "nil registry",
			registry: nil,
			want:     false,
		},
		{
			name:     "empty labels",
			registry: &entities.ActionRegistry{},
			want:     false,
		},
		{
			name:     "missing flag",
			registry: &entities.ActionRegistry{ActionLabels: `{"other":true}`},
			want:     false,
		},
		{
			name:     "flag false",
			registry: &entities.ActionRegistry{ActionLabels: `{"isProcessorMultiOutput":false}`},
			want:     false,
		},
		{
			name:     "flag true",
			registry: &entities.ActionRegistry{ActionLabels: `{"isProcessorMultiOutput":true}`},
			want:     true,
		},
		{
			name:     "invalid json",
			registry: &entities.ActionRegistry{ActionLabels: `not-json`},
			want:     false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, isProcessorMultiOutputRegistryAction(tt.registry))
		})
	}
}

func TestProcessAPIResponse_MultiOutputParentDefersChildUpsert(t *testing.T) {
	dm := mocks.NewMockDataManager(t)
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	engine := &Engine{
		dataManager: dm,
		logger:      logger,
		config:      &entities.Config{},
	}

	req := &utils.ExecutionRequest{
		JobID:   "job-1",
		RowId:   "row-1",
		TableID: "source-table",
		UserID:  "user-1",
		Node: &entities.Node{
			ID: "processor-col",
			ColumnConfig: &entities.ColumnConfig{
				ActionID: "action-multi-output",
				OutputMapping: entities.FlexibleStringMap{
					"full_name": "child-col-1",
				},
			},
		},
	}

	rawResponse := `[{"name":"Alice"},{"name":"Bob"}]`
	actionRegistry := &entities.ActionRegistry{
		ActionLabels:          `{"isProcessorMultiOutput":true}`,
		OutputParameterSchema: `[{"name":"full_name","outputPath":"$[*].name"}]`,
	}

	result, err := engine.processAPIResponse(context.Background(), req, []byte(rawResponse), false, actionRegistry, nil)
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Equal(t, entities.CellStatusCompleted, result.Status)
	assert.Equal(t, rawResponse, result.Metadata["raw_response"])

	values, ok := result.Value.([]interface{})
	require.True(t, ok, "multi-output parent should keep the full parsed response")
	require.Len(t, values, 2)
	assert.Equal(t, map[string]interface{}{"name": "Alice"}, values[0])
	assert.Equal(t, map[string]interface{}{"name": "Bob"}, values[1])

	dm.AssertNotCalled(t, "BulkUpsertCells", mock.Anything, mock.Anything)
}
