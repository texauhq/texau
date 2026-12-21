// Package notifsse is a user-keyed SSE manager for the in-app notification feed.
//
// It intentionally mirrors services/backend/sse/manager.go in behaviour (keep-alive
// cadence, dead-client cleanup, buffered channels) but keys clients by userID rather
// than tableID so broadcasts can target an individual recipient across all open
// tabs / sessions for that user. A dedicated manager also isolates the notification
// stream from the table-data stream, so bugs or hot-paths in one won't affect the
// other.
package notifsse

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
)

const (
	maxNotifSSEClientsPerUser = 20
	maxNotifSSEClientsGlobal  = 5000
)

var (
	ErrUserConnectionLimitReached   = errors.New("maximum concurrent notification SSE connections per user reached")
	ErrGlobalConnectionLimitReached = errors.New("maximum global concurrent notification SSE connections reached")
)

// Client represents one connected SSE subscriber.
type Client struct {
	ID      string
	UserID  string
	Channel chan []byte
	Done    chan bool
	closeMu sync.Mutex
	closed  bool
}

// IsClosed reports whether the client has been closed.
func (c *Client) IsClosed() bool {
	c.closeMu.Lock()
	defer c.closeMu.Unlock()
	return c.closed
}

// Close marks the client closed and signals its goroutines to stop.
//
// We intentionally do NOT close Channel here because broadcast/keepAlive senders
// can still race with client removal and panic on "send on closed channel".
func (c *Client) Close() {
	c.closeMu.Lock()
	defer c.closeMu.Unlock()
	if c.closed {
		return
	}

	c.closed = true

	select {
	case <-c.Done:
	default:
		close(c.Done)
	}
}

// Manager keeps track of all connected notification SSE clients, keyed by userID.
type Manager struct {
	clients      map[string][]*Client // userID -> clients
	totalClients int
	mu           sync.RWMutex
	logger       *clients.Logger
}

// active is the process's manager, so services can revoke streams without an import cycle.
var active atomic.Pointer[Manager]

// DisconnectUser closes the user's live notification streams on this process (sign-out,
// password change, account deletion). Other replicas rely on the handler's lifetime cap.
func DisconnectUser(userID string) int {
	if m := active.Load(); m != nil {
		return m.DisconnectUser(userID)
	}
	return 0
}

// DisconnectUser closes every client for userID and returns how many it closed.
func (m *Manager) DisconnectUser(userID string) int {
	m.mu.RLock()
	ids := make([]string, 0, len(m.clients[userID]))
	for _, c := range m.clients[userID] {
		ids = append(ids, c.ID)
	}
	m.mu.RUnlock()
	for _, id := range ids {
		m.RemoveClient(userID, id)
	}
	return len(ids)
}

// NewManager constructs an empty Manager.
func NewManager(logger *clients.Logger) *Manager {
	m := &Manager{
		clients: make(map[string][]*Client),
		logger:  logger,
	}
	active.Store(m)
	return m
}

// AddClient registers a new client under its userID and starts its keep-alive loop,
// enforcing global and per-user connection limits.
func (m *Manager) AddClient(userID string, c *Client) error {
	m.mu.Lock()
	if m.totalClients >= maxNotifSSEClientsGlobal {
		m.mu.Unlock()
		return ErrGlobalConnectionLimitReached
	}
	if len(m.clients[userID]) >= maxNotifSSEClientsPerUser {
		m.mu.Unlock()
		return ErrUserConnectionLimitReached
	}
	if m.clients == nil {
		m.clients = make(map[string][]*Client)
	}
	m.clients[userID] = append(m.clients[userID], c)
	m.totalClients++
	count := len(m.clients[userID])
	m.mu.Unlock()

	m.logger.WithFields(context.Background(), logrus.Fields{
		"user_id":       userID,
		"client_id":     c.ID,
		"total_clients": count,
	}).Debug("notification SSE client added")

	go m.keepAlive(c)
	return nil
}

// RemoveClient detaches and closes the named client for a user.
func (m *Manager) RemoveClient(userID, clientID string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	list := m.clients[userID]
	if list == nil {
		return
	}

	var toClose *Client
	remaining := make([]*Client, 0, len(list))
	for _, c := range list {
		if c.ID == clientID {
			toClose = c
			continue
		}
		remaining = append(remaining, c)
	}

	if len(remaining) == 0 {
		delete(m.clients, userID)
	} else {
		m.clients[userID] = remaining
	}

	if toClose != nil {
		if m.totalClients > 0 {
			m.totalClients--
		}
		toClose.Close()
	}
}

// Broadcast fans a pre-formatted SSE payload out to every open client for a user.
// Unlike the table-stream manager this is a fire-and-forget best-effort send —
// slow clients are culled but the call never blocks the caller.
func (m *Manager) Broadcast(userID string, data []byte, eventType string) {
	m.mu.RLock()
	existing := m.clients[userID]
	var list []*Client
	if len(existing) > 0 {
		list = make([]*Client, len(existing))
		copy(list, existing)
	}
	m.mu.RUnlock()

	if len(list) == 0 {
		return
	}

	dead := make([]string, 0)
	for _, c := range list {
		if c.IsClosed() {
			dead = append(dead, c.ID)
			continue
		}
		select {
		case c.Channel <- data:
		case <-c.Done:
			dead = append(dead, c.ID)
		default:
			m.logger.WithFields(context.Background(), logrus.Fields{
				"client_id": c.ID,
			}).Warn("notification SSE client channel full, marking for removal")
			dead = append(dead, c.ID)
		}
	}

	for _, id := range dead {
		m.RemoveClient(userID, id)
	}

	m.logger.WithFields(context.Background(), logrus.Fields{
		"user_id":      userID,
		"event_type":   eventType,
		"delivered":    len(list) - len(dead),
		"dead_clients": len(dead),
	}).Debug("notification SSE broadcast complete")
}

// ClientCount returns the number of active subscribers for a user.
func (m *Manager) ClientCount(userID string) int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.clients[userID])
}

func (m *Manager) keepAlive(c *Client) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-c.Done:
			return
		case <-ticker.C:
			if c.IsClosed() {
				return
			}
			select {
			case c.Channel <- KeepAliveFormat():
			case <-c.Done:
				return
			default:
				// Channel is full — treat as dead.
				c.Close()
				return
			}
		}
	}
}

// Shutdown closes every client. Called via FX lifecycle on graceful stop.
func (m *Manager) Shutdown(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	for userID, list := range m.clients {
		for _, c := range list {
			c.Close()
		}
		delete(m.clients, userID)
	}
	m.totalClients = 0

	m.logger.Info(ctx, "notification SSE manager shutdown complete")
	return nil
}

// StartCleanup runs a background goroutine that periodically prunes dead clients.
func (m *Manager) StartCleanup(ctx context.Context) {
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.cleanupDead()
		}
	}
}

func (m *Manager) cleanupDead() {
	m.mu.Lock()
	defer m.mu.Unlock()

	removed := 0
	for userID, list := range m.clients {
		alive := make([]*Client, 0, len(list))
		for _, c := range list {
			if c.IsClosed() {
				c.Close()
				removed++
				continue
			}
			alive = append(alive, c)
		}
		if len(alive) == 0 {
			delete(m.clients, userID)
		} else if len(alive) != len(list) {
			m.clients[userID] = alive
		}
	}

	if removed > 0 {
		if m.totalClients >= removed {
			m.totalClients -= removed
		} else {
			m.totalClients = 0
		}
		m.logger.WithFields(context.Background(), logrus.Fields{
			"removed_count": removed,
		}).Info("cleaned up dead notification SSE clients")
	}
}
