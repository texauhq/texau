package data

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMigration0072_RichAPILeadSearchV2(t *testing.T) {
	migBytes, err := os.ReadFile(filepath.Join("..", "..", "..", "db", "migrations", "0072_richapi_lead_search_v2.sql"))
	require.NoError(t, err)
	body := string(migBytes)

	require.Contains(t, body, `https://api.richapi.ai/api/v1/people_search_v2`)
	require.NotContains(t, body, `dev-api.richapi.ai`)
	require.Contains(t, body, `'019d3d64-059c-73b0-8b6a-2db299b4a009'`)
	require.Contains(t, body, `WHERE id = '019df74c-bcc3-71f0-af88-76b0b0d96ddb'`)

	for _, field := range []string{
		"page", "limit",
		"job_titles", "exclude_job_titles",
		"seniority", "exclude_seniority",
		"departments", "exclude_departments",
		"locations", "exclude_locations",
		"full_names", "skills", "keywords",
		"company_domains", "exclude_company_domains",
		"company_names", "company_urls",
		"industries", "exclude_industries",
		"company_locations", "company_types", "technologies",
		"employee_size_min", "employee_size_max",
		"revenue_min", "revenue_max",
		"founded_year_min", "founded_year_max",
		"match_mode",
	} {
		require.Contains(t, body, `"`+field+`"`, "missing RichAPI people_search_v2 field %s", field)
	}

	// Ensure fresh DB seed replay also includes 0072 after 0017 and 0057.
	seedBytes, err := os.ReadFile(filepath.Join("..", "..", "..", "db", "seeds", "0010_catalog_post_seed_fixes.sql"))
	require.NoError(t, err)
	seed := string(seedBytes)
	require.Contains(t, seed, "-- From 0072_richapi_lead_search_v2.sql")
	require.Contains(t, seed, `https://api.richapi.ai/api/v1/people_search_v2`)
}
