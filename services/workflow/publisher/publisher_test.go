package publisher

import (
	"testing"

	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

func TestNewPublisher(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{})
	config := &entities.Config{
		RabbitMQNotificationQueue: "test-notification-queue",
	}

	publisher := NewPublisher(nil, config, logger)

	if publisher == nil {
		t.Fatal("NewPublisher() returned nil")
	}
}

func TestFormatMessage(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{})
	config := &entities.Config{}
	publisher := &NotificationPublisher{
		logger: logger,
		config: config,
	}

	tests := []struct {
		name     string
		status   string
		jobID    string
		expected string
	}{
		{
			name:     "completed status",
			status:   entities.JobStatusCompleted,
			jobID:    "job-123",
			expected: "Your scheduled job job-123 has completed successfully.",
		},
		{
			name:     "failed status",
			status:   entities.JobStatusFailed,
			jobID:    "job-456",
			expected: "Your scheduled job job-456 has failed.",
		},
		{
			name:     "running status",
			status:   "running",
			jobID:    "job-789",
			expected: "Your scheduled job job-789 status: running",
		},
		{
			name:     "pending status",
			status:   "pending",
			jobID:    "job-abc",
			expected: "Your scheduled job job-abc status: pending",
		},
		{
			name:     "empty status",
			status:   "",
			jobID:    "job-def",
			expected: "Your scheduled job job-def status: ",
		},
		{
			name:     "custom status",
			status:   "processing",
			jobID:    "job-xyz",
			expected: "Your scheduled job job-xyz status: processing",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := publisher.formatMessage(tt.status, tt.jobID)
			if result != tt.expected {
				t.Errorf("formatMessage() = %q, want %q", result, tt.expected)
			}
		})
	}
}
