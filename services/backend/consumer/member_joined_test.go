package consumer

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
)

type sentEmail struct {
	to            []string
	subject, body string
}

func (e *sentEmail) SendEmail(_ context.Context, to []string, subject, body string) error {
	e.to, e.subject, e.body = to, subject, body
	return nil
}

func TestHandleMemberJoined(t *testing.T) {
	sent := &sentEmail{}
	h := NewNotificationHandler(sent, nil, nil, newTestLogger(), "https://app.texau.com/", nil, nil, &entities.Config{})
	n := &NotificationPayload{
		Type: events.NotificationTypeMemberJoined, RecipientIDs: []string{"owner@acme.com"},
		MemberName: "Ann <b>Lee</b>", WorkspaceName: "Acme & Co",
	}
	require.NoError(t, h.HandleMemberJoined(context.Background(), n))
	assert.Equal(t, []string{"owner@acme.com"}, sent.to)
	assert.Equal(t, "Ann <b>Lee</b> joined Acme & Co", sent.subject)
	assert.Contains(t, sent.body, "Ann &lt;b&gt;Lee&lt;/b&gt;")
	assert.Contains(t, sent.body, "Acme &amp; Co")
	assert.Contains(t, sent.body, `href="https://app.texau.com/settings/members"`)
	assert.NotContains(t, sent.body, "<b>Lee")
	assert.Equal(t, sent.subject, *notificationSubject(n))
}
