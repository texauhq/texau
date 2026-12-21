package posthog

import (
	"context"

	"github.com/texauhq/texau-v3-workflows/pkg/observability/logging"
)

// noopClient is a no-op PostHog client that doesn't fail the service
// Used when PostHog is disabled or unavailable - all operations succeed but don't actually send events
type noopClient struct {
	logger *logging.Logger
}

// Capture for noopClient is a no-op (does nothing, returns success)
func (n *noopClient) Capture(ctx context.Context, event CaptureEvent) error {
	// Log at debug level so it doesn't spam logs
	n.logger.WithFields(ctx, map[string]interface{}{
		"distinct_id": event.DistinctID,
		"event":       event.Event,
	}).Debug("PostHog capture event skipped (noop client)")
	return nil
}

// Identify for noopClient is a no-op (does nothing, returns success)
func (n *noopClient) Identify(ctx context.Context, event IdentifyEvent) error {
	// Log at debug level so it doesn't spam logs
	n.logger.WithFields(ctx, map[string]interface{}{
		"distinct_id": event.DistinctID,
	}).Debug("PostHog identify event skipped (noop client)")
	return nil
}

// Alias for noopClient is a no-op (does nothing, returns success)
func (n *noopClient) Alias(ctx context.Context, event AliasEvent) error {
	// Log at debug level so it doesn't spam logs
	n.logger.WithFields(ctx, map[string]interface{}{
		"distinct_id": event.DistinctID,
		"alias":       event.Alias,
	}).Debug("PostHog alias event skipped (noop client)")
	return nil
}

// Group for noopClient is a no-op (does nothing, returns success)
func (n *noopClient) Group(ctx context.Context, event GroupEvent) error {
	// Log at debug level so it doesn't spam logs
	n.logger.WithFields(ctx, map[string]interface{}{
		"distinct_id": event.DistinctID,
		"group_type":  event.GroupType,
		"group_key":   event.GroupKey,
	}).Debug("PostHog group event skipped (noop client)")
	return nil
}

// TrackWithFlags for noopClient is a no-op (does nothing, returns success)
func (n *noopClient) TrackWithFlags(ctx context.Context, event TrackEvent) error {
	// Log at debug level so it doesn't spam logs
	n.logger.WithFields(ctx, map[string]interface{}{
		"distinct_id":   event.DistinctID,
		"event":         event.Event,
		"send_identify": event.ShouldIdentify,
		"send_group":    event.ShouldGroup,
	}).Debug("PostHog track with flags event skipped (noop client)")
	return nil
}

// Close for noopClient is a no-op (nothing to close)
func (n *noopClient) Close() error {
	return nil
}
