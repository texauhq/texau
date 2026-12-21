package services

import (
	"context"
	"testing"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

type memberCountRepo struct{ nopRepo }

func (r *memberCountRepo) GetWorkspaceMemberCounts(ctx context.Context, ids []string) (map[string]int, error) {
	return map[string]int{"ws-1": 4}, nil
}

func TestWorkspaceListMeta(t *testing.T) {
	s := &service{
		repo:        &memberCountRepo{},
		logger:      clients.NewLogger(&entities.Config{LogLevel: "error"}),
		redisClient: &memRedisClient{data: map[string]string{}},
	}
	ctx := context.Background()
	s.RecordWorkspaceOpened(ctx, "user-1", "ws-1")

	ws := []responses.SimpleWorkspaceResponse{{ID: "ws-1"}, {ID: "ws-2"}}
	s.AddWorkspaceListMeta(ctx, "user-1", ws)
	if ws[0].MemberCount != 4 || ws[0].LastOpened == nil {
		t.Fatalf("ws-1: %+v", ws[0])
	}
	if ws[1].MemberCount != 0 || ws[1].LastOpened != nil {
		t.Fatalf("ws-2 should have no meta: %+v", ws[1])
	}

	other := []responses.SimpleWorkspaceResponse{{ID: "ws-1"}}
	s.AddWorkspaceListMeta(ctx, "user-2", other)
	if other[0].LastOpened != nil {
		t.Fatal("lastOpened must be per user")
	}
}
