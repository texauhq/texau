package posthog

import (
	"context"
	"fmt"
	"time"

	"github.com/posthog/posthog-go"
)

// mergeProperties merges context properties into event properties
// Context properties are added first, then event properties override if there are conflicts
func mergeProperties(properties, context map[string]interface{}) map[string]interface{} {
	if context == nil && properties == nil {
		return nil
	}

	merged := make(map[string]interface{})

	// Add context properties first
	if context != nil {
		for k, v := range context {
			merged[k] = v
		}
	}

	// Add/override with event properties
	if properties != nil {
		for k, v := range properties {
			merged[k] = v
		}
	}

	return merged
}

// Capture sends an event to PostHog
func (c *client) Capture(ctx context.Context, event CaptureEvent) error {
	if event.DistinctID == "" {
		return fmt.Errorf("distinctID is required for capture event")
	}
	if event.Event == "" {
		return fmt.Errorf("event name is required for capture event")
	}

	// Merge Context into Properties
	properties := mergeProperties(event.Properties, event.Context)

	// Build PostHog capture event
	phEvent := posthog.Capture{
		DistinctId: event.DistinctID,
		Event:      event.Event,
		Properties: properties,
	}

	// Set timestamp if provided
	if event.Timestamp != nil {
		phEvent.Timestamp = *event.Timestamp
	}

	// Send event
	if err := c.ph.Enqueue(phEvent); err != nil {
		c.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"distinct_id": event.DistinctID,
			"event":       event.Event,
		}).Error("Failed to capture PostHog event")
		return fmt.Errorf("failed to capture event: %w", err)
	}

	c.logger.WithFields(ctx, map[string]interface{}{
		"distinct_id": event.DistinctID,
		"event":       event.Event,
	}).Debug("PostHog event captured successfully")

	return nil
}

// Identify associates properties with a user
func (c *client) Identify(ctx context.Context, event IdentifyEvent) error {
	if event.DistinctID == "" {
		return fmt.Errorf("distinctID is required for identify event")
	}

	// Merge Context into Properties
	properties := mergeProperties(event.Properties, event.Context)

	// Build PostHog identify event
	phEvent := posthog.Identify{
		DistinctId: event.DistinctID,
		Properties: properties,
	}

	// Send event
	if err := c.ph.Enqueue(phEvent); err != nil {
		c.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"distinct_id": event.DistinctID,
		}).Error("Failed to identify user in PostHog")
		return fmt.Errorf("failed to identify user: %w", err)
	}

	c.logger.WithFields(ctx, map[string]interface{}{
		"distinct_id": event.DistinctID,
	}).Debug("PostHog user identified successfully")

	return nil
}

// Alias creates an alias for a user
func (c *client) Alias(ctx context.Context, event AliasEvent) error {
	if event.DistinctID == "" {
		return fmt.Errorf("distinctID is required for alias event")
	}
	if event.Alias == "" {
		return fmt.Errorf("alias is required for alias event")
	}

	// Build PostHog alias event
	phEvent := posthog.Alias{
		DistinctId: event.DistinctID,
		Alias:      event.Alias,
	}

	// Send event
	if err := c.ph.Enqueue(phEvent); err != nil {
		c.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"distinct_id": event.DistinctID,
			"alias":       event.Alias,
		}).Error("Failed to create user alias in PostHog")
		return fmt.Errorf("failed to create alias: %w", err)
	}

	c.logger.WithFields(ctx, map[string]interface{}{
		"distinct_id": event.DistinctID,
		"alias":       event.Alias,
	}).Debug("PostHog user alias created successfully")

	return nil
}

// Helper function to create a capture event with timestamp
func NewCaptureEvent(distinctID, eventName string, properties map[string]interface{}) CaptureEvent {
	return CaptureEvent{
		DistinctID: distinctID,
		Event:      eventName,
		Properties: properties,
		Timestamp:  nil, // Will use current time
	}
}

// Helper function to create a capture event with custom timestamp
func NewCaptureEventWithTimestamp(distinctID, eventName string, properties map[string]interface{}, timestamp time.Time) CaptureEvent {
	return CaptureEvent{
		DistinctID: distinctID,
		Event:      eventName,
		Properties: properties,
		Timestamp:  &timestamp,
	}
}

// Helper function to create an identify event
func NewIdentifyEvent(distinctID string, properties map[string]interface{}) IdentifyEvent {
	return IdentifyEvent{
		DistinctID: distinctID,
		Properties: properties,
	}
}

// Helper function to create an alias event
func NewAliasEvent(distinctID, alias string) AliasEvent {
	return AliasEvent{
		DistinctID: distinctID,
		Alias:      alias,
	}
}

// Group associates a user with a group
func (c *client) Group(ctx context.Context, event GroupEvent) error {
	if event.DistinctID == "" {
		return fmt.Errorf("distinctID is required for group event")
	}
	if event.GroupType == "" {
		return fmt.Errorf("groupType is required for group event")
	}
	if event.GroupKey == "" {
		return fmt.Errorf("groupKey is required for group event")
	}

	// Merge Context into GroupProperties
	groupProperties := mergeProperties(event.GroupProperties, event.Context)

	// IMPORTANT: DO NOT use posthog.GroupIdentify - it creates phantom person entries
	// with distinct_id: "$workspace_<id>"
	//
	// Instead, we associate the USER with the group using $groups property on a Capture event.
	// This correctly links the user to the group without creating phantom persons.

	// Build properties with $groups for user-to-group association
	properties := posthog.NewProperties().
		Set("$groups", map[string]string{
			event.GroupType: event.GroupKey,
		})

	// If group properties are provided, include them using $group_set
	// This sets properties on the group itself (not on a phantom person)
	if groupProperties != nil && len(groupProperties) > 0 {
		properties.Set("$group_set", map[string]interface{}{
			event.GroupType: groupProperties,
		})
	}

	// Send a Capture event with the user's distinct_id (NOT the workspace_id)
	captureEvent := posthog.Capture{
		DistinctId: event.DistinctID, // This is the USER's distinct_id
		Event:      "$set",           // Use $set to update properties
		Properties: properties,
	}

	if err := c.ph.Enqueue(captureEvent); err != nil {
		c.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"distinct_id": event.DistinctID,
			"group_type":  event.GroupType,
			"group_key":   event.GroupKey,
		}).Error("Failed to associate user with group in PostHog")
		return fmt.Errorf("failed to associate user with group: %w", err)
	}

	c.logger.WithFields(ctx, map[string]interface{}{
		"distinct_id": event.DistinctID,
		"group_type":  event.GroupType,
		"group_key":   event.GroupKey,
	}).Debug("PostHog group association successful")

	return nil
}

// TrackWithFlags sends an event and automatically triggers identify/group if flags are set
func (c *client) TrackWithFlags(ctx context.Context, event TrackEvent) error {
	if event.DistinctID == "" {
		return fmt.Errorf("distinctID is required for track event")
	}
	if event.Event == "" {
		return fmt.Errorf("event name is required for track event")
	}

	// 1. Send Identify if requested
	if event.ShouldIdentify && event.IdentifyProperties != nil {
		identifyEvent := IdentifyEvent{
			DistinctID: event.DistinctID,
			Properties: event.IdentifyProperties,
			Context:    event.Context,
		}
		if err := c.Identify(ctx, identifyEvent); err != nil {
			c.logger.WithError(ctx, err).Warn("Failed to send identify event, continuing with capture")
		}
	}

	// 2. Send Group if requested
	if event.ShouldGroup && event.GroupType != "" && event.GroupKey != "" {
		groupEvent := GroupEvent{
			DistinctID:      event.DistinctID,
			GroupType:       event.GroupType,
			GroupKey:        event.GroupKey,
			GroupProperties: event.GroupProperties,
			Context:         event.Context,
		}
		if err := c.Group(ctx, groupEvent); err != nil {
			c.logger.WithError(ctx, err).Warn("Failed to send group event, continuing with capture")
		}
	}

	// 3. Send Capture event
	captureEvent := CaptureEvent{
		DistinctID: event.DistinctID,
		Event:      event.Event,
		Properties: event.Properties,
		Context:    event.Context,
		Timestamp:  event.Timestamp,
	}
	if err := c.Capture(ctx, captureEvent); err != nil {
		return err
	}

	c.logger.WithFields(ctx, map[string]interface{}{
		"distinct_id":   event.DistinctID,
		"event":         event.Event,
		"sent_identify": event.ShouldIdentify,
		"sent_group":    event.ShouldGroup,
	}).Debug("PostHog track with flags completed successfully")

	return nil
}

// Helper function to create a track event
func NewTrackEvent(distinctID, eventName string, properties map[string]interface{}) TrackEvent {
	return TrackEvent{
		DistinctID:     distinctID,
		Event:          eventName,
		Properties:     properties,
		ShouldIdentify: false,
		ShouldGroup:    false,
	}
}

// Helper function to create a track event with identify
func NewTrackEventWithIdentify(distinctID, eventName string, properties, identifyProperties map[string]interface{}) TrackEvent {
	return TrackEvent{
		DistinctID:         distinctID,
		Event:              eventName,
		Properties:         properties,
		ShouldIdentify:     true,
		IdentifyProperties: identifyProperties,
		ShouldGroup:        false,
	}
}

// Helper function to create a track event with group
func NewTrackEventWithGroup(distinctID, eventName string, properties map[string]interface{}, groupType, groupKey string, groupProperties map[string]interface{}) TrackEvent {
	return TrackEvent{
		DistinctID:      distinctID,
		Event:           eventName,
		Properties:      properties,
		ShouldIdentify:  false,
		ShouldGroup:     true,
		GroupType:       groupType,
		GroupKey:        groupKey,
		GroupProperties: groupProperties,
	}
}

// Helper function to create a track event with both identify and group
func NewTrackEventWithIdentifyAndGroup(distinctID, eventName string, properties, identifyProperties map[string]interface{}, groupType, groupKey string, groupProperties map[string]interface{}) TrackEvent {
	return TrackEvent{
		DistinctID:         distinctID,
		Event:              eventName,
		Properties:         properties,
		ShouldIdentify:     true,
		IdentifyProperties: identifyProperties,
		ShouldGroup:        true,
		GroupType:          groupType,
		GroupKey:           groupKey,
		GroupProperties:    groupProperties,
	}
}

// Helper function to create a group event
func NewGroupEvent(distinctID, groupType, groupKey string, groupProperties map[string]interface{}) GroupEvent {
	return GroupEvent{
		DistinctID:      distinctID,
		GroupType:       groupType,
		GroupKey:        groupKey,
		GroupProperties: groupProperties,
	}
}
