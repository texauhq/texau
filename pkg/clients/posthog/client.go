package posthog

import (
	"context"
	"time"

	"github.com/posthog/posthog-go"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/config"
	"github.com/texauhq/texau-v3-workflows/pkg/observability/logging"
)

// Client represents a PostHog analytics client interface
type Client interface {
	// Capture sends an event to PostHog
	Capture(ctx context.Context, event CaptureEvent) error

	// Identify associates properties with a user
	Identify(ctx context.Context, event IdentifyEvent) error

	// Alias creates an alias for a user
	Alias(ctx context.Context, event AliasEvent) error

	// Group associates a user with a group
	Group(ctx context.Context, event GroupEvent) error

	// TrackWithFlags sends an event and automatically triggers identify/group if flags are set
	TrackWithFlags(ctx context.Context, event TrackEvent) error

	// Close flushes and closes the PostHog client
	Close() error
}

// CaptureEvent represents an event to be tracked
type CaptureEvent struct {
	DistinctID string
	Event      string
	Properties map[string]interface{}
	Context    map[string]interface{} // Optional: additional context (workspace_id, org_id, etc.)
	Timestamp  *time.Time             // Optional: defaults to now
}

// IdentifyEvent represents a user identification event
type IdentifyEvent struct {
	DistinctID string
	Properties map[string]interface{}
	Context    map[string]interface{} // Optional: additional context
}

// AliasEvent represents a user alias event
type AliasEvent struct {
	DistinctID string
	Alias      string
	Context    map[string]interface{} // Optional: additional context
}

// GroupEvent represents a group association event
type GroupEvent struct {
	DistinctID      string
	GroupType       string                 // e.g., "company", "workspace", "organization"
	GroupKey        string                 // The unique identifier for the group
	GroupProperties map[string]interface{} // Optional: properties to set on the group
	Context         map[string]interface{} // Optional: additional context
}

// TrackEvent represents an event with automatic identify/group capabilities
type TrackEvent struct {
	DistinctID         string
	Event              string
	Properties         map[string]interface{}
	Context            map[string]interface{} // Optional: additional context (workspace_id, org_id, etc.)
	Timestamp          *time.Time
	ShouldIdentify     bool                   // If true, automatically call Identify
	IdentifyProperties map[string]interface{} // Properties for Identify call
	ShouldGroup        bool                   // If true, automatically call Group
	GroupType          string                 // Group type for Group call (e.g., "workspace")
	GroupKey           string                 // Group key for Group call
	GroupProperties    map[string]interface{} // Properties for Group call
}

// client wraps the PostHog client
type client struct {
	ph     posthog.Client
	logger *logging.Logger
}

// NewClient creates a new PostHog client
// Returns a noop client if API key is missing or disabled flag is set (graceful degradation)
func NewClient(cfg *config.PostHogConfig, log *logging.Logger) (Client, error) {
	if log == nil {
		panic("logger is required")
	}

	// Return noop client if PostHog is disabled or API key is missing
	if cfg.Disabled || cfg.APIKey == "" {
		if cfg.Disabled {
			log.Info(context.Background(), "PostHog is disabled - using no-op client")
		} else {
			log.Warn(context.Background(), "PostHog API key is missing - using no-op client")
		}
		return &noopClient{
			logger: log,
		}, nil
	}
	// Return noop client if environment is not production
	if cfg.Environment != "" && cfg.Environment != "production" {
		log.Infof(context.Background(), "PostHog disabled for non-production environment (%s) - using no-op client", cfg.Environment)
		return &noopClient{
			logger: log,
		}, nil
	}

	// Create PostHog client with configuration
	phClient, err := posthog.NewWithConfig(
		cfg.APIKey,
		posthog.Config{
			Endpoint: cfg.Host,
			Interval: 30 * time.Second, // Batch events every 30 seconds
		},
	)
	if err != nil {
		log.WithError(context.Background(), err).Warn("Failed to initialize PostHog client - using no-op client")
		return &noopClient{
			logger: log,
		}, nil
	}

	log.Infof(context.Background(), "PostHog client initialized successfully - host: %s", cfg.Host)

	return &client{
		ph:     phClient,
		logger: log,
	}, nil
}

// Close flushes and closes the PostHog client
func (c *client) Close() error {
	if err := c.ph.Close(); err != nil {
		c.logger.WithError(context.Background(), err).Error("Failed to close PostHog client")
		return err
	}
	return nil
}
