package data

import "testing"

func TestBuildWaterfallProcessorConfig_SingleOutputWaterfall(t *testing.T) {
	cfg := buildWaterfallProcessorConfig(
		"wf-template-1",
		map[string]string{"profile_url": "input-col-uuid"},
		map[string]string{"email": "email"}, // legacy single-output mapping
		"provider-col-uuid",
		[]string{"input-col-uuid"},
	)

	outputMapping, ok := cfg["output_mapping"].(map[string]string)
	if !ok {
		t.Fatalf("expected output_mapping map[string]string, got %T", cfg["output_mapping"])
	}
	if outputMapping["email"] != "provider-col-uuid" {
		t.Fatalf("expected single-output email mapping to provider UUID, got %q", outputMapping["email"])
	}
}

func TestBuildWaterfallProcessorConfig_MultiOutputWaterfall(t *testing.T) {
	cfg := buildWaterfallProcessorConfig(
		"wf-template-2",
		map[string]string{"profile_url": "input-col-uuid"},
		map[string]string{
			"company":  "11111111-1111-1111-1111-111111111111",
			"title":    "22222222-2222-2222-2222-222222222222",
			"headline": "33333333-3333-3333-3333-333333333333",
		},
		"provider-col-uuid",
		[]string{"input-col-uuid"},
	)

	outputMapping, ok := cfg["output_mapping"].(map[string]string)
	if !ok {
		t.Fatalf("expected output_mapping map[string]string, got %T", cfg["output_mapping"])
	}
	if outputMapping["company"] != "11111111-1111-1111-1111-111111111111" {
		t.Fatalf("expected company to map to child UUID, got %q", outputMapping["company"])
	}
	if outputMapping["title"] != "22222222-2222-2222-2222-222222222222" {
		t.Fatalf("expected title to map to child UUID, got %q", outputMapping["title"])
	}
	if outputMapping["headline"] != "33333333-3333-3333-3333-333333333333" {
		t.Fatalf("expected headline to map to child UUID, got %q", outputMapping["headline"])
	}
}
