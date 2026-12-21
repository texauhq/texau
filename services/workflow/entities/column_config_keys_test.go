package entities

import (
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const columnConfigKeysGolden = "testdata/column_config_keys.golden"

const columnConfigKeysGoldenHeader = `# Column config keys the workflow service decodes, one dotted path per line.
# Generated from entities.ColumnConfig and entities.RunSettings (under run_settings) by
# TestColumnConfigKeyPaths_MatchGolden. The backend keeps an identical copy in
# services/backend/pkg/columncfg/column_config_keys.golden; regenerate with
# UPDATE_GOLDEN=1 go test ./entities -run TestColumnConfigKeyPaths_MatchGolden
# and copy the file to the backend.
`

func renderColumnConfigKeysGolden() string {
	return columnConfigKeysGoldenHeader + strings.Join(ColumnConfigKeyPaths(), "\n") + "\n"
}

// The list the backend canonicalizes against must match what this service decodes.
func TestColumnConfigKeyPaths_MatchGolden(t *testing.T) {
	got := renderColumnConfigKeysGolden()
	if os.Getenv("UPDATE_GOLDEN") == "1" {
		require.NoError(t, os.WriteFile(columnConfigKeysGolden, []byte(got), 0o644))
	}
	want, err := os.ReadFile(columnConfigKeysGolden)
	require.NoError(t, err)
	assert.Equal(t, string(want), got, "column config structs changed: regenerate the golden file and copy it to the backend")
}

// The backend copy must be byte-identical; the backend module asserts the same.
func TestColumnConfigKeysGolden_MatchesBackendCopy(t *testing.T) {
	own, err := os.ReadFile(columnConfigKeysGolden)
	require.NoError(t, err)
	backend, err := os.ReadFile("../../backend/pkg/columncfg/column_config_keys.golden")
	require.NoError(t, err)
	assert.Equal(t, string(own), string(backend))
}

func TestColumnConfigKeyPaths_IncludesSecurityRelevantFields(t *testing.T) {
	paths := ColumnConfigKeyPaths()
	for _, p := range []string{
		"action_id", "account_id", "prompt_id", "input_mapping", "output_mapping",
		"http_endpoint", "http_endpoint.headers", "http_endpoint.url",
		"prompt_config.use_web_search", "prompt_config.model_id", "prompt_config.tools[].type",
		"type", "isActive", "url", "run_settings.auto_trigger", "run_settings.depends_on",
	} {
		assert.Contains(t, paths, p)
	}
}

// Untagged exported fields are matched by Go name; json:"-" and unexported fields are not decoded.
func TestBuildConfigKeyNode_UntaggedAndSkippedFields(t *testing.T) {
	type inner struct {
		Leaf string `json:"leaf"`
	}
	type sample struct {
		Tagged   string `json:"tagged,omitempty"`
		Untagged int
		Skipped  string   `json:"-"`
		Nested   *inner   `json:"nested"`
		List     []inner  `json:"list"`
		Strings  []string `json:"strings"`
	}
	node := buildConfigKeyNode(reflect.TypeOf(sample{}))
	var names []string
	for _, f := range node.fields {
		names = append(names, f.name)
	}
	assert.ElementsMatch(t, []string{"tagged", "Untagged", "nested", "list", "strings"}, names)
	assert.NotNil(t, node.fields[foldConfigKey("nested")].child)
	assert.True(t, node.fields[foldConfigKey("list")].array)
	assert.Nil(t, node.fields[foldConfigKey("strings")].child)
}

func TestFoldConfigKey_MatchesEncodingJSON(t *testing.T) {
	assert.Equal(t, foldConfigKey("http_endpoint"), foldConfigKey("HTTP_ENDPOINT"))
	assert.Equal(t, foldConfigKey("isActive"), foldConfigKey("ISACTIVE"))
	// encoding/json folds the Kelvin sign to K and the long s to S.
	assert.Equal(t, foldConfigKey("k"), foldConfigKey("K"))
	assert.Equal(t, foldConfigKey("s"), foldConfigKey("ſ"))
	assert.NotEqual(t, foldConfigKey("http_endpoint"), foldConfigKey("httpendpoint"))
}

func TestCheckColumnConfigKeys(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		wantErr bool
	}{
		{"canonical", `{"http_endpoint":{"url":"https://a","headers":{"X":"1","x":"2"}},"input_mapping":{"Email":"a","email":"b"},"run_settings":{"auto_trigger":true}}`, false},
		{"empty", ``, false},
		{"single variant is not a conflict", `{"Http_Endpoint":{"URL":"https://a"}}`, false},
		{"unknown keys differing in case", `{"foo":1,"FOO":2}`, false},
		{"case collision at top level", `{"http_endpoint":{"url":"https://a"},"Http_Endpoint":{"url":"https://b"}}`, true},
		{"exact duplicate", `{"action_id":"a","action_id":"b"}`, true},
		{"collision nested", `{"prompt_config":{"use_web_search":false,"Use_Web_Search":true}}`, true},
		{"collision in run_settings", `{"run_settings":{"auto_trigger":false,"AUTO_TRIGGER":true}}`, true},
		{"collision in array element", `{"prompt_config":{"tools":[{"type":"a"},{"type":"a","Type":"b"}]}}`, true},
		{"exact duplicate camelCase", `{"isActive":true,"isActive":false}`, true},
		{"kelvin sign folds to k", "{\"http_endpoint\":{\"send_idempotency_key\":true,\"send_idempotency_\u212aey\":false}}", true},
		{"unicode fold", "{\"tas\":1,\"taſ\":2}", false},
		{"invalid json is left to the decoder", `{"action_id":`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := CheckColumnConfigKeys(tc.raw)
			if tc.wantErr {
				require.Error(t, err)
				assert.True(t, errors.Is(err, ErrColumnConfigKeys))
			} else {
				assert.NoError(t, err)
			}
		})
	}
}
