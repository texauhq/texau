package datasource

import (
	"context"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/processor/engines"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

func newTestEngine() *Engine {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	return NewEngine(nil, nil, nil, nil, logger, nil)
}

func TestHTTPError_Error(t *testing.T) {
	tests := []struct {
		name       string
		httpError  *engines.HTTPError
		wantString string
	}{
		{
			name: "basic 404 error",
			httpError: &engines.HTTPError{
				StatusCode: 404,
				Message:    "Resource not found",
				Body:       `{"error": "not found"}`,
			},
			wantString: "Resource not found",
		},
		{
			name: "500 server error",
			httpError: &engines.HTTPError{
				StatusCode: 500,
				Message:    "Internal server error",
				Body:       `{"error": "server error"}`,
			},
			wantString: "Internal server error",
		},
		{
			name: "401 unauthorized",
			httpError: &engines.HTTPError{
				StatusCode: 401,
				Message:    "Unauthorized: Invalid API key",
				Body:       "",
			},
			wantString: "Unauthorized: Invalid API key",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.httpError.Error()
			if result != tt.wantString {
				t.Errorf("HTTPError.Error() = %q, want %q", result, tt.wantString)
			}
		})
	}
}

func TestIsEmptyValue(t *testing.T) {
	tests := []struct {
		name     string
		value    interface{}
		expected bool
	}{
		{
			name:     "nil value",
			value:    nil,
			expected: true,
		},
		{
			name:     "empty string",
			value:    "",
			expected: true,
		},
		{
			name:     "non-empty string",
			value:    "test",
			expected: false,
		},
		{
			name:     "empty object",
			value:    map[string]interface{}{},
			expected: true,
		},
		{
			name:     "non-empty object",
			value:    map[string]interface{}{"key": "value"},
			expected: false,
		},
		{
			name:     "empty array",
			value:    []interface{}{},
			expected: true,
		},
		{
			name:     "non-empty array",
			value:    []interface{}{1, 2, 3},
			expected: false,
		},
		{
			name:     "number zero",
			value:    0,
			expected: false,
		},
		{
			name:     "number non-zero",
			value:    42,
			expected: false,
		},
		{
			name:     "boolean false",
			value:    false,
			expected: false,
		},
		{
			name:     "boolean true",
			value:    true,
			expected: false,
		},
		{
			name:     "whitespace string",
			value:    "   ",
			expected: false, // Only empty string "", not whitespace
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isEmptyValue(tt.value)
			if result != tt.expected {
				t.Errorf("isEmptyValue(%v) = %v, want %v", tt.value, result, tt.expected)
			}
		})
	}
}

func TestEngine_GetType(t *testing.T) {
	// Create engine with NewEngine to avoid nil pointer issues
	engine := NewEngine(nil, nil, nil, nil, nil, nil)

	got := engine.GetType()
	want := "datasource"

	if got != want {
		t.Errorf("GetType() = %q, want %q", got, want)
	}
}

func TestEngine_Validate(t *testing.T) {
	// Create engine with NewEngine to avoid nil pointer issues
	engine := NewEngine(nil, nil, nil, nil, nil, nil)

	tests := []struct {
		name    string
		node    *entities.Node
		wantErr bool
	}{
		{
			name: "valid node with action_id",
			node: &entities.Node{
				ID:   "col1",
				Type: "datasource",
				ColumnConfig: &entities.ColumnConfig{
					ActionID: "action-123",
				},
			},
			wantErr: false,
		},
		{
			name: "node without config",
			node: &entities.Node{
				ID:           "col2",
				Type:         "datasource",
				ColumnConfig: nil,
			},
			wantErr: true,
		},
		{
			name: "node with empty action_id",
			node: &entities.Node{
				ID:   "col3",
				Type: "datasource",
				ColumnConfig: &entities.ColumnConfig{
					ActionID: "",
				},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := engine.Validate(tt.node)
			if (err != nil) != tt.wantErr {
				t.Errorf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestOffsetPaginationStrategy_ApplyPagination(t *testing.T) {
	strategy := &OffsetPaginationStrategy{}

	tests := []struct {
		name        string
		offset      int
		limit       int
		expectKey   string
		expectValue string
	}{
		{
			name:        "basic offset and limit",
			offset:      0,
			limit:       10,
			expectKey:   "offset",
			expectValue: "0",
		},
		{
			name:        "non-zero offset",
			offset:      20,
			limit:       10,
			expectKey:   "offset",
			expectValue: "20",
		},
		{
			name:        "large offset",
			offset:      1000,
			limit:       50,
			expectKey:   "offset",
			expectValue: "1000",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			queryParams := make(map[string]string)
			strategy.ApplyPagination(queryParams, tt.offset, tt.limit)

			if queryParams["offset"] != tt.expectValue {
				t.Errorf("offset = %q, want %q", queryParams["offset"], tt.expectValue)
			}
			if queryParams["limit"] == "" {
				t.Error("limit was not set")
			}
		})
	}
}

func TestCursorPaginationStrategy_ApplyPagination(t *testing.T) {
	strategy := &CursorPaginationStrategy{}

	queryParams := make(map[string]string)
	strategy.ApplyPagination(queryParams, 0, 10)

	// Cursor strategy doesn't set cursor directly, it's handled via templates
	// Just verify it doesn't panic - no further validation needed
}

func TestBuildHTTPRequest_PaginatedRequestValidatesLimitAgainstSchema(t *testing.T) {
	engine := newTestEngine()
	req := &utils.ExecutionRequest{
		Node: &entities.Node{
			ID:           "datasource-col",
			ColumnConfig: &entities.ColumnConfig{},
		},
	}

	actionRegistry := &entities.ActionRegistry{
		InputParameterSchema: `[{"name":"limit","type":"number","pattern":"^(?!0+$)\\d+(?:00|50)$"}]`,
	}
	actionConfig := map[string]interface{}{
		"url":    "https://api.test/users",
		"method": "POST",
		"body": map[string]interface{}{
			"limit": "{{limit}}",
		},
	}

	httpReq, err := engine.buildHTTPRequest(context.Background(), req, actionConfig, nil, nil, nil, actionRegistry, 0, "", 23)
	require.Nil(t, httpReq)
	require.Error(t, err)

	validationErr, ok := err.(*utils.ValidationError)
	require.True(t, ok)
	require.Equal(t, "validation_failed", validationErr.Message)
	require.Contains(t, validationErr.Errors, "limit")
}

func TestBuildHTTPRequest_PagePaginationSupportsZeroBasedIndex(t *testing.T) {
	engine := newTestEngine()
	req := &utils.ExecutionRequest{
		Node: &entities.Node{
			ID:           "datasource-col",
			ColumnConfig: &entities.ColumnConfig{},
		},
		PaginationConfig: &entities.PaginationConfig{
			Type:           "page",
			PageSize:       50,
			ZeroBasedIndex: true,
		},
	}

	actionConfig := map[string]interface{}{
		"url":    "https://api.test/users/{{page}}",
		"method": "POST",
		"body": map[string]interface{}{
			"page": "{{page}}",
			"size": "{{limit}}",
		},
	}

	httpReq, err := engine.buildHTTPRequest(context.Background(), req, actionConfig, nil, nil, nil, &entities.ActionRegistry{}, 0, "", 50)
	require.NoError(t, err)
	require.Equal(t, "https://api.test/users/0", httpReq.URL.Scheme+"://"+httpReq.URL.Host+httpReq.URL.Path)

	bodyBytes, err := io.ReadAll(httpReq.Body)
	require.NoError(t, err)
	require.JSONEq(t, `{"page":0,"size":50}`, string(bodyBytes))
}

func TestTemplatePaginationStrategy_ApplyPagination(t *testing.T) {
	strategy := &TemplatePaginationStrategy{}

	queryParams := make(map[string]string)
	strategy.ApplyPagination(queryParams, 20, 10)

	// Template strategy doesn't modify queryParams directly
	// All pagination params must be in action config via templates
	// Just verify it doesn't panic - no further validation needed
}

func TestHTTPError_AsError(t *testing.T) {
	// Test that HTTPError implements error interface
	var _ error = (*engines.HTTPError)(nil)

	httpErr := &engines.HTTPError{
		StatusCode: 404,
		Message:    "Not Found",
		Body:       "{}",
	}

	// Should be usable as error
	var err error = httpErr
	if err.Error() != "Not Found" {
		t.Errorf("HTTPError as error: Error() = %q, want %q", err.Error(), "Not Found")
	}
}

func TestNewEngine(t *testing.T) {
	// Test that NewEngine creates an engine with proper initialization
	engine := NewEngine(nil, nil, nil, nil, nil, nil)

	if engine == nil {
		t.Fatal("NewEngine() returned nil")
	}

	if engine.httpClient == nil {
		t.Error("NewEngine() did not initialize httpClient")
	}

	if engine.credentialsHelper == nil {
		t.Error("NewEngine() did not initialize credentialsHelper")
	}

	if engine.authHelper == nil {
		t.Error("NewEngine() did not initialize authHelper")
	}

	// Verify GetType works on new engine
	if engine.GetType() != "datasource" {
		t.Errorf("NewEngine().GetType() = %q, want %q", engine.GetType(), "datasource")
	}
}

func TestPaginationStrategies_Interface(t *testing.T) {
	// Test that all strategies implement PaginationStrategy interface
	var _ PaginationStrategy = (*OffsetPaginationStrategy)(nil)
	var _ PaginationStrategy = (*CursorPaginationStrategy)(nil)
	var _ PaginationStrategy = (*TemplatePaginationStrategy)(nil)

	// Test that they all have the ApplyPagination method
	offset := &OffsetPaginationStrategy{}
	cursor := &CursorPaginationStrategy{}
	template := &TemplatePaginationStrategy{}

	queryParams := make(map[string]string)

	// Should not panic
	offset.ApplyPagination(queryParams, 0, 10)
	cursor.ApplyPagination(queryParams, 0, 10)
	template.ApplyPagination(queryParams, 0, 10)
}

func TestEngine_ExtractCreditsFromPricing(t *testing.T) {
	engine := NewEngine(nil, nil, nil, nil, nil, nil)

	tests := []struct {
		name            string
		pricingJSON     string
		fromCache       bool
		expectedCredits int
	}{
		{
			name:            "valid pricing config with credits",
			pricingJSON:     `{"credits":{"basic":10}}`,
			fromCache:       false,
			expectedCredits: 10000,
		},
		{
			name:            "valid pricing config with high credits",
			pricingJSON:     `{"credits":{"basic":100}}`,
			fromCache:       false,
			expectedCredits: 100000,
		},
		{
			name:            "from cache returns zero credits",
			pricingJSON:     `{"credits":{"basic":50}}`,
			fromCache:       true,
			expectedCredits: 0,
		},
		{
			name:            "empty pricing config",
			pricingJSON:     "",
			fromCache:       false,
			expectedCredits: 0,
		},
		{
			name:            "invalid JSON",
			pricingJSON:     `{invalid json}`,
			fromCache:       false,
			expectedCredits: 0,
		},
		{
			name:            "missing credits field",
			pricingJSON:     `{"other":"field"}`,
			fromCache:       false,
			expectedCredits: 0,
		},
		{
			name:            "missing basic field",
			pricingJSON:     `{"credits":{"premium":20}}`,
			fromCache:       false,
			expectedCredits: 0,
		},
		{
			name:            "credits as string",
			pricingJSON:     `{"credits":{"basic":"not a number"}}`,
			fromCache:       false,
			expectedCredits: 0,
		},
		{
			name:            "zero credits",
			pricingJSON:     `{"credits":{"basic":0}}`,
			fromCache:       false,
			expectedCredits: 0,
		},
		{
			name:            "negative credits (treated as float to int)",
			pricingJSON:     `{"credits":{"basic":-5}}`,
			fromCache:       false,
			expectedCredits: -5000,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := engine.extractCreditsFromPricing(tt.pricingJSON, tt.fromCache)
			if result != tt.expectedCredits {
				t.Errorf("extractCreditsFromPricing() = %d, want %d", result, tt.expectedCredits)
			}
		})
	}
}

func TestDeterminePaginationStrategy(t *testing.T) {
	engine := newTestEngine()
	ctx := context.Background()

	tests := []struct {
		name           string
		actionConfig   map[string]interface{}
		pagConfig      *entities.PaginationConfig
		wantType       string // "offset", "cursor", "template", "nil"
		wantErr        bool
		wantErrContain string
		// For offset strategy
		wantOffsetParam string
		wantLimitParam  string
	}{
		{
			name:           "cursor strategy with custom limit param",
			actionConfig:   map[string]interface{}{"paginationStrategy": "cursor"},
			pagConfig:      &entities.PaginationConfig{LimitParam: "first"},
			wantType:       "cursor",
			wantLimitParam: "first",
		},
		{
			name:            "offset strategy with custom params",
			actionConfig:    map[string]interface{}{"paginationStrategy": "offset"},
			pagConfig:       &entities.PaginationConfig{PaginationParam: "skip", LimitParam: "top"},
			wantType:        "offset",
			wantOffsetParam: "skip",
			wantLimitParam:  "top",
		},
		{
			name:         "template strategy",
			actionConfig: map[string]interface{}{"paginationStrategy": "template"},
			pagConfig:    nil,
			wantType:     "template",
		},
		{
			name:           "unknown strategy returns error",
			actionConfig:   map[string]interface{}{"paginationStrategy": "graphql"},
			pagConfig:      nil,
			wantErr:        true,
			wantErrContain: "unknown pagination strategy 'graphql'",
		},
		{
			name:         "no strategy key returns nil",
			actionConfig: map[string]interface{}{"url": "https://api.com"},
			pagConfig:    nil,
			wantType:     "nil",
		},
		{
			name:         "empty action config returns nil",
			actionConfig: map[string]interface{}{},
			pagConfig:    nil,
			wantType:     "nil",
		},
		{
			name:            "nil pagconfig with offset strategy uses empty params",
			actionConfig:    map[string]interface{}{"paginationStrategy": "offset"},
			pagConfig:       nil,
			wantType:        "offset",
			wantOffsetParam: "",
			wantLimitParam:  "",
		},
		{
			name:           "cursor strategy with nil pagconfig",
			actionConfig:   map[string]interface{}{"paginationStrategy": "cursor"},
			pagConfig:      nil,
			wantType:       "cursor",
			wantLimitParam: "",
		},
		{
			name:         "non-string strategy value returns nil",
			actionConfig: map[string]interface{}{"paginationStrategy": 123},
			pagConfig:    nil,
			wantType:     "nil",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			strategy, err := engine.determinePaginationStrategy(ctx, tt.actionConfig, tt.pagConfig)

			if tt.wantErr {
				assert.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErrContain)
				assert.Nil(t, strategy)
				return
			}

			assert.NoError(t, err)

			switch tt.wantType {
			case "nil":
				assert.Nil(t, strategy)
			case "cursor":
				cs, ok := strategy.(*CursorPaginationStrategy)
				assert.True(t, ok, "expected *CursorPaginationStrategy, got %T", strategy)
				assert.Equal(t, tt.wantLimitParam, cs.LimitParam)
			case "offset":
				os, ok := strategy.(*OffsetPaginationStrategy)
				assert.True(t, ok, "expected *OffsetPaginationStrategy, got %T", strategy)
				assert.Equal(t, tt.wantOffsetParam, os.OffsetParam)
				assert.Equal(t, tt.wantLimitParam, os.LimitParam)
			case "template":
				_, ok := strategy.(*TemplatePaginationStrategy)
				assert.True(t, ok, "expected *TemplatePaginationStrategy, got %T", strategy)
			}
		})
	}
}

func TestExtractNextCursor(t *testing.T) {
	engine := newTestEngine()
	ctx := context.Background()

	tests := []struct {
		name         string
		responseJSON interface{}
		pagConfig    *entities.PaginationConfig
		wantCursor   string
	}{
		{
			name:         "nil config returns empty",
			responseJSON: map[string]interface{}{"data": "test"},
			pagConfig:    nil,
			wantCursor:   "",
		},
		{
			name:         "empty next_value_path returns empty",
			responseJSON: map[string]interface{}{"data": "test"},
			pagConfig:    &entities.PaginationConfig{NextValuePath: ""},
			wantCursor:   "",
		},
		{
			name: "valid nested cursor extraction",
			responseJSON: map[string]interface{}{
				"paging": map[string]interface{}{
					"next": map[string]interface{}{
						"after": "abc123",
					},
				},
			},
			pagConfig:  &entities.PaginationConfig{NextValuePath: "$.paging.next.after"},
			wantCursor: "abc123",
		},
		{
			name: "numeric cursor converted to string",
			responseJSON: map[string]interface{}{
				"meta": map[string]interface{}{
					"next_page": float64(42),
				},
			},
			pagConfig:  &entities.PaginationConfig{NextValuePath: "$.meta.next_page"},
			wantCursor: "42",
		},
		{
			name: "path exists but value missing",
			responseJSON: map[string]interface{}{
				"paging": map[string]interface{}{},
			},
			pagConfig:  &entities.PaginationConfig{NextValuePath: "$.paging.next.after"},
			wantCursor: "",
		},
		{
			name:         "invalid jsonpath returns empty",
			responseJSON: map[string]interface{}{"data": "test"},
			pagConfig:    &entities.PaginationConfig{NextValuePath: "$[[[invalid"},
			wantCursor:   "",
		},
		{
			name: "null value at path returns empty",
			responseJSON: map[string]interface{}{
				"paging": map[string]interface{}{
					"next": map[string]interface{}{
						"after": nil,
					},
				},
			},
			pagConfig:  &entities.PaginationConfig{NextValuePath: "$.paging.next.after"},
			wantCursor: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cursor, err := engine.extractNextCursor(ctx, tt.responseJSON, tt.pagConfig)
			assert.NoError(t, err)
			assert.Equal(t, tt.wantCursor, cursor)
		})
	}
}

func TestOffsetPaginationStrategy_CustomParams(t *testing.T) {
	tests := []struct {
		name        string
		strategy    OffsetPaginationStrategy
		preExisting map[string]string
		offset      int
		limit       int
		wantParams  map[string]string
	}{
		{
			name:        "custom param names",
			strategy:    OffsetPaginationStrategy{OffsetParam: "skip", LimitParam: "top"},
			preExisting: map[string]string{},
			offset:      20,
			limit:       10,
			wantParams:  map[string]string{"skip": "20", "top": "10"},
		},
		{
			name:        "pre-existing offset not overwritten",
			strategy:    OffsetPaginationStrategy{},
			preExisting: map[string]string{"offset": "999"},
			offset:      20,
			limit:       10,
			wantParams:  map[string]string{"offset": "999", "limit": "10"},
		},
		{
			name:        "pre-existing limit not overwritten",
			strategy:    OffsetPaginationStrategy{},
			preExisting: map[string]string{"limit": "50"},
			offset:      0,
			limit:       10,
			wantParams:  map[string]string{"offset": "0", "limit": "50"},
		},
		{
			name:        "both pre-existing preserved",
			strategy:    OffsetPaginationStrategy{},
			preExisting: map[string]string{"offset": "5", "limit": "50"},
			offset:      0,
			limit:       10,
			wantParams:  map[string]string{"offset": "5", "limit": "50"},
		},
		{
			name:        "custom name pre-existing preserved",
			strategy:    OffsetPaginationStrategy{OffsetParam: "skip", LimitParam: "top"},
			preExisting: map[string]string{"skip": "100"},
			offset:      0,
			limit:       25,
			wantParams:  map[string]string{"skip": "100", "top": "25"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			queryParams := make(map[string]string)
			for k, v := range tt.preExisting {
				queryParams[k] = v
			}
			tt.strategy.ApplyPagination(queryParams, tt.offset, tt.limit)
			assert.Equal(t, tt.wantParams, queryParams)
		})
	}
}

func TestCursorPaginationStrategy_CustomParams(t *testing.T) {
	tests := []struct {
		name        string
		strategy    CursorPaginationStrategy
		preExisting map[string]string
		offset      int
		limit       int
		wantParams  map[string]string
	}{
		{
			name:        "default limit param",
			strategy:    CursorPaginationStrategy{},
			preExisting: map[string]string{},
			offset:      0,
			limit:       10,
			wantParams:  map[string]string{"limit": "10"},
		},
		{
			name:        "custom limit param",
			strategy:    CursorPaginationStrategy{LimitParam: "first"},
			preExisting: map[string]string{},
			offset:      0,
			limit:       25,
			wantParams:  map[string]string{"first": "25"},
		},
		{
			name:        "pre-existing limit not overwritten",
			strategy:    CursorPaginationStrategy{},
			preExisting: map[string]string{"limit": "50"},
			offset:      0,
			limit:       10,
			wantParams:  map[string]string{"limit": "50"},
		},
		{
			name:        "offset param not set by cursor strategy",
			strategy:    CursorPaginationStrategy{},
			preExisting: map[string]string{},
			offset:      100,
			limit:       10,
			wantParams:  map[string]string{"limit": "10"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			queryParams := make(map[string]string)
			for k, v := range tt.preExisting {
				queryParams[k] = v
			}
			tt.strategy.ApplyPagination(queryParams, tt.offset, tt.limit)
			assert.Equal(t, tt.wantParams, queryParams)
		})
	}
}

func TestExecute_WebhookColumnReturnsUTCReceiptTime(t *testing.T) {
	e := newTestEngine()
	res, err := e.Execute(context.Background(), &utils.ExecutionRequest{
		Node:  &entities.Node{ID: "col1", WebhookID: "wh1"},
		RowId: "row1",
	})
	require.NoError(t, err)
	require.Equal(t, entities.CellStatusCompleted, res.Status)
	// Same format the backend writes on ingest (services/backend/services/webhook_events.go).
	assert.Regexp(t, ` UTC$`, res.Value)
	assert.NotContains(t, res.Value, "GMT-07:00")
}

// A GET whose action config carries an empty "body" must not send "{}".
func TestBuildHTTPRequest_GetWithEmptyBodySendsNoBody(t *testing.T) {
	engine := newTestEngine()
	req := &utils.ExecutionRequest{Node: &entities.Node{ID: "c", ColumnConfig: &entities.ColumnConfig{}}}
	cfg := map[string]interface{}{
		"url": "https://api.test/records/1", "method": "GET",
		"body": map[string]interface{}{}, "query": map[string]interface{}{},
	}
	httpReq, err := engine.buildHTTPRequest(context.Background(), req, cfg, nil, nil, nil, &entities.ActionRegistry{}, 0, "", 25)
	require.NoError(t, err)
	assert.Nil(t, httpReq.Body)
	assert.Zero(t, httpReq.ContentLength)
}
