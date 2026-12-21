package clients

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

func TestAuthorizeInternalRequest_NoSecretFailsClosedInDev(t *testing.T) {
	for _, env := range []string{"", "local", "development", "production"} {
		hs := &HTTPService{config: &entities.Config{AppEnv: env}}
		rec := httptest.NewRecorder()
		if hs.authorizeInternalRequest(rec, httptest.NewRequest(http.MethodGet, "/", nil)) {
			t.Fatalf("env %q: request authorized without a configured secret", env)
		}
	}
}

func TestAuthorizeInternalRequest_Secret(t *testing.T) {
	hs := &HTTPService{config: &entities.Config{GRPCSharedSecret: "s3cret-s3cret-s3cret-s3cret-s3cret"}}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if hs.authorizeInternalRequest(httptest.NewRecorder(), req) {
		t.Fatal("missing header accepted")
	}
	req.Header.Set(internalSecretHeader, "s3cret-s3cret-s3cret-s3cret-s3cret")
	if !hs.authorizeInternalRequest(httptest.NewRecorder(), req) {
		t.Fatal("valid secret rejected")
	}
}
