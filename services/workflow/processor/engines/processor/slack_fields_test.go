package processor

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/sirupsen/logrus"
	logtest "github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

const (
	slackURL  = "https://slack.com/api/chat.postMessage"
	colA      = "11111111-1111-4111-8111-111111111111"
	colB      = "22222222-2222-4222-8222-222222222222"
	colAbsent = "33333333-3333-4333-8333-333333333333"
)

func slackReq(fields string, cells map[string]any) *utils.ExecutionRequest {
	cd := map[string]*entities.CellData{}
	for id, v := range cells {
		cd[id] = &entities.CellData{Value: v}
	}
	return &utils.ExecutionRequest{
		TableID:  "t1",
		CellData: cd,
		Node: &entities.Node{ColumnConfig: &entities.ColumnConfig{
			InputMapping: entities.FlexibleStringMap{"fields": fields},
		}},
	}
}

func fieldsJSON(label, id string) string {
	return fmt.Sprintf(`[{"label":%q,"value":"{{%s?}}"}]`, label, id)
}

func sectionFields(t *testing.T, b map[string]any) []map[string]any {
	t.Helper()
	return b["fields"].([]map[string]any)
}

func TestBuildSlackBlocks_Layout(t *testing.T) {
	var fs []slackField
	for i := 0; i < 12; i++ {
		fs = append(fs, slackField{Label: fmt.Sprintf("L%d", i), Value: fmt.Sprintf("v%d", i)})
	}
	link := "https://app.example/workbooks/open/t1"
	blocks := buildSlackBlocks("New lead", fs, link)
	require.Len(t, blocks, 4)
	assert.Equal(t, "section", blocks[0]["type"])
	assert.Equal(t, map[string]any{"type": "mrkdwn", "text": "New lead"}, blocks[0]["text"])
	assert.Equal(t, "section", blocks[1]["type"])
	assert.Len(t, sectionFields(t, blocks[1]), 10)
	assert.Len(t, sectionFields(t, blocks[2]), 2)
	assert.Equal(t, map[string]any{"type": "mrkdwn", "text": "*L0*\nv0"}, sectionFields(t, blocks[1])[0])
	assert.Equal(t, "context", blocks[3]["type"])
	els := blocks[3]["elements"].([]map[string]any)
	assert.Contains(t, els[0]["text"], "<"+link+"|Open in TexAu>")
}

func TestBuildSlackBlocks_SkipsEmptyAndTruncates(t *testing.T) {
	blocks := buildSlackBlocks("t", []slackField{
		{Label: "Empty", Value: ""},
		{Label: "Big", Value: strings.Repeat("x", 3000)},
	}, "")
	require.Len(t, blocks, 2)
	fs := sectionFields(t, blocks[1])
	require.Len(t, fs, 1)
	assert.LessOrEqual(t, len(fs[0]["text"].(string)), 2000)
	assert.True(t, strings.HasPrefix(fs[0]["text"].(string), "*Big*\n"))
	assert.Nil(t, buildSlackBlocks("t", []slackField{{Label: "E", Value: ""}}, ""))
}

func TestBuildSlackBlocks_CapsAt50Blocks(t *testing.T) {
	var fs []slackField
	for i := 0; i < 600; i++ {
		fs = append(fs, slackField{Label: "L", Value: "v"})
	}
	assert.LessOrEqual(t, len(buildSlackBlocks("t", fs, "https://x/y")), 50)
}

func TestApplySlackFields_EscapesAndSpecialChars(t *testing.T) {
	val := "He said \"hi\"\n<!channel> & co}}"
	req := slackReq(fieldsJSON("Note", colA), map[string]any{colA: val})
	body := map[string]interface{}{"text": "T", "fields": "{{fields}}"}
	out := applySlackFields(slackURL, body, req, "https://app.example").(map[string]interface{})
	_, has := out["fields"]
	assert.False(t, has)
	blocks := out["blocks"].([]map[string]any)
	fs := sectionFields(t, blocks[1])
	assert.Equal(t, "*Note*\nHe said \"hi\"\n&lt;!channel&gt; &amp; co}}", fs[0]["text"])
	_, err := json.Marshal(out)
	assert.NoError(t, err)
}

func TestApplySlackFields_ArraysAndObjects(t *testing.T) {
	raw := fmt.Sprintf(`[{"label":"Tags","value":"{{%s?}}"},{"label":"Obj","value":"{{%s?}}"}]`, colA, colB)
	obj := `{"k":"` + strings.Repeat("z", 500) + `"}`
	req := slackReq(raw, map[string]any{colA: `["a","b"]`, colB: obj})
	out := applySlackFields(slackURL, map[string]interface{}{"text": "T"}, req, "").(map[string]interface{})
	fs := sectionFields(t, out["blocks"].([]map[string]any)[1])
	require.Len(t, fs, 2)
	assert.Equal(t, "*Tags*\na, b", fs[0]["text"])
	v := strings.TrimPrefix(fs[1]["text"].(string), "*Obj*\n")
	assert.LessOrEqual(t, len(v), 300)
	assert.True(t, strings.HasPrefix(v, `{"k":"zzz`))
}

func TestApplySlackFields_MissingCellLeftOut(t *testing.T) {
	raw := fmt.Sprintf(`[{"label":"A","value":"{{%s?}}"},{"label":"Gone","value":"{{%s?}}"}]`, colA, colAbsent)
	req := slackReq(raw, map[string]any{colA: "hello"})
	out := applySlackFields(slackURL, map[string]interface{}{"text": "T"}, req, "").(map[string]interface{})
	fs := sectionFields(t, out["blocks"].([]map[string]any)[1])
	require.Len(t, fs, 1)
	assert.Equal(t, "*A*\nhello", fs[0]["text"])
}

func TestApplySlackFields_UserBlocksUntouched(t *testing.T) {
	req := slackReq(fieldsJSON("A", colA), map[string]any{colA: "x"})
	ub := []interface{}{map[string]interface{}{"type": "divider"}}
	body := map[string]interface{}{"text": "T", "blocks": ub, "fields": "{{fields}}"}
	out := applySlackFields(slackURL, body, req, "https://app.example")
	assert.Equal(t, map[string]interface{}{"text": "T", "blocks": ub}, out)
}

func TestApplySlackFields_AllEmptyKeepsText(t *testing.T) {
	req := slackReq(fieldsJSON("A", colAbsent), nil)
	out := applySlackFields(slackURL, map[string]interface{}{"text": "T", "fields": "x"}, req, "https://app.example")
	assert.Equal(t, map[string]interface{}{"text": "T"}, out)
}

func TestApplySlackFields_OtherURLUntouched(t *testing.T) {
	req := slackReq(fieldsJSON("A", colA), map[string]any{colA: "x"})
	body := map[string]interface{}{"text": "T", "fields": "keep"}
	out := applySlackFields("https://example.com/hook", body, req, "")
	assert.Equal(t, map[string]interface{}{"text": "T", "fields": "keep"}, out)
}

func TestApplySlackFields_NoFrontendURL(t *testing.T) {
	req := slackReq(fieldsJSON("A", colA), map[string]any{colA: "x"})
	out := applySlackFields(slackURL, map[string]interface{}{"text": "T"}, req, "").(map[string]interface{})
	blocks := out["blocks"].([]map[string]any)
	require.Len(t, blocks, 2)
	for _, b := range blocks {
		assert.NotEqual(t, "context", b["type"])
	}
}

func TestBuildSlackBlocks_TitleLimits(t *testing.T) {
	fs := []slackField{{Label: "A", Value: "v"}}
	long := buildSlackBlocks(strings.Repeat("é", 4000), fs, "")
	assert.Len(t, []rune(long[0]["text"].(map[string]any)["text"].(string)), 3000)

	empty := buildSlackBlocks("  \n", fs, "")
	require.Len(t, empty, 1)
	assert.Equal(t, "section", empty[0]["type"])
	assert.NotNil(t, empty[0]["fields"])
}

func TestBuildHTTPRequest_SlackFieldsThroughRealPath(t *testing.T) {
	engine := newPaginationTestEngine(&stubRedisClient{})
	engine.config.FrontendURL = "https://app.example"
	req := slackReq(fieldsJSON("Company", colA), map[string]any{colA: "Acme & <Co>"})
	req.Node.ColumnConfig.InputMapping["text"] = "New lead"
	actionConfig := map[string]interface{}{
		"url":    slackURL,
		"method": "POST",
		"body": map[string]interface{}{
			"channel": "C1", "text": "{{text}}", "blocks": "{{blocks}}", "fields": "{{fields}}",
		},
	}
	registry := &entities.ActionRegistry{
		ID: "slack-send-channel-message",
		InputParameterSchema: `[
			{"name":"channel","type":"string","optional":true,"input_type":"direct"},
			{"name":"text","type":"string","optional":false,"input_type":"direct"},
			{"name":"blocks","type":"array","optional":true,"input_type":"column"},
			{"name":"fields","type":"string","optional":true,"input_type":"direct"}
		]`,
	}
	req.Node.ColumnConfig.InputMapping["channel"] = "C1"
	httpReq, err := engine.buildHTTPRequest(context.Background(), req, actionConfig, nil, nil, registry, 0, "", 1)
	require.NoError(t, err)
	b, err := io.ReadAll(httpReq.Body)
	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, json.Unmarshal(b, &got))
	assert.Equal(t, "New lead", got["text"])
	assert.NotContains(t, got, "fields")
	blocks, ok := got["blocks"].([]any)
	require.True(t, ok, "blocks must be an array built from fields")
	require.Len(t, blocks, 3)
	f := blocks[1].(map[string]any)["fields"].([]any)[0].(map[string]any)
	assert.Equal(t, "*Company*\nAcme &amp; &lt;Co&gt;", f["text"])
}

func TestBuildSlackBlocks_EscapesLabel(t *testing.T) {
	blocks := buildSlackBlocks("", []slackField{{Label: "<!here> & co", Value: "v"}}, "")
	assert.Equal(t, "*&lt;!here&gt; &amp; co*\nv", sectionFields(t, blocks[0])[0]["text"])
}

func TestApplySlackFields_LargeIntegersInArrays(t *testing.T) {
	req := slackReq(fieldsJSON("IDs", colA), map[string]any{colA: `[1234567890, 2.5, 12345678901234567890]`})
	out := applySlackFields(slackURL, map[string]interface{}{"text": "T"}, req, "").(map[string]interface{})
	fs := sectionFields(t, out["blocks"].([]map[string]any)[1])
	assert.Equal(t, "*IDs*\n1234567890, 2.5, 12345678901234567890", fs[0]["text"])
}

func TestApplySlackFields_WarnsWhenNoFrontendURL(t *testing.T) {
	hook := logtest.NewGlobal()
	defer hook.Reset()
	req := slackReq(fieldsJSON("A", colA), map[string]any{colA: "x"})
	applySlackFields(slackURL, map[string]interface{}{"text": "T"}, req, "")
	require.Len(t, hook.AllEntries(), 1)
	assert.Equal(t, logrus.WarnLevel, hook.LastEntry().Level)
	assert.Equal(t, "t1", hook.LastEntry().Data["table_id"])

	hook.Reset()
	applySlackFields(slackURL, map[string]interface{}{"text": "T"}, req, "https://app.example")
	assert.Empty(t, hook.AllEntries())
}
