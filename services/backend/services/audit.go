package services

import (
	"context"
	"encoding/json"
	"time"

	"github.com/sirupsen/logrus"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/contextkeys"
)

// clientIPFromContext returns the client IP the request middleware stored, or "".
func clientIPFromContext(ctx context.Context) string {
	ip, _ := ctx.Value(contextkeys.ClientIP).(string)
	return ip
}

// actorFromContext returns the signed-in user id the auth middleware stored, or "".
func actorFromContext(ctx context.Context) string {
	id, _ := ctx.Value(contextkeys.UserID).(string)
	return id
}

// userAuditSource is the source of an audit row for a change a caller made: agent when a
// personal access token made it, user otherwise.
func userAuditSource(ctx context.Context) models.AuditSource {
	if isAgentCaller(ctx) {
		return models.AuditSourceAgent
	}
	return models.AuditSourceUser
}

// withAgentAudit marks an audit row a personal access token request writes: source agent
// (unless the call site chose another specific source) and details.agentGrantId, whatever
// shape the call site gave Details. Rows of other requests are returned unchanged. Every
// CreateAuditLog call in this package goes through it (agent_audit_test.go checks).
func withAgentAudit(ctx context.Context, entry models.AuditLog) models.AuditLog {
	a, ok := models.ActorFromContext(ctx)
	if !ok || a.Type != models.ActorAgent {
		return entry
	}
	if entry.Source == nil || *entry.Source == models.AuditSourceUser || *entry.Source == models.AuditSourceSystem {
		source := models.AuditSourceAgent
		entry.Source = &source
	}
	details := map[string]interface{}{}
	switch d := entry.Details.(type) {
	case nil:
	case map[string]interface{}:
		for k, v := range d {
			details[k] = v
		}
	case *map[string]interface{}:
		if d != nil {
			for k, v := range *d {
				details[k] = v
			}
		}
	default:
		if raw, err := json.Marshal(d); err == nil {
			_ = json.Unmarshal(raw, &details)
		}
		if len(details) == 0 {
			details["details"] = d
		}
	}
	details["agentGrantId"] = a.ID
	entry.Details = details
	if entry.Intent == nil {
		if intent := models.AgentIntentFromContext(ctx); intent != "" {
			entry.Intent = &intent
		}
	}
	return entry
}

// recordAudit writes one audit row. It fills the creation time, the user source and, when
// the entry has none, the client IP from ctx. A failed write is logged at Warn and never
// reaches the caller, so auditing cannot fail the request it describes.
func (s *service) recordAudit(ctx context.Context, entry models.AuditLog) {
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = time.Now()
	}
	if entry.Source == nil {
		source := userAuditSource(ctx)
		entry.Source = &source
	}
	if entry.SourceIP == nil {
		entry.SourceIP = stringPtr(clientIPFromContext(ctx))
	}
	if entry.Details == nil {
		entry.Details = map[string]interface{}{}
	}
	if err := s.repo.CreateAuditLog(ctx, withAgentAudit(ctx, entry)); err != nil {
		s.logger.WithError(ctx, err).WithFields(logrus.Fields{
			"event_type": entry.EventType,
		}).Warn("Failed to write audit log")
	}
}

// auditSelf records an event a user caused on their own account. Pass an empty sourceIP to
// use the request's client IP.
func (s *service) auditSelf(ctx context.Context, eventType, userID, email, sourceIP string, details map[string]interface{}) {
	if details == nil {
		details = map[string]interface{}{}
	}
	s.recordAudit(ctx, models.AuditLog{
		EventType:         eventType,
		AffectedUserID:    stringPtr(userID),
		AffectedUserEmail: stringPtr(email),
		InitiatedByUserID: stringPtr(userID),
		SourceIP:          stringPtr(sourceIP),
		Details:           details,
	})
}
