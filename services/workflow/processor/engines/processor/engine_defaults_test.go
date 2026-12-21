package processor

import (
	"context"
	"io"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

func TestBuildHTTPRequest_AppliesOptionalSchemaDefaults(t *testing.T) {
	engine := newPaginationTestEngine(&stubRedisClient{})
	req := &utils.ExecutionRequest{
		Node: &entities.Node{
			ID:           "processor-col",
			ColumnConfig: &entities.ColumnConfig{},
		},
	}

	actionConfig := map[string]interface{}{
		"url":    "https://api.heyreach.io/api/public/campaign/GetAll",
		"method": "POST",
		"body": map[string]interface{}{
			"limit":  "{{limit}}",
			"offset": "{{offset}}",
		},
	}

	actionRegistry := &entities.ActionRegistry{
		ID: "heyreach-get-all-campaigns",
		InputParameterSchema: `[
			{"name":"offset","type":"number","optional":true,"input_type":"direct","defaultValue":0},
			{"name":"limit","type":"number","optional":true,"input_type":"direct","defaultValue":10}
		]`,
	}

	httpReq, err := engine.buildHTTPRequest(context.Background(), req, actionConfig, nil, nil, actionRegistry, 0, "", 1)
	require.NoError(t, err)

	bodyBytes, err := io.ReadAll(httpReq.Body)
	require.NoError(t, err)
	require.JSONEq(t, `{"limit":10,"offset":0}`, string(bodyBytes))
}

func TestBuildHTTPRequest_Intercom(t *testing.T) {
	engine := newPaginationTestEngine(&stubRedisClient{})
	action := &entities.ActionRegistry{
		ActionKey:            "intercom-search-contacts",
		InputParameterSchema: `[{"name":"query","type":"object","optional":false,"input_type":"column"}]`,
	}
	config := map[string]interface{}{
		"url": "https://api.intercom.io/contacts/search", "method": "POST",
		"body": map[string]interface{}{"query": "{{query}}"},
	}
	const simple = `{"field":"email","operator":"=","value":"user@example.org"}`
	for _, tc := range []struct{ input, want string }{
		{simple, simple},
		{`{"query":` + simple + `}`, simple},
		{`{"operator":"AND","value":[` + simple + `]}`, `{"operator":"AND","value":[` + simple + `]}`},
		{`{"email":"user@example.org"}`, ""},
		{`not json`, ""},
	} {
		t.Run(tc.input, func(t *testing.T) {
			req := &utils.ExecutionRequest{
				Node: &entities.Node{ID: "processor-col", ColumnConfig: &entities.ColumnConfig{
					InputMapping: entities.FlexibleStringMap{"query": "col"},
				}},
				CellData: map[string]*entities.CellData{"col": {Value: tc.input}},
			}
			r, err := engine.buildHTTPRequest(context.Background(), req, config, nil, nil, action, 0, "", 1)
			if tc.want == "" {
				require.ErrorContains(t, err, "Intercom")
				return
			}
			require.NoError(t, err)
			body, err := io.ReadAll(r.Body)
			require.NoError(t, err)
			require.JSONEq(t, `{"query":`+tc.want+`}`, string(body))
		})
	}
}

// Attio requires data.entry_values; a blank optional input must still send an empty object.
func TestBuildHTTPRequest_AttioAddListEntryKeepsEmptyEntryValues(t *testing.T) {
	engine := newPaginationTestEngine(&stubRedisClient{})
	action := &entities.ActionRegistry{
		ActionKey: "attio-add-list-entry",
		InputParameterSchema: `[
			{"name":"parent_object","type":"string","optional":false,"input_type":"direct"},
			{"name":"entry_values","type":"object","optional":true,"input_type":"column"}
		]`,
	}
	config := map[string]interface{}{
		"url": "https://api.attio.com/v2/lists/sales/entries", "method": "POST",
		"body": map[string]interface{}{"data": map[string]interface{}{
			"parent_object": "{{parent_object}}", "entry_values": "{{entry_values}}",
		}},
	}
	for name, mapping := range map[string]map[string]string{
		"blank": {"parent_object": "people"},
		"empty": {"parent_object": "people", "entry_values": "{}"},
	} {
		req := &utils.ExecutionRequest{Node: &entities.Node{ID: "c", ColumnConfig: &entities.ColumnConfig{InputMapping: mapping}}}
		httpReq, err := engine.buildHTTPRequest(context.Background(), req, config, nil, nil, action, 0, "", 1)
		require.NoError(t, err, name)
		body, err := io.ReadAll(httpReq.Body)
		require.NoError(t, err, name)
		require.JSONEq(t, `{"data":{"parent_object":"people","entry_values":{}}}`, string(body), name)
	}
}
