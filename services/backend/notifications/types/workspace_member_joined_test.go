package types

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/notifications"
)

func TestWorkspaceMemberJoined(t *testing.T) {
	r := notifications.NewRegistry()
	RegisterAll(r)
	desc, ok := r.Get(models.EventTypeWorkspaceMemberJoined)
	require.True(t, ok)
	owner, joined := "owner-1", "member-1"
	log := &models.AuditLog{
		EventType: models.EventTypeWorkspaceMemberJoined, AffectedUserID: &owner, InitiatedByUserID: &joined,
		Details: &map[string]interface{}{"MemberName": "Ann Lee", "WorkspaceName": "Acme"},
	}
	assert.Equal(t, "Ann Lee joined Acme", desc.Render(log).Title)
	assert.Equal(t, []string{owner}, desc.ResolveRecipients(log, nil))
}
