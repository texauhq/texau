package sse

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

func TestSSEManager_AddClientWithLimit_WorkspaceConcurrency(t *testing.T) {
	mgr := NewSSEManager(clients.NewLogger(&entities.Config{LogLevel: "error"}))

	mkClient := func(id, userID, wsID string) *SSEClient {
		return &SSEClient{
			ID:          id,
			UserID:      userID,
			WorkspaceID: wsID,
			TableID:     "tbl-1",
			Channel:     make(chan []byte, 4),
			Done:        make(chan bool),
		}
	}

	// Allow up to 3 connections across distinct users in the same workspace (Platform tier).
	c1 := mkClient("c1", "u1", "ws-plat")
	c2 := mkClient("c2", "u2", "ws-plat")
	c3 := mkClient("c3", "u3", "ws-plat")
	c4 := mkClient("c4", "u4", "ws-plat")

	require.NoError(t, mgr.AddClientWithLimit("tbl-1", c1, 3))
	require.NoError(t, mgr.AddClientWithLimit("tbl-1", c2, 3))
	require.NoError(t, mgr.AddClientWithLimit("tbl-1", c3, 3))

	err := mgr.AddClientWithLimit("tbl-1", c4, 3)
	require.ErrorIs(t, err, ErrWorkspaceConnectionLimitReached)

	// Another workspace is tracked independently.
	other := mkClient("c-other", "u5", "ws-cloud")
	require.NoError(t, mgr.AddClientWithLimit("tbl-1", other, 3))

	// Removing one client frees its workspace slot.
	mgr.RemoveClient("tbl-1", "c2")
	require.NoError(t, mgr.AddClientWithLimit("tbl-1", c4, 3))

	// maxWorkspaceClients == 0 disables workspace cap (self-host / fallback).
	for i := 0; i < 5; i++ {
		c := mkClient("self-"+string(rune('a'+i)), "u-self-"+string(rune('a'+i)), "ws-self")
		assert.NoError(t, mgr.AddClientWithLimit("tbl-1", c, 0))
	}
}

func TestDisconnect_ByUserAndWorkspace(t *testing.T) {
	m := newSSEManager(clients.NewLogger(&entities.Config{}))
	add := func(table, user, ws string) *SSEClient {
		c := &SSEClient{ID: user + ws + table, UserID: user, WorkspaceID: ws, Channel: make(chan []byte, 1), Done: make(chan bool)}
		if err := m.AddClient(table, c); err != nil {
			t.Fatal(err)
		}
		return c
	}
	a := add("t1", "u1", "w1")
	b := add("t2", "u1", "w2")
	c := add("t1", "u2", "w1")
	if n := m.Disconnect("u1", "w1"); n != 1 || !a.IsClosed() || b.IsClosed() || c.IsClosed() {
		t.Fatalf("user+workspace disconnect wrong: n=%d", n)
	}
	if n := m.Disconnect("", "w1"); n != 1 || !c.IsClosed() {
		t.Fatalf("workspace disconnect wrong: n=%d", n)
	}
	if n := m.Disconnect("", ""); n != 0 || b.IsClosed() {
		t.Fatal("empty filter must be a no-op")
	}
	if n := m.Disconnect("u1", ""); n != 1 || !b.IsClosed() {
		t.Fatalf("user disconnect wrong: n=%d", n)
	}
}
