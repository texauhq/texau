package responses

import (
	"strings"
	"testing"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

func TestToAdminCopilotMessagesResponse_TruncatesByRunes(t *testing.T) {
	content := strings.Repeat("你", 121)
	messages := []models.CopilotMessage{
		{Content: content},
	}

	resp := ToAdminCopilotMessagesResponse(messages)
	if len(resp) != 1 {
		t.Fatalf("expected 1 response row, got %d", len(resp))
	}

	previewRunes := []rune(resp[0].ContentPreview)
	if len(previewRunes) != 120 {
		t.Fatalf("expected preview length 120 runes, got %d", len(previewRunes))
	}
	if !strings.HasPrefix(content, resp[0].ContentPreview) {
		t.Fatal("expected preview to be a valid prefix of content")
	}
}
