package redact

import (
	"strings"
	"testing"
)

// A 401 or 403 reply can quote the key in words no pattern knows.
func TestAuthReplyIsLeftOut(t *testing.T) {
	const key = "7f3a9c2e11d04b"
	body := `{"error":"invalid api key ` + key + `"}`
	for _, got := range []string{
		Reply(401, []byte(body), 500),
		Reply(403, []byte(body), 500),
		Error("datasource execution failed: API returned status 401: "+body, 500),
		Error("chunk 2 returned HTTP 403: "+body, 500),
		Error("HTTP 401: "+body, 500),
	} {
		if strings.Contains(got, key) {
			t.Errorf("key in %q", got)
		}
	}
	if got := Error("API returned status 500: upstream exploded", 500); got != "API returned status 500: upstream exploded" {
		t.Errorf("a 500 reply stays: %q", got)
	}
	if got := Reply(500, []byte("upstream exploded"), 500); got != "upstream exploded" {
		t.Errorf("a 500 reply stays: %q", got)
	}
	if got := Error("datasource execution failed: API returned status 401: "+body, 500); !strings.HasSuffix(got, "status 401: [reply omitted]") {
		t.Errorf("the status stays: %q", got)
	}
}
