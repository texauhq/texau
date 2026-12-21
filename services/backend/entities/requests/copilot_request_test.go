package requests

import "testing"

func TestAdminGetCopilotMessagesRequest_Validate(t *testing.T) {
	t.Run("valid request", func(t *testing.T) {
		req := &AdminGetCopilotMessagesRequest{
			Page:         1,
			Limit:        50,
			Sort:         "createdAt",
			Order:        "asc",
			Role:         "ai",
			MessageTypes: []string{"text", "plan_proposal"},
		}
		if got := req.Validate(); got != "" {
			t.Fatalf("expected no validation error, got %q", got)
		}
	})

	t.Run("invalid message type", func(t *testing.T) {
		req := &AdminGetCopilotMessagesRequest{
			Page:         1,
			Limit:        50,
			Sort:         "createdAt",
			Order:        "asc",
			MessageTypes: []string{"incoming_webhook_config"},
		}
		if got := req.Validate(); got == "" {
			t.Fatal("expected validation error for invalid message type")
		}
	})

	t.Run("invalid limit", func(t *testing.T) {
		req := &AdminGetCopilotMessagesRequest{
			Page:  1,
			Limit: 20,
			Sort:  "createdAt",
			Order: "asc",
		}
		if got := req.Validate(); got == "" {
			t.Fatal("expected validation error for invalid limit")
		}
	})

	t.Run("trims message types in place", func(t *testing.T) {
		req := &AdminGetCopilotMessagesRequest{
			Page:         1,
			Limit:        50,
			Sort:         "createdAt",
			Order:        "asc",
			MessageTypes: []string{" text ", "\tplan_proposal\t"},
		}
		if got := req.Validate(); got != "" {
			t.Fatalf("expected no validation error, got %q", got)
		}
		if req.MessageTypes[0] != "text" || req.MessageTypes[1] != "plan_proposal" {
			t.Fatalf("expected trimmed messageTypes, got %#v", req.MessageTypes)
		}
	})
}

func TestAdminGetCopilotChatsRequest_Validate(t *testing.T) {
	t.Run("valid request", func(t *testing.T) {
		req := &AdminGetCopilotChatsRequest{
			Page:           1,
			Limit:          50,
			Sort:           "createdAt",
			Order:          "desc",
			WorkspaceID:    "019dbfb2-7f05-779d-b4db-dfef6c4aa1a1",
			OrganizationID: "019dbfb2-7f05-779d-b4db-dfef6c4aa1a2",
			UserID:         "019dbfb2-7f05-779d-b4db-dfef6c4aa1a3",
		}
		if got := req.Validate(); got != "" {
			t.Fatalf("expected no validation error, got %q", got)
		}
	})

	t.Run("invalid limit", func(t *testing.T) {
		req := &AdminGetCopilotChatsRequest{
			Page:  1,
			Limit: 20,
			Sort:  "createdAt",
			Order: "desc",
		}
		if got := req.Validate(); got == "" {
			t.Fatal("expected validation error for invalid limit")
		}
	})

	t.Run("invalid sort", func(t *testing.T) {
		req := &AdminGetCopilotChatsRequest{
			Page:  1,
			Limit: 50,
			Sort:  "updatedAt",
			Order: "desc",
		}
		if got := req.Validate(); got == "" {
			t.Fatal("expected validation error for invalid sort")
		}
	})

	t.Run("invalid userId uuid", func(t *testing.T) {
		req := &AdminGetCopilotChatsRequest{
			Page:           1,
			Limit:          50,
			Sort:           "createdAt",
			Order:          "desc",
			WorkspaceID:    "019dbfb2-7f05-779d-b4db-dfef6c4aa1a1",
			OrganizationID: "019dbfb2-7f05-779d-b4db-dfef6c4aa1a2",
			UserID:         "not-a-uuid",
		}
		if got := req.Validate(); got == "" {
			t.Fatal("expected validation error for invalid userId")
		}
	})
}
