package entities

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// Column configs (processorConfig, derivedConfig, datasourceConfig, outConfig) are decoded
// into ColumnConfig with encoding/json, which matches object keys to struct fields without
// regard to case and keeps the last of several keys that match one field. run_settings is
// read from the same object by its exact key (extractColumnConfigAndRunSettings) and decoded
// into RunSettings. The backend validates these configs by exact key, so a config in which
// two keys set the same field could be validated on one value and run on another.
//
// The known keys are derived from the structs by reflection. The backend keeps a copy of the
// list (testdata/column_config_keys.golden); tests in both modules fail when they drift.

// configKeyNode is one level of a config object: its known fields by folded name.
type configKeyNode struct {
	fields map[string]*configKeyField
}

type configKeyField struct {
	name  string         // canonical spelling (json tag, or Go name when untagged)
	array bool           // the value is an array of objects
	child *configKeyNode // nil: the value is not decoded field by field
}

var (
	columnConfigKeysOnce sync.Once
	columnConfigKeysRoot *configKeyNode
)

func columnConfigKeySchema() *configKeyNode {
	columnConfigKeysOnce.Do(func() {
		root := buildConfigKeyNode(reflect.TypeOf(ColumnConfig{}))
		root.fields[foldConfigKey("run_settings")] = &configKeyField{
			name:  "run_settings",
			child: buildConfigKeyNode(reflect.TypeOf(RunSettings{})),
		}
		columnConfigKeysRoot = root
	})
	return columnConfigKeysRoot
}

// buildConfigKeyNode lists the fields encoding/json decodes for struct type t.
func buildConfigKeyNode(t reflect.Type) *configKeyNode {
	node := &configKeyNode{fields: map[string]*configKeyField{}}
	addConfigKeyFields(node, t)
	return node
}

func addConfigKeyFields(node *configKeyNode, t reflect.Type) {
	for i := 0; i < t.NumField(); i++ {
		sf := t.Field(i)
		tag := sf.Tag.Get("json")
		if tag == "-" {
			continue
		}
		name, _, _ := strings.Cut(tag, ",")
		ft := sf.Type
		for ft.Kind() == reflect.Pointer {
			ft = ft.Elem()
		}
		if sf.Anonymous && name == "" && ft.Kind() == reflect.Struct {
			addConfigKeyFields(node, ft)
			continue
		}
		if !sf.IsExported() {
			continue
		}
		if name == "" {
			name = sf.Name
		}
		field := &configKeyField{name: name}
		elem := ft
		if elem.Kind() == reflect.Slice || elem.Kind() == reflect.Array {
			elem = elem.Elem()
			for elem.Kind() == reflect.Pointer {
				elem = elem.Elem()
			}
			field.array = elem.Kind() == reflect.Struct
		}
		if elem.Kind() == reflect.Struct {
			field.child = buildConfigKeyNode(elem)
		}
		node.fields[foldConfigKey(name)] = field
	}
}

// ColumnConfigKeyPaths lists every known column config key as a dotted path, sorted.
// A field holding an array of objects is written name[] before its children.
func ColumnConfigKeyPaths() []string {
	var out []string
	var walk func(n *configKeyNode, prefix string)
	walk = func(n *configKeyNode, prefix string) {
		for _, f := range n.fields {
			path := prefix + f.name
			out = append(out, path)
			if f.child != nil {
				p := path
				if f.array {
					p += "[]"
				}
				walk(f.child, p+".")
			}
		}
	}
	walk(columnConfigKeySchema(), "")
	sort.Strings(out)
	return out
}

// foldConfigKey folds a key the way encoding/json compares object keys with field names
// (bytes.EqualFold semantics, including the Unicode simple folds).
func foldConfigKey(s string) string {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); {
		if c := s[i]; c < utf8.RuneSelf {
			if 'a' <= c && c <= 'z' {
				c -= 'a' - 'A'
			}
			out = append(out, c)
			i++
			continue
		}
		r, n := utf8.DecodeRuneInString(s[i:])
		for {
			r2 := unicode.SimpleFold(r)
			if r2 <= r {
				r = r2
				break
			}
			r = r2
		}
		out = utf8.AppendRune(out, r)
		i += n
	}
	return string(out)
}

// ErrColumnConfigKeys marks a config rejected for keys that set the same field twice.
var ErrColumnConfigKeys = errors.New("column config has conflicting keys")

// CheckColumnConfigKeys returns an error wrapping ErrColumnConfigKeys when, in any object
// decoded field by field, two keys set the same known field: an exact duplicate or two
// spellings that differ only in case. Unknown keys and keys inside free-form maps
// (input_mapping, headers, ...) are not checked. Invalid JSON is left to the decoder.
func CheckColumnConfigKeys(raw string) error {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader([]byte(raw)))
	err := checkConfigKeyValue(dec, columnConfigKeySchema(), "")
	if errors.Is(err, ErrColumnConfigKeys) {
		return err
	}
	return nil
}

func checkConfigKeyValue(dec *json.Decoder, node *configKeyNode, path string) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		seen := map[string]string{}
		for dec.More() {
			keyTok, err := dec.Token()
			if err != nil {
				return err
			}
			key, _ := keyTok.(string)
			var field *configKeyField
			if node != nil {
				field = node.fields[foldConfigKey(key)]
			}
			if field == nil {
				if err := skipConfigValue(dec); err != nil {
					return err
				}
				continue
			}
			if prev, dup := seen[field.name]; dup {
				return fmt.Errorf("%w: keys %q and %q both set %s", ErrColumnConfigKeys, prev, key, path+field.name)
			}
			seen[field.name] = key
			if field.child == nil {
				if err := skipConfigValue(dec); err != nil {
					return err
				}
				continue
			}
			if err := checkConfigKeyValue(dec, field.child, path+field.name+"."); err != nil {
				return err
			}
		}
	case '[':
		for dec.More() {
			if err := checkConfigKeyValue(dec, node, path); err != nil {
				return err
			}
		}
	}
	_, err = dec.Token() // closing delimiter
	return err
}

func skipConfigValue(dec *json.Decoder) error {
	depth := 0
	for {
		tok, err := dec.Token()
		if err != nil {
			if err == io.EOF {
				return io.ErrUnexpectedEOF
			}
			return err
		}
		if d, ok := tok.(json.Delim); ok {
			if d == '{' || d == '[' {
				depth++
			} else {
				depth--
			}
		}
		if depth == 0 {
			return nil
		}
	}
}
