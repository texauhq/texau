package data

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func loadMigration0058(t *testing.T) string {
	t.Helper()

	dir, err := os.Getwd()
	require.NoError(t, err)

	for {
		candidate := filepath.Join(dir, "db", "migrations", "0058_work_email_waterfall.sql")
		if data, readErr := os.ReadFile(candidate); readErr == nil {
			return string(data)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("db/migrations/0058_work_email_waterfall.sql not found above test working directory")
		}
		dir = parent
	}
}

func TestMigration0058_WorkEmailWaterfall(t *testing.T) {
	body := stripSQLComments(loadMigration0058(t))
	lower := strings.ToLower(body)

	// Action: hidden from the enrichment menu, AI Ark export endpoint, no hand-written auth header.
	require.Contains(t, body, `INSERT INTO public."ActionRegistry"`)
	require.Contains(t, body, `'019e0056-0000-7000-8000-000000000002'`)
	require.Contains(t, body, `'texau-work-email-linkedin'`)
	require.Contains(t, body, `'{integration}'`)
	require.NotContains(t, body, `enrichment}`)
	require.Contains(t, body, `https://api.ai-ark.com/api/developer-portal/v1/people/export/single`)
	require.Contains(t, body, `"method": "POST"`)
	require.Contains(t, body, `"body": {"url": "{{linkedin_url}}"}`)
	require.NotContains(t, lower, "x-token")
	require.Contains(t, body, `$.email.output[0].address`)
	require.Contains(t, body, `$.email.output[0].domainType`)
	require.Contains(t, body, `"name": "email_status"`)
	require.Contains(t, body, `{"function": "IF(''CATCH_ALL'',''catch_all'',''valid'')"}`)
	require.Contains(t, body, `"success_only": true`)
	require.Contains(t, body, `'019e0001-0000-7000-8000-000000000001'`)

	// Display text must not name the vendor.
	require.NotContains(t, lower, "ai ark")

	// Template.
	require.Contains(t, body, `INSERT INTO public."WaterfallTemplate"`)
	require.Contains(t, body, `'019e0056-0000-7000-8000-000000000001'`)
	require.Contains(t, body, `'work-email-finder'`)
	require.Contains(t, body, `'Work Email Finder'`)
	require.Contains(t, body, `ARRAY['019e0056-0000-7000-8000-000000000002','019dde20-d7b3-70f5-b9d0-67e9d065a885']`)
	require.Contains(t, body, `{"019e0056-0000-7000-8000-000000000002": "email", "019dde20-d7b3-70f5-b9d0-67e9d065a885": "email"}`)
	require.Contains(t, body, `[{"name": "linkedin_url", "optional": false}, {"name": "company", "optional": true}]`)
	require.Contains(t, body, `[{"name":"email_status","displayName":"Email Status","type":"text","optional":true}]`)
	require.Contains(t, body, "1000")
	require.Contains(t, lower, "on conflict")
}
