package models

import "context"

// ActorType says who made a change.
type ActorType string

// Actor types. History is written for user, agent and webhook; the others are reserved.
const (
	ActorUser      ActorType = "user"
	ActorAgent     ActorType = "agent"
	ActorWorkflow  ActorType = "workflow"
	ActorWebhook   ActorType = "webhook"
	ActorScheduler ActorType = "scheduler"
	ActorSystem    ActorType = "system"
)

// Actor identifies who made a change: a user, an agent grant, a webhook config and so on.
type Actor struct {
	Type  ActorType `json:"type"`
	ID    string    `json:"id"`
	Label string    `json:"label,omitempty"`
}

type actorContextKey struct{}

// WithActor returns a context that carries the actor of the writes made with it.
func WithActor(ctx context.Context, a Actor) context.Context {
	return context.WithValue(ctx, actorContextKey{}, a)
}

// ActorFromContext returns the actor set by WithActor.
func ActorFromContext(ctx context.Context) (Actor, bool) {
	a, ok := ctx.Value(actorContextKey{}).(Actor)
	return a, ok && a.Type != ""
}
