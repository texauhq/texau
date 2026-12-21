package types

import (
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/notifications"
)

// table_ran notifications are now created by the TableCompletionConsumer
// only when (a) the run targeted the whole table AND (b) it had failures —
// see services/backend/consumer/table_completion_consumer.go. The template
// reflects that: every row that lands here represents a failure to surface.
func registerTableRan(r *notifications.Registry) {
	if err := r.Register(notifications.Descriptor{
		EventType: models.EventTypeTableRan,
		TitleTpl:  `Table '{{if .TableName}}{{.TableName}}{{else}}Unnamed{{end}}' run had errors`,
		BodyTpl: `{{if and .FailedRows .TotalRows}}{{.FailedRows}} of {{.TotalRows}} rows failed{{else if .ErrorMessage}}{{.ErrorMessage}}{{else}}Some rows failed to process{{end}}` +
			`{{if .TableName}} in '{{.TableName}}'{{end}}.`,
		Category: "execution",
		ResolveRecipients: func(log *models.AuditLog, _ notifications.RecipientLookup) []string {
			if log.InitiatedByUserID == nil || *log.InitiatedByUserID == "" {
				return nil
			}
			return []string{*log.InitiatedByUserID}
		},
	}); err != nil {
		panic("notification type table_ran: " + err.Error())
	}
}
