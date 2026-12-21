package notifsse

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
)

// Handler exposes GET /notifications/subscribe. It authenticates via the standard
// auth middleware (user_id is read from the Gin context) and does NOT require a
// workspace-member check — notifications are cross-workspace per user.
type Handler struct {
	manager      *Manager
	logger       *clients.Logger
	sessionCheck SessionCheck
}

// recheckInterval is how often an open stream re-proves its session. A var so tests can shorten it.
var recheckInterval = 30 * time.Second

// SessionCheck reports whether the bearer token still identifies a live session.
type SessionCheck func(ctx context.Context, token string) bool

// SetSessionCheck installs the session re-check used by open streams. Sign-outs on other
// replicas reach a stream through this check within recheckInterval.
func (h *Handler) SetSessionCheck(f SessionCheck) { h.sessionCheck = f }

// NewHandler wires the handler with its dependencies.
func NewHandler(manager *Manager, logger *clients.Logger) *Handler {
	return &Handler{manager: manager, logger: logger}
}

// Subscribe streams notification events for the authenticated user.
func (h *Handler) Subscribe(c *gin.Context) {
	userIDVal, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	userID, ok := userIDVal.(string)
	if !ok || userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid user"})
		return
	}

	clientID := fmt.Sprintf("%s-%s", userID, uuid.New().String()[:8])
	channel := make(chan []byte, 16)
	done := make(chan bool)

	client := &Client{
		ID:      clientID,
		UserID:  userID,
		Channel: channel,
		Done:    done,
	}

	if err := h.manager.AddClient(userID, client); err != nil {
		h.logger.WithFields(context.Background(), logrus.Fields{
			"user_id": userID,
			"error":   err,
		}).Warn("notification SSE: rejected subscription, connection limit reached")
		c.JSON(http.StatusTooManyRequests, gin.H{"error": "too many concurrent SSE connections"})
		return
	}

	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Connection", "keep-alive")
	c.Writer.Header().Set("X-Accel-Buffering", "no")

	h.logger.WithFields(context.Background(), logrus.Fields{
		"client_id": clientID,
		"user_id":   userID,
	}).Info("notification SSE client connected")

	initMsg := fmt.Sprintf("event: connected\ndata: {\"clientId\":\"%s\",\"userId\":\"%s\"}\n\n", clientID, userID)
	if _, err := c.Writer.Write([]byte(initMsg)); err != nil {
		h.manager.RemoveClient(userID, clientID)
		return
	}
	c.Writer.Flush()

	notify := c.Request.Context().Done()

	// 10-minute cap on a single connection (matches table-data SSE). The client
	// auto-reconnects, so this is a no-op from the user's perspective but prevents
	// leaked goroutines if a client crashes without closing the TCP socket.
	timeout := time.NewTimer(10 * time.Minute)
	defer timeout.Stop()
	recheck := time.NewTicker(recheckInterval)
	defer recheck.Stop()
	token := strings.TrimPrefix(c.GetHeader("Authorization"), "Bearer ")

	for {
		select {
		case <-timeout.C:
			h.manager.RemoveClient(userID, clientID)
			return
		case <-recheck.C:
			if h.sessionCheck != nil && token != "" && !h.sessionCheck(c.Request.Context(), token) {
				h.manager.RemoveClient(userID, clientID)
				return
			}
		case <-notify:
			h.manager.RemoveClient(userID, clientID)
			return
		case <-done:
			return
		case msg, ok := <-channel:
			if !ok {
				return
			}
			h.logger.WithFields(context.Background(), logrus.Fields{
				"client_id": clientID,
				"msg_len":   len(msg),
			}).Debug("notification SSE: writing message to client")
			_, err := c.Writer.Write(msg)
			if err != nil {
				h.logger.WithFields(context.Background(), logrus.Fields{
					"client_id": clientID,
					"error":     err,
				}).Warn("notification SSE: write failed, removing client")
				h.manager.RemoveClient(userID, clientID)
				return
			}
			c.Writer.Flush()
		}
	}
}
