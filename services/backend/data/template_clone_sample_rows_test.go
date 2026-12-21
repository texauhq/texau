package data

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/columncfg"
)

func TestParseTemplateSampleRows_CapsAtFive(t *testing.T) {
	raw := `[
		{"email":"a@example.com"},
		{"email":"b@example.com"},
		{"email":"c@example.com"},
		{"email":"d@example.com"},
		{"email":"e@example.com"},
		{"email":"f@example.com"},
		{"email":"g@example.com"}
	]`
	rows := parseTemplateSampleRows(raw, maxCloneSampleRows)
	require.Len(t, rows, 5)
	assert.Equal(t, "e@example.com", rows[4]["email"])

	assert.Nil(t, parseTemplateSampleRows("", maxCloneSampleRows))
	assert.Nil(t, parseTemplateSampleRows("[]", maxCloneSampleRows))
	assert.Nil(t, parseTemplateSampleRows("null", maxCloneSampleRows))
}

func TestAppendSampleRowsSQL_InsertsRowsAndMatchingCells(t *testing.T) {
	rows := parseTemplateSampleRows(`[
		{"name":"Ada","score":99,"active":true,"unknown":"ignored"},
		{"name":"Grace","score":100}
	]`, maxCloneSampleRows)
	require.Len(t, rows, 2)

	mapping := map[string]ColumnMappingEntry{
		"col-name-uuid":   {Key: "name", Sequence: 1},
		"col-score-uuid":  {Key: "score", Sequence: 2},
		"col-active-uuid": {Key: "active", Sequence: 3},
		"col-child-uuid":  {Key: "unknown", Sequence: 4, child: true},
	}

	var b strings.Builder
	rowIDs := appendSampleRowsSQL(&b, rows, mapping, "table-1", "user-1", "2026-12-14T00:00:00Z")
	sql := b.String()

	require.Len(t, rowIDs, 2)
	assert.Equal(t, 2, strings.Count(sql, `INSERT INTO public."TableRow"`))
	assert.Equal(t, 5, strings.Count(sql, `INSERT INTO public."CellData"`))
	assert.Contains(t, sql, "'Ada'")
	assert.Contains(t, sql, "'Grace'")
	assert.Contains(t, sql, "99")
	assert.Contains(t, sql, "true")
	assert.NotContains(t, sql, "ignored")
}

func TestWave3CommunityTemplatesPack_Top10(t *testing.T) {
	repoRoot := findRepoRoot(t)
	state := loadEffectiveCatalog(t, repoRoot)

	activeByKey := make(map[string]*catalogTemplate, len(state.Templates))
	for _, tmpl := range state.Templates {
		if tmpl.IsActive && !tmpl.IsDeleted {
			activeByKey[tmpl.TemplateKey] = tmpl
		}
	}

	top10Keys := []string{
		"agency-client-lead-enrichment-pack",
		"website-visitor-to-buying-committee",
		"linkedin-post-engagers-outbound",
		"competitor-pricing-page-monitor",
		"podcast-guest-and-host-outreach",
		"b2b-saas-churn-winback-enrichment",
		"enterprise-rfp-account-dossier",
		"local-agency-audit-and-pitch",
		"investor-portfolio-company-prospecting",
		"webhook-inbound-lead-scoring-router",
	}

	for _, key := range top10Keys {
		tmpl, ok := activeByKey[key]
		require.True(t, ok, "top-10 community template %q must exist and be active", key)
		require.NotNil(t, tmpl)

		var parsedNodes []Node
		require.NoError(t, json.Unmarshal([]byte(tmpl.Nodes), &parsedNodes), "template %q nodes must parse", key)

		enumRes := &ValidationResult{}
		validateNodeEnumValuesForClone(parsedNodes, enumRes)
		require.False(t, enumRes.HasErrors(), "template %q failed clone enum validation: %s", key, enumRes.Error())

		// Verify every node's column_config and run_settings use canonical columncfg keys.
		var rawNodes []map[string]interface{}
		require.NoError(t, json.Unmarshal([]byte(tmpl.Nodes), &rawNodes))
		for _, rn := range rawNodes {
			if cfg, ok := rn["column_config"].(map[string]interface{}); ok {
				assert.Nil(t, columncfg.StoredConflict(cfg), "template %q node %v has conflicting config keys", key, rn["id"])
				_, changed := columncfg.CanonicalizeStored(cfg)
				assert.False(t, changed, "template %q node %v has non-canonical column_config keys", key, rn["id"])
			}
			if rs, ok := rn["run_settings"].(map[string]interface{}); ok {
				_, err := columncfg.CanonicalizeRunSettings(rs)
				assert.NoError(t, err, "template %q node %v has invalid run_settings keys", key, rn["id"])
			}
		}

		staticIDs := make(map[string]bool)
		for _, n := range parsedNodes {
			if n.Type == "static" {
				staticIDs[n.ID] = true
			}
		}

		rows := parseTemplateSampleRows(tmpl.SampleRows, maxCloneSampleRows)
		require.GreaterOrEqual(t, len(rows), 2, "template %q must include at least 2 sampleRows", key)
		for i, row := range rows {
			matched := false
			for colKey := range row {
				if staticIDs[colKey] {
					matched = true
					break
				}
			}
			assert.True(t, matched, "template %q sampleRows[%d] must match at least one static node ID", key, i)
		}
	}
}
