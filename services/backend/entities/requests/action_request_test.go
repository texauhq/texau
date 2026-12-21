package requests

import (
	"net/http"
	"testing"

	"github.com/gin-gonic/gin/binding"
	"github.com/stretchr/testify/require"
)

func TestGetActionsRequest_CRMDirectionValidation(t *testing.T) {
	tests := []struct {
		name          string
		query         string
		wantDirection string
		wantError     bool
	}{
		{name: "incoming accepted", query: "crmDirection=incoming", wantDirection: "incoming"},
		{name: "outgoing accepted", query: "crmDirection=outgoing", wantDirection: "outgoing"},
		{name: "unsupported rejected", query: "crmDirection=sideways", wantError: true},
		{name: "omitted accepted"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			target := "/api/v1/actions"
			if tt.query != "" {
				target += "?" + tt.query
			}
			httpRequest, err := http.NewRequest(http.MethodGet, target, nil)
			require.NoError(t, err)

			var request GetActionsRequest
			err = binding.Query.Bind(httpRequest, &request)
			if tt.wantError {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)
			require.Equal(t, tt.wantDirection, request.CRMDirection)
		})
	}
}

func TestGetActionsRequest_UsageCountSortValidation(t *testing.T) {
	httpRequest, err := http.NewRequest(
		http.MethodGet,
		"/api/v1/actions?sortBy=usageCount&sortOrder=desc",
		nil,
	)
	require.NoError(t, err)

	var request GetActionsRequest
	err = binding.Query.Bind(httpRequest, &request)

	require.NoError(t, err)
	require.Equal(t, "usageCount", request.SortBy)
	require.Equal(t, "desc", request.SortOrder)
}
