package clients

import (
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

func TestNewPostHogClient_NoKey_NoOp(t *testing.T) {
	logger := NewLogger(&entities.Config{LogLevel: "error"})
	logger.SetOutput(io.Discard)

	client, err := NewPostHogClient(&entities.Config{}, logger)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.ToLower(fmt.Sprintf("%T", client)), "noop") {
		t.Fatalf("got %T, want type name containing noop", client)
	}
}

func TestNewGrowthBookClient_NoKey_NoOp(t *testing.T) {
	logger := NewLogger(&entities.Config{LogLevel: "error"})
	logger.SetOutput(io.Discard)

	client, err := NewGrowthBookClient(&entities.Config{}, logger, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.ToLower(fmt.Sprintf("%T", client)), "noop") {
		t.Fatalf("got %T, want type name containing noop", client)
	}
}

func TestLoadConfig_CopilotOff_ClearsAgentAddress(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("AGENT_GRPC_ADDRESS", "")

	t.Setenv("COPILOT_ENABLED", "false")
	off, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if off.AgentGRPCAddress != "" {
		t.Fatalf("COPILOT_ENABLED=false AgentGRPCAddress = %q, want empty", off.AgentGRPCAddress)
	}

}

func TestLoadConfig_CopilotOff_ExplicitQdrantURL_Kept(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("COPILOT_ENABLED", "false")
	t.Setenv("QDRANT_URL", "http://qdrant.internal:6333")

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.QdrantURL != "http://qdrant.internal:6333" {
		t.Fatalf("QdrantURL = %q, want the explicit value", cfg.QdrantURL)
	}
}
