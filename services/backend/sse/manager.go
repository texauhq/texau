package sse

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
)

const (
	maxSSEClientsPerUser = 20
	maxSSEClientsGlobal  = 5000
	maxSSEReplayPerTable = 500
)

type sseReplayEntry struct {
	id          string
	version     int64
	workspaceID string
	payload     []byte
}

var (
	ErrUserConnectionLimitReached      = errors.New("maximum concurrent SSE connections per user reached")
	ErrWorkspaceConnectionLimitReached = errors.New("maximum concurrent SSE connections per workspace reached")
	ErrGlobalConnectionLimitReached    = errors.New("maximum global concurrent SSE connections reached")
)

// SSEClient represents a connected SSE client
type SSEClient struct {
	ID          string
	UserID      string
	WorkspaceID string
	TableID     string
	Channel     chan []byte
	Done        chan bool
	closeMu     sync.Mutex // protects closed
	closed      bool
}

// IsClosed checks if the client channel is closed
func (c *SSEClient) IsClosed() bool {
	c.closeMu.Lock()
	defer c.closeMu.Unlock()
	return c.closed
}

// Close marks the client closed. Channel is never closed: a broadcaster that read the
// client just before Close could still send on it, and a send on a closed channel panics.
// Callers close Done first, which stops the handler and every pending send.
func (c *SSEClient) Close() {
	c.closeMu.Lock()
	defer c.closeMu.Unlock()
	c.closed = true
}

// SSEManager manages active SSE connections
type SSEManager struct {
	clients         map[string][]*SSEClient // tableID -> clients
	userCounts      map[string]int          // userID -> active connection count
	workspaceCounts map[string]int          // workspaceID -> active connection count
	totalClients    int
	replay          map[string][]sseReplayEntry // tableID -> bounded replay ring buffer
	tableSeq        map[string]int64            // tableID -> monotonic per-table SSE id counter
	mu              sync.RWMutex
	logger          *clients.Logger
}

// active is the process's manager, so services can revoke streams without an import cycle.
var active atomic.Pointer[SSEManager]

// Disconnect closes live table streams when access is revoked. A non-empty userID limits it
// to that user, a non-empty workspaceID to that workspace; with both empty it does nothing.
// It only reaches streams held by this process; other replicas rely on the handler's
// connection lifetime cap.
func Disconnect(userID, workspaceID string) int {
	if m := active.Load(); m != nil {
		return m.Disconnect(userID, workspaceID)
	}
	return 0
}

// Disconnect closes matching clients and returns how many it closed.
func (m *SSEManager) Disconnect(userID, workspaceID string) int {
	if userID == "" && workspaceID == "" {
		return 0
	}
	type ref struct{ table, client string }
	var refs []ref
	m.mu.RLock()
	for table, list := range m.clients {
		for _, c := range list {
			if (userID == "" || c.UserID == userID) && (workspaceID == "" || c.WorkspaceID == workspaceID) {
				refs = append(refs, ref{table, c.ID})
			}
		}
	}
	m.mu.RUnlock()
	for _, r := range refs {
		m.RemoveClient(r.table, r.client)
	}
	return len(refs)
}

// NewSSEManager creates a new SSE manager
func NewSSEManager(logger *clients.Logger) *SSEManager {
	m := newSSEManager(logger)
	active.Store(m)
	return m
}

func newSSEManager(logger *clients.Logger) *SSEManager {
	return &SSEManager{
		clients:         make(map[string][]*SSEClient),
		userCounts:      make(map[string]int),
		workspaceCounts: make(map[string]int),
		replay:          make(map[string][]sseReplayEntry),
		logger:          logger,
	}
}

func (m *SSEManager) decrementCountsLocked(client *SSEClient) {
	if m.totalClients > 0 {
		m.totalClients--
	}
	if client.UserID != "" {
		if n := m.userCounts[client.UserID]; n <= 1 {
			delete(m.userCounts, client.UserID)
		} else {
			m.userCounts[client.UserID] = n - 1
		}
	}
	if client.WorkspaceID != "" {
		if n := m.workspaceCounts[client.WorkspaceID]; n <= 1 {
			delete(m.workspaceCounts, client.WorkspaceID)
		} else {
			m.workspaceCounts[client.WorkspaceID] = n - 1
		}
	}
}

// AddClient adds a new SSE client for a table, enforcing global and per-user limits.
func (m *SSEManager) AddClient(tableID string, client *SSEClient) error {
	return m.AddClientWithLimit(tableID, client, 0)
}

// AddClientWithLimit adds a new SSE client enforcing global, per-user, and optional per-workspace limits.
func (m *SSEManager) AddClientWithLimit(tableID string, client *SSEClient, maxWorkspaceClients int) error {
	m.mu.Lock()
	if m.totalClients >= maxSSEClientsGlobal {
		m.mu.Unlock()
		return ErrGlobalConnectionLimitReached
	}
	if client.UserID != "" && m.userCounts[client.UserID] >= maxSSEClientsPerUser {
		m.mu.Unlock()
		return ErrUserConnectionLimitReached
	}
	if maxWorkspaceClients > 0 && client.WorkspaceID != "" && m.workspaceCounts[client.WorkspaceID] >= maxWorkspaceClients {
		m.mu.Unlock()
		return ErrWorkspaceConnectionLimitReached
	}
	if m.clients == nil {
		m.clients = make(map[string][]*SSEClient)
	}
	if m.userCounts == nil {
		m.userCounts = make(map[string]int)
	}
	if m.workspaceCounts == nil {
		m.workspaceCounts = make(map[string]int)
	}

	m.clients[tableID] = append(m.clients[tableID], client)
	m.totalClients++
	if client.UserID != "" {
		m.userCounts[client.UserID]++
	}
	if client.WorkspaceID != "" {
		m.workspaceCounts[client.WorkspaceID]++
	}
	tableClients := len(m.clients[tableID])
	m.mu.Unlock()

	m.logger.WithFields(context.Background(), logrus.Fields{
		"table_id":      tableID,
		"client_id":     client.ID,
		"total_clients": tableClients,
	}).Debug("SSE client added")

	// Start keep-alive goroutine for this client
	go m.keepAlive(client)
	return nil
}

// RemoveClient removes an SSE client
func (m *SSEManager) RemoveClient(tableID, clientID string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	clients := m.clients[tableID]
	if clients == nil {
		return
	}

	// Find and signal the client to stop
	var clientToClose *SSEClient
	newClients := make([]*SSEClient, 0, len(clients))
	for _, c := range clients {
		if c.ID == clientID {
			clientToClose = c
		} else {
			newClients = append(newClients, c)
		}
	}

	if len(newClients) == 0 {
		delete(m.clients, tableID)
	} else {
		m.clients[tableID] = newClients
	}

	// Signal the goroutine to stop first
	if clientToClose != nil {
		m.decrementCountsLocked(clientToClose)
		select {
		case <-clientToClose.Done:
			// Already closed
		default:
			close(clientToClose.Done)
		}
		// Close the channel after signaling
		clientToClose.Close()

		m.logger.WithFields(context.Background(), logrus.Fields{
			"table_id":  tableID,
			"client_id": clientID,
		}).Debug("SSE client removed")
	}
}

// Broadcast sends a TableDataEvent to all clients subscribed to a table.
func (m *SSEManager) Broadcast(tableID string, event *TableDataEvent) {
	m.BroadcastWorkspace(tableID, "", event)
}

func (m *SSEManager) appendReplayLocked(tableID, workspaceID, idStr string, seq int64, frame []byte) {
	if m.replay == nil {
		m.replay = make(map[string][]sseReplayEntry)
	}
	buf := append(m.replay[tableID], sseReplayEntry{
		id:          idStr,
		version:     seq,
		workspaceID: workspaceID,
		payload:     frame,
	})
	if len(buf) > maxSSEReplayPerTable {
		buf = buf[len(buf)-maxSSEReplayPerTable:]
	}
	m.replay[tableID] = buf
}

func (m *SSEManager) nextTableSeqLocked(tableID string) int64 {
	if m.tableSeq == nil {
		m.tableSeq = make(map[string]int64)
	}
	m.tableSeq[tableID]++
	return m.tableSeq[tableID]
}

// BroadcastWorkspace sends a TableDataEvent scoped to workspaceID, recording it in the
// table's replay buffer with a monotonic per-table id: for Last-Event-ID delta replay.
func (m *SSEManager) BroadcastWorkspace(tableID, workspaceID string, event *TableDataEvent) {
	if event == nil {
		return
	}
	m.mu.Lock()
	seq := m.nextTableSeqLocked(tableID)
	idStr := strconv.FormatInt(seq, 10)
	frame := event.ToSSEFormatWithID(idStr)
	m.appendReplayLocked(tableID, workspaceID, idStr, seq, frame)
	m.mu.Unlock()

	m.broadcastBytesWorkspace(tableID, workspaceID, frame, event.EventType)
}

// BroadcastNamedWorkspace sends a pre-formatted named SSE event scoped to workspaceID,
// assigning a monotonic per-table id: and recording it in the replay buffer.
func (m *SSEManager) BroadcastNamedWorkspace(tableID, workspaceID string, sseFrame []byte, eventType string) {
	m.mu.Lock()
	seq := m.nextTableSeqLocked(tableID)
	idStr := strconv.FormatInt(seq, 10)
	frame := make([]byte, 0, len(idStr)+5+len(sseFrame))
	frame = append(frame, "id: "...)
	frame = append(frame, idStr...)
	frame = append(frame, '\n')
	frame = append(frame, sseFrame...)
	m.appendReplayLocked(tableID, workspaceID, idStr, seq, frame)
	m.mu.Unlock()

	m.broadcastBytesWorkspace(tableID, workspaceID, frame, eventType)
}

// ReplayEvents returns all buffered SSE frames for tableID strictly after lastEventID
// that belong to workspaceID (enforcing strict cross-workspace isolation).
func (m *SSEManager) ReplayEvents(tableID, workspaceID, lastEventID string) [][]byte {
	if workspaceID == "" {
		return nil
	}
	lastVer, err := strconv.ParseInt(lastEventID, 10, 64)
	if err != nil {
		return nil
	}
	m.mu.RLock()
	entries := m.replay[tableID]
	var out [][]byte
	for _, e := range entries {
		if e.version > lastVer && e.workspaceID == workspaceID {
			out = append(out, e.payload)
		}
	}
	m.mu.RUnlock()
	return out
}

// BroadcastBytes sends pre-formatted SSE bytes to all clients subscribed to a table.
// eventType is used only for debug logging.
func (m *SSEManager) BroadcastBytes(tableID string, data []byte, eventType string) {
	m.broadcastBytesWorkspace(tableID, "", data, eventType)
}

func (m *SSEManager) broadcastBytesWorkspace(tableID, workspaceID string, data []byte, eventType string) {
	m.mu.RLock()
	list := m.clients[tableID]
	var clients []*SSEClient
	for _, c := range list {
		if workspaceID == "" || c.WorkspaceID == "" || c.WorkspaceID == workspaceID {
			clients = append(clients, c)
		}
	}
	m.mu.RUnlock()

	if len(clients) == 0 {
		m.logger.WithFields(context.Background(), logrus.Fields{
			"table_id": tableID,
		}).Debug("No SSE clients for table")
		return
	}

	deadClients := make([]string, 0)

	for _, client := range clients {
		// Check if client is already closed
		if client.IsClosed() {
			deadClients = append(deadClients, client.ID)
			continue
		}

		select {
		case client.Channel <- data:
			m.logger.WithFields(context.Background(), logrus.Fields{
				"table_id":   tableID,
				"client_id":  client.ID,
				"event_type": eventType,
			}).Debug("SSE event sent to client")
		case <-client.Done:
			deadClients = append(deadClients, client.ID)
		default:
			// Client channel is full, mark for removal without blocking the broadcaster
			m.logger.WithFields(context.Background(), logrus.Fields{
				"client_id": client.ID,
			}).Warn("SSE client channel full, marking for removal")
			deadClients = append(deadClients, client.ID)
		}
	}

	// Clean up dead clients
	for _, clientID := range deadClients {
		m.RemoveClient(tableID, clientID)
	}

	m.logger.WithFields(context.Background(), logrus.Fields{
		"table_id":         tableID,
		"clients_notified": len(clients),
		"dead_clients":     len(deadClients),
	}).Debug("SSE event broadcast complete")
}

// GetClientCount returns the number of active clients for a table
func (m *SSEManager) GetClientCount(tableID string) int {
	m.mu.RLock()
	defer m.mu.RUnlock()

	clients := m.clients[tableID]
	return len(clients)
}

// keepAlive sends periodic keep-alive messages to keep the connection open
func (m *SSEManager) keepAlive(client *SSEClient) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-client.Done:
			m.logger.WithFields(context.Background(), logrus.Fields{
				"client_id": client.ID,
			}).Debug("Keep-alive stopped for client")
			return
		case <-ticker.C:
			// Check if channel is already closed
			if client.IsClosed() {
				return
			}

			select {
			case client.Channel <- KeepAliveFormat():
				m.logger.WithFields(context.Background(), logrus.Fields{
					"client_id": client.ID,
				}).Debug("Keep-alive sent to client")
			case <-client.Done:
				return
			default:
				// Channel is full, client might be dead
				m.logger.WithFields(context.Background(), logrus.Fields{
					"client_id": client.ID,
				}).Warn("Keep-alive failed, client might be dead")
				return
			}
		}
	}
}

// Cleanup removes all clients for a table (useful for testing)
func (m *SSEManager) Cleanup(tableID string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if clients, ok := m.clients[tableID]; ok {
		for _, client := range clients {
			m.decrementCountsLocked(client)
			select {
			case <-client.Done:
				// Already closed
			default:
				close(client.Done)
			}
			client.Close()
		}
		delete(m.clients, tableID)
	}
}

// Shutdown gracefully shuts down the SSE manager
func (m *SSEManager) Shutdown(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Close all client channels
	for tableID, clients := range m.clients {
		for _, client := range clients {
			select {
			case <-client.Done:
				// Already closed
			default:
				close(client.Done)
			}
			client.Close()
		}
		delete(m.clients, tableID)
	}
	m.totalClients = 0
	m.userCounts = make(map[string]int)

	m.logger.Info(ctx, "SSE manager shutdown complete")
	return nil
}

// StartCleanup starts a background goroutine that periodically cleans up dead clients
func (m *SSEManager) StartCleanup(ctx context.Context) {
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			m.logger.Info(ctx, "SSE cleanup goroutine stopping")
			return
		case <-ticker.C:
			m.cleanupDeadClients()
		}
	}
}

// cleanupDeadClients removes clients that have closed channels or are unresponsive
func (m *SSEManager) cleanupDeadClients() {
	m.mu.Lock()
	defer m.mu.Unlock()

	totalRemoved := 0
	for tableID, clients := range m.clients {
		alive := make([]*SSEClient, 0, len(clients))

		for _, client := range clients {
			// Check if client is already marked as closed
			if client.IsClosed() {
				m.decrementCountsLocked(client)
				// Signal the goroutine to stop if not already done
				select {
				case <-client.Done:
					// Already closed
				default:
					close(client.Done)
				}
				totalRemoved++
				continue
			}

			// Client is still alive
			alive = append(alive, client)
		}

		if len(alive) == 0 {
			delete(m.clients, tableID)
		} else if len(alive) != len(clients) {
			m.clients[tableID] = alive
		}
	}

	if totalRemoved > 0 {
		m.logger.WithFields(context.Background(), logrus.Fields{
			"removed_count": totalRemoved,
		}).Info("Cleaned up dead SSE clients")
	}
}
