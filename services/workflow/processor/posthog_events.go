package workflow

import (
	"context"
	"time"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/posthog"
)

func creditsToDisplayUnits(milicredits int) float64 {
	return float64(milicredits) / 1000
}

// PostHog Event Tracking Functions for Workflow Service
// This file contains PostHog event tracking functions specific to workflow execution
// Each function represents a feature usage event during workflow processing

// ============================================================================
// CORE FEATURE USAGE EVENTS
// ============================================================================

// TrackFormulaColumnUsed tracks when a formula column is used
func (we *WorkflowExecutor) TrackFormulaColumnUsed(ctx context.Context, userID, workspaceID, jobID, tableInstanceID, formulaType string, rowsProcessed int) error {
	if we.postHogClient == nil {
		// PostHog client not initialized, skip tracking
		return nil
	}

	timestamp := time.Now().UTC()

	return we.postHogClient.Capture(ctx, posthog.CaptureEvent{
		DistinctID: userID,
		Event:      "Formula Column Used",
		Properties: map[string]interface{}{
			"formula_type":      formulaType,
			"rows_processed":    rowsProcessed,
			"table_instance_id": tableInstanceID,
			"job_id":            jobID,
		},
		Context: map[string]interface{}{
			"group_id":  workspaceID,
			"timestamp": timestamp.Format(time.RFC3339),
		},
		Timestamp: &timestamp,
	})
}

// TrackAIColumnUsed tracks when an AI column is used
func (we *WorkflowExecutor) TrackAIColumnUsed(ctx context.Context, userID, workspaceID, jobID, tableInstanceID, promptID string, rowsProcessed, creditsConsumed int) error {
	if we.postHogClient == nil {
		// PostHog client not initialized, skip tracking
		return nil
	}

	timestamp := time.Now().UTC()

	return we.postHogClient.Capture(ctx, posthog.CaptureEvent{
		DistinctID: userID,
		Event:      "AI Column Used",
		Properties: map[string]interface{}{
			"prompt_id":         promptID,
			"rows_processed":    rowsProcessed,
			"credits_consumed":  creditsToDisplayUnits(creditsConsumed),
			"table_instance_id": tableInstanceID,
			"job_id":            jobID,
		},
		Context: map[string]interface{}{
			"group_id":  workspaceID,
			"timestamp": timestamp.Format(time.RFC3339),
		},
		Timestamp: &timestamp,
	})
}

// TrackEnricherColumnUsed tracks when an enricher column is used
func (we *WorkflowExecutor) TrackEnricherColumnUsed(ctx context.Context, userID, workspaceID, jobID, tableInstanceID, enrichmentType, actionID string, recordsEnriched, creditsConsumed int) error {
	if we.postHogClient == nil {
		// PostHog client not initialized, skip tracking
		return nil
	}

	timestamp := time.Now().UTC()

	return we.postHogClient.Capture(ctx, posthog.CaptureEvent{
		DistinctID: userID,
		Event:      "Enricher Column Used",
		Properties: map[string]interface{}{
			"enrichment_type":   enrichmentType,
			"action_id":         actionID,
			"records_enriched":  recordsEnriched,
			"credits_consumed":  creditsToDisplayUnits(creditsConsumed),
			"table_instance_id": tableInstanceID,
			"job_id":            jobID,
		},
		Context: map[string]interface{}{
			"group_id":  workspaceID,
			"timestamp": timestamp.Format(time.RFC3339),
		},
		Timestamp: &timestamp,
	})
}

// TrackHttpEndpointUsed tracks when an HTTP endpoint column is used
func (we *WorkflowExecutor) TrackHttpEndpointUsed(ctx context.Context, userID, workspaceID, jobID, tableInstanceID, endpointURL string, recordsProcessed, statusCode int) error {
	if we.postHogClient == nil {
		// PostHog client not initialized, skip tracking
		return nil
	}

	timestamp := time.Now().UTC()

	return we.postHogClient.Capture(ctx, posthog.CaptureEvent{
		DistinctID: userID,
		Event:      "HTTP Endpoint Used",
		Properties: map[string]interface{}{
			"endpoint_url":      endpointURL,
			"records_processed": recordsProcessed,
			"status_code":       statusCode,
			"table_instance_id": tableInstanceID,
			"job_id":            jobID,
		},
		Context: map[string]interface{}{
			"group_id":  workspaceID,
			"timestamp": timestamp.Format(time.RFC3339),
		},
		Timestamp: &timestamp,
	})
}

// ============================================================================
// CRM & WEBHOOK EVENTS
// ============================================================================

// TrackSyncToCRMUsed tracks when data is synced to a CRM
func (we *WorkflowExecutor) TrackSyncToCRMUsed(ctx context.Context, userID, workspaceID, jobID, tableInstanceID, crmProvider string, recordsSynced int, syncDirection string) error {
	if we.postHogClient == nil {
		// PostHog client not initialized, skip tracking
		return nil
	}

	timestamp := time.Now().UTC()

	return we.postHogClient.Capture(ctx, posthog.CaptureEvent{
		DistinctID: userID,
		Event:      "Sync to CRM Used",
		Properties: map[string]interface{}{
			"crm_provider":      crmProvider,
			"records_synced":    recordsSynced,
			"sync_direction":    syncDirection,
			"table_instance_id": tableInstanceID,
			"job_id":            jobID,
		},
		Context: map[string]interface{}{
			"group_id":  workspaceID,
			"timestamp": timestamp.Format(time.RFC3339),
		},
		Timestamp: &timestamp,
	})
}

// TrackWebhookIncomingReceived tracks when an incoming webhook is received
func (we *WorkflowExecutor) TrackWebhookIncomingReceived(ctx context.Context, userID, workspaceID, jobID, tableInstanceID, webhookSource string, recordsReceived int, payloadSizeKB float64) error {
	if we.postHogClient == nil {
		// PostHog client not initialized, skip tracking
		return nil
	}

	timestamp := time.Now().UTC()

	return we.postHogClient.Capture(ctx, posthog.CaptureEvent{
		DistinctID: userID,
		Event:      "Webhook Incoming Received",
		Properties: map[string]interface{}{
			"webhook_source":    webhookSource,
			"records_received":  recordsReceived,
			"payload_size_kb":   payloadSizeKB,
			"table_instance_id": tableInstanceID,
			"job_id":            jobID,
		},
		Context: map[string]interface{}{
			"group_id":  workspaceID,
			"timestamp": timestamp.Format(time.RFC3339),
		},
		Timestamp: &timestamp,
	})
}

// TrackWebhookOutgoingSent tracks when an outgoing webhook is sent
func (we *WorkflowExecutor) TrackWebhookOutgoingSent(ctx context.Context, userID, workspaceID, jobID, tableInstanceID, webhookDestination, provider string, recordsSent int, statusCode int) error {
	if we.postHogClient == nil {
		// PostHog client not initialized, skip tracking
		return nil
	}

	timestamp := time.Now().UTC()

	return we.postHogClient.Capture(ctx, posthog.CaptureEvent{
		DistinctID: userID,
		Event:      "Webhook Outgoing Sent",
		Properties: map[string]interface{}{
			"webhook_destination": webhookDestination,
			"provider":            provider,
			"records_sent":        recordsSent,
			"status_code":         statusCode,
			"table_instance_id":   tableInstanceID,
			"job_id":              jobID,
		},
		Context: map[string]interface{}{
			"group_id":  workspaceID,
			"timestamp": timestamp.Format(time.RFC3339),
		},
		Timestamp: &timestamp,
	})
}

// ============================================================================
// JOB EXECUTION EVENTS
// ============================================================================

// TrackJobStarted tracks when a workflow job starts execution
func (we *WorkflowExecutor) TrackJobStarted(ctx context.Context, userID, workspaceID, jobID, tableInstanceID, triggerType string, totalRows int) error {
	if we.postHogClient == nil {
		// PostHog client not initialized, skip tracking
		return nil
	}

	timestamp := time.Now().UTC()

	return we.postHogClient.Capture(ctx, posthog.CaptureEvent{
		DistinctID: userID,
		Event:      "Job Started",
		Properties: map[string]interface{}{
			"job_id":            jobID,
			"table_instance_id": tableInstanceID,
			"total_rows":        totalRows,
			"trigger_type":      triggerType, // "scheduled" or "manual"
		},
		Context: map[string]interface{}{
			"group_id":  workspaceID,
			"timestamp": timestamp.Format(time.RFC3339),
		},
		Timestamp: &timestamp,
	})
}

// TrackJobCompleted tracks when a workflow job completes successfully
func (we *WorkflowExecutor) TrackJobCompleted(ctx context.Context, userID, workspaceID, jobID, tableInstanceID, triggerType string, totalRows, successfulRows int, durationSeconds int, creditsConsumed int) error {
	if we.postHogClient == nil {
		// PostHog client not initialized, skip tracking
		return nil
	}

	timestamp := time.Now().UTC()

	return we.postHogClient.Capture(ctx, posthog.CaptureEvent{
		DistinctID: userID,
		Event:      "Job Completed",
		Properties: map[string]interface{}{
			"job_id":            jobID,
			"table_instance_id": tableInstanceID,
			"total_rows":        totalRows,
			"successful_rows":   successfulRows,
			"duration_seconds":  durationSeconds,
			"credits_consumed":  creditsToDisplayUnits(creditsConsumed),
			"trigger_type":      triggerType, // "scheduled" or "manual"
		},
		Context: map[string]interface{}{
			"group_id":  workspaceID,
			"timestamp": timestamp.Format(time.RFC3339),
		},
		Timestamp: &timestamp,
	})
}

// TrackJobFailed tracks when a workflow job fails
func (we *WorkflowExecutor) TrackJobFailed(ctx context.Context, userID, workspaceID, jobID, tableInstanceID, triggerType, failureReason string, totalRows, processedRows int, creditsConsumed int) error {
	if we.postHogClient == nil {
		// PostHog client not initialized, skip tracking
		return nil
	}

	timestamp := time.Now().UTC()

	return we.postHogClient.Capture(ctx, posthog.CaptureEvent{
		DistinctID: userID,
		Event:      "Job Failed",
		Properties: map[string]interface{}{
			"job_id":            jobID,
			"table_instance_id": tableInstanceID,
			"failure_reason":    failureReason,
			"total_rows":        totalRows,
			"processed_rows":    processedRows,
			"credits_consumed":  creditsToDisplayUnits(creditsConsumed),
			"trigger_type":      triggerType, // "scheduled" or "manual"
		},
		Context: map[string]interface{}{
			"group_id":  workspaceID,
			"timestamp": timestamp.Format(time.RFC3339),
		},
		Timestamp: &timestamp,
	})
}
