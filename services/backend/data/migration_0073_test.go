package data

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMigration0073_RichAPISearchV2FiltersAndEndpoints(t *testing.T) {
	migBytes, err := os.ReadFile(filepath.Join("..", "..", "..", "db", "migrations", "0073_richapi_search_v2_filters_and_endpoints.sql"))
	require.NoError(t, err)
	body := string(migBytes)

	// Endpoints
	require.Contains(t, body, `https://api.richapi.ai/api/v1/company_search_v2`)
	require.Contains(t, body, `https://api.richapi.ai/api/v1/job_search_v2`)
	require.Contains(t, body, `'texau-company-search'`)
	require.Contains(t, body, `'texau-job-search'`)
	require.Contains(t, body, `'019df74c-bcc3-71f0-af88-76b0b0d96ddb'`)
	require.Contains(t, body, `'019df74c-bcc3-71f0-af88-76b0b0d96ddc'`)
	require.Contains(t, body, `'019df74c-bcc3-71f0-af88-76b0b0d96dde'`)

	// TexAu pricing (NOT RichAPI upstream pricing)
	require.Contains(t, body, `"per_record":0.3`)
	require.Contains(t, body, `"per_record":0.5`)

	// Dropdown field types and canonical enum values
	require.Contains(t, body, `"type":"multi_select"`)
	require.Contains(t, body, `"type":"select"`)
	for _, v := range []string{
		"c_suite", "director", "founder", "mid_level",
		"PRIVATELY_HELD", "PUBLIC_COMPANY", "NON_PROFIT", "GOVERNMENT_AGENCY",
		"SMART", "STRICT", "WORD",
		"engineering_technical", "account_based_marketing",
		"DIRECT", "AGENCY",
		"full_time", "part_time", "contract",
	} {
		require.Contains(t, body, `"`+v+`"`, "missing canonical dropdown value %s", v)
	}

	// Ensure people_search_v2 output schema includes city/state/country/industry
	require.Contains(t, body, `$.content[*].location.city`)
	require.Contains(t, body, `$.content[*].location.state`)
	require.Contains(t, body, `$.content[*].location.country`)
	require.Contains(t, body, `$.content[*].industry`)

	// Company search technologies must be type=array so it groups per company instead of flattening rows.
	require.Contains(t, body, `{"name":"technologies","type":"array","optional":true,"outputPath":"$.content[*].technologies[*].name"`)

	// Fresh DB seed replay includes 0073
	seedBytes, err := os.ReadFile(filepath.Join("..", "..", "..", "db", "seeds", "0010_catalog_post_seed_fixes.sql"))
	require.NoError(t, err)
	seed := string(seedBytes)
	require.Contains(t, seed, "-- From 0073_richapi_search_v2_filters_and_endpoints.sql")
	require.Contains(t, seed, `https://api.richapi.ai/api/v1/company_search_v2`)
	require.Contains(t, seed, `https://api.richapi.ai/api/v1/job_search_v2`)
}
