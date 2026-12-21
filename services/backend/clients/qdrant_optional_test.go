package clients

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

func TestNewQdrant_EmptyURL_NoOp(t *testing.T) {
	for _, raw := range []string{"", "   "} {
		t.Run(fmt.Sprintf("%q", raw), func(t *testing.T) {
			var buf bytes.Buffer
			logger := NewLogger(&entities.Config{LogLevel: "info"})
			logger.SetOutput(&buf)

			start := time.Now()
			client, err := NewQdrant(&entities.Config{QdrantURL: raw}, logger)
			elapsed := time.Since(start)
			if err != nil {
				t.Fatal(err)
			}
			if elapsed > 100*time.Millisecond {
				t.Fatalf("empty QDRANT_URL took %s; Qdrant must not be dialled", elapsed)
			}
			if _, ok := client.(*noOpQdrantClient); !ok {
				t.Fatalf("got %T, want *noOpQdrantClient", client)
			}
			if !strings.Contains(buf.String(), "Qdrant disabled (QDRANT_URL empty)") {
				t.Fatalf("missing disable log: %s", buf.String())
			}
			if strings.Contains(buf.String(), "Connecting to Qdrant") {
				t.Fatalf("empty URL dialled: %s", buf.String())
			}
		})
	}
}

// Copilot off plus an unset or empty QDRANT_URL must not dial.
func TestNewQdrant_CopilotOff_UnsetOrEmptyURL_NotDialled(t *testing.T) {
	cases := []struct {
		name    string
		edition string
		copilot string
		url     string
	}{
		{"flag off unset", "", "false", ""},
		{"flag off empty", "", "false", "   "},
		{"oss unset", "oss", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setRequiredEnv(t)
			t.Setenv("EDITION", tc.edition)
			t.Setenv("COPILOT_ENABLED", tc.copilot)
			t.Setenv("QDRANT_URL", tc.url)

			cfg, err := LoadConfig()
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Features.CopilotEnabled {
				t.Fatal("CopilotEnabled = true, want false")
			}
			if cfg.QdrantURL != "" {
				t.Fatalf("QdrantURL = %q, want empty so NewQdrant does not dial", cfg.QdrantURL)
			}

			var buf bytes.Buffer
			logger := NewLogger(&entities.Config{LogLevel: "info"})
			logger.SetOutput(&buf)

			start := time.Now()
			client, err := NewQdrant(cfg, logger)
			if err != nil {
				t.Fatal(err)
			}
			if time.Since(start) > 100*time.Millisecond {
				t.Fatal("Qdrant was dialled")
			}
			if _, ok := client.(*noOpQdrantClient); !ok {
				t.Fatalf("got %T, want *noOpQdrantClient", client)
			}
			if strings.Contains(buf.String(), "Connecting to Qdrant") {
				t.Fatalf("dialled despite empty URL: %s", buf.String())
			}
		})
	}
}
