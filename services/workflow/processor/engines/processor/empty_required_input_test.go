package processor

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/mocks"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

// A required input mapped to an empty cell skips the cell before any cache, account,
// credit or provider step runs (Predict Gender "Run on this row" with a blank name).
func TestExecuteAPICall_EmptyRequiredInputSkipsBeforeCacheAndProvider(t *testing.T) {
	cache := mocks.NewMockRedisCacheManager(t)
	cache.EXPECT().GetActionRegistry(mock.Anything, "action-1").Return(&entities.ActionRegistry{
		ID:                   "action-1",
		PackageID:            "pkg-1",
		IsActive:             true,
		InputParameterSchema: `[{"name":"name","type":"string","optional":false}]`,
	}, nil)
	// No GetActionPackage expectation: the guard must return before account resolution.
	transport := &countingTransport{}
	engine := &Engine{
		cacheManager: cache,
		logger:       clients.NewLogger(&entities.Config{LogLevel: "error"}),
		httpClient:   &http.Client{Transport: transport},
		config:       &entities.Config{Features: edition.Defaults(edition.Hosted), LogLevel: "error", MockModeStrategy: "off"},
	}

	req := richAPIGateRequest()
	req.Node.ColumnConfig.InputMapping = entities.FlexibleStringMap{"name": "col-name"}
	req.CellData = map[string]*entities.CellData{"col-name": {ColumnID: "col-name", Value: ""}}

	res, err := engine.executeAPICall(context.Background(), req, "action-1")

	require.NoError(t, err)
	require.NotNil(t, res)
	assert.Equal(t, entities.CellStatusSkipped, res.Status)
	assert.Equal(t, "Input is empty: name", res.SkipReason)
	assert.Equal(t, 0, transport.calls)
}

// A paginated action fills {{limit}} itself, so a required limit with no usable mapping
// (blank, a literal, or an empty cell) must not skip the cell; a blank real input still does.
func TestEmptyRequiredMappedInput_PaginationVarsAreNotInputs(t *testing.T) {
	reg := &entities.ActionRegistry{ID: "a", InputParameterSchema: `[{"name":"urn","type":"text","optional":false},{"name":"limit","type":"number","optional":false,"defaultValue":50}]`}
	request := func(urn, limit string, paginated bool) *utils.ExecutionRequest {
		req := &utils.ExecutionRequest{
			Node:     &entities.Node{ID: "c", ColumnConfig: &entities.ColumnConfig{InputMapping: entities.FlexibleStringMap{"urn": "col-urn", "limit": limit}}},
			CellData: map[string]*entities.CellData{"col-urn": {Value: urn}, "col-limit": {Value: ""}},
		}
		if paginated {
			req.PaginationConfig = &entities.PaginationConfig{Type: "cursor", PageSize: 50, MaxCount: 2500}
		}
		return req
	}
	for _, limit := range []string{"", "50", "col-limit"} {
		_, empty := emptyRequiredMappedInput(request("urn:li:1", limit, true), reg)
		assert.False(t, empty, "limit mapping %q", limit)
	}
	name, empty := emptyRequiredMappedInput(request("", "", true), reg)
	assert.True(t, empty)
	assert.Equal(t, "urn", name)
	name, empty = emptyRequiredMappedInput(request("urn:li:1", "", false), reg)
	assert.True(t, empty)
	assert.Equal(t, "limit", name)
}
