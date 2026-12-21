package processor

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestURLValueEscaper(t *testing.T) {
	path := urlValueEscaper(nil, escapeURLPathValue)
	got, err := path("id", "123/../admin?x=1#")
	require.NoError(t, err)
	assert.Equal(t, "123%2F..%2Fadmin%3Fx=1%23", got)
	got, err = path("range", "Sheet 1!A1:B2")
	require.NoError(t, err)
	assert.Equal(t, "Sheet%201%21A1:B2", got)
	_, err = path("id", "..")
	assert.Error(t, err)

	query := urlValueEscaper(nil, escapeURLQueryValue)
	got, _ = query("q", "AT&T ceo=1")
	assert.Equal(t, "AT%26T+ceo%3D1", got)

	encoded := map[string][]interface{}{"q": {map[string]interface{}{"function": "ENCODE()"}}}
	got, _ = urlValueEscaper(encoded, escapeURLQueryValue)("q", "a%20b")
	assert.Equal(t, "a%20b", got, "an ENCODE transform already escaped the value")
}
