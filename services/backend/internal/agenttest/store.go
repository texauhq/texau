// Package agenttest holds fakes for personal access token tests. It is imported only by test
// files, so it is not linked into the server binary.
package agenttest

import (
	"context"
	"errors"
	"sort"
	"sync"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// MemStore is an in-memory data.AgentAccessRepository for tests. Grants and tokens are keyed
// by grant id; Lookups and Touches count GetTokenByHash and TouchTokenUsage calls.
type MemStore struct {
	mu      sync.Mutex
	Grants  map[string]*models.AgentGrant
	Tokens  map[string]*models.AgentToken // by grant id
	Touches int
	// FailGrantCheck makes IsGrantLive return an error.
	FailGrantCheck bool
	// FailGetToken makes GetPersonalToken return an error.
	FailGetToken bool
	Lookups      int
}

func NewMemStore() *MemStore {
	return &MemStore{Grants: map[string]*models.AgentGrant{}, Tokens: map[string]*models.AgentToken{}}
}

func (m *MemStore) CreatePersonalToken(_ context.Context, g *models.AgentGrant, t *models.AgentToken, maxLive int, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	live := 0
	for _, x := range m.Grants {
		if x.UserID == g.UserID && x.RevokedAt == nil && (x.ExpiresAt == nil || x.ExpiresAt.After(now)) {
			live++
		}
	}
	if live >= maxLive {
		return data.ErrAgentTokenLimit
	}
	gc, tc := *g, *t
	tc.GrantID = g.ID
	t.GrantID = g.ID
	m.Grants[g.ID], m.Tokens[g.ID] = &gc, &tc
	return nil
}

func (m *MemStore) list(filter func(*models.AgentGrant) bool) []models.PersonalAgentToken {
	out := []models.PersonalAgentToken{}
	for id, g := range m.Grants {
		if filter(g) {
			out = append(out, models.PersonalAgentToken{Grant: *g, Token: *m.Tokens[id]})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Grant.ID > out[j].Grant.ID })
	return out
}

func (m *MemStore) ListPersonalTokensByUser(_ context.Context, userID string) ([]models.PersonalAgentToken, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.list(func(g *models.AgentGrant) bool { return g.UserID == userID }), nil
}

func (m *MemStore) ListPersonalTokensByWorkspace(_ context.Context, ws string) ([]models.PersonalAgentToken, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.list(func(g *models.AgentGrant) bool { return g.WorkspaceID == ws }), nil
}

func (m *MemStore) GetPersonalToken(_ context.Context, id string) (*models.PersonalAgentToken, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.FailGetToken {
		return nil, errors.New("token lookup failed")
	}
	g, ok := m.Grants[id]
	if !ok {
		return nil, nil
	}
	return &models.PersonalAgentToken{Grant: *g, Token: *m.Tokens[id]}, nil
}

func (m *MemStore) GetTokenByHash(_ context.Context, hash string) (*models.PersonalAgentToken, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Lookups++
	for id, t := range m.Tokens {
		if t.TokenHash == hash {
			return &models.PersonalAgentToken{Grant: *m.Grants[id], Token: *t}, nil
		}
	}
	return nil, nil
}

// IsGrantLive reports whether the grant exists, is not revoked and has not expired. Set
// FailGrantCheck to make it fail.
func (m *MemStore) IsGrantLive(_ context.Context, id string, now time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.FailGrantCheck {
		return false, errors.New("grant check failed")
	}
	g, ok := m.Grants[id]
	if !ok || g.RevokedAt != nil || (g.ExpiresAt != nil && !now.Before(*g.ExpiresAt)) {
		return false, nil
	}
	return true, nil
}

func (m *MemStore) RevokeGrant(_ context.Context, id, by, reason string, now time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	g, ok := m.Grants[id]
	if !ok || g.RevokedAt != nil {
		return false, nil
	}
	g.RevokedAt, g.RevokedBy, g.RevokeReason = &now, &by, &reason
	return true, nil
}

func (m *MemStore) TouchTokenUsage(_ context.Context, tokenID, grantID, ip string, now time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Touches++
	t := m.Tokens[grantID]
	first := t.LastUsedAt == nil
	t.LastUsedAt, t.LastUsedIP = &now, &ip
	return first, nil
}

var _ data.AgentAccessRepository = (*MemStore)(nil)
