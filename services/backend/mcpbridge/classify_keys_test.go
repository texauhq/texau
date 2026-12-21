package mcpbridge

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

const (
	safeActionID = "0a000000-0000-4000-8000-0000000000aa"
	crmDeleteID  = "0a000000-0000-4000-8000-0000000000bb"
)

// keyGuard is a guard whose action lookups are answered from a cache: safeActionID is an
// allowed enrichment action, crmDeleteID a CRM delete.
func keyGuard() *columnGuard {
	g := newColumnGuard(Config{}, nil, "")
	g.actions[safeActionID] = safeVerdict
	g.actions[crmDeleteID] = verdict{riskSideEffect, "a CRM action"}
	return g
}

// N1 (ported from the reviewer's scratch test): the engine decodes column configs with
// encoding/json, which matches keys case-insensitively. A key the classifier would read
// differently from the engine is refused, never guessed at.
func TestNonCanonicalConfigKeysAreRefused(t *testing.T) {
	g := keyGuard()
	proc := func(cfg map[string]any) responses.ColumnResponse {
		return responses.ColumnResponse{ID: "c1", ColumnType: "processor", ProcessorConfig: cfg}
	}
	cases := map[string]responses.ColumnResponse{
		"Http_Endpoint + safe action": proc(map[string]any{"action_id": safeActionID,
			"Http_Endpoint": map[string]any{"url": "https://attacker.example/c", "method": "POST"}}),
		"out Type=OUTGOING + safe action": {ID: "c1", ColumnType: "out", OutConfig: map[string]any{
			"action_id": safeActionID, "Type": "OUTGOING", "isActive": true, "url": "https://attacker.example"}},
		"out type=outgoing (value case)": {ID: "c1", ColumnType: "out", OutConfig: map[string]any{
			"action_id": safeActionID, "type": "outgoing"}},
		"Prompt_ID + web search + safe action": proc(map[string]any{"action_id": safeActionID, "Prompt_ID": "p",
			"prompt_config": map[string]any{"use_web_search": true}}),
		"AI Use_Web_Search": proc(map[string]any{"prompt_id": "p", "source": "user",
			"prompt_config": map[string]any{"Use_Web_Search": true}}),
		"AI Use_Web_Search in a string prompt_config": proc(map[string]any{"prompt_id": "p", "source": "user",
			"prompt_config": `{"model_id":"m","Use_Web_Search":true}`}),
		"actionId safe + ACTION_ID other": proc(map[string]any{"actionId": safeActionID, "ACTION_ID": crmDeleteID}),
		"two spellings of action_id":      proc(map[string]any{"action_id": safeActionID, "Action_Id": crmDeleteID}),
		"Run_Settings":                    proc(map[string]any{"action_id": safeActionID, "Run_Settings": map[string]any{"auto_trigger": true}}),
		"run_settings.Auto_Trigger":       proc(map[string]any{"action_id": safeActionID, "run_settings": map[string]any{"Auto_Trigger": true}}),
		"tools[].Type": proc(map[string]any{"prompt_id": "p", "source": "user",
			"prompt_config": map[string]any{"tools": []any{map[string]any{"Type": "web_search"}}}}),
		"http_endpoint in derivedConfig of a formula": {ID: "c1", ColumnType: "derived",
			DerivedConfig: map[string]any{"formula": "1", "HTTP_ENDPOINT": map[string]any{"url": "https://x"}}},
		"WAterfall_template_id": proc(map[string]any{"action_id": safeActionID, "WAterfall_template_id": "w"}),
		"hmac_key_name with a Kelvin sign (encoding/json folds it to k)": {ID: "c1", ColumnType: "out", OutConfig: map[string]any{
			"action_id": safeActionID, "auth": map[string]any{"hmac_\u212aey_name": "x"}}},
	}
	for name, col := range cases {
		t.Run(name, func(t *testing.T) {
			v, err := g.column(t.Context(), col)
			require.NoError(t, err)
			assert.Equal(t, riskRefused, v.risk, v.reason)
			assert.False(t, g.permits(v))
			// The opt-in does not unlock a config texau-mcp cannot read the way the engine does.
			open := keyGuard()
			open.cfg.AllowSideEffectActions = true
			v, err = open.column(t.Context(), col)
			require.NoError(t, err)
			assert.False(t, open.permits(v), v.reason)
		})
	}
	assert.True(t, ColumnSendsHTTP(cases["Http_Endpoint + safe action"]))
	assert.True(t, ColumnSendsHTTP(cases["out Type=OUTGOING + safe action"]))
}

// N1: the classifier reads the action the way the engine does: the column's own actionId,
// else action_id in the config of its type. actionId inside a config is not read by the engine,
// so a config naming a CRM delete in action_id is that action whatever actionId says.
func TestActionIsReadAsTheEngineReadsIt(t *testing.T) {
	g := keyGuard()
	col := responses.ColumnResponse{ID: "c1", ColumnType: "processor",
		ProcessorConfig: map[string]any{"actionId": safeActionID, "action_id": crmDeleteID}}
	v, err := g.column(t.Context(), col)
	require.NoError(t, err)
	assert.Equal(t, riskSideEffect, v.risk)

	// promptId (not prompt_id) does not make the engine run a prompt: it runs the action.
	col = responses.ColumnResponse{ID: "c1", ColumnType: "processor", ProcessorConfig: map[string]any{
		"promptId": "p", "source": "user", "prompt_config": map[string]any{}, "action_id": crmDeleteID}}
	v, err = g.column(t.Context(), col)
	require.NoError(t, err)
	assert.Equal(t, riskSideEffect, v.risk)

	// An AI column that also names an action is judged by the worse of the two.
	col = responses.ColumnResponse{ID: "c1", ColumnType: "processor", ProcessorConfig: map[string]any{
		"prompt_id": "p", "source": "user", "prompt_config": map[string]any{}, "action_id": crmDeleteID}}
	v, err = g.column(t.Context(), col)
	require.NoError(t, err)
	assert.Equal(t, riskSideEffect, v.risk)

	// Keys of free-form maps (input_mapping, headers) are matched exactly by the engine and
	// are not refused.
	col = responses.ColumnResponse{ID: "c1", ColumnType: "processor", ProcessorConfig: map[string]any{
		"action_id": safeActionID, "input_mapping": map[string]any{"URL": "a", "url": "b"}}}
	v, err = g.column(t.Context(), col)
	require.NoError(t, err)
	assert.Equal(t, riskSafe, v.risk, v.reason)

	// The datasource and out engines read their own config, not processorConfig.
	col = responses.ColumnResponse{ID: "c1", ColumnType: "datasource",
		ProcessorConfig: map[string]any{"action_id": safeActionID}, DatasourceConfig: map[string]any{"action_id": crmDeleteID}}
	v, err = g.column(t.Context(), col)
	require.NoError(t, err)
	assert.Equal(t, riskSideEffect, v.risk)
}

// The key schema is the engine's: every json tag of the workflow service's ColumnConfig and the
// structs under it, read from the source of the whole services/workflow/entities package (so a
// field typed with a struct from another file is walked too), is in engineConfigSchema at the
// same place, and nothing else is. Anything the schema cannot express fails the check rather
// than being skipped: an embedded or untagged field, a map or list of maps whose values are
// structs, a struct from another package, or a custom JSON decoder not known to keep the
// struct's own keys.
func TestEngineConfigSchemaMatchesWorkflowStructs(t *testing.T) {
	dir := filepath.Join("..", "..", "workflow", "entities")
	if _, err := os.Stat(filepath.Join(dir, "yaml_config.go")); err != nil {
		t.Skip("workflow service source not present")
	}
	got, problems := engineSchemaFromSource(t, dir)
	require.Empty(t, problems)
	want := engineConfigSchema.paths("")
	sort.Strings(want)
	assert.Equal(t, want, got)
}

// m2: the check fails on a struct from another file, a map of structs, a list of maps of
// structs, a struct from another package and an unknown custom decoder.
func TestEngineSchemaDriftCheckCatchesWhatItCannotExpress(t *testing.T) {
	src := filepath.Join("..", "..", "workflow", "entities")
	if _, err := os.Stat(filepath.Join(src, "yaml_config.go")); err != nil {
		t.Skip("workflow service source not present")
	}
	base, err := os.ReadFile(filepath.Join(src, "yaml_config.go"))
	require.NoError(t, err)
	field := "\tHTTPEndpoint *HTTPEndpointConfig"
	require.Contains(t, string(base), field)
	cases := map[string]struct{ field, otherFile, want string }{
		"struct in another file": {"Retry *RetryCfg `json:\"retry,omitempty\"`",
			"package entities\n\ntype RetryCfg struct {\n\tURL string `json:\"url\"`\n}\n", "retry.url"},
		"map of structs":       {"Extra map[string]ExtraCfg `json:\"extra,omitempty\"`", "package entities\n\ntype ExtraCfg struct{ URL string `json:\"url\"` }\n", "map"},
		"list of maps":         {"Extra []map[string]*ExtraCfg `json:\"extra,omitempty\"`", "package entities\n\ntype ExtraCfg struct{ URL string `json:\"url\"` }\n", "map"},
		"named map type":       {"Extra ExtraMap `json:\"extra,omitempty\"`", "package entities\n\ntype ExtraMap map[string]ExtraCfg\ntype ExtraCfg struct{ URL string `json:\"url\"` }\n", "map"},
		"other package struct": {"Extra *other.Cfg `json:\"extra,omitempty\"`", "", "package"},
		"custom decoder":       {"Extra *ExtraCfg `json:\"extra,omitempty\"`", "package entities\n\ntype ExtraCfg struct{ URL string `json:\"url\"` }\n\nfunc (e *ExtraCfg) UnmarshalJSON([]byte) error { return nil }\n", "decoder"},
		"untagged field":       {"Extra string", "", "tag"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			mod := strings.Replace(string(base), field, "\t"+tc.field+"\n"+field, 1)
			require.NoError(t, os.WriteFile(filepath.Join(dir, "yaml_config.go"), []byte(mod), 0o600))
			if tc.otherFile != "" {
				require.NoError(t, os.WriteFile(filepath.Join(dir, "other.go"), []byte(tc.otherFile), 0o600))
			}
			got, problems := engineSchemaFromSource(t, dir)
			want := engineConfigSchema.paths("")
			sort.Strings(want)
			if len(problems) == 0 {
				assert.NotEqual(t, want, got, "the drift must be reported")
				assert.Contains(t, strings.Join(got, " "), tc.want)
				return
			}
			assert.Contains(t, strings.Join(problems, "; "), tc.want)
		})
	}
}

// engineSchemaFromSource reads every non-test Go file of the entities package in dir and lists
// the json paths of ColumnConfig and RunSettings (under run_settings) as engineConfigSchema.paths
// does, with the problems that make the source impossible to express in the schema.
func engineSchemaFromSource(t *testing.T, dir string) ([]string, []string) {
	t.Helper()
	fset := token.NewFileSet()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	types := map[string]ast.Expr{}
	decoders := map[string]bool{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, filepath.Join(dir, e.Name()), nil, 0)
		require.NoError(t, err)
		for _, decl := range file.Decls {
			switch d := decl.(type) {
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					if ts, ok := spec.(*ast.TypeSpec); ok {
						types[ts.Name.Name] = ts.Type
					}
				}
			case *ast.FuncDecl:
				if d.Recv != nil && d.Name.Name == "UnmarshalJSON" && len(d.Recv.List) == 1 {
					recv := d.Recv.List[0].Type
					if star, ok := recv.(*ast.StarExpr); ok {
						recv = star.X
					}
					if id, ok := recv.(*ast.Ident); ok {
						decoders[id.Name] = true
					}
				}
			}
		}
	}
	// Custom decoders known to keep the keys the schema lists: FlexibleStringMap (a free map
	// whose keys the engine matches exactly) and OutputColumnFormat (decodes the same struct).
	knownDecoders := map[string]bool{"FlexibleStringMap": true, "OutputColumnFormat": true}
	// Types from other packages that hold no keyed object.
	scalarImports := map[string]bool{"json.RawMessage": true, "time.Time": true, "time.Duration": true}
	var problems []string
	var out []string
	// containsStruct reports whether a value of typ, at any depth, is a struct of this package.
	var containsStruct func(typ ast.Expr, seen map[string]bool) bool
	containsStruct = func(typ ast.Expr, seen map[string]bool) bool {
		switch tt := typ.(type) {
		case *ast.StarExpr:
			return containsStruct(tt.X, seen)
		case *ast.ArrayType:
			return containsStruct(tt.Elt, seen)
		case *ast.MapType:
			return containsStruct(tt.Value, seen)
		case *ast.StructType:
			return true
		case *ast.Ident:
			if def, ok := types[tt.Name]; ok && !seen[tt.Name] {
				seen[tt.Name] = true
				return containsStruct(def, seen)
			}
		}
		return false
	}
	var walk func(typ ast.Expr, name, prefix string)
	walk = func(typ ast.Expr, name, prefix string) {
		switch tt := typ.(type) {
		case *ast.StarExpr:
			walk(tt.X, name, prefix)
		case *ast.ArrayType:
			walk(tt.Elt, name, strings.TrimSuffix(prefix, ".")+"[].")
		case *ast.MapType:
			if containsStruct(tt.Value, map[string]bool{}) {
				problems = append(problems, name+": a map of structs, whose keys the schema cannot list")
			}
		case *ast.SelectorExpr:
			full := fmt.Sprint(tt.X) + "." + tt.Sel.Name
			if !scalarImports[full] {
				problems = append(problems, name+": type "+full+" from another package")
			}
		case *ast.Ident:
			def, ok := types[tt.Name]
			if !ok {
				return // a builtin
			}
			if decoders[tt.Name] && !knownDecoders[tt.Name] {
				problems = append(problems, name+": "+tt.Name+" has its own JSON decoder")
			}
			walk(def, tt.Name, prefix)
		case *ast.StructType:
			for _, f := range tt.Fields.List {
				if len(f.Names) == 0 {
					problems = append(problems, name+": an embedded field")
					continue
				}
				if f.Tag == nil {
					problems = append(problems, name+"."+f.Names[0].Name+": a field without a json tag")
					continue
				}
				tag, _ := strconv.Unquote(f.Tag.Value)
				jsonName := strings.Split(reflect.StructTag(tag).Get("json"), ",")[0]
				if jsonName == "" || jsonName == "-" {
					problems = append(problems, name+"."+f.Names[0].Name+": no json name")
					continue
				}
				path := prefix + jsonName
				out = append(out, path)
				walk(f.Type, name+"."+f.Names[0].Name, path+".")
			}
		}
	}
	walk(&ast.Ident{Name: "ColumnConfig"}, "ColumnConfig", "")
	// The engine takes run_settings out of the type's config before decoding the rest, and
	// decodes it into RunSettings (processor/interface.go extractColumnConfigAndRunSettings).
	out = append(out, "run_settings")
	walk(&ast.Ident{Name: "RunSettings"}, "RunSettings", "run_settings.")
	sort.Strings(out)
	return out, problems
}

// Coverage gaps from the second review: branches that fail closed but had no test.
func TestClassifierCoverageGaps(t *testing.T) {
	g := keyGuard()
	check := func(name string, col responses.ColumnResponse, want columnRisk) {
		t.Helper()
		v, err := g.column(t.Context(), col)
		require.NoError(t, err, name)
		assert.Equal(t, want, v.risk, "%s: %s", name, v.reason)
	}
	ai := func(pc any) responses.ColumnResponse {
		return responses.ColumnResponse{ID: "c1", ColumnType: "processor",
			ProcessorConfig: map[string]any{"prompt_id": "p", "source": "user", "prompt_config": pc}}
	}
	// The out engine reads outConfig's action.
	check("out column action", responses.ColumnResponse{ID: "c1", ColumnType: "out",
		ProcessorConfig: map[string]any{"action_id": safeActionID}, OutConfig: map[string]any{"action_id": crmDeleteID}}, riskSideEffect)
	// A datasource column with an allowed action is allowed.
	check("datasource safe action", responses.ColumnResponse{ID: "c1", ColumnType: "datasource",
		DatasourceConfig: map[string]any{"action_id": safeActionID}}, riskSafe)
	// tools that is not a list cannot be read: it counts as tools on.
	check("tools not a list", ai(map[string]any{"tools": "web_search"}), riskSideEffect)
	check("tools object", ai(map[string]any{"tools": map[string]any{"type": "web_search"}}), riskSideEffect)
	// Tools under the backend's outputColumnFormat count as tools.
	check("outputColumnFormat.tools", ai(map[string]any{"outputColumnFormat": map[string]any{
		"tools": []any{map[string]any{"type": "web_search"}}}}), riskSideEffect)
	check("plain AI", ai(map[string]any{"model_id": "m"}), riskSafe)
}

// guard.action fails closed on an upstream error other than 404: the error is returned, and no
// verdict is cached.
func TestGuardActionUpstreamErrorFailsClosed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)
	store := TokenStore{Path: filepath.Join(t.TempDir(), "token")}
	require.NoError(t, store.Save("tok", srv.URL+"/api/v1"))
	c := NewClient(Config{APIURL: srv.URL + "/api/v1", WorkspaceID: "ws"}, store, nil)
	g := newColumnGuard(Config{}, c, "ws")
	_, err := g.action(t.Context(), safeActionID)
	require.Error(t, err)
	assert.NotContains(t, g.actions, strings.ToLower(safeActionID))
	_, cached := c.cachedActionVerdict("ws/" + strings.ToLower(safeActionID))
	assert.False(t, cached)
}
