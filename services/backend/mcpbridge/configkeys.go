package mcpbridge

import (
	"encoding/json"
	"sort"
	"strings"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

// keySchema describes a JSON object the workflow engine decodes into a Go struct with
// encoding/json, which matches object keys to field names case-insensitively (Unicode simple
// folding, as strings.EqualFold). fields maps each field's canonical json name to the schema of
// its value: nil for a value the engine reads as a scalar or as a free map (whose keys the engine
// matches exactly). list marks a field holding a list of objects of that schema.
type keySchema struct {
	fields map[string]*keySchema
	list   bool
}

func object(fields map[string]*keySchema) *keySchema { return &keySchema{fields: fields} }

func listOf(s *keySchema) *keySchema { return &keySchema{fields: s.fields, list: true} }

// engineConfigSchema is the engine's view of a column's type config, from the json tags of
// services/workflow/entities/yaml_config.go: ColumnConfig and the structs under it, plus
// run_settings, which processor/interface.go (extractColumnConfigAndRunSettings) takes out by
// that exact key and decodes into RunSettings. TestEngineConfigSchemaMatchesWorkflowStructs
// reads that file and checks this table against it.
var engineConfigSchema = object(map[string]*keySchema{
	"action_id":             nil,
	"function_id":           nil,
	"cache_not_found":       nil,
	"waterfall_template_id": nil,
	"account_id":            nil,
	"prompt_id":             nil,
	"input_mapping":         nil,
	"output_mapping":        nil,
	"prompt_config": object(map[string]*keySchema{
		"model_id":                  nil,
		"user_prompt":               nil,
		"system_prompt":             nil,
		"temperature":               nil,
		"max_output_tokens":         nil,
		"max_input_character":       nil,
		"output_type":               nil,
		"output_format":             nil,
		"use_web_search":            nil,
		"include_workspace_context": nil,
		"tools":                     listOf(object(map[string]*keySchema{"type": nil})),
		"output_column_format": object(map[string]*keySchema{
			"response_format": object(map[string]*keySchema{
				"type":        nil,
				"json_schema": object(map[string]*keySchema{"name": nil, "schema": nil}),
			}),
		}),
		"search_domain_filter":  nil,
		"search_recency_filter": nil,
	}),
	"formula":        nil,
	"expand_results": nil,
	"current_offset": nil,
	"type":           nil,
	"method":         nil,
	"url":            nil,
	"isActive":       nil,
	"auth": object(map[string]*keySchema{
		"type":          nil,
		"hmac_key_name": nil,
		"api_key_name":  nil,
		"header":        nil,
		"secret":        nil,
	}),
	"examplePayload":   nil,
	"bodyMapping":      nil,
	"validationSchema": nil,
	"event": object(map[string]*keySchema{
		"event_type": nil,
		"upsert_key": nil,
	}),
	"http_endpoint": object(map[string]*keySchema{
		"url":                   nil,
		"method":                nil,
		"headers":               nil,
		"body":                  nil,
		"timeout":               nil,
		"curl_command":          nil,
		"query_params":          nil,
		"path_params":           nil,
		"max_retries":           nil,
		"response_extract_path": nil,
		"send_idempotency_key":  nil,
		"rate_limit_per_minute": nil,
	}),
	"batch_config": object(map[string]*keySchema{
		"enabled":        nil,
		"max_batch_size": nil,
	}),
	"write_to_table": object(map[string]*keySchema{
		"targetTableId":    nil,
		"dedupKeyColumnId": nil,
		"columnMappings":   nil,
		"hopDepth":         nil,
	}),
	"run_settings": object(map[string]*keySchema{
		"run_conditions":  nil,
		"depends_on":      nil,
		"auto_trigger":    nil,
		"trigger_columns": nil,
	}),
})

// paths lists the schema's field paths ("prompt_config.tools[].type"), for the schema test.
func (s *keySchema) paths(prefix string) []string {
	var out []string
	for name, child := range s.fields {
		p := prefix + name
		out = append(out, p)
		if child != nil {
			if child.list {
				out = append(out, child.paths(p+"[].")...)
			} else {
				out = append(out, child.paths(p+".")...)
			}
		}
	}
	sort.Strings(out)
	return out
}

// nonCanonicalKey checks v against s the way the engine would decode it and returns a
// description of the first key that the engine could read differently from texau-mcp: two keys
// of one object that match case-insensitively (encoding/json then keeps whichever comes last in
// the stored text, which texau-mcp cannot see), or a field written in other than its canonical
// spelling. A string where an object is expected is checked as JSON when it parses (the backend
// parses such strings). It returns "" when every key is canonical. The description names
// canonical field names only: the keys themselves are untrusted table text.
func nonCanonicalKey(v any, s *keySchema, path string) string {
	if s == nil {
		return ""
	}
	if str, ok := v.(string); ok {
		var parsed any
		if json.Unmarshal([]byte(str), &parsed) != nil {
			return ""
		}
		v = parsed
	}
	if s.list {
		items, _ := v.([]any)
		item := &keySchema{fields: s.fields}
		for _, it := range items {
			if bad := nonCanonicalKey(it, item, path+"[]"); bad != "" {
				return bad
			}
		}
		return ""
	}
	m, ok := v.(map[string]any)
	if !ok {
		return ""
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for i, k := range keys {
		for _, other := range keys[i+1:] {
			if strings.EqualFold(k, other) {
				for name := range s.fields {
					if strings.EqualFold(k, name) {
						return "two spellings of " + path + name
					}
				}
				return "two keys under " + strings.TrimSuffix(path, ".") + " that differ only in letter case"
			}
		}
		for name, child := range s.fields {
			if !strings.EqualFold(k, name) {
				continue
			}
			if k != name {
				return path + name + " written in another letter case"
			}
			if bad := nonCanonicalKey(m[k], child, path+name+"."); bad != "" {
				return bad
			}
		}
	}
	return ""
}

// configKey returns m's value for the canonical key name, or for any key that matches it
// case-insensitively (the engine's reading). Callers have refused configs where that differs.
func configKey(m map[string]any, name string) (any, bool) {
	if v, ok := m[name]; ok {
		return v, true
	}
	for k, v := range m {
		if strings.EqualFold(k, name) {
			return v, true
		}
	}
	return nil, false
}

// columnConfigs returns the column's four configs.
func columnConfigs(col responses.ColumnResponse) []map[string]any {
	return []map[string]any{col.ProcessorConfig, col.DerivedConfig, col.DatasourceConfig, col.OutConfig}
}

// engineConfig is the config the workflow engine reads for the column's type
// (processor/interface.go extractColumnConfigAndRunSettings).
func engineConfig(col responses.ColumnResponse) map[string]any {
	switch col.ColumnType {
	case "static", "processor":
		return col.ProcessorConfig
	case "derived":
		return col.DerivedConfig
	case "datasource":
		return col.DatasourceConfig
	case "out":
		return col.OutConfig
	}
	return nil
}

// nonCanonicalConfig checks all four configs (the engine reads the type's, the backend reads
// the others) and returns the first problem nonCanonicalKey finds.
func nonCanonicalConfig(col responses.ColumnResponse) string {
	for _, cfg := range columnConfigs(col) {
		if cfg == nil {
			continue
		}
		if bad := nonCanonicalKey(cfg, engineConfigSchema, ""); bad != "" {
			return bad
		}
	}
	return ""
}
