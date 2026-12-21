// Package types registers all supported notification event type descriptors.
//
// Call RegisterAll(r) once during application startup (via fx.Invoke in main.go).
// Adding a new notification type: create a new .go file in this package that
// defines a register<Type>(r) function, then add a call to it inside RegisterAll.
// No other code changes are required.
package types

import "github.com/texauhq/texau-v3-workflows/services/backend/notifications"

// RegisterAll registers every notification type descriptor with the given Registry.
// It is called from main.go via fx.Invoke so the registry is already populated
// before the HTTP server and dispatcher start handling events.
func RegisterAll(r *notifications.Registry) {
	registerWorkspaceMemberInvited(r)
	registerWorkspaceMemberJoined(r)
	registerTableRan(r)
	registerWorkspaceMemberRoleChange(r)
	registerScheduledJobFailed(r)
}
