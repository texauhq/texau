package services

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// notifListRepo overrides GetNotificationsForUser to return a fixed set of rows
// (read + unread) so we can assert ListNotifications maps ReadAt through faithfully.
type notifListRepo struct {
	nopRepo
	rows  []data.NotificationRow
	total int
}

func (r *notifListRepo) GetNotificationsForUser(ctx context.Context, userID string, registeredEventTypes []string, page, limit int) ([]data.NotificationRow, int, error) {
	return r.rows, r.total, nil
}

func TestListNotifications_PropagatesReadAt(t *testing.T) {
	readTs := time.Date(2026, 7, 22, 10, 0, 0, 0, time.UTC)

	repo := &notifListRepo{
		rows: []data.NotificationRow{
			{AuditLog: models.AuditLog{ID: "read-row", EventType: "test.event"}, ReadAt: &readTs},
			{AuditLog: models.AuditLog{ID: "unread-row", EventType: "test.event"}, ReadAt: nil},
		},
		total: 2,
	}

	s := &service{repo: repo, notifEventTypes: []string{"test.event"}}

	resp, err := s.ListNotifications(context.Background(), "user-1", 1, 20)
	assert.NoError(t, err)
	assert.Len(t, resp.Notifications, 2)

	// Read row must carry the join's timestamp through, not nil.
	assert.Equal(t, "read-row", resp.Notifications[0].ID)
	if assert.NotNil(t, resp.Notifications[0].ReadAt) {
		assert.Equal(t, readTs, *resp.Notifications[0].ReadAt)
	}

	// Unread row must stay nil.
	assert.Equal(t, "unread-row", resp.Notifications[1].ID)
	assert.Nil(t, resp.Notifications[1].ReadAt)
}
