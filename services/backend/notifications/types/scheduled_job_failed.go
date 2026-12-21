package types

import (
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/notifications"
)

func registerScheduledJobFailed(r *notifications.Registry) {
	if err := r.Register(notifications.Descriptor{
		EventType: models.EventTypeScheduledJobFailed,
		TitleTpl:  `Scheduled run for '{{if .TableName}}{{.TableName}}{{else}}Unnamed{{end}}' failed`,
		BodyTpl: `Your scheduled job{{if .TableName}} for '{{.TableName}}'{{end}} failed: ` +
			`{{if .ErrorMessage}}{{.ErrorMessage}}{{else if and .FailedRows .TotalRows}}{{.FailedRows}} of {{.TotalRows}} rows errored{{else}}see job details{{end}}.`,
		Category: "execution",
		ResolveRecipients: func(log *models.AuditLog, _ notifications.RecipientLookup) []string {
			if log.InitiatedByUserID == nil || *log.InitiatedByUserID == "" {
				return nil
			}
			return []string{*log.InitiatedByUserID}
		},
	}); err != nil {
		panic("notification type scheduled_job_failed: " + err.Error())
	}
}
