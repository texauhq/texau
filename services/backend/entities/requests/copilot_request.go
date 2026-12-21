package requests

import (
	"strings"

	"github.com/google/uuid"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// CopilotChatURI represents URI parameters for chat-related endpoints
type CopilotChatURI struct {
	ChatID string `uri:"chatId" binding:"required,uuid"`
}

// CreateChatRequest is the request body for POST /chats
type CreateChatRequest struct {
	Title string `json:"title"`
}

// QueryChatRequest is the request body for POST /chats/:chatId/query
type QueryChatRequest struct {
	Message      string            `json:"message"`       // empty allowed on the onboarding kickoff turn (start_demo_chat=true); agent's empty-query guard handles other cases
	MessageType  string            `json:"message_type"`  // "query" (default) or "answer"
	CsvContext   string            `json:"csv_context"`   // JSON string: {file_id, columns, sample_rows, column_recommendations}
	FormType     string            `json:"form_type"`     // "incoming_webhook_config" | "outgoing_webhook_config" | ""
	FormResponse map[string]string `json:"form_response"` // structured form fields key→value
	// Onboarding-demo passthrough. Only set on the kickoff turn; ignored otherwise.
	StartDemoChat bool `json:"start_demo_chat,omitempty"`
	// DemoChat is true on every turn of the onboarding-demo chat (card-pick,
	// form-submit, etc.), not just the kickoff. Forwarded to the agent so it keeps
	// the turn on the demo rails. StartDemoChat marks only the first turn.
	DemoChat          bool                   `json:"demo_chat,omitempty"`
	OnboardingAnswers *OnboardingChatAnswers `json:"onboarding_answers,omitempty"`
}

// OnboardingChatAnswers mirrors the agent proto OnboardingAnswers message.
// Values must match the canonical strings in the onboarding spec.
type OnboardingChatAnswers struct {
	Team        string `json:"team"`
	Role        string `json:"role"`
	TeamSize    string `json:"team_size"`
	PrimaryNeed string `json:"primary_need"`
	DataOnHand  string `json:"data_on_hand"`
}

// GetChatsRequest represents query parameters for GET /chats
type GetChatsRequest struct {
	Page  int `form:"page" binding:"min=1"`
	Limit int `form:"limit" binding:"min=1,max=100"`
}

// SetDefaults sets default values for pagination
func (r *GetChatsRequest) SetDefaults() {
	if r.Page == 0 {
		r.Page = 1
	}
	if r.Limit == 0 {
		r.Limit = 20
	}
}

// GetMessagesRequest represents query parameters for GET /chats/:chatId/messages
type GetMessagesRequest struct {
	Page  int `form:"page" binding:"min=1"`
	Limit int `form:"limit" binding:"min=1,max=100"`
}

// SetDefaults sets default values for pagination
func (r *GetMessagesRequest) SetDefaults() {
	if r.Page == 0 {
		r.Page = 1
	}
	if r.Limit == 0 {
		r.Limit = 50
	}
}

// AdminGetCopilotMessagesRequest represents query parameters for
// GET /api/v1/admin/copilot/chats/:chatId/messages
type AdminGetCopilotMessagesRequest struct {
	Page           int      `form:"page"`
	Limit          int      `form:"limit"`
	Sort           string   `form:"sort"`
	Order          string   `form:"order"`
	MessageTypes   []string `form:"messageTypes"`
	Role           string   `form:"role"`
	IsError        *bool    `form:"isError"`
	IsFinal        *bool    `form:"isFinal"`
	IncludeDeleted bool     `form:"includeDeleted"`
	Search         string   `form:"search"`
	MetadataSearch string   `form:"metadataSearch"`
}

// AdminGetCopilotChatsRequest represents query parameters for
// GET /api/v1/admin/copilot/chats
type AdminGetCopilotChatsRequest struct {
	Page           int    `form:"page"`
	Limit          int    `form:"limit"`
	Sort           string `form:"sort"`
	Order          string `form:"order"`
	Search         string `form:"search"`
	WorkspaceID    string `form:"workspaceId"`
	OrganizationID string `form:"organizationId"`
	UserID         string `form:"userId"`
	IncludeDeleted bool   `form:"includeDeleted"`
}

// SetDefaults applies defaults for admin chat list endpoint.
func (r *AdminGetCopilotChatsRequest) SetDefaults() {
	if r.Page == 0 {
		r.Page = 1
	}
	if r.Limit == 0 {
		r.Limit = 50
	}
	if r.Sort == "" {
		r.Sort = "createdAt"
	}
	if r.Order == "" {
		r.Order = "desc"
	}
}

// Validate validates admin copilot chat list query params.
func (r *AdminGetCopilotChatsRequest) Validate() string {
	if r.Page < 1 {
		return "page must be >= 1"
	}

	allowedLimit := map[int]bool{25: true, 50: true, 100: true}
	if !allowedLimit[r.Limit] {
		return "limit must be one of 25, 50, or 100"
	}
	if r.Sort != "createdAt" {
		return "sort must be createdAt"
	}
	if r.Order != "asc" && r.Order != "desc" {
		return "order must be asc or desc"
	}

	for _, id := range []string{r.WorkspaceID, r.OrganizationID, r.UserID} {
		if strings.TrimSpace(id) == "" {
			continue
		}
		if _, err := uuid.Parse(id); err != nil {
			return "workspaceId, organizationId, and userId must be valid UUIDs"
		}
	}

	return ""
}

// SetDefaults applies PRD defaults.
func (r *AdminGetCopilotMessagesRequest) SetDefaults() {
	if r.Page == 0 {
		r.Page = 1
	}
	if r.Limit == 0 {
		r.Limit = 50
	}
	if r.Sort == "" {
		r.Sort = "createdAt"
	}
	if r.Order == "" {
		r.Order = "asc"
	}
}

// Validate validates admin copilot message query params.
func (r *AdminGetCopilotMessagesRequest) Validate() string {
	if r.Page < 1 {
		return "page must be >= 1"
	}

	allowedLimit := map[int]bool{25: true, 50: true, 100: true}
	if !allowedLimit[r.Limit] {
		return "limit must be one of 25, 50, or 100"
	}

	if r.Sort != "createdAt" {
		return "sort must be createdAt"
	}
	if r.Order != "asc" && r.Order != "desc" {
		return "order must be asc or desc"
	}
	if r.Role != "" && r.Role != string(models.CopilotMessageRoleUser) && r.Role != string(models.CopilotMessageRoleAI) {
		return "role must be user or ai"
	}

	allowedTypes := map[string]bool{
		// NOTE: Intentionally scoped to PRD v1 "admin message filters" types only.
		// The CopilotMessageType model currently contains additional persisted enum values
		// (incoming_webhook_config, outgoing_webhook_config, form_response), but they are
		// deliberately excluded here to enforce the agreed 8-type filter surface.
		// If product decides admins should filter all stored categories, extend this map.
		string(models.CopilotMessageTypeText):            true,
		string(models.CopilotMessageTypeQuestion):        true,
		string(models.CopilotMessageTypeAnswer):          true,
		string(models.CopilotMessageTypeNodeStructure):   true,
		string(models.CopilotMessageTypePreview):         true,
		string(models.CopilotMessageTypeFinal):           true,
		string(models.CopilotMessageTypeValidationError): true,
		string(models.CopilotMessageTypePlanProposal):    true,
	}
	for i, mt := range r.MessageTypes {
		t := strings.TrimSpace(mt)
		if t == "" || !allowedTypes[t] {
			return "messageTypes contains invalid value"
		}
		r.MessageTypes[i] = t
	}

	return ""
}

// UpdateChatRequest is the request body for PATCH /chats/:chatId
type UpdateChatRequest struct {
	Title string `json:"title" binding:"required"`
}
