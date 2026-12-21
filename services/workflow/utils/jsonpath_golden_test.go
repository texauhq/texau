package utils

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"
)

// TestExtractOutputParamValuesPerRecordGolden pins the perRecord result of every seeded array
// output param. testdata/array_output_schemas.json was produced from the local seeded database:
//
//	select coalesce(jsonb_pretty(jsonb_agg(jsonb_build_object('actionKey',"actionKey",
//	  'schema',(select jsonb_agg(e - 'displayName' - 'dataSemanticType' - 'description')
//	  from jsonb_array_elements("outputParameterSchema") e)) order by "actionKey")),'[]')
//	from "ActionRegistry" where exists (select 1 from jsonb_array_elements("outputParameterSchema") e
//	  where e->>'type'='array')
//
// run with: podman exec tfa-pg psql -U postgres -d texau -At -c "<query>".
// Set GOLDEN_PRINT=1 to print the table.
func TestExtractOutputParamValuesPerRecordGolden(t *testing.T) {
	raw, err := os.ReadFile("testdata/array_output_schemas.json")
	if err != nil {
		t.Fatal(err)
	}
	var actions []struct {
		ActionKey string                   `json:"actionKey"`
		Schema    []map[string]interface{} `json:"schema"`
	}
	if err := json.Unmarshal(raw, &actions); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, a := range actions {
		for _, p := range a.Schema {
			if !IsArrayParam(p) {
				continue
			}
			// perRecord can depend on whether the response is a root array, so pin both.
			for label, data := range map[string]interface{}{"object": map[string]interface{}{}, "rootarray": []interface{}{map[string]interface{}{}}} {
				_, perRecord, err := ExtractOutputParamValues(data, GetString(p, "outputPath"), p, a.Schema)
				if err != nil {
					t.Fatalf("%s/%s: %v", a.ActionKey, GetString(p, "name"), err)
				}
				got = append(got, fmt.Sprintf("%s/%s/%s=%v", a.ActionKey, GetString(p, "name"), label, perRecord))
			}
		}
	}
	sort.Strings(got)
	if os.Getenv("GOLDEN_PRINT") != "" {
		fmt.Println(strings.Join(got, "\n"))
	}
	want, err := os.ReadFile("testdata/array_output_per_record.golden")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(want)) != strings.Join(got, "\n") {
		t.Fatalf("perRecord changed; run with GOLDEN_PRINT=1 and diff against testdata/array_output_per_record.golden\n%s", strings.Join(got, "\n"))
	}
}
