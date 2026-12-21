// Package notifications implements an AuditLog-backed in-app notification feed.
//
// The system is registry-driven: each supported event type provides a Descriptor
// describing (a) how to render a notification for it and (b) which users should
// receive it. To add a new notification type, define its descriptor under
// notifications/types/ and include it in the central registration path invoked
// by types.RegisterAll(r) (including updating notifications/types/types.go as
// needed). No handler, service, SQL, or router changes are required.
package notifications

import (
	"sync"
	"text/template"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// RecipientResolver computes the set of user IDs that should receive a notification
// for a given AuditLog row. Implementations may read from the repo for additional
// context (e.g. resolving all workspace members for a broadcast event).
type RecipientResolver func(log *models.AuditLog, resolver RecipientLookup) []string

// RecipientLookup is the subset of the repository surface exposed to RecipientResolver
// functions so they can expand groups (e.g. workspace members) without depending on
// the full RepositoryManager (which would create import cycles via the notifications
// package pulling data, which in turn references notifications).
type RecipientLookup interface {
	GetWorkspaceMemberUserIDs(workspaceID string) ([]string, error)
	GetOrganizationMemberUserIDs(organizationID string) ([]string, error)
}

// Descriptor registers a notification type. EventType matches AuditLog.EventType.
// TitleTpl and BodyTpl are Go text/template strings rendered with AuditLog.Details
// (as map[string]interface{}) plus a few well-known fields (WorkspaceName, etc.)
// injected by the dispatcher when resolvable.
type Descriptor struct {
	EventType         string
	TitleTpl          string
	BodyTpl           string
	Category          string
	ResolveRecipients RecipientResolver

	// compiled templates; populated by Register so each dispatch doesn't re-parse.
	title *template.Template
	body  *template.Template
}

// Registry is a thread-safe map from eventType to Descriptor. A single global
// Registry is provided via NewRegistry (wired through FX); tests can construct
// isolated registries when needed.
type Registry struct {
	mu      sync.RWMutex
	entries map[string]Descriptor
}

// NewRegistry returns an empty Registry.
func NewRegistry() *Registry {
	return &Registry{entries: make(map[string]Descriptor)}
}

// Register adds a Descriptor to the registry, compiling its templates. Subsequent
// calls for the same EventType overwrite the prior entry — this keeps init-order
// issues silent rather than panicking in production.
func (r *Registry) Register(d Descriptor) error {
	t, err := template.New(d.EventType + ":title").Parse(d.TitleTpl)
	if err != nil {
		return err
	}
	b, err := template.New(d.EventType + ":body").Parse(d.BodyTpl)
	if err != nil {
		return err
	}
	d.title = t
	d.body = b

	r.mu.Lock()
	r.entries[d.EventType] = d
	r.mu.Unlock()
	return nil
}

// Get returns the Descriptor for an event type (and whether it was registered).
func (r *Registry) Get(eventType string) (Descriptor, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	d, ok := r.entries[eventType]
	return d, ok
}

// All returns a snapshot of every registered Descriptor. The returned slice is
// safe for callers to hold — it is a copy of the internal map's values.
func (r *Registry) All() []Descriptor {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Descriptor, 0, len(r.entries))
	for _, d := range r.entries {
		out = append(out, d)
	}
	return out
}

// EventTypes returns the set of registered event types. Used by the repository
// layer to filter AuditLog rows down to rows that are actually surfaced as
// notifications.
func (r *Registry) EventTypes() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]string, 0, len(r.entries))
	for k := range r.entries {
		out = append(out, k)
	}
	return out
}
