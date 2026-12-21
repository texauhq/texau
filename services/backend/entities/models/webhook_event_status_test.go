package models

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestWebhookEventStatus_CanTransitionTo(t *testing.T) {
	tests := []struct {
		from WebhookEventStatus
		to   WebhookEventStatus
		want bool
	}{
		{WebhookEventStatusPending, WebhookEventStatusProcessing, true},
		{WebhookEventStatusPending, WebhookEventStatusFailed, true},
		{WebhookEventStatusProcessing, WebhookEventStatusSuccess, true},
		{WebhookEventStatusProcessing, WebhookEventStatusFailed, true},
		{WebhookEventStatusFailed, WebhookEventStatusRetrying, true},
		{WebhookEventStatusRetrying, WebhookEventStatusProcessing, true},
		{WebhookEventStatusProcessing, WebhookEventStatusRetrying, true},
		{WebhookEventStatusRetrying, WebhookEventStatusSuccess, true},
		{WebhookEventStatusRetrying, WebhookEventStatusFailed, true},
		{WebhookEventStatusFailed, WebhookEventStatusProcessing, true},

		{WebhookEventStatusPending, WebhookEventStatusSuccess, false},
		{WebhookEventStatusPending, WebhookEventStatusRetrying, false},
		{WebhookEventStatusProcessing, WebhookEventStatusPending, false},
		{WebhookEventStatusSuccess, WebhookEventStatusProcessing, false},
		{WebhookEventStatusSuccess, WebhookEventStatusFailed, false},
		{WebhookEventStatusFailed, WebhookEventStatusSuccess, false},
	}

	for _, tt := range tests {
		t.Run(string(tt.from)+"->"+string(tt.to), func(t *testing.T) {
			assert.Equal(t, tt.want, tt.from.CanTransitionTo(tt.to))
		})
	}
}
