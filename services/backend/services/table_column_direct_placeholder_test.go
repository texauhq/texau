package services

import (
	"context"
	"sort"
	"strings"
	"testing"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

const (
	phColA = "019ab9f3-3e85-7cff-9013-aeb337168f01"
	phColB = "019ab9f3-3e85-7cff-9013-aeb337168f02"
	phColC = "019ab9f3-3e85-7cff-9013-aeb337168f03"
)

func directPlaceholderRepo() *selectDynamicInputMappingMockRepo {
	schema := `[
		{"name":"text","type":"string","input_type":"direct","optional":false},
		{"name":"status","type":"select","input_type":"direct","optional":true}
	]`
	return &selectDynamicInputMappingMockRepo{
		action: &models.ActionRegistry{ID: "act", InputParameterSchema: models.JSONBRaw([]byte(schema))},
		existingColumnByID: map[string]*models.TableColumn{
			phColA: {ID: phColA, TableInstanceID: "table-1"},
		},
	}
}

func directPlaceholderRefs(t *testing.T, mapping map[string]interface{}) []string {
	t.Helper()
	s := newSelectDynamicInputMappingTestService(directPlaceholderRepo())
	refs := s.extractColumnReferencesFromActionConfig(context.Background(), "act", map[string]interface{}{"input_mapping": mapping}, true)
	sort.Strings(refs)
	return refs
}

func TestDirectPlaceholderDependencies(t *testing.T) {
	tests := []struct {
		name    string
		mapping map[string]interface{}
		want    []string
	}{
		{"placeholders incl optional and duplicate", map[string]interface{}{"text": "Hi {{" + phColA + "}} {{" + phColB + "?}} {{" + phColA + "}}"}, []string{phColA, phColB}},
		{"plain UUID literal", map[string]interface{}{"text": phColA}, []string{}},
		{"non-UUID placeholder ignored", map[string]interface{}{"text": "Hi {{name}}"}, []string{}},
		{"whitespace trimmed like the engine", map[string]interface{}{"text": "{{ " + phColA + " }} {{" + phColB + " ?}}"}, []string{phColA, phColB}},
		{"uppercase UUID not canonical", map[string]interface{}{"text": "{{" + strings.ToUpper(phColA) + "}}"}, []string{}},
		{"32-hex UUID not canonical", map[string]interface{}{"text": "{{" + strings.ReplaceAll(phColA, "-", "") + "}}"}, []string{}},
		{"urn UUID not canonical", map[string]interface{}{"text": "{{urn:uuid:" + phColA + "}}"}, []string{}},
		{"select field placeholder ignored", map[string]interface{}{"status": "{{" + phColA + "}}"}, []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := directPlaceholderRefs(t, tt.mapping)
			if strings.Join(got, ",") != strings.Join(tt.want, ",") {
				t.Fatalf("got %v want %v", got, tt.want)
			}
		})
	}
}

func TestDirectPlaceholderValidation(t *testing.T) {
	s := newSelectDynamicInputMappingTestService(directPlaceholderRepo())
	validate := func(text string) error {
		name := "col"
		actionID := "act"
		req := &requests.CreateColumnRequest{
			DisplayName: "c", ColumnType: "processor", DataType: "text", ActionID: &actionID,
			ProcessorConfig: map[string]interface{}{
				"input_mapping":  map[string]interface{}{"text": text},
				"output_mapping": map[string]interface{}{"result": true},
			},
		}
		return s.validateColumnCreate(context.Background(), "table-1", "ws-1", &name, req, nil)
	}

	if err := validate("Hi {{" + phColA + "}}"); err != nil {
		t.Fatalf("existing column placeholder should pass: %v", err)
	}
	if err := validate("literal " + phColB + " {{name}}"); err != nil {
		t.Fatalf("literal and non-UUID text should pass: %v", err)
	}
	for _, bad := range []string{strings.ToUpper(phColA), strings.ReplaceAll(phColA, "-", ""), "urn:uuid:" + phColA} {
		err := validate("Hi {{ " + bad + " }}")
		wantBad := `placeholder "{{` + bad + `}}" in input "text" must use the column id in lowercase form`
		if err == nil || err.Error() != wantBad {
			t.Fatalf("got %v want %q", err, wantBad)
		}
	}
	err := validate("Hi {{" + phColB + "?}}")
	want := "input_mapping value for 'text' references column '" + phColB + "' that does not exist in this table"
	if err == nil || err.Error() != want {
		t.Fatalf("got %v want %q", err, want)
	}
}

func dependsOnSet(t *testing.T, cfg map[string]interface{}) map[string]bool {
	t.Helper()
	rs, _ := cfg["run_settings"].(map[string]interface{})
	deps, ok := rs["depends_on"].([]interface{})
	if !ok {
		t.Fatalf("depends_on missing: %v", rs)
	}
	out := map[string]bool{}
	for _, d := range deps {
		out[d.(string)] = true
	}
	return out
}

func placeholderConfig() map[string]interface{} {
	return map[string]interface{}{
		"input_mapping": map[string]interface{}{"text": "Hi {{" + phColA + "}} {{ " + phColB + "? }}", "status": "{{" + phColA + "}}"},
		"run_settings":  map[string]interface{}{"depends_on": []interface{}{}, "trigger_columns": []interface{}{}},
	}
}

func TestDirectPlaceholderDependsOnCreate(t *testing.T) {
	s := newSelectDynamicInputMappingTestService(directPlaceholderRepo())
	actionID := "act"
	req := &requests.CreateColumnRequest{ColumnType: "processor", ActionID: &actionID, ProcessorConfig: placeholderConfig()}
	s.syncInputMappingWithDependsOn(context.Background(), req)
	got := dependsOnSet(t, req.ProcessorConfig)
	if !got[phColA] || !got[phColB] || len(got) != 2 {
		t.Fatalf("got %v", got)
	}

	// plain UUID literal is not a dependency
	req = &requests.CreateColumnRequest{ColumnType: "processor", ActionID: &actionID, ProcessorConfig: map[string]interface{}{
		"input_mapping": map[string]interface{}{"text": phColA},
		"run_settings":  map[string]interface{}{"depends_on": []interface{}{}, "trigger_columns": []interface{}{}},
	}}
	s.syncInputMappingWithDependsOn(context.Background(), req)
	if got := dependsOnSet(t, req.ProcessorConfig); len(got) != 0 {
		t.Fatalf("literal produced deps %v", got)
	}
}

func TestDirectPlaceholderDependsOnUpdate(t *testing.T) {
	s := newSelectDynamicInputMappingTestService(directPlaceholderRepo())
	actionID := "act"
	req := &requests.UpdateColumnRequest{ProcessorConfig: placeholderConfig()}
	s.syncInputMappingForUpdate(context.Background(), &models.TableColumn{ActionID: &actionID}, req)
	got := dependsOnSet(t, req.ProcessorConfig)
	if !got[phColA] || !got[phColB] || len(got) != 2 {
		t.Fatalf("got %v", got)
	}
}

// The engine expands placeholders for processor paths only; datasource configs save as before.
func TestDirectPlaceholderDatasourceUnchanged(t *testing.T) {
	s := newSelectDynamicInputMappingTestService(directPlaceholderRepo())
	name, actionID := "col", "act"
	req := &requests.CreateColumnRequest{
		DisplayName: "c", ColumnType: "datasource", DataType: "text", ActionID: &actionID,
		DatasourceConfig: map[string]interface{}{"input_mapping": map[string]interface{}{"text": "Hi {{" + phColB + "}}"}},
	}
	if err := s.validateColumnCreate(context.Background(), "table-1", "ws-1", &name, req, nil); err != nil {
		t.Fatalf("datasource save should be unchanged: %v", err)
	}
	cr := &requests.CreateColumnRequest{ColumnType: "datasource", ActionID: &actionID, DatasourceConfig: placeholderConfig()}
	s.syncInputMappingWithDependsOn(context.Background(), cr)
	if got := dependsOnSet(t, cr.DatasourceConfig); len(got) != 0 {
		t.Fatalf("datasource got deps %v", got)
	}
}

func TestDirectPlaceholderHandleInputMappingChanges(t *testing.T) {
	s := newSelectDynamicInputMappingTestService(directPlaceholderRepo())
	actionID := "act"
	col := &models.TableColumn{ID: "self", ColumnType: "processor", ActionID: &actionID,
		ProcessorConfig: map[string]interface{}{"input_mapping": map[string]interface{}{"text": "{{ " + phColB + " }}"}}}
	req := &requests.UpdateColumnRequest{ProcessorConfig: map[string]interface{}{
		"input_mapping": map[string]interface{}{"text": "x " + phColA + " {{name}} {{ " + phColA + " }}"},
		"run_settings":  map[string]interface{}{"depends_on": []interface{}{phColB}, "trigger_columns": []interface{}{}},
	}}
	if err := s.handleInputMappingChanges(context.Background(), col, req); err != nil {
		t.Fatalf("update rejected: %v", err)
	}
	got := dependsOnSet(t, req.ProcessorConfig)
	if !got[phColA] || got[phColB] || got["name"] || got[" "+phColA+" "] || len(got) != 1 {
		t.Fatalf("depends_on = %v, want only %s (old {{ B }} removed)", got, phColA)
	}
}

func TestDirectPlaceholderHandleInputMappingChangesLiteral(t *testing.T) {
	s := newSelectDynamicInputMappingTestService(directPlaceholderRepo())
	actionID := "act"
	col := &models.TableColumn{ID: "self", ColumnType: "processor", ActionID: &actionID,
		ProcessorConfig: map[string]interface{}{"input_mapping": map[string]interface{}{"text": "old"}}}
	req := &requests.UpdateColumnRequest{ProcessorConfig: map[string]interface{}{
		"input_mapping": map[string]interface{}{"text": phColB},
		"run_settings":  map[string]interface{}{"depends_on": []interface{}{}, "trigger_columns": []interface{}{}},
	}}
	if err := s.handleInputMappingChanges(context.Background(), col, req); err != nil {
		t.Fatalf("update rejected: %v", err)
	}
	if got := dependsOnSet(t, req.ProcessorConfig); len(got) != 0 {
		t.Fatalf("plain UUID literal became a dependency: %v", got)
	}
}

func twoDirectFieldRepo() *selectDynamicInputMappingMockRepo {
	r := directPlaceholderRepo()
	r.existingColumnByID[phColC] = &models.TableColumn{ID: phColC, TableInstanceID: "table-1"}
	r.action.InputParameterSchema = models.JSONBRaw([]byte(`[
		{"name":"subject","type":"string","input_type":"direct"},
		{"name":"body","type":"string","input_type":"direct"},
		{"name":"a","type":"string","input_type":"column"},
		{"name":"b","type":"string","input_type":"column"}
	]`))
	return r
}

func TestDirectPlaceholderMayRepeatAcrossDirectFields(t *testing.T) {
	s := newSelectDynamicInputMappingTestService(twoDirectFieldRepo())
	name, actionID := "col", "act"
	create := func(m map[string]interface{}) error {
		req := &requests.CreateColumnRequest{DisplayName: "c", ColumnType: "processor", DataType: "text", ActionID: &actionID,
			ProcessorConfig: map[string]interface{}{"input_mapping": m, "output_mapping": map[string]interface{}{"r": true}}}
		return s.validateColumnCreate(context.Background(), "table-1", "ws-1", &name, req, nil)
	}
	ph := "{{" + phColA + "}}"
	if err := create(map[string]interface{}{"subject": "S " + ph, "body": "B " + ph, "a": phColA, "b": "{{" + phColC + "}}"}); err != nil {
		t.Fatalf("repeated placeholder across direct fields and a mapped column should save: %v", err)
	}
	if err := create(map[string]interface{}{"subject": "s", "body": "b", "a": phColA, "b": phColA}); err == nil {
		t.Fatal("two non-direct fields mapped to one column must still fail")
	}
}

func TestDirectPlaceholderUpdateValidation(t *testing.T) {
	s := newSelectDynamicInputMappingTestService(twoDirectFieldRepo())
	actionID := "act"
	col := &models.TableColumn{ID: "self", ColumnType: "processor", ActionID: &actionID}
	update := func(m map[string]interface{}) error {
		req := &requests.UpdateColumnRequest{ProcessorConfig: map[string]interface{}{"input_mapping": m}}
		return s.validateColumnUpdate(context.Background(), "table-1", "self", col, req)
	}
	ph := "{{" + phColA + "}}"
	if err := update(map[string]interface{}{"subject": ph, "body": ph, "a": phColA}); err != nil {
		t.Fatalf("update should save: %v", err)
	}
	for _, bad := range []string{strings.ToUpper(phColA), strings.ReplaceAll(phColA, "-", "")} {
		err := update(map[string]interface{}{"subject": "{{" + bad + "}}"})
		want := `placeholder "{{` + bad + `}}" in input "subject" must use the column id in lowercase form`
		if err == nil || err.Error() != want {
			t.Fatalf("got %v want %q", err, want)
		}
	}
	if err := update(map[string]interface{}{"subject": "{{" + phColB + "}}"}); err == nil {
		t.Fatal("missing placeholder column must be rejected on update")
	}
}
