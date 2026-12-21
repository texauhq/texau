package data

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func loadMigration0057(t *testing.T) string {
	t.Helper()

	dir, err := os.Getwd()
	require.NoError(t, err)

	for {
		candidate := filepath.Join(dir, "db", "migrations", "0057_lead_search_texau_provided.sql")
		if data, readErr := os.ReadFile(candidate); readErr == nil {
			return string(data)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("db/migrations/0057_lead_search_texau_provided.sql not found above test working directory")
		}
		dir = parent
	}
}

func TestMigration0057_LeadSearchTexauProvided(t *testing.T) {
	body := stripSQLComments(loadMigration0057(t))
	lower := strings.ToLower(body)

	require.Contains(t, body, `"isTexauProvided" = true`)
	require.Contains(t, body, `'TexAu Lead Search'`)
	require.Contains(t, body, `"packageKey" = 'ai-ark'`)
	require.Contains(t, body, `"actionKey" = 'texau-lead-search'`)
	require.Contains(t, body, `"per_record": 1`)
	require.NotContains(t, lower, "ai ark")
	require.NotContains(t, lower, "(0 texau credits charged)")
}
