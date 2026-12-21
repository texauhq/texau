package middleware

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

func newBackpressureRouter(maxInFlight int, handler gin.HandlerFunc) *gin.Engine {
	gin.SetMode(gin.TestMode)
	cfg := &entities.Config{WebhookMaxInFlight: maxInFlight, LogLevel: "error"}
	bp := NewBackpressure(cfg, clients.NewLogger(cfg))

	router := gin.New()
	router.Use(bp.Handler())
	router.POST("/test", handler)
	return router
}

func TestBackpressure_AcceptsWithinCapacity(t *testing.T) {
	router := newBackpressureRouter(10, func(c *gin.Context) { c.Status(http.StatusOK) })

	for i := 0; i < 20; i++ {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/test", nil))
		assert.Equal(t, http.StatusOK, w.Code, "sequential requests never exceed the in-flight cap")
	}
}

func TestBackpressure_RejectsWhenAtCapacity(t *testing.T) {
	release := make(chan struct{})
	entered := make(chan struct{}, 2)
	router := newBackpressureRouter(2, func(c *gin.Context) {
		entered <- struct{}{}
		<-release
		c.Status(http.StatusOK)
	})

	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/test", nil))
		}()
	}
	<-entered
	<-entered

	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/test", nil))
	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	assert.Equal(t, "5", w.Header().Get("Retry-After"))

	close(release)
	wg.Wait()

	// Capacity is released once in-flight requests finish
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/test", nil))
	assert.Equal(t, http.StatusOK, w.Code)
}
