package handlers

import (
	"context"
	"encoding/json"
	"io"
	"math/rand"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	agentpb "github.com/texauhq/texau-v3-workflows/pkg/proto/agent"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
	"github.com/texauhq/texau-v3-workflows/services/backend/sse"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// validateAndGetChatID validates the chatId from URI parameters and returns it
func validateAndGetChatID(c *gin.Context) (string, bool) {
	var uri requests.CopilotChatURI
	if err := c.ShouldBindUri(&uri); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid chat ID format"})
		return "", false
	}
	return uri.ChatID, true
}

// handleChatAccessError handles ChatAccessError by returning the appropriate HTTP response
func handleChatAccessError(c *gin.Context, err error) bool {
	if accessErr, ok := err.(*services.ChatAccessError); ok {
		switch accessErr.Type {
		case "not_found":
			c.JSON(http.StatusNotFound, gin.H{"error": accessErr.Message})
		case "forbidden":
			c.JSON(http.StatusForbidden, gin.H{"error": accessErr.Message})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": accessErr.Message})
		}
		return true
	}
	return false
}

// CreateChat handles POST /api/v1/copilot/chats
func (h *handler) CreateChat(c *gin.Context) {
	userID, _ := c.Get("user_id")
	workspaceID := workspaceIDFromContext(c)
	if workspaceID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "X-Workspace-Id header is required"})
		return
	}

	organizationID, exists := c.Get("organization_id")
	if !exists {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "organization context not found"})
		return
	}

	var req requests.CreateChatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	chat, err := h.copilotService.CreateChat(c.Request.Context(), userID.(string), workspaceID, organizationID.(string), req.Title)
	if err != nil {
		h.logger.WithFields(context.Background(), logrus.Fields{
			"workspace_id": workspaceID,
			"user_id":      userID,
			"error":        err,
		}).Error("Failed to create copilot chat")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create chat"})
		return
	}

	h.logger.WithFields(context.Background(), logrus.Fields{
		"chat_id":      chat.ID,
		"workspace_id": workspaceID,
		"user_id":      userID,
	}).Info("Copilot chat created")

	resp := responses.ToCopilotChatResponse(chat)
	c.JSON(http.StatusCreated, resp)
}

// QueryChat handles POST /api/v1/copilot/chats/:chatId/query
func (h *handler) QueryChat(c *gin.Context) {
	userID, _ := c.Get("user_id")
	firstName := c.GetString("first_name")
	lastName := c.GetString("last_name")
	workspaceID := workspaceIDFromContext(c)
	if workspaceID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "X-Workspace-Id header is required"})
		return
	}

	chatID, ok := validateAndGetChatID(c)
	if !ok {
		return
	}

	chat, err := h.copilotService.ValidateChatAccess(c.Request.Context(), chatID, workspaceID)
	if err != nil {
		if handleChatAccessError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get chat"})
		return
	}

	var req requests.QueryChatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// An empty message is only valid on the onboarding-demo flow (the kickoff turn
	// carries no query; later demo turns are driven by card-picks/form-submits).
	// For every other chat turn a non-empty message is required — the binding tag
	// was dropped to allow the demo case, so enforce it explicitly here.
	// Demo status is decided from the chat, not from the client's demo flags.
	if strings.TrimSpace(req.Message) == "" && !services.IsCopilotDemoTurn(chat, req.Message, req.StartDemoChat) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "message is required"})
		return
	}

	if err := h.copilotService.SaveUserMessage(c.Request.Context(), chat.ID, req.Message, req.MessageType, req.FormType, req.FormResponse); err != nil {
		h.logger.WithFields(context.Background(), logrus.Fields{
			"chat_id": chat.ID,
			"error":   err,
		}).Error("Failed to save user message")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save user message"})
		return
	}

	var titleCh chan string
	if chat.Title == "New Chat" {
		titleCh = make(chan string, 1)
		go h.copilotService.GenerateChatTitle(context.Background(), chat.ID, req.Message, titleCh)
	}

	// Set SSE headers
	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Header().Set("Connection", "keep-alive")
	c.Writer.Header().Set("X-Accel-Buffering", "no")
	c.Writer.Flush()

	grpcFormResponse := make(map[string]string, len(req.FormResponse)+2)
	for k, v := range req.FormResponse {
		grpcFormResponse[k] = v
	}
	// Ephemeral viewer identity for turn-scoped personalization only.
	if firstName != "" {
		grpcFormResponse["__viewer_first_name"] = firstName
	}
	if lastName != "" {
		grpcFormResponse["__viewer_last_name"] = lastName
	}

	grpcReq := &agentpb.QueryRequest{
		Query:          req.Message,
		ChatId:         chatID,
		WorkspaceId:    chat.WorkspaceID,
		OrganizationId: chat.OrganizationID,
		UserId:         userID.(string),
		CsvContext:     req.CsvContext,
		FormType:       req.FormType,
		FormResponse:   grpcFormResponse,
		StartDemoChat:  req.StartDemoChat,
		DemoChat:       req.DemoChat,
	}
	if req.OnboardingAnswers != nil {
		grpcReq.OnboardingAnswers = &agentpb.OnboardingAnswers{
			Team:        req.OnboardingAnswers.Team,
			Role:        req.OnboardingAnswers.Role,
			TeamSize:    req.OnboardingAnswers.TeamSize,
			PrimaryNeed: req.OnboardingAnswers.PrimaryNeed,
			DataOnHand:  req.OnboardingAnswers.DataOnHand,
		}
	}

	ctx, cancel := context.WithCancel(c.Request.Context())
	defer cancel()

	stream, err := h.copilotService.ProcessQuery(ctx, grpcReq)
	if err != nil {
		// Retry once on Unavailable — gRPC connection may have been recycled by
		// the server's MaxConnectionAge policy between requests.
		if st, ok := status.FromError(err); ok && st.Code() == codes.Unavailable {
			h.logger.WithFields(context.Background(), logrus.Fields{
				"chat_id": chat.ID,
				"error":   err,
			}).Warn("Agent gRPC connection unavailable, retrying ProcessQuery")
			stream, err = h.copilotService.ProcessQuery(ctx, grpcReq)
		}
	}
	if err != nil {
		h.logger.WithFields(context.Background(), logrus.Fields{
			"chat_id": chat.ID,
			"error":   err,
		}).Error("Failed to start agent stream")
		payload := map[string]interface{}{
			"token":         agentErrMsg(err),
			"done":          true,
			"error":         true,
			"retryable":     isRetryableGRPCErr(err),
			"response_type": "text",
		}
		if _, err := c.Writer.Write(sse.FormatSSE("error", payload)); err != nil {
			h.logger.Warnf(context.Background(), "failed to write SSE message: %v", err)
		}
		c.Writer.Flush()
		return
	}

	notify := c.Request.Context().Done()

	// state_snapshot is an internal signal from Python — we never forward it to the SSE
	// client or store it as a chat message. We buffer the latest one and persist it once,
	// at the end of the turn, after the turn's AI message rows (e.g. recommendation_set)
	// have been created. SaveStateSnapshot attaches the blob to the most recent AI row, so
	// writing it the instant the frame arrives loses it on the kickoff turn, where the
	// snapshot frame can precede any AI row — the UPDATE then matches nothing and the next
	// turn's load_snapshot returns hit=false. Deferring removes that ordering dependency.
	var (
		snapshotSeen      bool
		snapshotValue     string
		snapshotPersisted bool
	)
	persistSnapshot := func() {
		if !snapshotSeen || snapshotPersisted {
			return
		}
		snapshotPersisted = true
		// Background context: the request context may already be cancelled (client
		// disconnect) but the snapshot must still land for the next turn to resume.
		if err := h.copilotService.SaveStateSnapshot(context.Background(), chat.ID, snapshotValue); err != nil {
			h.logger.WithFields(context.Background(), logrus.Fields{
				"chat_id": chat.ID,
				"error":   err,
			}).Warn("Failed to persist state snapshot")
		}
	}
	// Fallback for EOF / error / client-disconnect exits, where no final frame is
	// processed. On the normal is_final path the snapshot is flushed earlier (below),
	// before the final SSE event reaches the client.
	defer persistSnapshot()

	for {
		select {
		case <-notify:
			cancel()
			// Bills only if an answer was already streamed; otherwise releases the quota.
			return
		default:
			resp, recvErr := stream.Recv()
			if recvErr == io.EOF {
				// title may not have been emitted mid-stream if the stream ended before the next iteration
				sendTitleEvent(c, titleCh, h)
				return
			}
			if recvErr != nil && c.Request.Context().Err() != nil {
				// The client went away while Recv was blocked (gRPC returns Canceled). Bill
				// only if an answer was already streamed; otherwise this releases the quota.
				return
			}
			if recvErr != nil {
				h.logger.WithFields(context.Background(), logrus.Fields{
					"chat_id": chat.ID,
					"error":   recvErr,
				}).Error("gRPC stream recv error")

				payload := map[string]interface{}{
					"token":         agentErrMsg(recvErr),
					"done":          true,
					"error":         true,
					"retryable":     isRetryableGRPCErr(recvErr),
					"response_type": "text",
				}
				if _, err := c.Writer.Write(sse.FormatSSE("error", payload)); err != nil {
					h.logger.Warnf(context.Background(), "failed to write SSE message: %v", err)
				}
				c.Writer.Flush()
				return
			}

			h.logger.WithFields(context.Background(), logrus.Fields{
				"chat_id":       chat.ID,
				"response_type": resp.ResponseType,
				"node_name":     resp.NodeName,
				"is_final":      resp.IsFinal,
				"is_error":      resp.IsError,
				"token_length":  len(resp.Token),
				"token_preview": truncateCopilot(resp.Token, 200),
				"has_payload":   resp.Payload != "",
				"payload":       truncateCopilot(resp.Payload, 500),
			}).Info("gRPC stream message received")

			// Buffer the latest state_snapshot; it is flushed to the DB by the deferred
			// writer above, once this turn's AI rows exist. Keep the last value seen —
			// an empty payload is a deliberate "clear" signal when the pipeline finalizes.
			if resp.ResponseType == "state_snapshot" {
				snapshotSeen = true
				snapshotValue = resp.Payload
				continue
			}

			h.copilotService.SaveAgentMessage(c.Request.Context(), chat.ID, resp)

			// On the final frame, commit the buffered state snapshot BEFORE emitting the
			// final SSE event. The client may begin its next ProcessQuery the instant it
			// receives is_final, and Python resumes by reading the most recent ai row's
			// snapshot — so the write must be committed first. SaveAgentMessage above has
			// already created this turn's final ai row for the snapshot to attach to.
			if resp.IsFinal {
				persistSnapshot()
			}

			eventName := h.copilotService.MapResponseTypeToEvent(resp.ResponseType)

			payload := map[string]interface{}{
				"token":         resp.Token,
				"done":          resp.IsFinal,
				"error":         resp.IsError,
				"node":          resp.NodeName,
				"response_type": resp.ResponseType,
			}
			if resp.Payload != "" {
				payload["payload"] = json.RawMessage(resp.Payload)
			}

			if _, err := c.Writer.Write(sse.FormatSSE(eventName, payload)); err != nil {
				h.logger.Warnf(context.Background(), "failed to write SSE message: %v", err)
				return
			}
			c.Writer.Flush()

			// emit title as soon as it's ready, without waiting for the stream to end
			if titleCh != nil {
				select {
				case title := <-titleCh:
					titlePayload := map[string]interface{}{
						"title":         title,
						"response_type": "chat_title",
					}
					if _, err := c.Writer.Write(sse.FormatSSE("chat_title", titlePayload)); err != nil {
						h.logger.Warnf(context.Background(), "failed to write chat_title SSE event: %v", err)
					} else {
						c.Writer.Flush()
					}
					titleCh = nil
				default:
				}
			}

			if resp.IsFinal {
				return
			}
		}
	}
}

// sendTitleEvent waits up to 5 seconds for a generated chat title and emits it as a
// chat_title SSE event. Only called on normal stream endings, not on client disconnect.
func sendTitleEvent(c *gin.Context, titleCh chan string, h *handler) {
	if titleCh == nil {
		return
	}
	select {
	case title := <-titleCh:
		payload := map[string]interface{}{
			"title":         title,
			"response_type": "chat_title",
		}
		if _, err := c.Writer.Write(sse.FormatSSE("chat_title", payload)); err != nil {
			h.logger.Warnf(context.Background(), "failed to write chat_title SSE event: %v", err)
			return
		}
		c.Writer.Flush()
	case <-time.After(5 * time.Second):
	}
}

// GetChats handles GET /api/v1/copilot/chats
func (h *handler) GetChats(c *gin.Context) {
	workspaceID := workspaceIDFromContext(c)
	if workspaceID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "X-Workspace-Id header is required"})
		return
	}

	var req requests.GetChatsRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		req.SetDefaults()
	} else if req.Page == 0 || req.Limit == 0 {
		req.SetDefaults()
	}

	chats, total, err := h.copilotService.GetChats(c.Request.Context(), workspaceID, req.Page, req.Limit)
	if err != nil {
		h.logger.WithFields(context.Background(), logrus.Fields{
			"workspace_id": workspaceID,
			"error":        err,
		}).Error("Failed to get copilot chats")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get chats"})
		return
	}

	c.JSON(http.StatusOK, responses.GetChatsResponse{
		Data: responses.ToCopilotChatsResponse(chats),
		Pagination: responses.PaginationMeta{
			Page:  req.Page,
			Limit: req.Limit,
			Total: int(total),
		},
	})
}

// GetMessages handles GET /api/v1/copilot/chats/:chatId/messages
func (h *handler) GetMessages(c *gin.Context) {
	workspaceID := workspaceIDFromContext(c)
	if workspaceID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "X-Workspace-Id header is required"})
		return
	}

	chatID, ok := validateAndGetChatID(c)
	if !ok {
		return
	}

	if _, err := h.copilotService.ValidateChatAccess(c.Request.Context(), chatID, workspaceID); err != nil {
		if handleChatAccessError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get chat"})
		return
	}

	var req requests.GetMessagesRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		req.SetDefaults()
	} else if req.Page == 0 || req.Limit == 0 {
		req.SetDefaults()
	}

	messages, total, err := h.copilotService.GetMessages(c.Request.Context(), chatID, req.Page, req.Limit)
	if err != nil {
		h.logger.WithFields(context.Background(), logrus.Fields{
			"chat_id": chatID,
			"error":   err,
		}).Error("Failed to get messages")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get messages"})
		return
	}

	c.JSON(http.StatusOK, responses.GetMessagesResponse{
		Data: responses.ToCopilotMessagesResponse(messages),
		Pagination: responses.PaginationMeta{
			Page:  req.Page,
			Limit: req.Limit,
			Total: int(total),
		},
	})
}

// UpdateChat handles PATCH /api/v1/copilot/chats/:chatId
func (h *handler) UpdateChat(c *gin.Context) {
	workspaceID := workspaceIDFromContext(c)
	if workspaceID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "X-Workspace-Id header is required"})
		return
	}

	chatID, ok := validateAndGetChatID(c)
	if !ok {
		return
	}

	if _, err := h.copilotService.ValidateChatAccess(c.Request.Context(), chatID, workspaceID); err != nil {
		if handleChatAccessError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get chat"})
		return
	}

	var req requests.UpdateChatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	updatedChat, err := h.copilotService.UpdateChat(c.Request.Context(), chatID, map[string]interface{}{
		"title": req.Title,
	})
	if err != nil {
		h.logger.WithFields(context.Background(), logrus.Fields{
			"chat_id": chatID,
			"error":   err,
		}).Error("Failed to update chat")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update chat"})
		return
	}

	c.JSON(http.StatusOK, responses.ToCopilotChatResponse(updatedChat))
}

// DeleteChat handles DELETE /api/v1/copilot/chats/:chatId
func (h *handler) DeleteChat(c *gin.Context) {
	workspaceID := workspaceIDFromContext(c)
	if workspaceID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "X-Workspace-Id header is required"})
		return
	}

	chatID, ok := validateAndGetChatID(c)
	if !ok {
		return
	}

	if _, err := h.copilotService.ValidateChatAccess(c.Request.Context(), chatID, workspaceID); err != nil {
		if handleChatAccessError(c, err) {
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get chat"})
		return
	}

	if err := h.copilotService.DeleteChat(c.Request.Context(), chatID); err != nil {
		h.logger.WithFields(context.Background(), logrus.Fields{
			"chat_id": chatID,
			"error":   err,
		}).Error("Failed to delete chat")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete chat"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Chat deleted successfully"})
}

// GetSuggestions handles GET /api/v1/copilot/suggestions
func (h *handler) GetSuggestions(c *gin.Context) {
	pool := make([]SuggestionItem, len(suggestionPool))
	copy(pool, suggestionPool)
	rand.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
	const count = 6
	if len(pool) > count {
		pool = pool[:count]
	}
	c.JSON(http.StatusOK, gin.H{"data": pool})
}

// truncateCopilot returns the first n characters of s, or s itself if shorter.
func truncateCopilot(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

// agentErrMsg converts a gRPC error into a user-friendly message.
// The raw gRPC error string is never exposed to the frontend.
func agentErrMsg(err error) string {
	if st, ok := status.FromError(err); ok {
		switch st.Code() {
		case codes.Unavailable:
			return "Connection to the assistant was reset. Please try again."
		case codes.DeadlineExceeded:
			return "The assistant took too long to respond. Please try again."
		case codes.Canceled:
			return "The request was cancelled."
		case codes.ResourceExhausted:
			return "The assistant is busy. Please wait a moment and try again."
		case codes.Unauthenticated:
			return "Authentication failed. Please refresh and try again."
		case codes.PermissionDenied:
			return "You don't have permission to perform this action."
		case codes.NotFound:
			return "The assistant service could not be found. Please contact support."
		case codes.Internal:
			return "The assistant encountered an internal error. Please try again."
		}
	}
	return "Something went wrong with the assistant. Please try again."
}

// isRetryableGRPCErr returns true for transient errors the client can safely retry.
func isRetryableGRPCErr(err error) bool {
	if st, ok := status.FromError(err); ok {
		switch st.Code() {
		case codes.Unavailable, codes.DeadlineExceeded, codes.ResourceExhausted:
			return true
		}
	}
	return false
}
