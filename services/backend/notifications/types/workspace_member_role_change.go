package types

import (
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/notifications"
)

func registerWorkspaceMemberRoleChange(r *notifications.Registry) {
	if err := r.Register(notifications.Descriptor{
		EventType: models.EventTypeWorkspaceMemberRoleChange,
		TitleTpl:  `Your role in {{if .WorkspaceName}}{{.WorkspaceName}}{{else}}a workspace{{end}} was changed`,
		BodyTpl:   `Your role{{if .WorkspaceName}} in {{.WorkspaceName}}{{end}} was changed{{if .NewRole}} to {{.NewRole}}{{end}}.`,
		Category:  "workspace",
		ResolveRecipients: func(log *models.AuditLog, _ notifications.RecipientLookup) []string {
			if log.AffectedUserID == nil || *log.AffectedUserID == "" {
				return nil
			}
			return []string{*log.AffectedUserID}
		},
	}); err != nil {
		panic("notification type workspace_member_role_change: " + err.Error())
	}
}
