package consumer

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/sirupsen/logrus"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

type createOnlyRepo struct{ data.RepositoryManager }

func (createOnlyRepo) CreateNotification(context.Context, *models.Notification) error { return nil }

func TestProcessNotificationDoesNotLogInviteToken(t *testing.T) {
	const token = "tok-SECRET-invite-acceptance-123"
	var buf bytes.Buffer
	l := logrus.New()
	l.SetLevel(logrus.DebugLevel)
	l.SetOutput(&buf)
	logger := &clients.Logger{Logger: l}
	c := &NotificationConsumer{logger: logger, handler: NewNotificationHandler(nil, nil, nil, logger, "", createOnlyRepo{}, nil, nil)}

	msg := &NotificationMessage{Payload: map[string]interface{}{
		"type":             "invite",
		"acceptance_token": token,
		"recipient_ids":    []string{},
	}}
	// Unknown type is fine: the point is that the payload never reaches the log.
	msg.Payload.(map[string]interface{})["type"] = "no-such-type"
	_ = c.processNotification(context.Background(), msg)

	if strings.Contains(buf.String(), token) {
		t.Fatalf("invite token leaked into logs: %s", buf.String())
	}
	if buf.Len() == 0 {
		t.Fatal("expected some log output to make the check meaningful")
	}
}
