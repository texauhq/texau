package types

import (
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/notifications"
)

func registerWorkspaceMemberJoined(r *notifications.Registry) {
	if err := r.Register(notifications.Descriptor{
		EventType: models.EventTypeWorkspaceMemberJoined,
		TitleTpl:  `{{if .MemberName}}{{.MemberName}}{{else}}Someone{{end}} joined {{if .WorkspaceName}}{{.WorkspaceName}}{{else}}your workspace{{end}}`,
		BodyTpl:   `They joined as a Viewer through your company email domain.`,
		Category:  "workspace",
		ResolveRecipients: func(log *models.AuditLog, _ notifications.RecipientLookup) []string {
			if log.AffectedUserID == nil || *log.AffectedUserID == "" {
				return nil
			}
			return []string{*log.AffectedUserID}
		},
	}); err != nil {
		panic("notification type workspace_member_joined: " + err.Error())
	}
}
