package services

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/sirupsen/logrus"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/openai"
	agentpb "github.com/texauhq/texau-v3-workflows/pkg/proto/agent"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/gateway"
	gatewayinterfaces "github.com/texauhq/texau-v3-workflows/services/backend/gateway/interfaces"
)

// AgentQueryClient abstracts the gRPC agent client to avoid a circular dependency.
// Implemented by *grpc.AgentGRPCClient.
type AgentQueryClient interface {
	ProcessQuery(ctx context.Context, req *agentpb.QueryRequest) (agentpb.AgentService_ProcessQueryClient, error)
}

// ChatAccessError represents an error when accessing a chat
type ChatAccessError struct {
	Type    string // "not_found", "forbidden", "internal"
	Message string
}

func (e *ChatAccessError) Error() string {
	return e.Message
}

// CopilotService defines business logic operations for copilot chat
type CopilotService interface {
	CreateChat(ctx context.Context, userID, workspaceID, orgID, title string) (*models.CopilotChat, error)
	GetChatByID(ctx context.Context, chatID string) (*models.CopilotChat, error)
	GetChats(ctx context.Context, workspaceID string, page, limit int) ([]models.CopilotChat, int, error)
	GetMessages(ctx context.Context, chatID string, page, limit int) ([]models.CopilotMessage, int, error)
	UpdateChat(ctx context.Context, chatID string, updates map[string]interface{}) (*models.CopilotChat, error)
	DeleteChat(ctx context.Context, chatID string) error
	SaveUserMessage(ctx context.Context, chatID, message, messageType, formType string, formResponse map[string]string) error
	SaveAgentMessage(ctx context.Context, chatID string, resp *agentpb.QueryResponse)
	// SaveStateSnapshot persists the encrypted state blob on the most recent AI message.
	// Empty snapshot clears the field (pipeline finalized).
	SaveStateSnapshot(ctx context.Context, chatID string, snapshot string) error
	GenerateChatTitle(ctx context.Context, chatID, userMessage string, titleCh chan<- string)
	ProcessQuery(ctx context.Context, req *agentpb.QueryRequest) (agentpb.AgentService_ProcessQueryClient, error)
	MapResponseTypeToEvent(responseType string) string
	// ValidateChatAccess validates if the chat exists and belongs to the workspace
	ValidateChatAccess(ctx context.Context, chatID, workspaceID string) (*models.CopilotChat, error)
}

type copilotService struct {
	repo         data.RepositoryManager
	logger       *clients.Logger
	agentClient  AgentQueryClient
	openaiClient *openai.Client
	redisClient  clients.RedisClient
	quotaService gatewayinterfaces.QuotaService
	rabbitMQ     *clients.RabbitMQClient
}

// NewCopilotService creates a new CopilotService instance
func NewCopilotService(
	repo data.RepositoryManager,
	logger *clients.Logger,
	agentClient AgentQueryClient,
	openaiClient *openai.Client,
	redisClient clients.RedisClient,
	gw *gateway.Gateway,
	rabbitMQ *clients.RabbitMQClient,
) CopilotService {
	var quotaService gatewayinterfaces.QuotaService
	if gw != nil {
		quotaService = gw.QuotaService
	}
	return &copilotService{
		repo:         repo,
		logger:       logger,
		agentClient:  agentClient,
		openaiClient: openaiClient,
		redisClient:  redisClient,
		quotaService: quotaService,
		rabbitMQ:     rabbitMQ,
	}
}

func (s *copilotService) CreateChat(ctx context.Context, userID, workspaceID, orgID, title string) (*models.CopilotChat, error) {
	if title == "" {
		title = "New Chat"
	}
	chat := &models.CopilotChat{
		Title:          title,
		UserID:         userID,
		WorkspaceID:    workspaceID,
		OrganizationID: orgID,
	}
	if err := s.repo.CreateCopilotChat(ctx, chat); err != nil {
		s.logger.WithFields(ctx, logrus.Fields{
			"workspace_id": workspaceID,
			"user_id":      userID,
			"error":        err,
		}).Error("Failed to create copilot chat")
		return nil, fmt.Errorf("failed to create chat: %w", err)
	}
	return chat, nil
}

func (s *copilotService) GetChatByID(ctx context.Context, chatID string) (*models.CopilotChat, error) {
	return s.repo.GetCopilotChatByID(ctx, chatID)
}

func (s *copilotService) GetChats(ctx context.Context, workspaceID string, page, limit int) ([]models.CopilotChat, int, error) {
	return s.repo.GetCopilotChatsByWorkspaceID(ctx, workspaceID, page, limit)
}

func (s *copilotService) GetMessages(ctx context.Context, chatID string, page, limit int) ([]models.CopilotMessage, int, error) {
	return s.repo.GetCopilotMessagesByChatID(ctx, chatID, page, limit)
}

func (s *copilotService) UpdateChat(ctx context.Context, chatID string, updates map[string]interface{}) (*models.CopilotChat, error) {
	if err := s.repo.UpdateCopilotChat(ctx, chatID, updates); err != nil {
		return nil, fmt.Errorf("failed to update chat: %w", err)
	}
	return s.repo.GetCopilotChatByID(ctx, chatID)
}

func (s *copilotService) DeleteChat(ctx context.Context, chatID string) error {
	return s.repo.DeleteCopilotChat(ctx, chatID)
}

func (s *copilotService) SaveUserMessage(ctx context.Context, chatID, message, messageType, formType string, formResponse map[string]string) error {
	msgType := models.CopilotMessageTypeText
	switch {
	case formType == "incoming_webhook_config":
		msgType = models.CopilotMessageTypeFormResponse
	case formType == "outgoing_webhook_config":
		msgType = models.CopilotMessageTypeFormResponse
	case messageType == "answer":
		msgType = models.CopilotMessageTypeAnswer
	}

	// Serialize form_response as JSON metadata so session_router can reconstruct it
	metadata := ""
	if formType != "" && len(formResponse) > 0 {
		if b, err := json.Marshal(map[string]interface{}{
			"form_type":     formType,
			"form_response": formResponse,
		}); err == nil {
			metadata = string(b)
		}
	}

	msg := &models.CopilotMessage{
		ChatID:      chatID,
		Role:        models.CopilotMessageRoleUser,
		MessageType: msgType,
		Content:     message,
		Metadata:    metadata,
	}
	return s.repo.CreateCopilotMessage(ctx, msg)
}

// SaveAgentMessage persists a single gRPC stream response to the database.
// Status messages (transient UX progress) and empty sentinel messages are skipped.
func (s *copilotService) SaveAgentMessage(ctx context.Context, chatID string, resp *agentpb.QueryResponse) {
	if resp.ResponseType == "status" {
		return
	}
	if resp.Token == "" && resp.Payload == "" {
		return
	}

	// For structured payloads the Payload field holds the JSON that Python reads
	// back on the next turn. Always store Payload as Content for these types so
	// DB restoration works regardless of whether Token also carries a summary.
	// inline_result and table carry enrichment output that must be persisted.
	// For plain text messages, fall back to Token → Payload as before.
	content := resp.Token
	structuredTypes := map[string]bool{
		"plan_proposal":        true,
		"inline_plan_proposal": true,
		"node_structure":       true,
		"question":             true,
		"inline_result":        true,
		"table":                true,
		"feature_blocked":      true,
		"recommendation_set":   true,
	}
	if resp.Payload != "" && structuredTypes[resp.ResponseType] {
		content = resp.Payload
	} else if content == "" {
		content = resp.Payload
	}

	msg := &models.CopilotMessage{
		ChatID:      chatID,
		Role:        models.CopilotMessageRoleAI,
		MessageType: models.CopilotMessageType(resp.ResponseType),
		Content:     content,
		NodeName:    resp.NodeName,
		IsError:     resp.IsError,
		IsFinal:     resp.IsFinal,
		Metadata:    resp.Payload,
	}
	if err := s.repo.CreateCopilotMessage(ctx, msg); err != nil {
		s.logger.WithFields(ctx, logrus.Fields{
			"chat_id":       chatID,
			"response_type": resp.ResponseType,
			"node_name":     resp.NodeName,
			"error":         err,
		}).Error("Failed to save agent message")
		return
	}
}

// SaveStateSnapshot persists the encrypted state blob sent by Python on the most recent AI
// CopilotMessage row for this chat. Empty snapshot clears the field (pipeline finalized).
// Fails silently — never blocks the response stream.
func (s *copilotService) SaveStateSnapshot(ctx context.Context, chatID string, snapshot string) error {
	if err := s.repo.SaveStateSnapshot(ctx, chatID, snapshot); err != nil {
		s.logger.WithFields(ctx, logrus.Fields{
			"chat_id": chatID,
			"error":   err,
		}).Warn("Failed to save state snapshot")
		return err
	}
	return nil
}

// GenerateChatTitle generates a concise chat title via OpenAI, updates the chat, and sends
// the title on titleCh so the caller can forward it over the active SSE stream.
func (s *copilotService) GenerateChatTitle(ctx context.Context, chatID, userMessage string, titleCh chan<- string) {
	if s.openaiClient == nil {
		s.logger.Warnf(ctx, "OpenAI client not configured, skipping chat title generation")
		return
	}

	prompt := fmt.Sprintf(`Generate a concise, descriptive title (3-6 words) for a chat conversation based on this user message.
The title should capture the main topic or intent. Do not use quotes or punctuation at the end.
Only respond with the title, nothing else.

User message: %s`, userMessage)

	req := openai.ChatCompletionRequest{
		Messages: []openai.ChatMessage{
			{Role: "system", Content: "You are a helpful assistant that generates concise chat titles."},
			{Role: "user", Content: prompt},
		},
		Temperature: 0.7,
		MaxTokens:   30,
	}

	resp, err := s.openaiClient.CreateChatCompletion(ctx, req)
	if err != nil {
		s.logger.WithFields(ctx, logrus.Fields{
			"chat_id": chatID,
			"error":   err,
		}).Error("Failed to generate chat title with OpenAI")
		return
	}

	if len(resp.Choices) == 0 || resp.Choices[0].Message.Content == "" {
		s.logger.WithFields(ctx, logrus.Fields{
			"chat_id": chatID,
		}).Warn("OpenAI returned empty response for chat title")
		return
	}

	title := strings.TrimSpace(resp.Choices[0].Message.Content)
	title = strings.Trim(title, "\"'")
	if len(title) > 100 {
		title = title[:97] + "..."
	}

	if err := s.repo.UpdateCopilotChat(ctx, chatID, map[string]interface{}{"title": title}); err != nil {
		s.logger.WithFields(ctx, logrus.Fields{
			"chat_id": chatID,
			"title":   title,
			"error":   err,
		}).Error("Failed to update chat title")
		return
	}

	s.logger.WithFields(ctx, logrus.Fields{
		"chat_id": chatID,
		"title":   title,
	}).Info("Chat title generated and updated")

	if titleCh != nil {
		titleCh <- title
	}
}

// ProcessQuery starts the gRPC streaming query to the agent service.
func (s *copilotService) ProcessQuery(ctx context.Context, req *agentpb.QueryRequest) (agentpb.AgentService_ProcessQueryClient, error) {
	if s.agentClient == nil {
		return nil, fmt.Errorf("agent not configured")
	}
	return s.agentClient.ProcessQuery(ctx, req)
}

// MapResponseTypeToEvent maps agent response_type values to SSE event names.
func (s *copilotService) MapResponseTypeToEvent(responseType string) string {
	switch responseType {
	case "text":
		return "text"
	case "status":
		return "status"
	case "node_structure":
		return "node_structure"
	case "preview":
		return "preview"
	case "validation_error":
		return "validation_error"
	case "question":
		return "question"
	case "incoming_webhook_config":
		return "incoming_webhook_config"
	case "outgoing_webhook_config":
		return "outgoing_webhook_config"
	case "plan_proposal":
		return "plan_proposal"
	case "inline_plan_proposal":
		return "inline_plan_proposal"
	case "inline_result":
		return "inline_result"
	case "table":
		return "table"
	case "feature_blocked":
		return "feature_blocked"
	case "recommendation_set":
		return "recommendation_set"
	case "final":
		return "done"
	default:
		return "message"
	}
}

// ValidateChatAccess validates if the chat exists and belongs to the workspace.
// Returns the chat if access is granted, or an error with the appropriate type.
func (s *copilotService) ValidateChatAccess(ctx context.Context, chatID, workspaceID string) (*models.CopilotChat, error) {
	chat, err := s.repo.GetCopilotChatByID(ctx, chatID)
	if err != nil {
		s.logger.WithFields(ctx, logrus.Fields{
			"chat_id": chatID,
			"error":   err,
		}).Error("Failed to get chat from database")
		return nil, &ChatAccessError{Type: "internal", Message: "failed to get chat"}
	}
	if chat == nil {
		return nil, &ChatAccessError{Type: "not_found", Message: "chat not found"}
	}
	if chat.WorkspaceID != workspaceID {
		return nil, &ChatAccessError{Type: "forbidden", Message: "access denied"}
	}
	return chat, nil
}
