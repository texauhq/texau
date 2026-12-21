package mcpbridge

import (
	"bytes"
	"encoding/json"
	"reflect"
)

// Every tool result passes through sanitizeResult before it is sent: each string in it (names,
// labels, messages, error text from the server) is cleaned with cleanText, and a result that
// carries names gets NamesNotice when it has no notice of its own. The one exception is a cell
// value, which a tool wraps in exactValue: it goes out exactly as stored, so a value the agent
// reads and writes back is not changed behind its back. JSON escaping keeps control
// characters in it harmless to the protocol; capRowCells adds containsHiddenCharacters and a
// cleaned display copy next to a value that holds characters cleanText would drop.

// exactValue is a cell value sent exactly as stored.
type exactValue struct{ v any }

// MarshalJSON encodes the wrapped value.
func (e exactValue) MarshalJSON() ([]byte, error) { return json.Marshal(e.v) }

// nameKeys are result keys whose values are server names or labels.
var nameKeys = map[string]bool{
	"name": true, "displayName": true, "workbookName": true, "columnName": true, "templateName": true,
	"title": true, "provider": true, "providerName": true, "description": true, "header": true,
}

// sanitizeResult cleans every string of a result except exact cell values, and adds
// NamesNotice when the result carries names and no notice.
func sanitizeResult(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	named := false
	out := sanitizeMap(m, &named)
	if _, has := out["notice"]; named && !has {
		out["notice"] = NamesNotice
	}
	return out
}

func sanitizeMap(m map[string]any, named *bool) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		if nameKeys[k] {
			*named = true
		}
		ck := cleanText(k)
		if ck != k {
			if _, taken := m[ck]; taken {
				ck = k
			}
		}
		out[ck] = sanitizeAny(v, named)
	}
	return out
}

func sanitizeAny(v any, named *bool) any {
	switch t := v.(type) {
	case nil, bool, int, int64, float64, json.Number:
		return t
	case exactValue:
		return t.v
	case string:
		return cleanText(t)
	case map[string]any:
		return sanitizeMap(t, named)
	case []any:
		out := make([]any, len(t))
		for i, item := range t {
			out[i] = sanitizeAny(item, named)
		}
		return out
	case []string:
		out := make([]string, len(t))
		for i, item := range t {
			out[i] = cleanText(item)
		}
		return out
	case []map[string]any:
		out := make([]map[string]any, len(t))
		for i, item := range t {
			out[i] = sanitizeMap(item, named)
		}
		return out
	}
	// A typed value (a response struct, a typed slice): read it as JSON, and keep the typed
	// value when cleaning changes nothing, so its numbers keep their types.
	if rv := reflect.ValueOf(v); (rv.Kind() == reflect.Pointer || rv.Kind() == reflect.Slice || rv.Kind() == reflect.Map) && rv.IsNil() {
		return v
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return v
	}
	var generic any
	if json.Unmarshal(raw, &generic) != nil {
		return v
	}
	cleaned := sanitizeAny(generic, named)
	before, err1 := json.Marshal(generic)
	after, err2 := json.Marshal(cleaned)
	if err1 == nil && err2 == nil && bytes.Equal(before, after) {
		return v
	}
	return cleaned
}

// exactCellValue sets the value member of one cell object: exact, with
// containsHiddenCharacters and a cleaned display copy when cleaning would change it. Every
// other member (status, error text) is cleaned by sanitizeResult as usual.
func exactCellValue(cell map[string]any, value any) {
	cell["value"] = exactValue{v: value}
	if hasHiddenText(value) {
		cell["containsHiddenCharacters"] = true
		cell["display"] = cleanValue(value)
	}
}

// hasHiddenText reports whether cleaning would change any string or key in v. It checks each
// one, so a cleaned key that collides with another key (and is kept as it was) still counts.
func hasHiddenText(v any) bool {
	switch t := v.(type) {
	case string:
		return cleanText(t) != t
	case map[string]any:
		for k, item := range t {
			if cleanText(k) != k || hasHiddenText(item) {
				return true
			}
		}
	case []any:
		for _, item := range t {
			if hasHiddenText(item) {
				return true
			}
		}
	}
	return false
}
