package middleware

import (
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"golang.org/x/time/rate"
)

// maxLimiterKeys caps the limiter map; past it one existing bucket is evicted per new key.
const maxLimiterKeys = 100_000

// PerIPRateLimit allows each client IP `burst` requests at once, refilled at `limit`.
// Over the limit it answers 429.
// In-memory per instance; move to Redis if the public routes see real abuse
// or the backend runs many replicas.
// c.ClientIP() reads X-Forwarded-For only from the proxies in TRUSTED_PROXIES.
// Local mode with that variable unset trusts no proxies, so a spoofed XFF is ignored.
// Hosted with it unset keeps Gin's trust-everyone default.
func PerIPRateLimit(limit rate.Limit, burst int) gin.HandlerFunc {
	return keyedRateLimit(limit, burst, (*gin.Context).ClientIP)
}

// PerUserRateLimit is PerIPRateLimit keyed by the authenticated user_id; place it after auth.
func PerUserRateLimit(limit rate.Limit, burst int) gin.HandlerFunc {
	return keyedRateLimit(limit, burst, func(c *gin.Context) string { return c.GetString("user_id") })
}

func keyedRateLimit(limit rate.Limit, burst int, key func(*gin.Context) string) gin.HandlerFunc {
	l := newKeyedLimiter(limit, burst, time.Now)
	return func(c *gin.Context) {
		if !l.allow(key(c)) {
			c.AbortWithStatusJSON(http.StatusTooManyRequests, responses.ErrorResponse{
				Success: false,
				Error:   "Too many requests",
				Code:    "RATE_LIMITED",
			})
			return
		}
		c.Next()
	}
}

// keyedLimiter holds one token bucket per key and drops buckets idle longer than idleTTL.
// A bucket idle that long is full again, so dropping it changes no answer.
type keyedLimiter struct {
	mu        sync.Mutex
	limit     rate.Limit
	burst     int
	idleTTL   time.Duration
	now       func() time.Time
	lastSweep time.Time
	buckets   map[string]*bucket
}

type bucket struct {
	lim  *rate.Limiter
	seen time.Time
}

func newKeyedLimiter(limit rate.Limit, burst int, now func() time.Time) *keyedLimiter {
	idleTTL := time.Minute
	if refill := time.Duration(float64(burst) / float64(limit) * float64(time.Second)); refill > idleTTL {
		idleTTL = refill
	}
	return &keyedLimiter{limit: limit, burst: burst, idleTTL: idleTTL, now: now, lastSweep: now(), buckets: map[string]*bucket{}}
}

func (l *keyedLimiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if now.Sub(l.lastSweep) > l.idleTTL {
		for k, b := range l.buckets {
			if now.Sub(b.seen) > l.idleTTL {
				delete(l.buckets, k)
			}
		}
		l.lastSweep = now
	}
	b, ok := l.buckets[key]
	if !ok {
		if len(l.buckets) >= maxLimiterKeys {
			// Evict a single arbitrary bucket; wiping the map would reset every other client's limit.
			for k := range l.buckets {
				delete(l.buckets, k)
				break
			}
		}
		b = &bucket{lim: rate.NewLimiter(l.limit, l.burst)}
		l.buckets[key] = b
	}
	b.seen = now
	return b.lim.AllowN(now, 1)
}
