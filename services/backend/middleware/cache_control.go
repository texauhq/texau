package middleware

import "github.com/gin-gonic/gin"

const (
	cacheControlHeader = "Cache-Control"
	pragmaHeader       = "Pragma"
	expiresHeader      = "Expires"
	varyHeader         = "Vary"

	sensitiveCacheControl = "no-store, no-cache, must-revalidate, private"
	streamCacheControl    = "no-cache"
	privateShortCache     = "private, max-age=60, stale-while-revalidate=120"
)

// CacheControl applies response cache policies to HTTP routes.
type CacheControl struct{}

// NewCacheControl creates a new cache-control middleware helper.
func NewCacheControl() *CacheControl {
	return &CacheControl{}
}

// Sensitive disables storage of sensitive responses in browsers and shared caches.
func (cc *CacheControl) Sensitive() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header(cacheControlHeader, sensitiveCacheControl)
		c.Header(pragmaHeader, streamCacheControl)
		c.Header(expiresHeader, "0")
		c.Next()
	}
}

// Stream applies streaming-safe cache headers and clears strict cache markers.
func (cc *CacheControl) Stream() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header(cacheControlHeader, streamCacheControl)
		c.Writer.Header().Del(pragmaHeader)
		c.Writer.Header().Del(expiresHeader)
		c.Next()
	}
}

// PrivateShort enables short-lived browser caching for authenticated, non-sensitive metadata.
func (cc *CacheControl) PrivateShort() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header(cacheControlHeader, privateShortCache)
		c.Header(varyHeader, "Authorization")
		c.Writer.Header().Del(pragmaHeader)
		c.Writer.Header().Del(expiresHeader)
		c.Next()
	}
}

// Public clears cache-control headers set by parent middleware for exempt routes.
func (cc *CacheControl) Public() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Writer.Header().Del(cacheControlHeader)
		c.Writer.Header().Del(pragmaHeader)
		c.Writer.Header().Del(expiresHeader)
		c.Next()
	}
}
