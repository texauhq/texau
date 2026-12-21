package processor

import (
	"context"
	"testing"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/growthbook"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

type mockFlagClient struct {
	growthbook.Client
	called bool
}

func (c *mockFlagClient) EvaluateFeature(_ context.Context, _ string, _ map[string]interface{}) (*growthbook.FeatureResult, error) {
	c.called = true
	return &growthbook.FeatureResult{Value: true}, nil
}

func TestMockMode_DisabledForAllWorkspaces(t *testing.T) {
	for _, strategy := range []string{"", "off", "full", "partial"} {
		t.Run("strategy_"+strategy, func(t *testing.T) {
			flag := &mockFlagClient{}
			cfg := &entities.Config{MockModeStrategy: strategy}
			e := &Engine{config: cfg, logger: clients.NewLogger(cfg), growthbookClient: flag}
			if e.shouldUseMockMode(context.Background(), "action", "", "", "workspace") {
				t.Fatal("mock mode must remain disabled")
			}
			if flag.called {
				t.Fatal("mock mode must not evaluate GrowthBook")
			}
		})
	}
	t.Run("no_growthbook_client", func(t *testing.T) {
		e := &Engine{config: &entities.Config{MockModeStrategy: "full"}}
		if e.shouldUseMockMode(context.Background(), "action", "", "", "workspace") {
			t.Fatal("mock mode must remain disabled without GrowthBook")
		}
	})
}
