package consumer

import (
	"context"
	"testing"
	"time"

	"github.com/rabbitmq/amqp091-go"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

func TestValidateAndParse(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{})
	consumer := &Consumer{
		logger: logger,
	}

	tests := []struct {
		name        string
		msgBody     string
		msgID       string
		corrID      string
		wantErr     bool
		errContains string
		validateMsg func(*testing.T, *entities.WorkflowMessage)
	}{
		{
			name: "valid message with all fields",
			msgBody: `{
				"table_instance_id": "123e4567-e89b-12d3-a456-426614174000",
				"job_id": "job-123",
				"user_id": "user-456",
				"organization_id": "org-789",
				"workspace_id": "ws-abc",
				"event_type": "workflow.execute",
				"inputs": {"key": "value"}
			}`,
			msgID:   "msg-001",
			corrID:  "corr-001",
			wantErr: false,
			validateMsg: func(t *testing.T, msg *entities.WorkflowMessage) {
				if msg.EventPayload.TableInstanceID != "123e4567-e89b-12d3-a456-426614174000" {
					t.Errorf("TableInstanceID = %q, want %q", msg.EventPayload.TableInstanceID, "123e4567-e89b-12d3-a456-426614174000")
				}
				if msg.EventPayload.JobId != "job-123" {
					t.Errorf("JobId = %q, want %q", msg.EventPayload.JobId, "job-123")
				}
				if msg.EventConfig.CorrelationID != "corr-001" {
					t.Errorf("CorrelationID = %q, want %q", msg.EventConfig.CorrelationID, "corr-001")
				}
			},
		},
		{
			name: "valid message with timestamp set",
			msgBody: `{
				"table_instance_id": "123e4567-e89b-12d3-a456-426614174000",
				"job_id": "job-123",
				"user_id": "user-456",
				"organization_id": "org-789",
				"workspace_id": "ws-abc",
				"event_type": "workflow.execute",
				"timestamp": "2024-01-01T00:00:00Z"
			}`,
			msgID:   "msg-002",
			wantErr: false,
			validateMsg: func(t *testing.T, msg *entities.WorkflowMessage) {
				if msg.EventPayload.Timestamp.IsZero() {
					t.Error("Timestamp should not be zero")
				}
			},
		},
		{
			name: "message without timestamp - should set default",
			msgBody: `{
				"table_instance_id": "123e4567-e89b-12d3-a456-426614174000",
				"job_id": "job-123",
				"user_id": "user-456",
				"organization_id": "org-789",
				"workspace_id": "ws-abc",
				"event_type": "workflow.execute"
			}`,
			msgID:   "msg-003",
			wantErr: false,
			validateMsg: func(t *testing.T, msg *entities.WorkflowMessage) {
				if msg.EventPayload.Timestamp.IsZero() {
					t.Error("Timestamp should be set to default (now)")
				}
			},
		},
		{
			name:        "invalid JSON",
			msgBody:     `{invalid json`,
			msgID:       "msg-004",
			wantErr:     true,
			errContains: "",
		},
		{
			name: "missing required field - table_instance_id",
			msgBody: `{
				"job_id": "job-123",
				"user_id": "user-456",
				"organization_id": "org-789",
				"workspace_id": "ws-abc",
				"event_type": "workflow.execute"
			}`,
			msgID:       "msg-005",
			wantErr:     true,
			errContains: "validation failed",
		},
		{
			name: "missing required field - job_id",
			msgBody: `{
				"table_instance_id": "123e4567-e89b-12d3-a456-426614174000",
				"user_id": "user-456",
				"organization_id": "org-789",
				"workspace_id": "ws-abc",
				"event_type": "workflow.execute"
			}`,
			msgID:       "msg-006",
			wantErr:     true,
			errContains: "validation failed",
		},
		{
			name: "missing required field - user_id",
			msgBody: `{
				"table_instance_id": "123e4567-e89b-12d3-a456-426614174000",
				"job_id": "job-123",
				"organization_id": "org-789",
				"workspace_id": "ws-abc",
				"event_type": "workflow.execute"
			}`,
			msgID:       "msg-007",
			wantErr:     true,
			errContains: "validation failed",
		},
		{
			name: "redelivered message",
			msgBody: `{
				"table_instance_id": "123e4567-e89b-12d3-a456-426614174000",
				"job_id": "job-123",
				"user_id": "user-456",
				"organization_id": "org-789",
				"workspace_id": "ws-abc",
				"event_type": "workflow.execute"
			}`,
			msgID:   "msg-008",
			wantErr: false,
			validateMsg: func(t *testing.T, msg *entities.WorkflowMessage) {
				if !msg.EventConfig.Redelivered {
					t.Error("Redelivered should be true")
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()

			// Create mock AMQP delivery
			delivery := amqp091.Delivery{
				Body:          []byte(tt.msgBody),
				MessageId:     tt.msgID,
				CorrelationId: tt.corrID,
				DeliveryTag:   12345,
				Redelivered:   tt.name == "redelivered message",
			}

			result, err := consumer.validateAndParse(ctx, delivery)

			if tt.wantErr {
				if err == nil {
					t.Error("validateAndParse() expected error, got nil")
				} else if tt.errContains != "" && !contains(err.Error(), tt.errContains) {
					t.Errorf("validateAndParse() error = %q, want to contain %q", err.Error(), tt.errContains)
				}
				return
			}

			if err != nil {
				t.Errorf("validateAndParse() unexpected error: %v", err)
				return
			}

			if result == nil {
				t.Fatal("validateAndParse() returned nil result")
			}

			// Verify EventConfig is set
			if result.EventConfig == nil {
				t.Fatal("EventConfig should not be nil")
			}

			if result.EventConfig.DeliveryTag != 12345 {
				t.Errorf("DeliveryTag = %d, want 12345", result.EventConfig.DeliveryTag)
			}

			if result.EventConfig.ReceivedAt.IsZero() {
				t.Error("ReceivedAt should be set")
			}

			// Run custom validation if provided
			if tt.validateMsg != nil {
				tt.validateMsg(t, result)
			}
		})
	}
}

func TestValidateAndParse_EventConfigFields(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{})
	consumer := &Consumer{
		logger: logger,
	}

	ctx := context.Background()
	msgBody := `{
		"table_instance_id": "123e4567-e89b-12d3-a456-426614174000",
		"job_id": "job-123",
		"user_id": "user-456",
		"organization_id": "org-789",
		"workspace_id": "ws-abc",
		"event_type": "workflow.execute"
	}`

	delivery := amqp091.Delivery{
		Body:          []byte(msgBody),
		MessageId:     "msg-test",
		CorrelationId: "corr-test",
		DeliveryTag:   99999,
		Redelivered:   true,
	}

	result, err := consumer.validateAndParse(ctx, delivery)
	if err != nil {
		t.Fatalf("validateAndParse() error = %v", err)
	}

	// Test all EventConfig fields
	if result.EventConfig.DeliveryTag != 99999 {
		t.Errorf("DeliveryTag = %d, want 99999", result.EventConfig.DeliveryTag)
	}

	if !result.EventConfig.Redelivered {
		t.Error("Redelivered should be true")
	}

	if result.EventConfig.CorrelationID != "corr-test" {
		t.Errorf("CorrelationID = %q, want %q", result.EventConfig.CorrelationID, "corr-test")
	}

	if result.EventConfig.ReceivedAt.IsZero() {
		t.Error("ReceivedAt should not be zero")
	}

	// ReceivedAt should be very recent (within last 5 seconds)
	timeSinceReceived := time.Since(result.EventConfig.ReceivedAt)
	if timeSinceReceived > 5*time.Second {
		t.Errorf("ReceivedAt is too old: %v", timeSinceReceived)
	}
}

// Helper function to check if string contains substring
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(substr) == 0 ||
		(len(s) > 0 && len(substr) > 0 && findSubstring(s, substr)))
}

func findSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
