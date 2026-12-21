package processor

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/mocks"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

func TestClassifyErrorResponse(t *testing.T) {
	cases := []struct {
		name       string
		status     int
		body       string
		want       string
		maxRetries int
		minCalls   int
	}{
		{name: "404 empty body", status: 404, body: "", want: entities.CellStatusNotFound, maxRetries: 0, minCalls: 1},
		{name: "400 profile not found", status: 400, body: `{"error":"profile not found"}`, want: entities.CellStatusNotFound, maxRetries: 0, minCalls: 1},
		{name: "401 key not found", status: 401, body: `{"error":"key not found"}`, want: entities.CellStatusFailed, maxRetries: 0, minCalls: 1},
		{name: "500 not found", status: 500, body: "not found", want: entities.CellStatusFailed, maxRetries: 0, minCalls: 1},
		{name: "429 user not found is retried", status: 429, body: "user not found", want: entities.CellStatusFailed, maxRetries: 1, minCalls: 2},
		{name: "200 ok false is a failure", status: 200, body: `{"ok":false,"error":"channel_not_found"}`, want: entities.CellStatusFailed, maxRetries: 0, minCalls: 1},
		{name: "200 ok true is not a failure", status: 200, body: `{"ok":true,"ts":"1"}`, want: entities.CellStatusCompleted, maxRetries: 0, minCalls: 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
			actionID := "action-classify"
			actionConfig := fmt.Sprintf(
				`{"url":"https://example.com/lookup","method":"GET","retryConfig":{"maxRetries":%d,"retryDelay":0}}`,
				tc.maxRetries,
			)

			cache := mocks.NewMockRedisCacheManager(t)
			cache.EXPECT().GetActionRegistry(mock.Anything, actionID).Return(&entities.ActionRegistry{
				ID:            actionID,
				PackageID:     "pkg-classify",
				IsActive:      true,
				ActionConfig:  &actionConfig,
				PricingConfig: `{"credits":{"basic":1.0}}`,
			}, nil)
			cache.EXPECT().GetActionPackage(mock.Anything, "pkg-classify").Return(&entities.ActionPackage{
				ID:         "pkg-classify",
				PackageKey: "clearbit",
				AuthConfig: "",
			}, nil)

			calls := 0
			httpClient := &http.Client{Transport: creditTestTransport(func(req *http.Request) (*http.Response, error) {
				calls++
				return &http.Response{
					StatusCode: tc.status,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader(tc.body)),
					Request:    req,
				}, nil
			})}

			engine := &Engine{
				cacheManager: cache,
				redisClient:  &stubRedisClient{},
				logger:       logger,
				httpClient:   httpClient,
				authHelper:   utils.NewAuthHelper(logger, httpClient),
				config:       &entities.Config{LogLevel: "error"},
			}

			req := &utils.ExecutionRequest{
				JobID:          "job-classify",
				RowId:          "row-classify",
				OrganizationID: "org-1",
				WorkspaceID:    "ws-classify",
				UserID:         "user-1",
				TableID:        "table-1",
				Node: &entities.Node{
					ID: "col-classify",
					ColumnConfig: &entities.ColumnConfig{
						ActionID: actionID,
					},
				},
			}

			result, err := engine.executeAPICall(context.Background(), req, actionID)
			require.NoError(t, err)
			require.GreaterOrEqual(t, calls, tc.minCalls)
			require.Equal(t, tc.want, result.Status)
		})
	}
}
