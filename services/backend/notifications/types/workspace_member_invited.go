package types

import (
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/notifications"
)

func registerWorkspaceMemberInvited(r *notifications.Registry) {
	if err := r.Register(notifications.Descriptor{
		EventType: models.EventTypeWorkspaceMemberInvited,
		TitleTpl:  `You've been invited to {{if .WorkspaceName}}{{.WorkspaceName}}{{else}}a workspace{{end}}`,
		BodyTpl:   `{{if .InvitedByName}}{{.InvitedByName}} invited you{{else}}You were invited{{end}} to join {{if .WorkspaceName}}{{.WorkspaceName}}{{else}}a workspace{{end}}.`,
		Category:  "workspace",
		ResolveRecipients: func(log *models.AuditLog, _ notifications.RecipientLookup) []string {
			if log.AffectedUserID == nil || *log.AffectedUserID == "" {
				return nil
			}
			return []string{*log.AffectedUserID}
		},
	}); err != nil {
		panic("notification type workspace_member_invited: " + err.Error())
	}
}
