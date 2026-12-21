package processor

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/data"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

func runBodyFailure(t *testing.T, actionKey, actionConfig, body string) *utils.ExecutionResult {
	t.Helper()
	engine := newPaginationTestEngine(&stubRedisClient{})
	req := &utils.ExecutionRequest{
		JobID: "job", RowId: "row", OrganizationID: "org-1", WorkspaceID: "ws-1", UserID: "user-1", TableID: "table-1",
		Node: &entities.Node{ID: "col", ColumnConfig: &entities.ColumnConfig{ActionID: "a"}},
	}
	reg := &entities.ActionRegistry{
		ActionKey:             actionKey,
		PricingConfig:         `{"credits":{"basic":1.0}}`,
		OutputParameterSchema: "not json",
	}
	if actionConfig != "" {
		reg.ActionConfig = &actionConfig
	}
	res, err := engine.processAPIResponse(context.Background(), req, []byte(body), false, reg, nil)
	require.NoError(t, err)
	return res
}

func TestProcessAPIResponse_OKFalseBodies(t *testing.T) {
	cases := []struct {
		name, body, want string
	}{
		{"error string", `{"ok":false,"error":"channel_not_found"}`, "Slack error: channel_not_found"},
		{"empty error uses response_metadata", `{"ok":false,"error":"","response_metadata":{"messages":["[ERROR] missing required field: channel"]}}`, "Slack error: [ERROR] missing required field: channel"},
		{"non-string error falls to message", `{"ok":false,"error":{"code":1},"message":"bad thing"}`, "Slack error: bad thing"},
		{"message only", `{"ok":false,"message":"Campaign not active"}`, "Slack error: Campaign not active"},
		{"nothing usable is generic", `{"ok":false,"error":{"code":1},"secret":"sk-live-123"}`, "Slack reported a failure without saying why"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := runBodyFailure(t, "slack-post-message", "", tc.body)
			require.Equal(t, entities.CellStatusFailed, res.Status)
			require.Equal(t, data.ProviderFailurePrefix+tc.want, res.Error.Error())
			require.Equal(t, tc.want, data.ConvertErrorToUserFriendly(res.Error.Error()))
		})
	}
	t.Run("ok true unaffected", func(t *testing.T) {
		require.Equal(t, entities.CellStatusCompleted, runBodyFailure(t, "slack-post-message", "", `{"ok":true}`).Status)
	})
}

func TestProcessAPIResponse_FailIfBodyEquals(t *testing.T) {
	cfg := `{"failIfBodyEquals":["0"],"failIfBodyEqualsMessage":"HeyReach added 0 leads"}`
	res := runBodyFailure(t, "heyreach-add-leads-to-campaign", cfg, `0`)
	require.Equal(t, entities.CellStatusFailed, res.Status)
	require.Equal(t, "HeyReach added 0 leads", data.ConvertErrorToUserFriendly(res.Error.Error()))

	res = runBodyFailure(t, "heyreach-add-leads-to-campaign", cfg, " \"0\"\n")
	require.Equal(t, entities.CellStatusFailed, res.Status)

	require.Equal(t, entities.CellStatusCompleted, runBodyFailure(t, "heyreach-add-leads-to-campaign", cfg, `1`).Status)
	require.Equal(t, entities.CellStatusCompleted, runBodyFailure(t, "heyreach-add-leads-to-campaign", `{"url":"x"}`, `0`).Status)

	res = runBodyFailure(t, "x", `{"failIfBodyEquals":["0"]}`, `0`)
	require.Equal(t, "The provider returned 0, which means nothing was done", data.ConvertErrorToUserFriendly(res.Error.Error()))
}

func TestProcessAPIResponse_NonSlackOKFalseTextStaysInternal(t *testing.T) {
	for _, body := range []string{`{"ok":false,"error":"platform key out of credits"}`, `{"ok":false}`} {
		res := runBodyFailure(t, "acme-lookup", "", body)
		require.Equal(t, entities.CellStatusFailed, res.Status)
		require.NotContains(t, res.Error.Error(), data.ProviderFailurePrefix)
		require.NotContains(t, data.ConvertErrorToUserFriendly(res.Error.Error()), "platform key")
	}
}
