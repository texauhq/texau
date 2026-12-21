package events

// TTL Delete event constants
const (
	RoutingTTLDelete = "ttl.delete"
	QueueTTLDelete   = "ttl.delete.queue"
)

// TTLDeletePayload represents the payload for TTL deletion events
type TTLDeletePayload struct {
	// ModelName is the name of the model to delete (e.g., "TableInstance", "TableColumn", "TableRow", "Workspace", "TableTemplate", "Prompt")
	ModelName string `json:"modelName"`

	// ID is the UUID of the record to permanently delete
	ID string `json:"id"`

	// Cascade indicates whether to use cascade deletion.
	// When false (default), manual cascading is performed from child to parent entities.
	Cascade bool `json:"cascade,omitempty"`
}
