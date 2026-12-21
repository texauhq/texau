package services

import (
	"strings"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

func IsCopilotDemoTurn(chat *models.CopilotChat, message string, start bool) bool {
	if chat == nil || strings.TrimSpace(message) != "" {
		return false
	}
	var earliest *models.CopilotMessage
	for i := range chat.Messages {
		msg := &chat.Messages[i]
		if msg.Role != models.CopilotMessageRoleUser {
			continue
		}
		if earliest == nil || msg.CreatedAt.Before(earliest.CreatedAt) {
			earliest = msg
		}
	}
	if earliest != nil {
		return strings.TrimSpace(earliest.Content) == ""
	}
	return start
}
