package services

import (
	"strings"

	"github.com/google/uuid"

	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/columncfg"
)

// Column configs and personal access tokens.
//
// The backend reads column configs as maps with exact keys; the workflow service decodes the
// same JSON into structs, and encoding/json matches field names without regard to case (and
// keeps the last of duplicate keys). So "Http_Endpoint" is an HTTP column to the workflow and
// an unknown key to an exact-key check.
//
// Two rules close that gap:
//   - Reading: the policy looks a key up under every spelling encoding/json would accept
//     (configValues), so a column stored with an odd spelling is judged by what runs.
//   - Writing: a config a token sends must use exactly the keys below, spelled exactly, with
//     no key repeated under another case, and only in the config the column type runs. The
//     backend then stores the canonical form canonicalAgentConfig builds, never the client map.

// agentConfigKeys are the exact keys a token may set in that config, per column type.
var agentConfigKeys = map[string]map[string]bool{
	"static":     {"run_settings": true},
	"processor":  {"action_id": true, "input_mapping": true, "output_mapping": true, "run_settings": true},
	"datasource": {"action_id": true, "input_mapping": true, "output_mapping": true, "run_settings": true},
	"derived":    {"formula": true, "run_settings": true},
}

var agentRunSettingsKeys = map[string]bool{"depends_on": true, "trigger_columns": true, "auto_trigger": true, "run_conditions": true}

var agentCrossRefKeys = map[string]bool{"tableInstanceId": true, "columnId": true}

// sameJSONKey reports whether encoding/json could decode key a into a field named b
// (columncfg.Fold, the fold the canonical key table uses). It is a superset: strings.EqualFold
// also counts.
func sameJSONKey(a, b string) bool {
	return strings.EqualFold(a, b) || columncfg.Fold(a) == columncfg.Fold(b)
}

// configValues returns the values of every key in cfg that encoding/json would read as key.
func configValues(cfg map[string]interface{}, key string) []interface{} {
	var out []interface{}
	for k, v := range cfg {
		if sameJSONKey(k, key) {
			out = append(out, v)
		}
	}
	return out
}

// configHas reports whether any spelling of any of the keys holds a non-empty value.
func configHas(cfg map[string]interface{}, keys ...string) bool {
	for _, key := range keys {
		for _, v := range configValues(cfg, key) {
			if nonEmpty(v) {
				return true
			}
		}
	}
	return false
}

// checkExactKeys refuses a key that is not allowed, a key that differs from an allowed key only
// by case, and two keys the workflow would read as the same field.
func checkExactKeys(m map[string]interface{}, allowed map[string]bool, where string) error {
	seen := map[string]string{}
	for k := range m {
		if !allowed[k] {
			return agentColumnRefused("new", "config_key_not_allowed:"+where+"."+k)
		}
		f := columncfg.Fold(k)
		if prev, dup := seen[f]; dup {
			return agentColumnRefused("new", "config_key_repeated:"+where+"."+prev)
		}
		seen[f] = k
	}
	return nil
}

// canonicalAgentConfig checks a config a token sends for a column type and returns the form
// the backend stores. Anything outside the allow-list is refused, not dropped.
func canonicalAgentConfig(columnType string, cfg map[string]interface{}) (map[string]interface{}, error) {
	allowed, ok := agentConfigKeys[columnType]
	if !ok {
		return nil, agentColumnRefused("new", "config_not_allowed")
	}
	if err := checkExactKeys(cfg, allowed, columncfg.ConfigFieldForColumnType(columnType)); err != nil {
		return nil, err
	}
	out := make(map[string]interface{}, len(cfg))
	for k, v := range cfg {
		switch k {
		case "action_id":
			id, ok := v.(string)
			if !ok {
				return nil, agentColumnRefused("new", "invalid_action_id")
			}
			if _, err := uuid.Parse(id); err != nil {
				return nil, agentColumnRefused("new", "invalid_action_id")
			}
			out[k] = id
		case "formula":
			f, ok := v.(string)
			if !ok {
				return nil, agentColumnRefused("new", "invalid_formula")
			}
			out[k] = f
		case "input_mapping", "output_mapping":
			m, err := canonicalMapping(k, v)
			if err != nil {
				return nil, err
			}
			out[k] = m
		case "run_settings":
			rs, err := canonicalRunSettings(v)
			if err != nil {
				return nil, err
			}
			out[k] = rs
		}
	}
	return out, nil
}

// canonicalMapping accepts an object whose values are scalars or cross-table references
// spelled exactly {"tableInstanceId": "...", "columnId": "..."}.
func canonicalMapping(key string, v interface{}) (map[string]interface{}, error) {
	m, ok := v.(map[string]interface{})
	if !ok {
		return nil, agentColumnRefused("new", "invalid_"+key)
	}
	if err := checkExactKeysAnyName(m, key); err != nil {
		return nil, err
	}
	out := make(map[string]interface{}, len(m))
	for field, val := range m {
		switch x := val.(type) {
		case nil, string, bool, float64:
			out[field] = x
		case map[string]interface{}:
			if err := checkExactKeys(x, agentCrossRefKeys, key+"."+field); err != nil {
				return nil, err
			}
			t, tok := x["tableInstanceId"].(string)
			c, cok := x["columnId"].(string)
			if !tok || !cok {
				return nil, agentColumnRefused(key+"."+field, "invalid_reference")
			}
			out[field] = map[string]interface{}{"tableInstanceId": t, "columnId": c}
		default:
			return nil, agentColumnRefused(key+"."+field, "invalid_reference")
		}
	}
	return out, nil
}

// checkExactKeysAnyName refuses two mapping keys the workflow could read as one.
func checkExactKeysAnyName(m map[string]interface{}, where string) error {
	seen := map[string]bool{}
	for k := range m {
		f := columncfg.Fold(k)
		if seen[f] {
			return agentColumnRefused("new", "config_key_repeated:"+where+"."+k)
		}
		seen[f] = true
	}
	return nil
}

// canonicalRunSettings accepts depends_on and trigger_columns (lists of column ids),
// auto_trigger (a boolean) and run_conditions only as null: a token cannot set run conditions.
func canonicalRunSettings(v interface{}) (map[string]interface{}, error) {
	m, ok := v.(map[string]interface{})
	if !ok {
		return nil, agentColumnRefused("new", "invalid_run_settings")
	}
	if err := checkExactKeys(m, agentRunSettingsKeys, "run_settings"); err != nil {
		return nil, err
	}
	out := map[string]interface{}{}
	for k, val := range m {
		switch k {
		case "auto_trigger":
			b, ok := val.(bool)
			if !ok {
				return nil, agentColumnRefused("new", "invalid_run_settings")
			}
			out[k] = b
		case "depends_on", "trigger_columns":
			list, ok := val.([]interface{})
			if !ok && val != nil {
				return nil, agentColumnRefused("new", "invalid_run_settings")
			}
			ids := make([]interface{}, 0, len(list))
			for _, item := range list {
				id, ok := item.(string)
				if !ok {
					return nil, agentColumnRefused("new", "invalid_run_settings")
				}
				if _, err := uuid.Parse(id); err != nil {
					return nil, agentColumnRefused("new", "invalid_run_settings")
				}
				ids = append(ids, id)
			}
			out[k] = ids
		case "run_conditions":
			if val != nil {
				return nil, agentColumnRefused("new", "run_conditions")
			}
			out[k] = nil
		}
	}
	return out, nil
}
