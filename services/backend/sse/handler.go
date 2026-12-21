package sse

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

// Handler handles SSE HTTP requests for real-time table updates
type Handler struct {
	manager      *SSEManager
	logger       *clients.Logger
	repo         data.RepositoryManager
	sessionCheck SessionCheck
}

// recheckInterval is how often an open stream re-proves its session and workspace membership.
// A var so tests can shorten it.
var recheckInterval = 30 * time.Second

// SessionCheck reports whether the bearer token still identifies a live session.
type SessionCheck func(ctx context.Context, token string) bool

// SetSessionCheck installs the session re-check used by open streams. Revocations on other
// replicas reach a stream through this check within recheckInterval.
func (h *Handler) SetSessionCheck(f SessionCheck) { h.sessionCheck = f }

// stillAuthorized re-checks the session, the user's workspace membership, and (when tableID is
// non-empty and the user's workspace role is below ADMIN) per-workbook access for that table.
func (h *Handler) stillAuthorized(ctx context.Context, token, userID, workspaceID, tableID string) bool {
	if h.sessionCheck != nil && token != "" && !h.sessionCheck(ctx, token) {
		return false
	}
	member, err := h.repo.GetWorkspaceMember(ctx, workspaceID, userID)
	if err != nil {
		return true // lookup failed: keep the stream, the next tick retries
	}
	if member == nil {
		return false
	}
	if tableID == "" || member.Role == models.WorkspaceRoleOwner || member.Role == models.WorkspaceRoleAdmin {
		return true
	}
	table, err := h.repo.GetTableByID(ctx, tableID, workspaceID)
	if err != nil {
		if errors.Is(err, data.ErrTableNotFound) {
			return false
		}
		return true // lookup failed: keep the stream, the next tick retries
	}
	if table == nil {
		return false
	}
	if table.WorkbookID == nil || *table.WorkbookID == "" {
		return true
	}
	wbMember, err := h.repo.GetWorkbookMember(ctx, *table.WorkbookID, userID)
	if err != nil {
		return true // lookup failed: keep the stream, the next tick retries
	}
	if wbMember != nil {
		return models.HasWorkspaceRoleOrAbove(wbMember.Role, models.WorkspaceRoleViewer)
	}
	count, err := h.repo.CountWorkbookMembers(ctx, *table.WorkbookID)
	if err != nil {
		return true // lookup failed: keep the stream, the next tick retries
	}
	return count == 0
}

// NewHandler creates a new SSE handler
func NewHandler(manager *SSEManager, logger *clients.Logger, repo data.RepositoryManager) *Handler {
	return &Handler{
		manager: manager,
		logger:  logger,
		repo:    repo,
	}
}

// Subscribe handles SSE subscription requests for table updates
// GET /tables/:tableId/subscribe
func (h *Handler) Subscribe(c *gin.Context) {
	var req requests.TableURI
	if err := c.ShouldBindUri(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "tableId is required"})
		return
	}

	// Get user ID from context (set by auth middleware)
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

	// Get workspace ID from header (set by workspace member middleware)
	workspaceID := c.GetHeader("X-Workspace-Id")
	if workspaceID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "X-Workspace-Id header is required"})
		return
	}

	// Verify the table exists and belongs to the user's workspace
	table, err := h.repo.GetTableByID(c.Request.Context(), req.TableID, workspaceID)
	if err != nil || table == nil {
		h.logger.WithFields(context.Background(), logrus.Fields{
			"table_id":     req.TableID,
			"workspace_id": workspaceID,
			"user_id":      userID,
			"error":        err,
		}).Warn("Table not found or access denied for SSE subscription")
		c.JSON(http.StatusNotFound, gin.H{"error": "table not found"})
		return
	}

	// Create a unique client ID
	clientID := fmt.Sprintf("%s-%s", userID, uuid.New().String()[:8])

	// Create channels for this client
	// BroadcastBytes drops a client as soon as its buffer is full (it no longer waits),
	// so the buffer must absorb the bursts a table run produces while the writer flushes.
	channel := make(chan []byte, 256)
	done := make(chan bool)

	// Create the client
	client := &SSEClient{
		ID:          clientID,
		UserID:      userID,
		WorkspaceID: workspaceID,
		TableID:     req.TableID,
		Channel:     channel,
		Done:        done,
	}

	maxWorkspaceSSE := 0
	if ent, entErr := h.repo.GetWorkspaceEntitlement(c.Request.Context(), workspaceID); entErr == nil && ent != nil && !ent.IsSelfHost() {
		if ent.MaxConcurrentSse != nil && *ent.MaxConcurrentSse > 0 {
			maxWorkspaceSSE = *ent.MaxConcurrentSse
		}
	}

	// Add client to manager (enforces per-workspace, per-user, and global concurrency caps)
	if err := h.manager.AddClientWithLimit(req.TableID, client, maxWorkspaceSSE); err != nil {
		h.logger.WithFields(context.Background(), logrus.Fields{
			"table_id":     req.TableID,
			"workspace_id": workspaceID,
			"user_id":      userID,
			"error":        err,
		}).Warn("Rejected SSE subscription: connection limit reached")
		c.JSON(http.StatusTooManyRequests, gin.H{"error": "too many concurrent SSE connections"})
		return
	}

	// Set SSE headers
	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Connection", "keep-alive")
	c.Writer.Header().Set("X-Accel-Buffering", "no") // Disable nginx buffering

	h.logger.WithFields(context.Background(), logrus.Fields{
		"client_id": clientID,
		"table_id":  req.TableID,
		"user_id":   userID,
	}).Info("SSE client connected")

	// Send initial connection message
	initMsg := fmt.Sprintf("event: connected\ndata: {\"clientId\":\"%s\",\"tableId\":\"%s\"}\n\n", clientID, req.TableID)
	if _, err := c.Writer.Write([]byte(initMsg)); err != nil {
		h.logger.WithFields(context.Background(), logrus.Fields{
			"client_id": clientID,
			"error":     err,
		}).Warn("Failed to send initial SSE message")
		h.manager.RemoveClient(req.TableID, clientID)
		return
	}

	// Flush the response to ensure the client receives the headers immediately
	c.Writer.Flush()

	// Replay missed events if the client reconnected with Last-Event-ID
	if lastEventID := c.GetHeader("Last-Event-ID"); lastEventID != "" {
		for _, frame := range h.manager.ReplayEvents(req.TableID, workspaceID, lastEventID) {
			if _, err := c.Writer.Write(frame); err != nil {
				h.manager.RemoveClient(req.TableID, clientID)
				return
			}
		}
		c.Writer.Flush()
	}

	// Stream events to the client
	notify := c.Request.Context().Done()

	// Add timeout to prevent indefinite connections from leaking memory
	// Frontend will automatically reconnect if needed
	timeout := time.NewTimer(10 * time.Minute)
	defer timeout.Stop()
	recheck := time.NewTicker(recheckInterval)
	defer recheck.Stop()
	token := strings.TrimPrefix(c.GetHeader("Authorization"), "Bearer ")

	for {
		select {
		case <-timeout.C:
			// Connection timeout - force close to prevent memory leak
			h.logger.WithFields(context.Background(), logrus.Fields{
				"client_id": clientID,
				"table_id":  req.TableID,
			}).Info("SSE connection timeout - closing to prevent memory leak")
			h.manager.RemoveClient(req.TableID, clientID)
			return

		case <-recheck.C:
			if !h.stillAuthorized(c.Request.Context(), token, userID, workspaceID, req.TableID) {
				h.logger.WithFields(context.Background(), logrus.Fields{
					"client_id": clientID,
					"user_id":   userID,
					"table_id":  req.TableID,
				}).Info("SSE access revoked, closing stream")
				h.manager.RemoveClient(req.TableID, clientID)
				return
			}

		case <-notify:
			// Client disconnected
			h.logger.WithFields(context.Background(), logrus.Fields{
				"client_id": clientID,
				"table_id":  req.TableID,
			}).Info("SSE client disconnected (context closed)")
			h.manager.RemoveClient(req.TableID, clientID)
			return

		case <-done:
			// Server-side close
			h.logger.WithFields(context.Background(), logrus.Fields{
				"client_id": clientID,
				"table_id":  req.TableID,
			}).Info("SSE client closed by server")
			return

		case msg, ok := <-channel:
			if !ok {
				// Channel closed
				h.logger.WithFields(context.Background(), logrus.Fields{
					"client_id": clientID,
					"table_id":  req.TableID,
				}).Info("SSE channel closed")
				return
			}

			// Write message to response
			if _, err := c.Writer.Write(msg); err != nil {
				h.logger.WithFields(context.Background(), logrus.Fields{
					"client_id": clientID,
					"error":     err,
				}).Warn("Failed to write SSE message")
				h.manager.RemoveClient(req.TableID, clientID)
				return
			}

			// Flush to ensure immediate delivery
			c.Writer.Flush()
		}
	}
}
