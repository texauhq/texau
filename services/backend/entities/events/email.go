package events

// MessageEnvelope wraps all messages from Node.js services
type MessageEnvelope struct {
	ID        string            `json:"id"`        // UUID
	Type      string            `json:"type"`      // Message type: "send.email"
	Timestamp string            `json:"timestamp"` // ISO 8601 timestamp
	Payload   SendEmailPayload  `json:"payload"`   // The actual email data
	Headers   map[string]string `json:"headers,omitempty"`
}

// SendEmailPayload represents the email data structure from billing service
type SendEmailPayload struct {
	To      string    `json:"to"`             // Recipient email address
	Subject string    `json:"subject"`        // Email subject
	HTML    string    `json:"html"`           // HTML email body
	Text    string    `json:"text,omitempty"` // Optional plain text version
	Meta    EmailMeta `json:"meta"`           // Metadata for deduplication and scheduling
}

// EmailMeta contains metadata for email processing
type EmailMeta struct {
	IdempotencyKey string  `json:"idempotencyKey"`        // Unique key for deduplication
	ScheduledAt    *string `json:"scheduledAt,omitempty"` // Optional: ISO timestamp for scheduled sending
}
