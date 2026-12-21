package router

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/middleware"
	"golang.org/x/time/rate"
)

func clientIP(t *testing.T, proxies []string, authProvider, remote, xff string) string {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	applyTrustedProxies(r, proxies, authProvider)
	var got string
	r.GET("/", func(c *gin.Context) { got = c.ClientIP() })
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = remote + ":443"
	req.Header.Set("X-Forwarded-For", xff)
	r.ServeHTTP(httptest.NewRecorder(), req)
	return got
}

func TestTrustedProxies(t *testing.T) {
	lb := []string{"10.0.0.0/16"}
	// Through the load balancer: the client's fake entry is skipped, the LB-appended IP wins.
	if got := clientIP(t, lb, "", "10.0.1.5", "6.6.6.6, 203.0.113.9"); got != "203.0.113.9" {
		t.Fatalf("via LB: got %s", got)
	}
	// Direct from the internet: XFF is ignored.
	if got := clientIP(t, lb, "", "198.51.100.7", "6.6.6.6"); got != "198.51.100.7" {
		t.Fatalf("direct: got %s", got)
	}
	// Hosted, unset: XFF from a public sender is ignored; from a private LB it is honoured.
	if got := clientIP(t, nil, edition.AuthProviderClerk, "198.51.100.7", "6.6.6.6"); got != "198.51.100.7" {
		t.Fatalf("hosted unset, public sender: got %s", got)
	}
	if got := clientIP(t, nil, edition.AuthProviderClerk, "10.0.1.5", "6.6.6.6, 203.0.113.9"); got != "203.0.113.9" {
		t.Fatalf("hosted unset, via private LB: got %s", got)
	}
	// Local, unset: XFF is ignored.
	if got := clientIP(t, nil, edition.AuthProviderLocal, "198.51.100.7", "6.6.6.6"); got != "198.51.100.7" {
		t.Fatalf("local unset: got %s", got)
	}
}

// Rotating X-Forwarded-For must not mint a new per-IP bucket when local mode
// has no trusted proxies. The sixth request from the same socket is 429.
func TestLocalMode_SpoofedXFFDoesNotBypassIPLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	applyTrustedProxies(r, nil, edition.AuthProviderLocal)
	r.POST("/login", middleware.PerIPRateLimit(rate.Every(time.Minute), 5), func(c *gin.Context) {
		c.Status(http.StatusUnauthorized)
	})

	for i := 0; i < 5; i++ {
		rec := postLogin(r, fmt.Sprintf("1.2.3.%d", i))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: got %d, want 401", i, rec.Code)
		}
	}
	rec := postLogin(r, "9.9.9.9")
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("spoofed XFF bypassed the limit: got %d, want 429", rec.Code)
	}
}

// Hosted with TRUSTED_PROXIES unset no longer trusts a public sender's XFF.
func TestHostedUnsetProxies_SpoofedXFFDoesNotBypassIPLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	applyTrustedProxies(r, nil, edition.AuthProviderClerk)
	r.POST("/login", middleware.PerIPRateLimit(rate.Every(time.Minute), 5), func(c *gin.Context) {
		c.Status(http.StatusUnauthorized)
	})
	for i := 0; i < 5; i++ {
		postLogin(r, fmt.Sprintf("203.0.113.%d", i))
	}
	if rec := postLogin(r, "9.9.9.9"); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("spoofed XFF bypassed the limit: got %d, want 429", rec.Code)
	}
}

func postLogin(r *gin.Engine, xff string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/login", nil)
	req.RemoteAddr = "198.51.100.7:443"
	req.Header.Set("X-Forwarded-For", xff)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}
