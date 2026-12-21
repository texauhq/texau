package events

// Incoming webhook event constants. The ingest endpoint publishes to ExchangeTexauEvents
// with routing key "webhook.event.<direction>"; WebhookEventConsumer processes them.
const (
	RoutingWebhookEventPrefix  = "webhook.event."
	RoutingWebhookEventPattern = "webhook.event.*"
	QueueWebhookEvents         = "webhook_events"
	QueueWebhookEventsDLQ      = "webhook_events.dlq"
)

// WebhookEventPayload is the message published for every accepted incoming webhook request.
type WebhookEventPayload struct {
	EventID        string                 `json:"event_id"`
	ConfigID       string                 `json:"config_id"`
	TableID        string                 `json:"table_id"`
	ColumnID       string                 `json:"column_id"`
	Payload        map[string]interface{} `json:"payload"`
	EventType      map[string]interface{} `json:"event_type"`
	UserID         string                 `json:"user_id"`
	OrganizationID string                 `json:"organization_id"`
	// WorkspaceID is the fairness key for the consumer's per-workspace concurrency cap
	WorkspaceID string `json:"workspace_id,omitempty"`
	// IdempotencyKey is the claimed Redis key, released if processing fails so the sender can retry
	IdempotencyKey string `json:"idempotency_key,omitempty"`
	// WillRetry is set by the consumer (never serialized) when a failure of this delivery will be
	// redelivered, so the event stays RETRYING instead of FAILED
	WillRetry bool `json:"-"`
}
