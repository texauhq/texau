package processor

import (
	"context"
	"io"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

func newPaginationTestEngine(redisClient *stubRedisClient) *Engine {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	return NewEngine(nil, nil, redisClient, nil, logger, &entities.Config{}, nil, nil, nil, nil)
}

func TestBuildHTTPRequest_SubstitutesPaginationVars(t *testing.T) {
	engine := newPaginationTestEngine(&stubRedisClient{})
	req := &utils.ExecutionRequest{
		Node: &entities.Node{
			ID:           "processor-col",
			ColumnConfig: &entities.ColumnConfig{},
		},
		PaginationConfig: &entities.PaginationConfig{
			Type:            "cursor",
			PaginationParam: "after",
			LimitParam:      "count",
		},
	}

	actionConfig := map[string]interface{}{
		"url":                "https://api.test/users/{{page}}",
		"method":             "POST",
		"paginationStrategy": "cursor",
		"query": map[string]interface{}{
			"cursor": "{{after}}",
		},
		"body": map[string]interface{}{
			"limit":  "{{limit}}",
			"offset": "{{offset}}",
			"page":   "{{page}}",
			"after":  "{{after}}",
		},
	}

	httpReq, err := engine.buildHTTPRequest(context.Background(), req, actionConfig, nil, nil, &entities.ActionRegistry{}, 20, "abc123", 10)
	require.NoError(t, err)
	require.Equal(t, "https://api.test/users/3", httpReq.URL.Scheme+"://"+httpReq.URL.Host+httpReq.URL.Path)
	require.Equal(t, "10", httpReq.URL.Query().Get("count"))
	require.Equal(t, "abc123", httpReq.URL.Query().Get("cursor"))

	bodyBytes, err := io.ReadAll(httpReq.Body)
	require.NoError(t, err)
	require.JSONEq(t, `{"limit":10,"offset":20,"page":3,"after":"abc123"}`, string(bodyBytes))
}

func TestBuildHTTPRequest_PagePaginationUsesConfiguredPageSizeForPageNumber(t *testing.T) {
	engine := newPaginationTestEngine(&stubRedisClient{})
	req := &utils.ExecutionRequest{
		Node: &entities.Node{
			ID:           "processor-col",
			ColumnConfig: &entities.ColumnConfig{},
		},
		PaginationConfig: &entities.PaginationConfig{
			Type:     "page",
			PageSize: 25,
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

	httpReq, err := engine.buildHTTPRequest(context.Background(), req, actionConfig, nil, nil, &entities.ActionRegistry{}, 50, "", 6)
	require.NoError(t, err)
	require.Equal(t, "https://api.test/users/3", httpReq.URL.Scheme+"://"+httpReq.URL.Host+httpReq.URL.Path)

	bodyBytes, err := io.ReadAll(httpReq.Body)
	require.NoError(t, err)
	require.JSONEq(t, `{"page":3,"size":6}`, string(bodyBytes))
}

func TestBuildHTTPRequest_PagePaginationSupportsZeroBasedIndex(t *testing.T) {
	engine := newPaginationTestEngine(&stubRedisClient{})
	req := &utils.ExecutionRequest{
		Node: &entities.Node{
			ID:           "processor-col",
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

	httpReq, err := engine.buildHTTPRequest(context.Background(), req, actionConfig, nil, nil, &entities.ActionRegistry{}, 0, "", 50)
	require.NoError(t, err)
	require.Equal(t, "https://api.test/users/0", httpReq.URL.Scheme+"://"+httpReq.URL.Host+httpReq.URL.Path)

	bodyBytes, err := io.ReadAll(httpReq.Body)
	require.NoError(t, err)
	require.JSONEq(t, `{"page":0,"size":50}`, string(bodyBytes))
}

func TestBuildHTTPRequest_PaginatedRequestValidatesLimitAgainstSchema(t *testing.T) {
	engine := newPaginationTestEngine(&stubRedisClient{})
	req := &utils.ExecutionRequest{
		Node: &entities.Node{
			ID:           "processor-col",
			ColumnConfig: &entities.ColumnConfig{},
		},
		PaginationConfig: &entities.PaginationConfig{
			Type:     "page",
			PageSize: 25,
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

	httpReq, err := engine.buildHTTPRequest(context.Background(), req, actionConfig, nil, nil, actionRegistry, 0, "", 23)
	require.Nil(t, httpReq)
	require.Error(t, err)

	validationErr, ok := err.(*utils.ValidationError)
	require.True(t, ok)
	require.Equal(t, "validation_failed", validationErr.Message)
	require.Contains(t, validationErr.Errors, "limit")
}

func TestBuildHTTPRequest_NonPaginatedRequestPreservesLegacyLimitPlaceholder(t *testing.T) {
	engine := newPaginationTestEngine(&stubRedisClient{})
	req := &utils.ExecutionRequest{
		Node: &entities.Node{
			ID: "processor-col",
			ColumnConfig: &entities.ColumnConfig{
				InputMapping: map[string]string{
					"limit": "limit-col",
				},
			},
		},
		CellData: map[string]*entities.CellData{
			"limit-col": {Value: float64(42)},
		},
	}

	actionRegistry := &entities.ActionRegistry{
		InputParameterSchema: `[{"name":"limit","type":"number"}]`,
	}
	actionConfig := map[string]interface{}{
		"url":    "https://api.test/users",
		"method": "POST",
		"body": map[string]interface{}{
			"limit": "{{limit}}",
		},
	}

	httpReq, err := engine.buildHTTPRequest(context.Background(), req, actionConfig, nil, nil, actionRegistry, 20, "abc123", 10)
	require.NoError(t, err)

	bodyBytes, err := io.ReadAll(httpReq.Body)
	require.NoError(t, err)
	require.JSONEq(t, `{"limit":42}`, string(bodyBytes))
}

func TestBuildHTTPRequest_NonPaginatedRequestPreservesLegacyLimitQueryPlaceholder(t *testing.T) {
	engine := newPaginationTestEngine(&stubRedisClient{})
	req := &utils.ExecutionRequest{
		Node: &entities.Node{
			ID: "processor-col",
			ColumnConfig: &entities.ColumnConfig{
				InputMapping: map[string]string{
					"limit": "limit-col",
				},
			},
		},
		CellData: map[string]*entities.CellData{
			"limit-col": {Value: float64(42)},
		},
	}

	actionRegistry := &entities.ActionRegistry{
		InputParameterSchema: `[{"name":"limit","type":"number"}]`,
	}
	actionConfig := map[string]interface{}{
		"url":    "https://api.test/users",
		"method": "GET",
		"query": map[string]interface{}{
			"limit": "{{limit}}",
		},
	}

	httpReq, err := engine.buildHTTPRequest(context.Background(), req, actionConfig, nil, nil, actionRegistry, 20, "abc123", 10)
	require.NoError(t, err)
	require.Equal(t, "42", httpReq.URL.Query().Get("limit"))
}

func TestBuildHTTPRequest_NonPaginatedRequestDoesNotApplyPaginationStrategy(t *testing.T) {
	engine := newPaginationTestEngine(&stubRedisClient{})
	req := &utils.ExecutionRequest{
		Node: &entities.Node{
			ID: "processor-col",
			ColumnConfig: &entities.ColumnConfig{
				InputMapping: map[string]string{
					"limit": "limit-col",
				},
			},
		},
		CellData: map[string]*entities.CellData{
			"limit-col": {Value: float64(42)},
		},
	}

	actionRegistry := &entities.ActionRegistry{
		InputParameterSchema: `[{"name":"limit","type":"number"}]`,
	}
	actionConfig := map[string]interface{}{
		"url":                "https://api.test/users",
		"method":             "GET",
		"paginationStrategy": "offset",
		"query": map[string]interface{}{
			"limit": "{{limit}}",
		},
	}

	httpReq, err := engine.buildHTTPRequest(context.Background(), req, actionConfig, nil, nil, actionRegistry, 20, "abc123", 10)
	require.NoError(t, err)
	require.Equal(t, "42", httpReq.URL.Query().Get("limit"))
	require.Empty(t, httpReq.URL.Query().Get("offset"))
}

func TestProcessAPIResponse_SkipCreditDeductionStillReturnsNextCursor(t *testing.T) {
	redisClient := &stubRedisClient{}
	engine := newPaginationTestEngine(redisClient)

	req := &utils.ExecutionRequest{
		JobID:               "job-1",
		RowId:               "row-1",
		OrganizationID:      "org-1",
		WorkspaceID:         "ws-1",
		UserID:              "user-1",
		TableID:             "table-1",
		SkipCreditDeduction: true,
		PaginationConfig: &entities.PaginationConfig{
			Type:          "cursor",
			NextValuePath: "$.paging.next.after",
		},
		Node: &entities.Node{
			ID: "processor-col",
			ColumnConfig: &entities.ColumnConfig{
				ActionID: "action-1",
				OutputMapping: entities.FlexibleStringMap{
					"full_name": "child-col-1",
				},
			},
		},
	}

	actionRegistry := &entities.ActionRegistry{
		ActionLabels:          `{"isProcessorMultiOutput":true}`,
		PricingConfig:         `{"credits":{"basic":1.0}}`,
		OutputParameterSchema: `[{"name":"full_name","outputPath":"$.data[*].name"}]`,
	}
	rawResponse := `{"data":[{"name":"Alice"}],"paging":{"next":{"after":"next-1"}}}`

	result, err := engine.processAPIResponse(context.Background(), req, []byte(rawResponse), false, actionRegistry, nil)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, entities.CellStatusCompleted, result.Status)
	require.Equal(t, "next-1", result.Metadata["next_cursor"])
	require.Equal(t, 1000, result.Metadata["credits_consumed"])
	require.Empty(t, redisClient.lastStream)
}

func TestBuildHTTPRequest_OmitsUnmappedOptionalQueryParams(t *testing.T) {
	engine := newPaginationTestEngine(&stubRedisClient{})
	req := &utils.ExecutionRequest{
		Node: &entities.Node{
			ID: "processor-col",
			ColumnConfig: &entities.ColumnConfig{
				InputMapping: entities.FlexibleStringMap{
					"word": "word-col",
				},
			},
		},
		CellData: map[string]*entities.CellData{
			"word-col": {Value: "Stripe"},
		},
	}

	actionRegistry := &entities.ActionRegistry{
		InputParameterSchema: `[
			{"name":"word","type":"string","optional":true},
			{"name":"criteria","type":"string","optional":true},
			{"name":"cursor","type":"string","optional":true}
		]`,
	}
	actionConfig := map[string]interface{}{
		"url":    "https://api.test/contacts/search",
		"method": "GET",
		"query": map[string]interface{}{
			"word":     "{{word}}",
			"criteria": "{{criteria}}",
			"cursor":   "{{cursor}}",
			"mode":     "exact",
		},
	}

	httpReq, err := engine.buildHTTPRequest(context.Background(), req, actionConfig, nil, nil, actionRegistry, 0, "", 25)
	require.NoError(t, err)
	q := httpReq.URL.Query()
	require.Equal(t, "Stripe", q.Get("word"))
	require.Equal(t, "exact", q.Get("mode"))
	require.False(t, q.Has("criteria"), "unmapped optional query parameter criteria must be omitted")
	require.False(t, q.Has("cursor"), "unmapped optional query parameter cursor must be omitted")
}

func TestQA21CachedRichAPIPageCarriesOwnAccountBilling(t *testing.T) {
	engine := newPaginationTestEngine(&stubRedisClient{})
	req := &utils.ExecutionRequest{
		Node:                  &entities.Node{ID: "col", ColumnConfig: &entities.ColumnConfig{ActionID: "act"}},
		UsesOwnRichAPIAccount: true,
		SkipCreditDeduction:   true,
	}
	registry := &entities.ActionRegistry{
		OutputParameterSchema: `[]`,
		PricingConfig:         `{"credits":{"basic":2,"per_record":3}}`,
	}
	result, err := engine.processAPIResponse(context.Background(), req, []byte(`{"rows":[{"name":"Jane"}]}`), true, registry, nil)
	require.NoError(t, err)
	require.Equal(t, entities.CellStatusCompleted, result.Status)
	require.Equal(t, true, result.Metadata["own_richapi_account"])
	require.Equal(t, 0, result.Metadata["credits_consumed"])
}

func TestQA22ProcessorRowCacheKeepsCopiesIndependent(t *testing.T) {
	first := &utils.ExecutionRequest{
		Node: &entities.Node{ID: "first", ColumnConfig: &entities.ColumnConfig{
			InputMapping: map[string]string{"input_text": "first-input"},
		}},
	}
	second := &utils.ExecutionRequest{
		Node: &entities.Node{ID: "second", ColumnConfig: &entities.ColumnConfig{
			InputMapping: map[string]string{"input_text": "second-input"},
		}},
	}
	require.NotEqual(t, processorRowAPICacheKey("action", first), processorRowAPICacheKey("action", second))
}

func TestQA22ProcessorRowCacheKeepsJobsIndependent(t *testing.T) {
	req := &utils.ExecutionRequest{JobID: "previous", Node: &entities.Node{ID: "column"}}
	before := processorRowAPICacheKey("action", req)
	req.JobID = "rerun"
	require.NotEqual(t, before, processorRowAPICacheKey("action", req))
}
