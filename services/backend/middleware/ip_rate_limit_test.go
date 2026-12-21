package middleware

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
)

func TestKeyedLimiter_EvictsIdleKeys(t *testing.T) {
	now := time.Unix(0, 0)
	l := newKeyedLimiter(rate.Every(time.Second), 2, func() time.Time { return now })

	got := []bool{l.allow("a"), l.allow("a"), l.allow("a")}
	if got[0] != true || got[1] != true || got[2] != false {
		t.Fatalf("want burst 2 for key a, got %v", got)
	}
	l.allow("b")
	if len(l.buckets) != 2 {
		t.Fatalf("want 2 buckets, got %d", len(l.buckets))
	}

	now = now.Add(2 * time.Minute)
	if !l.allow("c") {
		t.Fatal("want c allowed")
	}
	if len(l.buckets) != 1 {
		t.Fatalf("idle buckets not evicted: %d left", len(l.buckets))
	}
}

func TestKeyedLimiter_CapsKeys(t *testing.T) {
	now := time.Unix(0, 0)
	l := newKeyedLimiter(rate.Every(time.Second), 1, func() time.Time { return now })
	for i := range maxLimiterKeys {
		l.buckets[strconv.Itoa(i)] = &bucket{lim: rate.NewLimiter(1, 1), seen: now}
	}
	l.allow("new")
	if len(l.buckets) != maxLimiterKeys {
		t.Fatalf("want one bucket evicted at cap, not a wipe, got %d", len(l.buckets))
	}
}

func TestPerUserRateLimit_KeysByUser(t *testing.T) {
	gin.SetMode(gin.TestMode)
	limit := PerUserRateLimit(rate.Every(time.Hour), 1)
	call := func(user string) int {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/integrations/test", nil)
		c.Set("user_id", user)
		limit(c)
		return w.Code
	}
	if code := call("u1"); code != http.StatusOK {
		t.Fatalf("first call: want 200, got %d", code)
	}
	if code := call("u1"); code != http.StatusTooManyRequests {
		t.Fatalf("second call same user: want 429, got %d", code)
	}
	if code := call("u2"); code != http.StatusOK {
		t.Fatalf("other user: want 200, got %d", code)
	}
}
