package clients

import "testing"

func TestValidateJWTSecretRejectsPlaceholders(t *testing.T) {
	for _, s := range []string{"", "your-secret-key", "your-secret-key-change-this-in-production", "Please-Change-This-now-0123456789abcdef"} {
		if validateJWTSecret(s) == nil {
			t.Errorf("%q must be rejected", s)
		}
	}
	if validateJWTSecret("9f2c1d7e4b8a43c6a5e0d1f2b3c4a5d6") != nil {
		t.Error("random secret must pass")
	}
}
