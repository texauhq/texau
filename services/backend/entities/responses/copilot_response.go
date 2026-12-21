package responses

import (
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

const adminCopilotContentPreviewMaxRunes = 120

// CopilotChatResponse represents a single chat in the response
type CopilotChatResponse struct {
	ID           string                `json:"id"`
	Title        string                `json:"title"`
	WorkspaceID  string                `json:"workspace_id"`
	CreatedAt    time.Time             `json:"created_at"`
	UpdatedAt    time.Time             `json:"updated_at,omitempty"`
	CopilotQuota *CopilotQuotaResponse `json:"copilot_quota,omitempty"`
}

// GetChatsResponse represents the response for getting chats
type GetChatsResponse struct {
	Data       []CopilotChatResponse `json:"data"`
	Pagination PaginationMeta        `json:"pagination"`
}

// CopilotMessageResponse represents a single message in the response
type CopilotMessageResponse struct {
	ID          string    `json:"id"`
	ChatID      string    `json:"chat_id"`
	Role        string    `json:"role"`
	MessageType string    `json:"message_type"`
	Content     string    `json:"content"`
	NodeName    string    `json:"node_name,omitempty"`
	IsError     bool      `json:"is_error,omitempty"`
	IsFinal     bool      `json:"is_final,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

// AdminCopilotMessageResponse represents a copilot message row for admin listing.
type AdminCopilotMessageResponse struct {
	ID             string     `json:"id"`
	ChatID         string     `json:"chat_id"`
	Role           string     `json:"role"`
	MessageType    string     `json:"message_type"`
	Content        string     `json:"content"`
	ContentPreview string     `json:"content_preview"`
	Metadata       string     `json:"metadata,omitempty"`
	HasMetadata    bool       `json:"has_metadata"`
	NodeName       string     `json:"node_name,omitempty"`
	IsError        bool       `json:"is_error"`
	IsFinal        bool       `json:"is_final"`
	CreatedAt      time.Time  `json:"created_at"`
	DeletedAt      *time.Time `json:"deleted_at,omitempty"`
}

// AdminGetCopilotMessagesResponse represents response for admin copilot message listing.
type AdminGetCopilotMessagesResponse struct {
	Data       []AdminCopilotMessageResponse `json:"data"`
	Pagination PaginationMeta                `json:"pagination"`
}

// AdminCopilotChatResponse represents a chat row for admin chat listing.
type AdminCopilotChatResponse struct {
	ID             string     `json:"id"`
	Title          string     `json:"title"`
	UserID         string     `json:"user_id"`
	WorkspaceID    string     `json:"workspace_id"`
	OrganizationID string     `json:"organization_id"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at,omitempty"`
	DeletedAt      *time.Time `json:"deleted_at,omitempty"`
}

// AdminGetCopilotChatsResponse represents response for admin copilot chat listing.
type AdminGetCopilotChatsResponse struct {
	Data       []AdminCopilotChatResponse `json:"data"`
	Pagination PaginationMeta             `json:"pagination"`
}

// GetMessagesResponse represents the response for getting messages
type GetMessagesResponse struct {
	Data         []CopilotMessageResponse `json:"data"`
	Pagination   PaginationMeta           `json:"pagination"`
	CopilotQuota *CopilotQuotaResponse    `json:"copilot_quota,omitempty"`
}

// CopilotQuotaResponse represents the current included Copilot message quota.
type CopilotQuotaResponse struct {
	Available int    `json:"available"`
	Used      int    `json:"used"`
	Limit     int    `json:"limit"`
	TTL       int    `json:"ttl"`
	Mode      string `json:"mode"`
	PlanKey   string `json:"plan_key"`
	Exhausted bool   `json:"exhausted"`
}

// ToCopilotChatResponse converts a models.CopilotChat to CopilotChatResponse
func ToCopilotChatResponse(chat *models.CopilotChat) *CopilotChatResponse {
	if chat == nil {
		return nil
	}
	return &CopilotChatResponse{
		ID:          chat.ID,
		Title:       chat.Title,
		WorkspaceID: chat.WorkspaceID,
		CreatedAt:   chat.CreatedAt,
		UpdatedAt:   chat.UpdatedAt,
	}
}

// ToCopilotChatsResponse converts []models.CopilotChat to []CopilotChatResponse
func ToCopilotChatsResponse(chats []models.CopilotChat) []CopilotChatResponse {
	result := make([]CopilotChatResponse, len(chats))
	for i, chat := range chats {
		result[i] = CopilotChatResponse{
			ID:          chat.ID,
			Title:       chat.Title,
			WorkspaceID: chat.WorkspaceID,
			CreatedAt:   chat.CreatedAt,
			UpdatedAt:   chat.UpdatedAt,
		}
	}
	return result
}

// ToCopilotMessageResponse converts a models.CopilotMessage to CopilotMessageResponse
func ToCopilotMessageResponse(msg *models.CopilotMessage) *CopilotMessageResponse {
	if msg == nil {
		return nil
	}
	return &CopilotMessageResponse{
		ID:          msg.ID,
		ChatID:      msg.ChatID,
		Role:        string(msg.Role),
		MessageType: string(msg.MessageType),
		Content:     msg.Content,
		NodeName:    msg.NodeName,
		IsError:     msg.IsError,
		IsFinal:     msg.IsFinal,
		CreatedAt:   msg.CreatedAt,
	}
}

// ToCopilotMessagesResponse converts []models.CopilotMessage to []CopilotMessageResponse
func ToCopilotMessagesResponse(messages []models.CopilotMessage) []CopilotMessageResponse {
	result := make([]CopilotMessageResponse, len(messages))
	for i, msg := range messages {
		result[i] = CopilotMessageResponse{
			ID:          msg.ID,
			ChatID:      msg.ChatID,
			Role:        string(msg.Role),
			MessageType: string(msg.MessageType),
			Content:     msg.Content,
			NodeName:    msg.NodeName,
			IsError:     msg.IsError,
			IsFinal:     msg.IsFinal,
			CreatedAt:   msg.CreatedAt,
		}
	}
	return result
}

// ToAdminCopilotMessagesResponse converts []models.CopilotMessage to []AdminCopilotMessageResponse.
func ToAdminCopilotMessagesResponse(messages []models.CopilotMessage) []AdminCopilotMessageResponse {
	result := make([]AdminCopilotMessageResponse, len(messages))
	for i, msg := range messages {
		preview := truncateRunes(msg.Content, adminCopilotContentPreviewMaxRunes)
		result[i] = AdminCopilotMessageResponse{
			ID:             msg.ID,
			ChatID:         msg.ChatID,
			Role:           string(msg.Role),
			MessageType:    string(msg.MessageType),
			Content:        msg.Content,
			ContentPreview: preview,
			Metadata:       msg.Metadata,
			HasMetadata:    msg.Metadata != "",
			NodeName:       msg.NodeName,
			IsError:        msg.IsError,
			IsFinal:        msg.IsFinal,
			CreatedAt:      msg.CreatedAt,
			DeletedAt:      msg.DeletedAt,
		}
	}
	return result
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes])
}

// ToAdminCopilotChatsResponse converts []models.CopilotChat to []AdminCopilotChatResponse.
func ToAdminCopilotChatsResponse(chats []models.CopilotChat) []AdminCopilotChatResponse {
	result := make([]AdminCopilotChatResponse, len(chats))
	for i, chat := range chats {
		result[i] = AdminCopilotChatResponse{
			ID:             chat.ID,
			Title:          chat.Title,
			UserID:         chat.UserID,
			WorkspaceID:    chat.WorkspaceID,
			OrganizationID: chat.OrganizationID,
			CreatedAt:      chat.CreatedAt,
			UpdatedAt:      chat.UpdatedAt,
			DeletedAt:      chat.DeletedAt,
		}
	}
	return result
}
