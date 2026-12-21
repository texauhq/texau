package services

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

// Undo tokens back the "Undo" toast after an invite decline or mark-all-read. A token is
// random, bound to the user who did the action and the kind of action, single-use, and
// expires after undoTokenTTL. Stored in Redis only: losing one just means no undo.
const undoTokenTTL = 10 * time.Minute

const (
	undoKindInviteDecline = "invite-decline"
	undoKindMarkAllRead   = "notifications-read"
)

type undoRecord struct {
	Kind   string   `json:"kind"`
	UserID string   `json:"userId"`
	IDs    []string `json:"ids"`
}

func undoTokenKey(token string) string { return "backend:undo:" + token }

func (s *service) issueUndoToken(ctx context.Context, kind, userID string, ids []string) (string, error) {
	raw, err := json.Marshal(undoRecord{Kind: kind, UserID: userID, IDs: ids})
	if err != nil {
		return "", fmt.Errorf("failed to encode undo token: %w", err)
	}
	token := uuid.NewString()
	if err := s.redisClient.Set(ctx, undoTokenKey(token), string(raw), undoTokenTTL); err != nil {
		return "", fmt.Errorf("failed to store undo token: %w", err)
	}
	return token, nil
}

// consumeUndoToken returns the IDs saved with the token and deletes it. A missing, expired,
// foreign or wrong-kind token is the same 404 so a caller learns nothing about other users.
// Get then Del is not atomic; a double submit restores the same rows twice, which is harmless.
func (s *service) consumeUndoToken(ctx context.Context, kind, userID, token string) ([]string, error) {
	notFound := backendErrors.NewNotFoundError("Undo token not found or expired")
	if _, err := uuid.Parse(token); err != nil {
		return nil, notFound
	}
	raw, err := s.redisClient.Get(ctx, undoTokenKey(token))
	if err != nil {
		return nil, fmt.Errorf("failed to read undo token: %w", err)
	}
	var rec undoRecord
	if raw == "" || json.Unmarshal([]byte(raw), &rec) != nil || rec.Kind != kind || rec.UserID != userID {
		return nil, notFound
	}
	if err := s.redisClient.Del(ctx, undoTokenKey(token)); err != nil {
		return nil, fmt.Errorf("failed to delete undo token: %w", err)
	}
	return rec.IDs, nil
}

// IssueInviteDeclineUndoToken returns a token that UndoInviteDecline accepts.
func (s *service) IssueInviteDeclineUndoToken(ctx context.Context, userID, inviteID string) (string, error) {
	id := inviteID
	if s.unverifiedLocalEmail() {
		invite, err := s.inviteForAcceptance(ctx, inviteID)
		if err != nil {
			return "", err
		}
		id = invite.ID
	}
	return s.issueUndoToken(ctx, undoKindInviteDecline, userID, []string{id})
}

// UndoInviteDecline puts a declined invite back to pending.
func (s *service) UndoInviteDecline(ctx context.Context, userID, token string) error {
	ids, err := s.consumeUndoToken(ctx, undoKindInviteDecline, userID, token)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := s.repo.RestoreDeclinedWorkspaceInvite(ctx, id); err != nil {
			return err
		}
	}
	return nil
}
