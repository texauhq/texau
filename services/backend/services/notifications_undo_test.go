package services

import (
	"context"
	"testing"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

type notifReadRepo struct {
	nopRepo
	marked   []string
	unreadBy string
	unread   []string
}

func (r *notifReadRepo) MarkAllNotificationsRead(ctx context.Context, userID string, types []string) ([]string, error) {
	return r.marked, nil
}

func (r *notifReadRepo) MarkNotificationsUnread(ctx context.Context, userID string, ids []string) error {
	r.unreadBy, r.unread = userID, ids
	return nil
}

func TestMarkAllReadUndo_RestoresExactlyThoseNotifications(t *testing.T) {
	repo := &notifReadRepo{marked: []string{"a1", "a2"}}
	s := &service{
		repo:        repo,
		logger:      clients.NewLogger(&entities.Config{LogLevel: "error"}),
		redisClient: &memRedisDel{memRedisClient{data: map[string]string{}}},
	}
	ctx := context.Background()

	token, err := s.MarkAllNotificationsRead(ctx, "user-1")
	if err != nil || token == "" {
		t.Fatalf("token %q err %v", token, err)
	}
	if err := s.UndoMarkAllNotificationsRead(ctx, "user-2", token); !isNotFound(err) {
		t.Fatalf("other user must not use the token: %v", err)
	}
	if err := s.UndoInviteDecline(ctx, "user-1", token); !isNotFound(err) {
		t.Fatalf("token must not undo an invite decline: %v", err)
	}
	if err := s.UndoMarkAllNotificationsRead(ctx, "user-1", token); err != nil {
		t.Fatal(err)
	}
	if repo.unreadBy != "user-1" || len(repo.unread) != 2 || repo.unread[0] != "a1" || repo.unread[1] != "a2" {
		t.Fatalf("unread %s %v", repo.unreadBy, repo.unread)
	}
	if err := s.UndoMarkAllNotificationsRead(ctx, "user-1", token); !isNotFound(err) {
		t.Fatalf("token must be single-use: %v", err)
	}
}
