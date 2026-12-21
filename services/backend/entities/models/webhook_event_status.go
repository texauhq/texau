package models

// webhookEventTransitions lists the allowed WebhookEvent status transitions.
var webhookEventTransitions = map[WebhookEventStatus][]WebhookEventStatus{
	WebhookEventStatusPending:    {WebhookEventStatusProcessing, WebhookEventStatusFailed},
	WebhookEventStatusProcessing: {WebhookEventStatusSuccess, WebhookEventStatusFailed, WebhookEventStatusRetrying},
	// FAILED -> PROCESSING is a manual replay
	WebhookEventStatusFailed: {WebhookEventStatusRetrying, WebhookEventStatusProcessing},
	// RETRYING events are redelivered by the consumer: they succeed, fail again or run out of attempts
	WebhookEventStatusRetrying: {WebhookEventStatusProcessing, WebhookEventStatusSuccess, WebhookEventStatusFailed, WebhookEventStatusRetrying},
}

// CanTransitionTo reports whether a webhook event may move from s to the given status.
func (s WebhookEventStatus) CanTransitionTo(to WebhookEventStatus) bool {
	for _, allowed := range webhookEventTransitions[s] {
		if allowed == to {
			return true
		}
	}
	return false
}
