package responses

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAgentSafeTable_KeepsSchemaDropsConfigAndPeople(t *testing.T) {
	desc := "d"
	action := "act-1"
	wb := "wb-1"
	credits := 2.0
	in := &TableResponse{
		ID: "t1", Name: "Leads", Description: &desc, IsActive: true, Status: "ready",
		Settings:  map[string]interface{}{"webhookSecret": "whsec_live"},
		CreatedBy: &UserResponse{ID: "u2", Email: "other@example.com"},
		UpdatedBy: &UserResponse{ID: "u3", Email: "third@example.com"},
		Views:     []TableViewResponse{{ID: "v1", Name: "mine"}},
		RowCount:  3, ColumnCount: 2, WorkbookID: &wb, WorkbookName: "WB", CreatedAt: time.Unix(1, 0),
		Columns: []ColumnResponse{{
			ID: "c1", ColumnName: "email", DisplayName: "Email", ColumnType: "processor", DataType: "text", ActionID: &action,
			ColumnOrder: 4, Credits: &credits, AccountID: &action, WebhookConfigID: &action,
			ProcessorConfig:  map[string]interface{}{"http_endpoint": map[string]interface{}{"headers": map[string]interface{}{"Authorization": "Bearer sk-live"}}},
			DatasourceConfig: map[string]interface{}{"apiKey": "sk-ds"},
			DerivedConfig:    map[string]interface{}{"x": "y"},
			OutConfig:        map[string]interface{}{"auth": "secret"},
			ValidationRules:  map[string]interface{}{"regex": ".*"},
			WaterfallGroup:   &WaterfallGroupResponse{ID: "wg", AdditionalSettings: map[string]interface{}{"key": "sk-wf"}},
		}, {ID: "c2", ColumnName: "name", ColumnType: "static"}},
	}
	infos := map[string]AgentColumnInfo{
		"c1": {AgentRunnable: false, BlockedReason: "http_endpoint", AutoRun: true, Runnable: true, DependsOn: []string{"c2"}},
	}
	out := AgentSafeTable(in, infos)
	b, err := json.Marshal(out)
	require.NoError(t, err)
	body := string(b)
	for _, secret := range []string{"whsec_live", "other@example.com", "third@example.com", "sk-live", "sk-ds", "sk-wf", "regex", "\"x\"", "processorConfig", "accountId", "webhookConfigId", "settings", "views"} {
		assert.NotContains(t, body, secret)
	}
	require.Len(t, out.Columns, 2)
	c1 := out.Columns[0]
	assert.Equal(t, "c1", c1.ID)
	assert.Equal(t, "Email", c1.DisplayName)
	assert.Equal(t, &action, c1.ActionID)
	assert.Equal(t, 4, c1.ColumnOrder)
	assert.Equal(t, &credits, c1.Credits)
	assert.False(t, c1.AgentRunnable)
	assert.Equal(t, "http_endpoint", c1.AgentBlockedReason)
	assert.True(t, c1.AutoRun)
	assert.True(t, c1.Runnable)
	assert.Equal(t, []string{"c2"}, c1.DependsOn)

	c2 := out.Columns[1]
	assert.False(t, c2.AgentRunnable, "a column with no verdict is not runnable by a token")
	assert.Equal(t, "unknown", c2.AgentBlockedReason)
	assert.NotNil(t, c2.DependsOn, "dependsOn is always a list")

	assert.Equal(t, "Leads", out.Name)
	assert.Equal(t, 3, out.RowCount)
	assert.Equal(t, "WB", out.WorkbookName)
	assert.NotNil(t, in.Settings, "the input is not modified")
	assert.Nil(t, AgentSafeTable(nil, nil))

	var generic map[string]interface{}
	require.NoError(t, json.Unmarshal(b, &generic))
	col := generic["columns"].([]interface{})[0].(map[string]interface{})
	for _, k := range []string{"id", "columnName", "displayName", "columnType", "dataType", "columnOrder", "agentRunnable", "agentBlockedReason", "autoRun", "runnable", "dependsOn", "credits", "actionId"} {
		assert.Contains(t, col, k)
	}
}
