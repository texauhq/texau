package services

import (
	"context"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

// lastOpenedTTL keeps "last opened" for workspaces opened in the last 180 days.
const lastOpenedTTL = 180 * 24 * time.Hour

func workspaceOpenedKey(userID, workspaceID string) string {
	return "backend:workspace-opened:" + userID + ":" + workspaceID
}

// RecordWorkspaceOpened stores now as the time userID last opened workspaceID. Best-effort:
// a Redis failure is logged and never fails the request.
func (s *service) RecordWorkspaceOpened(ctx context.Context, userID, workspaceID string) {
	if userID == "" || workspaceID == "" {
		return
	}
	if err := s.redisClient.Set(ctx, workspaceOpenedKey(userID, workspaceID), time.Now().UTC().Format(time.RFC3339), lastOpenedTTL); err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to record workspace opened")
	}
}

// AddWorkspaceListMeta fills MemberCount and LastOpened (for userID) on each workspace.
// One Redis GET per workspace; switch to MGET if users get many workspaces.
func (s *service) AddWorkspaceListMeta(ctx context.Context, userID string, workspaces []responses.SimpleWorkspaceResponse) {
	if len(workspaces) == 0 {
		return
	}
	ids := make([]string, len(workspaces))
	for i := range workspaces {
		ids[i] = workspaces[i].ID
	}
	counts, err := s.repo.GetWorkspaceMemberCounts(ctx, ids)
	if err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to load workspace member counts")
	}
	for i := range workspaces {
		workspaces[i].MemberCount = counts[workspaces[i].ID]
		raw, err := s.redisClient.Get(ctx, workspaceOpenedKey(userID, workspaces[i].ID))
		if err != nil || raw == "" {
			continue
		}
		if t, err := time.Parse(time.RFC3339, raw); err == nil {
			workspaces[i].LastOpened = &t
		}
	}
}
