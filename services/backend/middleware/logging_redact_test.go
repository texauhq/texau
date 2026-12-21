package middleware

import (
	"strings"
	"testing"
)

func TestRedactQuery(t *testing.T) {
	got := redactQuery("code=abc&state=xyz&sig=s3cret&page=2")
	for _, secret := range []string{"abc", "xyz", "s3cret"} {
		if strings.Contains(got, secret) {
			t.Errorf("secret %q leaked: %s", secret, got)
		}
	}
	if !strings.Contains(got, "page=2") {
		t.Errorf("page should be kept: %s", got)
	}
}
