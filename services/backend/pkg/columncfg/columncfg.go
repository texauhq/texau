// Package columncfg keeps table column configs (processorConfig, derivedConfig,
// datasourceConfig, outConfig) in one canonical key spelling.
//
// The workflow service decodes these configs into Go structs with encoding/json, which
// matches object keys to fields without regard to case, while the backend reads them as maps
// by exact key. A key spelled Http_Endpoint was therefore invisible to backend validation but
// used by the engine. Every config the backend accepts or reads is mapped here to the
// canonical spelling of the field it sets, so both services see the same thing.
//
// The known fields come from column_config_keys.golden, a copy of the list the workflow
// service generates from its structs (entities.ColumnConfig, and entities.RunSettings under
// run_settings). Tests in both modules fail if the copies or the structs drift.
//
// Unknown keys are kept as sent. By construction they never fold to a known field at the
// same level: such a key is a variant spelling of that field and is renamed.
package columncfg

import (
	"bufio"
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

//go:embed column_config_keys.golden
var goldenKeys string

type node struct {
	fields map[string]*field // by folded name
}

type field struct {
	name  string
	child *node // nil: value is free-form (map, scalar, list of scalars)
}

var root = parseKeyPaths(goldenKeys)

// parseKeyPaths builds the key tree from dotted paths; "name[]" marks an array of objects
// and is transparent here (arrays are walked element by element).
func parseKeyPaths(list string) *node {
	r := &node{fields: map[string]*field{}}
	sc := bufio.NewScanner(strings.NewReader(list))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		cur := r
		parts := strings.Split(line, ".")
		for i, part := range parts {
			name := strings.TrimSuffix(part, "[]")
			f := cur.fields[Fold(name)]
			if f == nil {
				f = &field{name: name}
				cur.fields[Fold(name)] = f
			}
			if i < len(parts)-1 {
				if f.child == nil {
					f.child = &node{fields: map[string]*field{}}
				}
				cur = f.child
			}
		}
	}
	return r
}

// KeyPaths lists the known key paths in the golden file format (for drift tests).
func KeyPaths() []string {
	var out []string
	var walk func(n *node, prefix string)
	walk = func(n *node, prefix string) {
		for _, f := range n.fields {
			out = append(out, prefix+f.name)
			if f.child != nil {
				walk(f.child, prefix+f.name+".")
			}
		}
	}
	walk(root, "")
	sort.Strings(out)
	return out
}

// Fold folds a key the way encoding/json compares object keys with struct field names.
func Fold(s string) string {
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

// KeyError reports two keys of one object that set the same field.
type KeyError struct {
	Path   string // canonical path of the field, e.g. "http_endpoint.url"
	First  string
	Second string
}

func (e *KeyError) Error() string {
	if e.First == e.Second {
		return fmt.Sprintf("key %q appears more than once", e.First)
	}
	return fmt.Sprintf("keys %q and %q both set %q; send it once, spelled %q", e.First, e.Second, e.Path, lastSegment(e.Path))
}

func lastSegment(path string) string {
	if i := strings.LastIndexByte(path, '.'); i >= 0 {
		return path[i+1:]
	}
	return path
}

// jsonbOrder sorts keys the way PostgreSQL stores jsonb object keys (shorter first, then by
// bytes). encoding/json keeps the last of several keys that set one field, so on a stored
// config the key last in this order is the one the workflow service used.
func jsonbOrder(keys []string) {
	sort.Slice(keys, func(i, j int) bool {
		if len(keys[i]) != len(keys[j]) {
			return len(keys[i]) < len(keys[j])
		}
		return keys[i] < keys[j]
	})
}

// Canonicalize returns a copy of cfg in which every known key, at every level decoded field by
// field, has its canonical spelling. Two keys that set one field are an error (*KeyError).
// A nil map stays nil.
func Canonicalize(cfg map[string]interface{}) (map[string]interface{}, error) {
	if cfg == nil {
		return nil, nil
	}
	out, _, err := canonObject(cfg, root, "", true)
	return out, err
}

// CanonicalizeRunSettings canonicalizes a bare run_settings object (as stored on a
// waterfall group), using the run_settings fields.
func CanonicalizeRunSettings(rs map[string]interface{}) (map[string]interface{}, error) {
	if rs == nil {
		return nil, nil
	}
	out, _, err := canonObject(rs, root.fields[Fold("run_settings")].child, "run_settings.", true)
	return out, err
}

// CanonicalizeStored is Canonicalize for configs already in the database, which may hold
// variant spellings written before canonicalization. It never fails. A config in which two
// keys set one field (see StoredConflict) is returned unchanged: no winner is picked, because
// the workflow used both (object twins were merged). changed reports whether anything was
// renamed or dropped.
func CanonicalizeStored(cfg map[string]interface{}) (out map[string]interface{}, changed bool) {
	if cfg == nil {
		return nil, false
	}
	if StoredConflict(cfg) != nil {
		return cfg, false
	}
	out, changed, _ = canonObject(cfg, root, "", false)
	return out, changed
}

// StoredConflict reports the first pair of keys in a stored config that set one field (at
// any level, within one object), or nil. It accepts the same shapes as
// CanonicalizeStoredValue. A config stored as a JSON string is inert and has no conflict.
func StoredConflict(v interface{}) *KeyError {
	inner := unwrap(v)
	var m map[string]interface{}
	switch t := inner.(type) {
	case nil:
		return nil
	case map[string]interface{}:
		m = t
	case []byte:
		m = storedObject(t)
	case json.RawMessage:
		m = storedObject(t)
	case string:
		m = storedObject([]byte(t))
	default:
		m, _ = asStringMap(inner)
	}
	if m == nil {
		return nil
	}
	_, _, err := canonObject(m, root, "", true)
	var ke *KeyError
	if errors.As(err, &ke) {
		return ke
	}
	return nil
}

// storedObject decodes raw JSON holding an object that may need canonicalization; nil for
// anything else (including a JSON string and an already canonical object).
func storedObject(raw []byte) map[string]interface{} {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' || !mayNeedCanon(trimmed) {
		return nil
	}
	var m map[string]interface{}
	if json.Unmarshal(trimmed, &m) != nil {
		return nil
	}
	return m
}

// IsJSONString reports whether a stored config is a JSON string (a double-encoded object).
// The workflow ignores such a config, so callers must neither read it as an object nor write
// it back as one.
func IsJSONString(v interface{}) bool {
	var raw []byte
	switch t := unwrap(v).(type) {
	case []byte:
		raw = t
	case json.RawMessage:
		raw = t
	case string:
		raw = []byte(t)
	default:
		return false
	}
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) > 0 && trimmed[0] == '"'
}

// StoredReadings returns the ways the backend must consider a stored config read, in
// canonical spelling. A config without conflicting keys has one reading. A config in which two
// keys set one field has three: the first spelling alone, the last spelling alone (jsonb key
// order), and the release workflow's reading (keys in byte order, object twins merged, the
// later one winning per field). Callers take the strictest result over all readings.
func StoredReadings(cfg map[string]interface{}) []map[string]interface{} {
	if cfg == nil {
		return nil
	}
	if StoredConflict(cfg) == nil {
		out, _ := CanonicalizeStored(cfg)
		return []map[string]interface{}{out}
	}
	return []map[string]interface{}{
		readingObject(cfg, root, true, readFirst),
		readingObject(cfg, root, true, readLast),
		readingObject(cfg, root, true, readMerge),
	}
}

type readMode int

const (
	readFirst readMode = iota
	readLast
	readMerge
)

func readingObject(in map[string]interface{}, n *node, top bool, mode readMode) map[string]interface{} {
	keys := make([]string, 0, len(in))
	for k := range in {
		keys = append(keys, k)
	}
	if mode == readMerge {
		sort.Strings(keys) // the release workflow re-marshalled the config through a map
	} else {
		jsonbOrder(keys)
	}
	out := make(map[string]interface{}, len(in))
	for _, k := range keys {
		v := in[k]
		f := n.fields[Fold(k)]
		if f == nil {
			out[k] = v
			continue
		}
		if top && f.name == "run_settings" && k != f.name {
			continue // read by its exact key only
		}
		if f.child != nil {
			v = readingValue(v, f.child, mode)
		}
		prev, dup := out[f.name]
		switch {
		case !dup:
			out[f.name] = v
		case mode == readLast:
			out[f.name] = v
		case mode == readMerge:
			out[f.name] = deepMerge(prev, v)
		}
	}
	return out
}

func readingValue(v interface{}, n *node, mode readMode) interface{} {
	switch t := v.(type) {
	case map[string]interface{}:
		return readingObject(t, n, false, mode)
	case []interface{}:
		out := make([]interface{}, len(t))
		for i, e := range t {
			out[i] = readingValue(e, n, mode)
		}
		return out
	}
	return v
}

// deepMerge merges b into a as encoding/json decodes a second object into the same value:
// objects merge key by key, anything else is replaced.
func deepMerge(a, b interface{}) interface{} {
	am, aok := a.(map[string]interface{})
	bm, bok := b.(map[string]interface{})
	if !aok || !bok {
		return b
	}
	out := make(map[string]interface{}, len(am)+len(bm))
	for k, v := range am {
		out[k] = v
	}
	for k, v := range bm {
		if prev, ok := out[k]; ok {
			out[k] = deepMerge(prev, v)
		} else {
			out[k] = v
		}
	}
	return out
}

func canonObject(in map[string]interface{}, n *node, path string, strict bool) (map[string]interface{}, bool, error) {
	keys := make([]string, 0, len(in))
	for k := range in {
		keys = append(keys, k)
	}
	jsonbOrder(keys)
	out := make(map[string]interface{}, len(in))
	from := make(map[string]string, len(in)) // canonical name -> source key
	changed := false
	for _, k := range keys {
		v := in[k]
		f := n.fields[Fold(k)]
		if f == nil {
			out[k] = v
			continue
		}
		if !strict && path == "" && f.name == "run_settings" && k != f.name {
			// The workflow reads run_settings by its exact key only; a stored variant was
			// never used, so it is not used here either.
			changed = true
			continue
		}
		if prev, dup := from[f.name]; dup {
			if strict {
				return nil, false, &KeyError{Path: path + f.name, First: prev, Second: k}
			}
			changed = true // an earlier key is dropped
		}
		if k != f.name {
			changed = true
		}
		from[f.name] = k
		if f.child != nil {
			cv, c, err := canonValue(v, f.child, path+f.name+".", strict)
			if err != nil {
				return nil, false, err
			}
			v = cv
			changed = changed || c
		}
		out[f.name] = v
	}
	return out, changed, nil
}

func canonValue(v interface{}, n *node, path string, strict bool) (interface{}, bool, error) {
	switch t := v.(type) {
	case map[string]interface{}:
		return canonObject(t, n, path, strict)
	case []interface{}:
		out := make([]interface{}, len(t))
		changed := false
		for i, e := range t {
			ce, c, err := canonValue(e, n, path, strict)
			if err != nil {
				return nil, false, err
			}
			out[i] = ce
			changed = changed || c
		}
		return out, changed, nil
	case []map[string]interface{}:
		out := make([]interface{}, len(t))
		changed := false
		for i, e := range t {
			ce, c, err := canonObject(e, n, path, strict)
			if err != nil {
				return nil, false, err
			}
			out[i] = ce
			changed = changed || c
		}
		return out, changed, nil
	}
	return v, false, nil
}

// CanonicalizeStoredValue canonicalizes a config as loaded from a jsonb column. It accepts
// the shapes a load produces: []byte, string, json.RawMessage or a map, also behind pointers
// and interfaces (GORM fills an interface{} field with a *interface{}). It returns v itself
// when nothing changes, and otherwise the canonical value without the pointer (raw JSON stays
// raw JSON of the same kind; a double-encoded JSON string comes back as plain JSON bytes).
// Values that are not a JSON object, configs stored as a JSON string (inert in the
// workflow), configs with conflicting keys (StoredConflict) and nil pointers are returned
// unchanged.
//
// Raw JSON is edited in place: only known keys are renamed and dropped, so numbers, string
// escaping, whitespace and key order stay exactly as stored.
func CanonicalizeStoredValue(v interface{}) interface{} {
	inner := unwrap(v)
	if inner == nil {
		return v
	}
	switch t := inner.(type) {
	case map[string]interface{}:
		if out, changed := CanonicalizeStored(t); changed {
			return out
		}
	case []byte:
		if out, ok := canonicalizeStoredJSON(t); ok {
			return out
		}
	case json.RawMessage:
		if out, ok := canonicalizeStoredJSON(t); ok {
			return json.RawMessage(out)
		}
	case string:
		if out, ok := canonicalizeStoredJSON([]byte(t)); ok {
			return string(out)
		}
	default:
		if m, ok := asStringMap(inner); ok {
			if out, changed := CanonicalizeStored(m); changed {
				return out
			}
		}
	}
	return v
}

// unwrap follows pointers and interfaces to the value they hold; nil for a nil pointer.
func unwrap(v interface{}) interface{} {
	for v != nil {
		rv := reflect.ValueOf(v)
		if rv.Kind() != reflect.Ptr && rv.Kind() != reflect.Interface {
			return v
		}
		if rv.IsNil() {
			return nil
		}
		v = rv.Elem().Interface()
	}
	return nil
}

// asStringMap converts a named map type with string keys (such as models.JSONB).
func asStringMap(v interface{}) (map[string]interface{}, bool) {
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Map || rv.Type().Key().Kind() != reflect.String {
		return nil, false
	}
	m := make(map[string]interface{}, rv.Len())
	iter := rv.MapRange()
	for iter.Next() {
		m[iter.Key().String()] = iter.Value().Interface()
	}
	return m, true
}

func canonicalizeStoredJSON(raw []byte) ([]byte, bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, false
	}
	// A JSON string (double-encoded object) is inert in the workflow: left as stored.
	if trimmed[0] != '{' || !mayNeedCanon(raw) {
		return nil, false
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	edits, err := rawEdits(dec, raw, root, true)
	if err != nil || len(edits) == 0 {
		return nil, false
	}
	out := make([]byte, 0, len(raw))
	pos := 0
	for _, e := range edits {
		out = append(out, raw[pos:e.start]...)
		out = append(out, e.repl...)
		pos = e.end
	}
	out = append(out, raw[pos:]...)
	return out, true
}

// knownFolds maps the folded spelling of every known key, at any level, to its canonical
// spelling(s). Used by mayNeedCanon.
var knownFolds = func() map[string][]string {
	m := map[string][]string{}
	var walk func(n *node)
	walk = func(n *node) {
		for fold, f := range n.fields {
			if !containsString(m[fold], f.name) {
				m[fold] = append(m[fold], f.name)
			}
			if f.child != nil {
				walk(f.child)
			}
		}
	}
	walk(root)
	return m
}()

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// mayNeedCanon is a fast, allocation-free scan of raw JSON: false when no object key (at any
// level) is a variant spelling of a known key, so the stored config is already canonical.
// Keys with escapes or non-ASCII bytes answer true (the full walk decides).
func mayNeedCanon(raw []byte) bool {
	var buf [64]byte
	for i := 0; i < len(raw); i++ {
		if raw[i] != '"' {
			continue
		}
		start := i + 1
		j := start
		simple := true
		for ; j < len(raw) && raw[j] != '"'; j++ {
			if raw[j] == '\\' {
				simple = false
				j++
			} else if raw[j] >= utf8.RuneSelf {
				simple = false
			}
		}
		if j >= len(raw) {
			return true
		}
		i = j
		k := skipSpace(raw, j+1)
		if k >= len(raw) || raw[k] != ':' {
			continue // a string value, not a key
		}
		key := raw[start:j]
		if !simple {
			return true
		}
		if len(key) > len(buf) {
			continue // longer than every known key
		}
		folded := buf[:len(key)]
		for x, c := range key {
			if 'a' <= c && c <= 'z' {
				c -= 'a' - 'A'
			}
			folded[x] = c
		}
		names, ok := knownFolds[string(folded)]
		if !ok {
			continue
		}
		if !containsString(names, string(key)) {
			return true
		}
	}
	return false
}

// errTwins stops the raw rewrite of a config in which two keys set one field.
var errTwins = errors.New("columncfg: conflicting keys")

// rawEdit replaces raw[start:end] with repl.
type rawEdit struct {
	start, end int
	repl       string
}

type rawMember struct {
	prevEnd, keyStart, keyEnd, valEnd int
	key                               string
	f                                 *field
	child                             []rawEdit
}

// rawEdits walks one JSON value and returns, in order, the edits that put the known keys of
// node n (nil: not a decoded struct, nothing to change) in canonical spelling. Of several keys
// for one field the last one is kept, as encoding/json does; the others are removed. At the
// top level a variant of run_settings is removed: the workflow reads run_settings by its exact
// key only and never used it.
func rawEdits(dec *json.Decoder, raw []byte, n *node, top bool) ([]rawEdit, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	d, ok := tok.(json.Delim)
	if !ok {
		return nil, nil
	}
	var edits []rawEdit
	switch d {
	case '[':
		for dec.More() {
			e, err := rawEdits(dec, raw, n, false)
			if err != nil {
				return nil, err
			}
			edits = append(edits, e...)
		}
	case '{':
		var members []rawMember
		prevEnd := int(dec.InputOffset())
		for dec.More() {
			kt, err := dec.Token()
			if err != nil {
				return nil, err
			}
			m := rawMember{prevEnd: prevEnd, keyEnd: int(dec.InputOffset())}
			m.key, _ = kt.(string)
			m.keyStart = openingQuote(raw, m.keyEnd)
			if m.keyStart < 0 {
				return nil, errors.New("columncfg: key not found")
			}
			var child *node
			if n != nil {
				m.f = n.fields[Fold(m.key)]
				if m.f != nil {
					child = m.f.child
				}
			}
			if m.child, err = rawEdits(dec, raw, child, false); err != nil {
				return nil, err
			}
			m.valEnd = int(dec.InputOffset())
			prevEnd = m.valEnd
			members = append(members, m)
		}
		ignored := func(m rawMember) bool {
			return top && m.f != nil && m.f.name == "run_settings" && m.key != "run_settings"
		}
		last := map[string]int{} // canonical field -> index of the member that sets it
		seen := map[string]bool{}
		for i, m := range members {
			if m.f == nil {
				continue
			}
			if seen[m.f.name] {
				return nil, errTwins // two keys for one field: left as stored
			}
			seen[m.f.name] = true
			if !ignored(m) {
				last[m.f.name] = i
			}
		}
		keptBefore := false
		for i, m := range members {
			drop := ignored(m) || (m.f != nil && last[m.f.name] != i)
			if drop {
				if keptBefore {
					edits = append(edits, rawEdit{start: m.prevEnd, end: m.valEnd})
				} else {
					end := skipSpace(raw, m.valEnd)
					if end < len(raw) && raw[end] == ',' {
						end = skipSpace(raw, end+1)
					} else {
						end = m.valEnd
					}
					edits = append(edits, rawEdit{start: m.keyStart, end: end})
				}
				continue
			}
			keptBefore = true
			if m.f != nil && m.key != m.f.name {
				edits = append(edits, rawEdit{start: m.keyStart, end: m.keyEnd, repl: `"` + m.f.name + `"`})
			}
			edits = append(edits, m.child...)
		}
	}
	if _, err := dec.Token(); err != nil { // closing delimiter
		return nil, err
	}
	return edits, nil
}

// openingQuote returns the index of the quote that opens the JSON string ending at end (the
// byte before end is its closing quote), or -1.
func openingQuote(raw []byte, end int) int {
	for i := end - 2; i >= 0; i-- {
		if raw[i] != '"' {
			continue
		}
		bs := 0
		for j := i - 1; j >= 0 && raw[j] == '\\'; j-- {
			bs++
		}
		if bs%2 == 0 {
			return i
		}
	}
	return -1
}

func skipSpace(raw []byte, i int) int {
	for i < len(raw) && (raw[i] == ' ' || raw[i] == '\t' || raw[i] == '\n' || raw[i] == '\r') {
		i++
	}
	return i
}

// ErrDuplicateKey marks raw JSON in which one object has the same key twice.
var ErrDuplicateKey = errors.New("duplicate key")

// CheckDuplicateKeys returns an error wrapping ErrDuplicateKey when any object in raw has
// the same key twice (after unescaping). encoding/json silently keeps the last one. Invalid
// JSON returns nil; the decoder that follows reports it.
func CheckDuplicateKeys(raw []byte) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber() // numbers out of float64 range (1e400) are still walked past
	err := checkDupValue(dec, "")
	if errors.Is(err, ErrDuplicateKey) {
		return err
	}
	return nil
}

func checkDupValue(dec *json.Decoder, path string) error {
	tok, err := dec.Token()
	if err != nil {
		if err == io.EOF {
			return nil
		}
		return err
	}
	d, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	switch d {
	case '{':
		seen := map[string]bool{}
		for dec.More() {
			kt, err := dec.Token()
			if err != nil {
				return err
			}
			k, _ := kt.(string)
			if seen[k] {
				return fmt.Errorf("%w %q in %s", ErrDuplicateKey, k, displayPath(path))
			}
			seen[k] = true
			if err := checkDupValue(dec, path+"."+k); err != nil {
				return err
			}
		}
	case '[':
		for dec.More() {
			if err := checkDupValue(dec, path+"[]"); err != nil {
				return err
			}
		}
	}
	_, err = dec.Token()
	return err
}

func displayPath(path string) string {
	if path == "" {
		return "the request body"
	}
	return strings.TrimPrefix(path, ".")
}

// ConfigFieldForColumnType names the config the workflow service reads a column's settings
// (and run_settings) from: processorConfig for static and processor columns, and the config
// of the same name for derived, datasource and out columns. Unknown types return "".
func ConfigFieldForColumnType(columnType string) string {
	switch columnType {
	case "static", "processor":
		return "processorConfig"
	case "derived":
		return "derivedConfig"
	case "datasource":
		return "datasourceConfig"
	case "out":
		return "outConfig"
	}
	return ""
}
