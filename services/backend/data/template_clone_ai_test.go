package data

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// A template AI node with an inline prompt_config and no prompt_id clones into a workspace
// prompt and an AI column that names it, so the workflow runs it as an AI column.
func TestGenerateTableColumnsSQL_InlinePromptBecomesWorkspacePrompt(t *testing.T) {
	var nodes []Node
	require.NoError(t, json.Unmarshal([]byte(`[
		{"id":"full_name","name":"Full Name","type":"static","is_input":true,"data_type":"text","data_semantic_type":"fullName"},
		{"id":"email_draft","name":"Rep's Email","type":"processor","data_type":"text","data_semantic_type":"text","processor_type":"ai",
		 "column_config":{"action_id":null,"prompt_config":{"model_id":"b1a2c3d4-e5f6-7890-abcd-600000000001","system_prompt":"Be brief.","user_prompt":"Write to {{full_name}}.","temperature":"0.3","max_output_tokens":200,"output_type":"text"}},
		 "run_settings":{"depends_on":["full_name"],"auto_trigger":false}}
	]`), &nodes))

	m := &postgresRepositoryManager{}
	sql, mapping, _, err := m.generateTableColumnsSQL(context.Background(), nodes, "t1", "org1", "ws1", "user1", "texau-ws", "2026-12-10 00:00:00")
	require.NoError(t, err)

	var nameCol string
	for id, entry := range mapping {
		if entry.Key == "full_name" {
			nameCol = id
		}
	}
	require.NotEmpty(t, nameCol)

	insert := regexp.MustCompile(`INSERT INTO public."Prompt" .*\nVALUES \('([0-9a-f-]{36})', 'Rep''s Email', '', '\{\}', 'b1a2c3d4-e5f6-7890-abcd-600000000001', 'user', COALESCE\(\(SELECT "creditCostEstimate" FROM public."AIModel" WHERE id = 'b1a2c3d4-e5f6-7890-abcd-600000000001'\), 0\), 'Write to \{\{` + nameCol + `\}\}.', 'Be brief.', 'text', '0.3', \(SELECT "maxInputCharacter" FROM public."AIModel" WHERE id = 'b1a2c3d4-e5f6-7890-abcd-600000000001'\), 200, false, '\{\}'::jsonb, 'ws1', 'user1',`)
	match := insert.FindStringSubmatch(sql)
	require.NotNil(t, match, sql)
	promptID := match[1]

	// The prompt is inserted before the column that names it.
	require.Less(t, strings.Index(sql, `INSERT INTO public."Prompt"`), strings.Index(sql, `"TableColumn"`))
	require.Contains(t, sql, `"prompt_id":"`+promptID+`"`)
	require.Contains(t, sql, `"model_id":"b1a2c3d4-e5f6-7890-abcd-600000000001"`)
}

func TestResolveColumnReference_PrefersTopLevelAndMainField(t *testing.T) {
	mapping := map[string]ColumnMappingEntry{
		"enrich":      {Key: "company_data", Sequence: 1, inputColumnID: "enrich-desc"},
		"enrich-desc": {Key: "description", Sequence: 2, child: true},
		"enrich-name": {Key: "company_name", Sequence: 3, child: true},
		"name":        {Key: "company_name", Sequence: 9},
	}
	for i := 0; i < 20; i++ { // map order is random; the answer must not be
		require.Equal(t, "name", resolveColumnReference("company_name", mapping))
		require.Equal(t, "{{name}}", convertFormulaIDsToUUIDs("{{company_name}}", mapping))
	}
	// depends_on keeps the parent, so the action still runs before the reader.
	require.Equal(t, []string{"enrich"}, resolveColumnReferences([]string{"company_data"}, mapping))
	// An input reads the parent's main output field, not the whole response object.
	require.Equal(t, map[string]string{"text": "enrich-desc"}, resolveInputMapping(map[string]string{"text": "company_data"}, mapping, nil))
}
