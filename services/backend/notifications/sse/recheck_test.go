package notifsse

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

// A stream whose session check starts failing must end on the next recheck tick.
func TestSubscribeClosesWhenSessionEnds(t *testing.T) {
	gin.SetMode(gin.TestMode)
	old := recheckInterval
	recheckInterval = 20 * time.Millisecond
	defer func() { recheckInterval = old }()

	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	h := NewHandler(NewManager(logger), logger)
	h.SetSessionCheck(func(context.Context, string) bool { return false })

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/subscribe", nil)
	c.Request.Header.Set("Authorization", "Bearer tok")
	c.Set("user_id", "u1")

	done := make(chan struct{})
	go func() { h.Subscribe(c); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("stream stayed open after the session ended")
	}
}
