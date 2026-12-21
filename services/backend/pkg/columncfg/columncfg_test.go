package columncfg

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The embedded list must be byte-identical to the one the workflow service generates from
// its structs (TestColumnConfigKeyPaths_MatchGolden there checks the structs side).
func TestGoldenKeys_MatchWorkflowCopy(t *testing.T) {
	wf, err := os.ReadFile("../../../workflow/entities/testdata/column_config_keys.golden")
	require.NoError(t, err)
	assert.Equal(t, string(wf), goldenKeys)
}

// The tree parsed from the golden list reproduces it (no path lost in parsing).
func TestKeyPaths_RoundTripGolden(t *testing.T) {
	var want []string
	for _, line := range strings.Split(goldenKeys, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		want = append(want, strings.ReplaceAll(line, "[]", ""))
	}
	got := KeyPaths()
	assert.ElementsMatch(t, want, got)
}

func TestCanonicalize_RenamesVariantsAtEveryLevel(t *testing.T) {
	in := map[string]interface{}{
		"Http_Endpoint": map[string]interface{}{
			"URL":     "https://example.com",
			"Headers": map[string]interface{}{"Authorization": "x", "authorization": "y"},
		},
		"Prompt_Config": map[string]interface{}{
			"USE_WEB_SEARCH": true,
			"Tools":          []interface{}{map[string]interface{}{"TYPE": "web_search"}},
			"Output_Column_Format": map[string]interface{}{
				"Response_Format": map[string]interface{}{"Json_Schema": map[string]interface{}{"Name": "n", "Schema": map[string]interface{}{"Type": "object"}}},
			},
		},
		"Run_Settings":  map[string]interface{}{"Auto_Trigger": true, "Run_Conditions": map[string]interface{}{"Conditions": []interface{}{}}},
		"Input_Mapping": map[string]interface{}{"Email": "col-1"},
		"ISACTIVE":      true,
		"customKey":     "kept",
	}
	out, err := Canonicalize(in)
	require.NoError(t, err)

	ep := out["http_endpoint"].(map[string]interface{})
	assert.Equal(t, "https://example.com", ep["url"])
	// headers are a free-form map: keys are not touched
	assert.Equal(t, map[string]interface{}{"Authorization": "x", "authorization": "y"}, ep["headers"])

	pc := out["prompt_config"].(map[string]interface{})
	assert.Equal(t, true, pc["use_web_search"])
	assert.Equal(t, "web_search", pc["tools"].([]interface{})[0].(map[string]interface{})["type"])
	js := pc["output_column_format"].(map[string]interface{})["response_format"].(map[string]interface{})["json_schema"].(map[string]interface{})
	assert.Equal(t, "n", js["name"])
	// schema is free-form JSON
	assert.Equal(t, map[string]interface{}{"Type": "object"}, js["schema"])

	rs := out["run_settings"].(map[string]interface{})
	assert.Equal(t, true, rs["auto_trigger"])
	// run_conditions is read as a map by exact key on both sides: untouched
	assert.Contains(t, rs["run_conditions"], "Conditions")

	assert.Equal(t, map[string]interface{}{"Email": "col-1"}, out["input_mapping"])
	assert.Equal(t, true, out["isActive"])
	assert.Equal(t, "kept", out["customKey"])
	assert.NotContains(t, out, "Http_Endpoint")
	assert.Len(t, out, 6)
}

func TestCanonicalize_CanonicalInputUnchanged(t *testing.T) {
	in := map[string]interface{}{
		"action_id":     "a",
		"input_mapping": map[string]interface{}{"x": "y"},
		"run_settings":  map[string]interface{}{"auto_trigger": false, "depends_on": []interface{}{"c"}},
		"promptConfig":  map[string]interface{}{"modelId": "m"}, // backend-only key, kept as sent
	}
	out, err := Canonicalize(in)
	require.NoError(t, err)
	assert.Equal(t, in, out)
	got, changed := CanonicalizeStored(in)
	assert.False(t, changed)
	assert.Equal(t, in, got)
}

func TestCanonicalize_Collisions(t *testing.T) {
	cases := map[string]map[string]interface{}{
		"top level":    {"http_endpoint": map[string]interface{}{}, "Http_Endpoint": map[string]interface{}{}},
		"two variants": {"Action_ID": "a", "ACTION_ID": "b"},
		"nested":       {"prompt_config": map[string]interface{}{"use_web_search": false, "Use_Web_Search": true}},
		"in array element": {"prompt_config": map[string]interface{}{"tools": []interface{}{
			map[string]interface{}{"type": "a", "Type": "b"},
		}}},
		"run_settings": {"run_settings": map[string]interface{}{"auto_trigger": false, "AUTO_TRIGGER": true}},
		"unicode fold": {"http_endpoint": map[string]interface{}{"send_idempotency_key": true, "send_idempotency_Key": false}},
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Canonicalize(in)
			var ke *KeyError
			require.True(t, errors.As(err, &ke), "got %v", err)
		})
	}
}

// Keys that differ only in case but set no known field are kept: the engine ignores them.
func TestCanonicalize_UnknownKeysDifferingInCaseKept(t *testing.T) {
	in := map[string]interface{}{"note": 1, "Note": 2}
	out, err := Canonicalize(in)
	require.NoError(t, err)
	assert.Equal(t, in, out)
}

// A stored config with two keys for one field is left exactly as stored: no winner is
// picked (the release engine merged object twins), and the conflict is reported.
func TestCanonicalizeStored_TwinsLeftAsStored(t *testing.T) {
	in := map[string]interface{}{"http_endpoint": "canonical", "Http_Endpoint": "variant", "Prompt_Config": map[string]interface{}{}}
	out, changed := CanonicalizeStored(in)
	assert.False(t, changed)
	assert.Equal(t, in, out)

	ke := StoredConflict(in)
	require.NotNil(t, ke)
	assert.Equal(t, "http_endpoint", ke.Path)
	assert.ElementsMatch(t, []string{"http_endpoint", "Http_Endpoint"}, []string{ke.First, ke.Second})
	assert.Nil(t, StoredConflict(map[string]interface{}{"Http_Endpoint": map[string]interface{}{}}))

	// nested and run_settings twins count too
	assert.NotNil(t, StoredConflict(map[string]interface{}{"prompt_config": map[string]interface{}{"model_id": "a", "MODEL_ID": "b"}}))
	assert.NotNil(t, StoredConflict(map[string]interface{}{"run_settings": map[string]interface{}{}, "Run_Settings": map[string]interface{}{}}))
}

// Readings of a conflicted config: each spelling alone, and the release engine's merge.
func TestStoredReadings(t *testing.T) {
	in := map[string]interface{}{
		"Http_Endpoint": map[string]interface{}{"url": "a", "headers": map[string]interface{}{"X": "1"}},
		"http_endpoint": map[string]interface{}{"url": "b"},
	}
	readings := StoredReadings(in)
	var urls []string
	sawMergedHeaders := false
	for _, r := range readings {
		ep := r["http_endpoint"].(map[string]interface{})
		urls = append(urls, ep["url"].(string))
		if ep["url"] == "b" && ep["headers"] != nil {
			sawMergedHeaders = true
		}
		assert.NotContains(t, r, "Http_Endpoint")
	}
	assert.Contains(t, urls, "a")
	assert.Contains(t, urls, "b")
	assert.True(t, sawMergedHeaders, "engine merge: url from the later key, headers from the earlier")

	clean := map[string]interface{}{"Http_Endpoint": map[string]interface{}{"url": "a"}}
	assert.Equal(t, []map[string]interface{}{{"http_endpoint": map[string]interface{}{"url": "a"}}}, StoredReadings(clean))
}

func TestCanonicalizeStoredValue_PreservesKind(t *testing.T) {
	raw := []byte(`{"Http_Endpoint":{"Headers":{"X":"1"}}}`)
	got := CanonicalizeStoredValue(raw)
	b, ok := got.([]byte)
	require.True(t, ok)
	assert.JSONEq(t, `{"http_endpoint":{"headers":{"X":"1"}}}`, string(b))

	s, ok := CanonicalizeStoredValue(string(raw)).(string)
	require.True(t, ok)
	assert.JSONEq(t, `{"http_endpoint":{"headers":{"X":"1"}}}`, s)

	rm, ok := CanonicalizeStoredValue(json.RawMessage(raw)).(json.RawMessage)
	require.True(t, ok)
	assert.JSONEq(t, `{"http_endpoint":{"headers":{"X":"1"}}}`, string(rm))

	// A config stored as a JSON string is inert in the workflow: left as stored.
	dbl, _ := json.Marshal(string(raw))
	assert.Equal(t, dbl, CanonicalizeStoredValue(dbl))
	assert.True(t, IsJSONString(dbl))
	var wrapped interface{} = dbl
	assert.True(t, IsJSONString(&wrapped))
	assert.False(t, IsJSONString(raw))
	assert.Nil(t, StoredConflict(dbl))

	canonical := []byte(`{"http_endpoint":{"url":"u"}}`)
	assert.Equal(t, canonical, CanonicalizeStoredValue(canonical), "unchanged value returned as is")
	assert.Equal(t, []byte(`[1,2]`), CanonicalizeStoredValue([]byte(`[1,2]`)))
	assert.Nil(t, CanonicalizeStoredValue(nil))
}

func TestCanonicalizeRunSettings(t *testing.T) {
	out, err := CanonicalizeRunSettings(map[string]interface{}{"Auto_Trigger": true, "Depends_On": []interface{}{"a"}})
	require.NoError(t, err)
	assert.Equal(t, map[string]interface{}{"auto_trigger": true, "depends_on": []interface{}{"a"}}, out)
	_, err = CanonicalizeRunSettings(map[string]interface{}{"auto_trigger": true, "Auto_Trigger": false})
	assert.Error(t, err)
}

func TestCheckDuplicateKeys(t *testing.T) {
	assert.NoError(t, CheckDuplicateKeys([]byte(`{"a":1,"A":2,"b":{"c":[{"d":1},{"d":2}]}}`)))
	assert.NoError(t, CheckDuplicateKeys([]byte(`not json`)))
	assert.NoError(t, CheckDuplicateKeys(nil))

	err := CheckDuplicateKeys([]byte(`{"processorConfig":{"http_endpoint":{},"http_endpoint":{}}}`))
	require.ErrorIs(t, err, ErrDuplicateKey)
	assert.Contains(t, err.Error(), "processorConfig")

	// escapes are decoded before comparing
	err = CheckDuplicateKeys([]byte(`{"x":[{"action_id":"a","action_id":"b"}]}`))
	require.ErrorIs(t, err, ErrDuplicateKey)
}

func TestConfigFieldForColumnType(t *testing.T) {
	assert.Equal(t, "processorConfig", ConfigFieldForColumnType("static"))
	assert.Equal(t, "processorConfig", ConfigFieldForColumnType("processor"))
	assert.Equal(t, "derivedConfig", ConfigFieldForColumnType("derived"))
	assert.Equal(t, "datasourceConfig", ConfigFieldForColumnType("datasource"))
	assert.Equal(t, "outConfig", ConfigFieldForColumnType("out"))
	assert.Equal(t, "", ConfigFieldForColumnType("other"))
}

// GORM fills an interface{} jsonb field with a *interface{} (wrapping []byte or string);
// other code paths hold *[]byte, *string or a named map type.
func TestCanonicalizeStoredValue_UnwrapsLoadedShapes(t *testing.T) {
	const raw = `{"Http_Endpoint":{"URL":"u"}}`
	const want = `{"http_endpoint":{"url":"u"}}`
	asJSON := func(v interface{}) string {
		switch x := v.(type) {
		case []byte:
			return string(x)
		case string:
			return x
		}
		b, err := json.Marshal(v)
		require.NoError(t, err)
		return string(b)
	}

	var ifBytes interface{} = []byte(raw)
	var ifString interface{} = raw
	b := []byte(raw)
	str := raw
	var nested interface{} = &ifBytes
	type namedMap map[string]interface{}

	for name, in := range map[string]interface{}{
		"*interface{} bytes":  &ifBytes,
		"*interface{} string": &ifString,
		"*[]byte":             &b,
		"*string":             &str,
		"**interface{}":       &nested,
		"named map":           namedMap{"Http_Endpoint": map[string]interface{}{"URL": "u"}},
	} {
		t.Run(name, func(t *testing.T) {
			assert.JSONEq(t, want, asJSON(CanonicalizeStoredValue(in)))
		})
	}

	var nilIface *interface{}
	assert.Equal(t, nilIface, CanonicalizeStoredValue(nilIface))
	var nilBytes *[]byte
	assert.Equal(t, nilBytes, CanonicalizeStoredValue(nilBytes))

	// canonical values come back as the same pointer
	var canon interface{} = []byte(want)
	assert.Same(t, &canon, CanonicalizeStoredValue(&canon).(*interface{}))
}

// Canonicalizing a stored row renames keys only: numbers, string escaping, whitespace and
// key order stay byte for byte as stored.
func TestCanonicalizeStoredValue_PreservesBytes(t *testing.T) {
	raw := `{"n": 9007199254740993, "d": 0.1000000000000000055511151231257827021181583404541015625, ` +
		`"big": 1e400, "html": "<a href=\"x\">&amp;</a>", "esc": "<é", ` +
		`"Http_Endpoint": {"Timeout": 30.0, "url": "https://a.example/?a=1&b=<2>", "body": {"Url": 1}}, ` +
		`"list": [1.0, 2E5, -0]}`
	want := strings.NewReplacer(`"Http_Endpoint"`, `"http_endpoint"`, `"Timeout"`, `"timeout"`).Replace(raw)
	got := CanonicalizeStoredValue([]byte(raw))
	assert.Equal(t, want, string(got.([]byte)))
}

// The workflow reads run_settings by its exact key only, so a stored variant of it is not
// used for planning: it is dropped on load rather than renamed.
func TestCanonicalizeStoredValue_DropsRunSettingsVariant(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{`{"Run_Settings":{"auto_trigger":true},"url":"u"}`, `{"url":"u"}`},
		{`{"url":"u", "Run_Settings":{"auto_trigger":true}}`, `{"url":"u"}`},
		{`{"Run_Settings":{"auto_trigger":true}}`, `{}`},
	} {
		got := CanonicalizeStoredValue([]byte(tc.in))
		assert.Equal(t, tc.want, string(got.([]byte)), tc.in)
	}
	out, changed := CanonicalizeStored(map[string]interface{}{"Run_Settings": map[string]interface{}{"auto_trigger": true}, "url": "u"})
	assert.True(t, changed)
	assert.Equal(t, map[string]interface{}{"url": "u"}, out)
	// a request may still spell it in any case: it is what the backend validates
	req, err := Canonicalize(map[string]interface{}{"Run_Settings": map[string]interface{}{"auto_trigger": true}})
	require.NoError(t, err)
	assert.Contains(t, req, "run_settings")
}

// Raw stored twins are left byte for byte, at any level, and reported.
func TestCanonicalizeStoredValue_TwinsLeftAsStored(t *testing.T) {
	for _, in := range []string{
		`{"URL":"b","url":"a"}`,
		`{"a":1, "URL":"b", "url":"a", "Prompt_Config":{}}`,
		`{"http_endpoint":{"url":"x"},"Http_Endpoint":{"URL":"y"}}`,
		`{"prompt_config":{"tools":[{"type":"a","Type":"b"}]}}`,
	} {
		raw := []byte(in)
		assert.Equal(t, raw, CanonicalizeStoredValue(raw), in)
		var wrapped interface{} = raw
		assert.Same(t, &wrapped, CanonicalizeStoredValue(&wrapped).(*interface{}), in)
		assert.NotNil(t, StoredConflict(&wrapped), in)
	}
	// twins in different array elements are not twins
	clean := []byte(`{"prompt_config":{"tools":[{"type":"a"},{"Type":"b"}]}}`)
	assert.Nil(t, StoredConflict(clean))
	assert.Equal(t, `{"prompt_config":{"tools":[{"type":"a"},{"type":"b"}]}}`, string(CanonicalizeStoredValue(clean).([]byte)))
}

func TestCheckDuplicateKeys_PastHugeNumbers(t *testing.T) {
	err := CheckDuplicateKeys([]byte(`{"zzz":1e400,"processorConfig":{"url":"a","url":"b"}}`))
	assert.ErrorIs(t, err, ErrDuplicateKey)
}

func BenchmarkCanonicalizeStoredValue_Canonical(b *testing.B) {
	raw := []byte(`{"action_id":"a","input_mapping":{"x":"{{c}}"},"prompt_config":{"model_id":"m","user_prompt":"` +
		strings.Repeat("lorem ipsum ", 200) + `","output_column_format":{"response_format":{"type":"json_schema","json_schema":{"name":"n","schema":{"type":"object","properties":{"a":{"type":"string"}}}}}}},"run_settings":{"auto_trigger":true,"depends_on":["x"]}}`)
	var v interface{} = raw
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		CanonicalizeStoredValue(&v)
	}
}
