package posthog

import (
	"context"
	"sync"
)

// MockClient is a mock PostHog client for testing
type MockClient struct {
	mu sync.RWMutex

	// Captured events
	captureEvents  []CaptureEvent
	identifyEvents []IdentifyEvent
	aliasEvents    []AliasEvent
	groupEvents    []GroupEvent
	trackEvents    []TrackEvent

	// Error simulation
	captureError  error
	identifyError error
	aliasError    error
	groupError    error
	trackError    error
	closeError    error

	// Call tracking
	captureCalls  int
	identifyCalls int
	aliasCalls    int
	groupCalls    int
	trackCalls    int
	closeCalls    int
}

// NewMockClient creates a new mock PostHog client
func NewMockClient() *MockClient {
	return &MockClient{
		captureEvents:  make([]CaptureEvent, 0),
		identifyEvents: make([]IdentifyEvent, 0),
		aliasEvents:    make([]AliasEvent, 0),
		groupEvents:    make([]GroupEvent, 0),
		trackEvents:    make([]TrackEvent, 0),
	}
}

// Capture records a capture event
func (m *MockClient) Capture(ctx context.Context, event CaptureEvent) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.captureCalls++

	if m.captureError != nil {
		return m.captureError
	}

	m.captureEvents = append(m.captureEvents, event)
	return nil
}

// Identify records an identify event
func (m *MockClient) Identify(ctx context.Context, event IdentifyEvent) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.identifyCalls++

	if m.identifyError != nil {
		return m.identifyError
	}

	m.identifyEvents = append(m.identifyEvents, event)
	return nil
}

// Alias records an alias event
func (m *MockClient) Alias(ctx context.Context, event AliasEvent) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.aliasCalls++

	if m.aliasError != nil {
		return m.aliasError
	}

	m.aliasEvents = append(m.aliasEvents, event)
	return nil
}

// Group records a group event
func (m *MockClient) Group(ctx context.Context, event GroupEvent) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.groupCalls++

	if m.groupError != nil {
		return m.groupError
	}

	m.groupEvents = append(m.groupEvents, event)
	return nil
}

// TrackWithFlags records a track event with flags
func (m *MockClient) TrackWithFlags(ctx context.Context, event TrackEvent) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.trackCalls++

	if m.trackError != nil {
		return m.trackError
	}

	m.trackEvents = append(m.trackEvents, event)

	// Simulate the behavior of the real client
	if event.ShouldIdentify && event.IdentifyProperties != nil {
		m.identifyEvents = append(m.identifyEvents, IdentifyEvent{
			DistinctID: event.DistinctID,
			Properties: event.IdentifyProperties,
		})
		m.identifyCalls++
	}

	if event.ShouldGroup && event.GroupType != "" && event.GroupKey != "" {
		m.groupEvents = append(m.groupEvents, GroupEvent{
			DistinctID:      event.DistinctID,
			GroupType:       event.GroupType,
			GroupKey:        event.GroupKey,
			GroupProperties: event.GroupProperties,
		})
		m.groupCalls++
	}

	// Also record as a capture event
	m.captureEvents = append(m.captureEvents, CaptureEvent{
		DistinctID: event.DistinctID,
		Event:      event.Event,
		Properties: event.Properties,
		Context:    event.Context,
		Timestamp:  event.Timestamp,
	})
	m.captureCalls++

	return nil
}

// Close simulates closing the client
func (m *MockClient) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.closeCalls++

	if m.closeError != nil {
		return m.closeError
	}

	return nil
}

// GetCaptureEvents returns all captured events
func (m *MockClient) GetCaptureEvents() []CaptureEvent {
	m.mu.RLock()
	defer m.mu.RUnlock()

	events := make([]CaptureEvent, len(m.captureEvents))
	copy(events, m.captureEvents)
	return events
}

// GetIdentifyEvents returns all identify events
func (m *MockClient) GetIdentifyEvents() []IdentifyEvent {
	m.mu.RLock()
	defer m.mu.RUnlock()

	events := make([]IdentifyEvent, len(m.identifyEvents))
	copy(events, m.identifyEvents)
	return events
}

// GetAliasEvents returns all alias events
func (m *MockClient) GetAliasEvents() []AliasEvent {
	m.mu.RLock()
	defer m.mu.RUnlock()

	events := make([]AliasEvent, len(m.aliasEvents))
	copy(events, m.aliasEvents)
	return events
}

// GetGroupEvents returns all group events
func (m *MockClient) GetGroupEvents() []GroupEvent {
	m.mu.RLock()
	defer m.mu.RUnlock()

	events := make([]GroupEvent, len(m.groupEvents))
	copy(events, m.groupEvents)
	return events
}

// GetTrackEvents returns all track events
func (m *MockClient) GetTrackEvents() []TrackEvent {
	m.mu.RLock()
	defer m.mu.RUnlock()

	events := make([]TrackEvent, len(m.trackEvents))
	copy(events, m.trackEvents)
	return events
}

// GetCaptureCalls returns the number of times Capture was called
func (m *MockClient) GetCaptureCalls() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.captureCalls
}

// GetIdentifyCalls returns the number of times Identify was called
func (m *MockClient) GetIdentifyCalls() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.identifyCalls
}

// GetAliasCalls returns the number of times Alias was called
func (m *MockClient) GetAliasCalls() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.aliasCalls
}

// GetGroupCalls returns the number of times Group was called
func (m *MockClient) GetGroupCalls() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.groupCalls
}

// GetTrackCalls returns the number of times TrackWithFlags was called
func (m *MockClient) GetTrackCalls() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.trackCalls
}

// GetCloseCalls returns the number of times Close was called
func (m *MockClient) GetCloseCalls() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.closeCalls
}

// SetCaptureError sets an error to be returned by Capture
func (m *MockClient) SetCaptureError(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.captureError = err
}

// SetIdentifyError sets an error to be returned by Identify
func (m *MockClient) SetIdentifyError(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.identifyError = err
}

// SetAliasError sets an error to be returned by Alias
func (m *MockClient) SetAliasError(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.aliasError = err
}

// SetCloseError sets an error to be returned by Close
func (m *MockClient) SetCloseError(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closeError = err
}

// SetGroupError sets an error to be returned by Group
func (m *MockClient) SetGroupError(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.groupError = err
}

// SetTrackError sets an error to be returned by TrackWithFlags
func (m *MockClient) SetTrackError(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.trackError = err
}

// Reset clears all recorded events and errors
func (m *MockClient) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.captureEvents = make([]CaptureEvent, 0)
	m.identifyEvents = make([]IdentifyEvent, 0)
	m.aliasEvents = make([]AliasEvent, 0)
	m.groupEvents = make([]GroupEvent, 0)
	m.trackEvents = make([]TrackEvent, 0)

	m.captureError = nil
	m.identifyError = nil
	m.aliasError = nil
	m.groupError = nil
	m.trackError = nil
	m.closeError = nil

	m.captureCalls = 0
	m.identifyCalls = 0
	m.aliasCalls = 0
	m.groupCalls = 0
	m.trackCalls = 0
	m.closeCalls = 0
}

// HasCaptureEvent checks if a specific capture event exists
func (m *MockClient) HasCaptureEvent(distinctID, event string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()

	for _, e := range m.captureEvents {
		if e.DistinctID == distinctID && e.Event == event {
			return true
		}
	}
	return false
}

// HasIdentifyEvent checks if a specific identify event exists
func (m *MockClient) HasIdentifyEvent(distinctID string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()

	for _, e := range m.identifyEvents {
		if e.DistinctID == distinctID {
			return true
		}
	}
	return false
}

// HasAliasEvent checks if a specific alias event exists
func (m *MockClient) HasAliasEvent(distinctID, alias string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()

	for _, e := range m.aliasEvents {
		if e.DistinctID == distinctID && e.Alias == alias {
			return true
		}
	}
	return false
}

// HasGroupEvent checks if a specific group event exists
func (m *MockClient) HasGroupEvent(distinctID, groupType, groupKey string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()

	for _, e := range m.groupEvents {
		if e.DistinctID == distinctID && e.GroupType == groupType && e.GroupKey == groupKey {
			return true
		}
	}
	return false
}

// HasTrackEvent checks if a specific track event exists
func (m *MockClient) HasTrackEvent(distinctID, event string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()

	for _, e := range m.trackEvents {
		if e.DistinctID == distinctID && e.Event == event {
			return true
		}
	}
	return false
}
