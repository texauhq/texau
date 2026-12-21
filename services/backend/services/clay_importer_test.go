package services

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMapClayTableToTexAu_MapsColumnsFormulasAndWarnings(t *testing.T) {
	req := ClayTableImportRequest{
		TableName: "Outbound Prospects",
		Columns: []ClayColumnSpec{
			{Name: "Full Name", Type: "text"},
			{Name: "Company Domain", Type: "url"},
			{Name: "Work Email", Type: "waterfall_email", ActionName: "Find Work Email"},
			{Name: "AI Summary", Type: "claygent", Prompt: "Summarize {{Company Domain}}"},
			{Name: "Greeting", Type: "formula", Formula: `"Hi " + {{Full Name}}`},
			{Name: "Custom Webhook", Type: "http_api", URL: "https://api.example.com/enrich"},
			{Name: "Sync Attio", Type: "attio_assert_record"},
			{Name: "Exotic Widget", Type: "unknown_clay_widget"},
		},
	}

	res, err := MapClayTableToTexAu(req)
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.Equal(t, "Outbound Prospects", res.TableName)
	require.Len(t, res.Columns, 8)

	assert.Equal(t, "full_name", res.Columns[0].ColumnName)
	assert.Equal(t, "static", res.Columns[0].ColumnType)
	assert.Equal(t, "text", res.Columns[0].DataType)

	assert.Equal(t, "company_domain", res.Columns[1].ColumnName)
	assert.Equal(t, "static", res.Columns[1].ColumnType)
	assert.Equal(t, "url", res.Columns[1].DataSemanticType)

	assert.Equal(t, "processor", res.Columns[2].ColumnType)
	assert.Equal(t, "waterfall", res.Columns[2].ProcessorConfig["type"])

	assert.Equal(t, "processor", res.Columns[3].ColumnType)
	promptCfg := res.Columns[3].ProcessorConfig["prompt_config"].(map[string]any)
	assert.Contains(t, promptCfg["user_prompt"], "{{company_domain}}")
	assert.Equal(t, "text", promptCfg["output_type"])

	assert.Equal(t, "derived", res.Columns[4].ColumnType)
	assert.Contains(t, res.Columns[4].DerivedConfig["formula"], "{{full_name}}")

	assert.Equal(t, "processor", res.Columns[5].ColumnType)
	httpCfg := res.Columns[5].ProcessorConfig["http_endpoint"].(map[string]any)
	assert.Equal(t, "https://api.example.com/enrich", httpCfg["url"])

	assert.Equal(t, "out", res.Columns[6].ColumnType)
	assert.Equal(t, "attio-assert-record", res.Columns[6].ActionKey)

	assert.Equal(t, 7, res.MappedCount)
	assert.Equal(t, 1, res.UnmappedCount)
	assert.True(t, res.Columns[7].RequiresManualFix)
	assert.NotEmpty(t, res.Warnings)
}

func TestMapClayTableToTexAu_UniqueSlugCollisions(t *testing.T) {
	res, err := MapClayTableToTexAu(ClayTableImportRequest{
		TableName: "Slug Test",
		Columns: []ClayColumnSpec{
			{Name: "a", Type: "text"},
			{Name: "a", Type: "text"},
			{Name: "a_2", Type: "text"},
		},
	})
	require.NoError(t, err)
	assert.Equal(t, "a", res.Columns[0].ColumnName)
	assert.Equal(t, "a_2", res.Columns[1].ColumnName)
	assert.Equal(t, "a_2_2", res.Columns[2].ColumnName)
}

func TestCheckCSVParity_KeyMatchingAndEdgeCases(t *testing.T) {
	sourceCSV := strings.Join([]string{
		"email,full_name,company",
		"alice@acme.com,Alice Smith,Acme",
		"bob@beta.io,Bob Jones,Beta",
		"carol@gamma.co,Carol Lee,Gamma",
	}, "\n")

	targetCSV := strings.Join([]string{
		"Email,full_name,company,extra_col",
		"alice@acme.com,Alice Smith,Acme,1",
		"bob@beta.io,Bob J.,Beta,2",
		"dave@delta.dev,Dave Kim,Delta,3",
		",Empty Key Row,Empty,4",
	}, "\n")

	report, err := CheckCSVParity(context.Background(), []byte(sourceCSV), []byte(targetCSV), CSVParityOptions{
		KeyColumn:       "email",
		CaseInsensitive: true,
	})
	require.NoError(t, err)
	require.NotNil(t, report)

	assert.Equal(t, 3, report.SourceRowCount)
	assert.Equal(t, 4, report.TargetRowCount)
	assert.Equal(t, []string{"email", "full_name", "company"}, report.MatchedColumns)
	assert.Empty(t, report.MissingInTarget)
	assert.Equal(t, []string{"extra_col"}, report.ExtraInTarget)
	assert.Equal(t, 1, report.MatchedRows)
	assert.Equal(t, 1, report.MismatchedRows)
	assert.Equal(t, 1, report.MissingRowsInTarget)
	assert.Equal(t, 2, report.ExtraRowsInTarget)
	assert.NotEmpty(t, report.SampleDiffs)
	assert.Greater(t, report.OverallParityPercent, 0.0)
	assert.Less(t, report.OverallParityPercent, 100.0)

	// Missing keyColumn returns an explicit error instead of silent positional fallback.
	_, keyErr := CheckCSVParity(context.Background(), []byte(sourceCSV), []byte(targetCSV), CSVParityOptions{
		KeyColumn: "nonexistent_col",
	})
	require.Error(t, keyErr)
	assert.Contains(t, keyErr.Error(), "nonexistent_col")
}

func TestCSVParity_HeaderWidth(t *testing.T) {
	csv := []byte(strings.Repeat("field,", 499) + "last\n")
	_, err := CheckCSVParity(context.Background(), csv, csv, CSVParityOptions{})
	require.NoError(t, err)
	wide := []byte(strings.Repeat("field,", 500) + "last\n")
	for _, pair := range [][2][]byte{{wide, csv}, {csv, wide}} {
		_, err = CheckCSVParity(context.Background(), pair[0], pair[1], CSVParityOptions{})
		require.ErrorContains(t, err, "column count exceeds 500")
	}
}

func TestCSVParity_NormalizedMatchedHeadersAreUnique(t *testing.T) {
	source := []byte("Name, NAME \nBea,Ada\n")
	target := []byte("name,Name\nAda,Ada\n")
	report, err := CheckCSVParity(context.Background(), source, target, CSVParityOptions{CaseInsensitive: true})
	require.NoError(t, err)
	assert.Equal(t, []string{"Name"}, report.MatchedColumns)
	require.Len(t, report.ColumnParity, 1)
	assert.Equal(t, 1, report.ColumnParity[0].MatchedCells)
}

func TestCSVParity_CanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	csv := []byte("name\nAda\n")
	report, err := CheckCSVParity(ctx, csv, csv, CSVParityOptions{})
	require.ErrorIs(t, err, context.Canceled)
	assert.Nil(t, report)
}

func TestCSVParity_RowWidthHandlesQuotedFields(t *testing.T) {
	quoted := []byte("name,notes\nAda,\"first line\n" + strings.Repeat("comma,", 500) + " and \"\"a quote\"\"\"\n")
	_, err := CheckCSVParity(context.Background(), quoted, quoted, CSVParityOptions{})
	require.NoError(t, err)

	wide := []byte("name\n" + strings.Repeat("value,", 500) + "last\n")
	_, err = CheckCSVParity(context.Background(), wide, quoted, CSVParityOptions{})
	require.ErrorContains(t, err, "column count exceeds 500")
}
