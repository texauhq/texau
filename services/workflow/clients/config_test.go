package clients

import "testing"

func TestLoadConfig_MockModeSettings(t *testing.T) {
	t.Setenv("MOCK_MODE_STRATEGY", "partial")
	t.Setenv("MOCK_MODE_EXCLUDED_ACTION_IDS", "action-1")
	t.Setenv("MOCK_MODE_EXCLUDED_WATERFALL_IDS", "waterfall-1")
	t.Setenv("MOCK_MODE_EXCLUDED_PROMPT_IDS", "prompt-1")
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MockModeStrategy != "partial" || cfg.MockModeExcludedActionIDs != "action-1" ||
		cfg.MockModeExcludedWaterfallIDs != "waterfall-1" || cfg.MockModeExcludedPromptIDs != "prompt-1" {
		t.Fatal("mock settings not loaded from environment")
	}
}

func TestLoadConfig_MockModeDefaultsOff(t *testing.T) {
	t.Setenv("MOCK_MODE_STRATEGY", "")
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MockModeStrategy != "off" {
		t.Fatalf("mock strategy = %q, want off", cfg.MockModeStrategy)
	}
}

func TestLoadConfig_QAMockProviderSettings(t *testing.T) {
	t.Setenv("QA_MOCK_PROVIDER_URL", "http://127.0.0.1:9900")
	t.Setenv("QA_MOCK_SKIP_HOSTS", "api.richapi.ai, OpenRouter.ai ")
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.QAMockProviderURL != "http://127.0.0.1:9900" {
		t.Fatalf("QAMockProviderURL = %q, want http://127.0.0.1:9900", cfg.QAMockProviderURL)
	}
	if len(cfg.QAMockSkipHosts) != 2 || cfg.QAMockSkipHosts[0] != "api.richapi.ai" || cfg.QAMockSkipHosts[1] != "openrouter.ai" {
		t.Fatalf("QAMockSkipHosts = %v, want [api.richapi.ai openrouter.ai]", cfg.QAMockSkipHosts)
	}
}

func TestLoadConfig_QAMockProviderDefaultsEmpty(t *testing.T) {
	t.Setenv("QA_MOCK_PROVIDER_URL", "")
	t.Setenv("QA_MOCK_SKIP_HOSTS", "")
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.QAMockProviderURL != "" || len(cfg.QAMockSkipHosts) != 0 {
		t.Fatalf("expected empty QA mock defaults, got (%q, %v)", cfg.QAMockProviderURL, cfg.QAMockSkipHosts)
	}
}

func TestLoadDispatcherPlanPriority_Defaults(t *testing.T) {
	t.Setenv("WORKFLOW_DISPATCHER_PLAN_PRIORITY", "")

	got, err := loadDispatcherPlanPriority()
	if err != nil {
		t.Fatalf("loadDispatcherPlanPriority() error = %v", err)
	}

	want := map[string]int{
		"teams_plan":   2,
		"starter_plan": 2,
		"solo_plan":    2,
		"ltd":          2,
	}

	for tier, wantWeight := range want {
		if got[tier] != wantWeight {
			t.Errorf("priority[%q] = %d, want %d", tier, got[tier], wantWeight)
		}
	}
}

func TestLoadDispatcherPlanPriority_OverridesFromEnv(t *testing.T) {
	t.Setenv("WORKFLOW_DISPATCHER_PLAN_PRIORITY", `{"teams_plan":5,"starter_plan":4,"solo_plan":3,"ltd":2}`)

	got, err := loadDispatcherPlanPriority()
	if err != nil {
		t.Fatalf("loadDispatcherPlanPriority() error = %v", err)
	}

	want := map[string]int{
		"teams_plan":   5,
		"starter_plan": 4,
		"solo_plan":    3,
		"ltd":          2,
	}

	for tier, wantWeight := range want {
		if got[tier] != wantWeight {
			t.Errorf("priority[%q] = %d, want %d", tier, got[tier], wantWeight)
		}
	}
}

func TestLoadDispatcherPlanPriority_InvalidEnv(t *testing.T) {
	t.Setenv("WORKFLOW_DISPATCHER_PLAN_PRIORITY", `{"teams_plan":0}`)

	_, err := loadDispatcherPlanPriority()
	if err == nil {
		t.Fatal("expected error for non-positive plan priority")
	}
}

func TestLoadWorkspaceConcurrencyLimit_Defaults(t *testing.T) {
	t.Setenv("WORKFLOW_WORKSPACE_CONCURRENCY_LIMIT", "")

	got, err := loadWorkspaceConcurrencyLimit()
	if err != nil {
		t.Fatalf("loadWorkspaceConcurrencyLimit() error = %v", err)
	}

	want := map[string]int{
		"teams_plan":     10,
		"starter_plan":   5,
		"solo_plan":      3,
		"self_host_plan": 100,
	}

	for tier, wantLimit := range want {
		if got[tier] != wantLimit {
			t.Errorf("limit[%q] = %d, want %d", tier, got[tier], wantLimit)
		}
	}
}

func TestLoadWorkspaceConcurrencyLimit_OverridesFromEnv(t *testing.T) {
	t.Setenv("WORKFLOW_WORKSPACE_CONCURRENCY_LIMIT", `{"teams_plan":12,"starter_plan":6,"solo_plan":4}`)

	got, err := loadWorkspaceConcurrencyLimit()
	if err != nil {
		t.Fatalf("loadWorkspaceConcurrencyLimit() error = %v", err)
	}

	want := map[string]int{
		"teams_plan":   12,
		"starter_plan": 6,
		"solo_plan":    4,
	}

	for tier, wantLimit := range want {
		if got[tier] != wantLimit {
			t.Errorf("limit[%q] = %d, want %d", tier, got[tier], wantLimit)
		}
	}
}

func TestLoadWorkspaceConcurrencyLimit_InvalidEnv(t *testing.T) {
	t.Setenv("WORKFLOW_WORKSPACE_CONCURRENCY_LIMIT", `{"teams_plan":0}`)

	_, err := loadWorkspaceConcurrencyLimit()
	if err == nil {
		t.Fatal("expected error for non-positive concurrency limit")
	}
}
