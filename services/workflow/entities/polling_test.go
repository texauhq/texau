package entities

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestParsePollingConfig(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		expectError bool
	}{
		{
			name: "valid polling config",
			input: `{
				"enabled": true,
				"idPath": "$.jobId",
				"pollingUrl": "https://api.example.com/jobs/{{id}}",
				"successCondition": {
					"statusPath": "$.status",
					"successValue": "completed"
				}
			}`,
			expectError: false,
		},
		{
			name:        "empty config",
			input:       "",
			expectError: true,
		},
		{
			name:        "invalid JSON",
			input:       `{invalid json}`,
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := ParsePollingConfig(tt.input)
			if tt.expectError {
				assert.Error(t, err)
				assert.Nil(t, result)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, result)
			}
		})
	}
}

func TestPollingConfig_SetDefaults(t *testing.T) {
	tests := []struct {
		name     string
		config   *PollingConfig
		validate func(*testing.T, *PollingConfig)
	}{
		{
			name:   "empty config sets defaults",
			config: &PollingConfig{},
			validate: func(t *testing.T, pc *PollingConfig) {
				assert.Equal(t, "GET", pc.PollingMethod)
				assert.Equal(t, 2000, pc.PollingInterval)
				assert.Equal(t, 10, pc.MaxPollingAttempts)
				assert.Equal(t, 60000, pc.TimeoutMs)
			},
		},
		{
			name: "existing values not overridden",
			config: &PollingConfig{
				PollingMethod:      "POST",
				PollingInterval:    5000,
				MaxPollingAttempts: 20,
				TimeoutMs:          120000,
			},
			validate: func(t *testing.T, pc *PollingConfig) {
				assert.Equal(t, "POST", pc.PollingMethod)
				assert.Equal(t, 5000, pc.PollingInterval)
				assert.Equal(t, 20, pc.MaxPollingAttempts)
				assert.Equal(t, 120000, pc.TimeoutMs)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.config.SetDefaults()
			tt.validate(t, tt.config)
		})
	}
}

func TestPollingConfig_Validate(t *testing.T) {
	tests := []struct {
		name        string
		config      *PollingConfig
		expectError bool
		errorMsg    string
	}{
		{
			name: "valid config",
			config: &PollingConfig{
				Enabled:    true,
				IdPath:     "$.jobId",
				PollingUrl: "https://api.example.com/jobs/{{id}}",
				SuccessCondition: &SuccessCondition{
					StatusPath:   "$.status",
					SuccessValue: "completed",
				},
				PollingInterval: 2000,
				TimeoutMs:       60000,
			},
			expectError: false,
		},
		{
			name: "disabled polling",
			config: &PollingConfig{
				Enabled: false,
			},
			expectError: true,
			errorMsg:    "polling is not enabled",
		},
		{
			name: "missing idPath",
			config: &PollingConfig{
				Enabled:    true,
				IdPath:     "",
				PollingUrl: "https://api.example.com/jobs",
			},
			expectError: true,
			errorMsg:    "idPath is required",
		},
		{
			name: "missing pollingUrl",
			config: &PollingConfig{
				Enabled:    true,
				IdPath:     "$.jobId",
				PollingUrl: "",
			},
			expectError: true,
			errorMsg:    "pollingUrl is required",
		},
		{
			name: "missing successCondition",
			config: &PollingConfig{
				Enabled:          true,
				IdPath:           "$.jobId",
				PollingUrl:       "https://api.example.com/jobs",
				SuccessCondition: nil,
			},
			expectError: true,
			errorMsg:    "successCondition is required",
		},
		{
			name: "missing successCondition statusPath",
			config: &PollingConfig{
				Enabled:    true,
				IdPath:     "$.jobId",
				PollingUrl: "https://api.example.com/jobs",
				SuccessCondition: &SuccessCondition{
					StatusPath:   "",
					SuccessValue: "completed",
				},
			},
			expectError: true,
			errorMsg:    "successCondition.statusPath is required",
		},
		{
			name: "missing successCondition successValue",
			config: &PollingConfig{
				Enabled:    true,
				IdPath:     "$.jobId",
				PollingUrl: "https://api.example.com/jobs",
				SuccessCondition: &SuccessCondition{
					StatusPath:   "$.status",
					SuccessValue: "",
				},
			},
			expectError: true,
			errorMsg:    "successCondition.successValue is required",
		},
		{
			name: "invalid polling interval too low",
			config: &PollingConfig{
				Enabled:    true,
				IdPath:     "$.jobId",
				PollingUrl: "https://api.example.com/jobs",
				SuccessCondition: &SuccessCondition{
					StatusPath:   "$.status",
					SuccessValue: "completed",
				},
				PollingInterval: 50,
			},
			expectError: true,
			errorMsg:    "pollingInterval must be >= 100ms",
		},
		{
			name: "invalid max polling attempts too high",
			config: &PollingConfig{
				Enabled:    true,
				IdPath:     "$.jobId",
				PollingUrl: "https://api.example.com/jobs",
				SuccessCondition: &SuccessCondition{
					StatusPath:   "$.status",
					SuccessValue: "completed",
				},
				PollingInterval:    2000,
				MaxPollingAttempts: 1001,
			},
			expectError: true,
			errorMsg:    "maxPollingAttempts must be <= 1000",
		},
		{
			name: "invalid timeout too high",
			config: &PollingConfig{
				Enabled:    true,
				IdPath:     "$.jobId",
				PollingUrl: "https://api.example.com/jobs",
				SuccessCondition: &SuccessCondition{
					StatusPath:   "$.status",
					SuccessValue: "completed",
				},
				PollingInterval: 2000,
				TimeoutMs:       600001,
			},
			expectError: true,
			errorMsg:    "timeoutMs must be <= 600000ms",
		},
		{
			name: "failure condition missing statusPath",
			config: &PollingConfig{
				Enabled:    true,
				IdPath:     "$.jobId",
				PollingUrl: "https://api.example.com/jobs",
				SuccessCondition: &SuccessCondition{
					StatusPath:   "$.status",
					SuccessValue: "completed",
				},
				FailureCondition: &FailureCondition{
					StatusPath:    "",
					FailureValues: []string{"failed"},
				},
			},
			expectError: true,
			errorMsg:    "failureCondition.statusPath is required",
		},
		{
			name: "failure condition empty failure values",
			config: &PollingConfig{
				Enabled:    true,
				IdPath:     "$.jobId",
				PollingUrl: "https://api.example.com/jobs",
				SuccessCondition: &SuccessCondition{
					StatusPath:   "$.status",
					SuccessValue: "completed",
				},
				FailureCondition: &FailureCondition{
					StatusPath:    "$.status",
					FailureValues: []string{},
				},
			},
			expectError: true,
			errorMsg:    "failureCondition.failureValues must have at least one value",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Validate()
			if tt.expectError {
				assert.Error(t, err)
				if tt.errorMsg != "" {
					assert.Contains(t, err.Error(), tt.errorMsg)
				}
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestPollingConfig_GetPollInterval(t *testing.T) {
	config := &PollingConfig{
		PollingInterval: 5000,
	}
	expected := 5 * time.Second
	assert.Equal(t, expected, config.GetPollInterval())
}

func TestPollingConfig_GetTimeout(t *testing.T) {
	config := &PollingConfig{
		TimeoutMs: 120000,
	}
	expected := 120 * time.Second
	assert.Equal(t, expected, config.GetTimeout())
}

func TestPollingConfig_BuildPollURL(t *testing.T) {
	tests := []struct {
		name     string
		config   *PollingConfig
		jobID    string
		expected string
	}{
		{
			name: "URL with {{id}} placeholder",
			config: &PollingConfig{
				PollingUrl: "https://api.example.com/jobs/{{id}}/status",
			},
			jobID:    "job-123",
			expected: "https://api.example.com/jobs/job-123/status",
		},
		{
			name: "URL with {{jobId}} placeholder",
			config: &PollingConfig{
				PollingUrl: "https://api.example.com/status/{{jobId}}",
			},
			jobID:    "job-456",
			expected: "https://api.example.com/status/job-456",
		},
		{
			name: "URL with multiple placeholders",
			config: &PollingConfig{
				PollingUrl: "https://api.example.com/{{id}}/status/{{id}}",
			},
			jobID:    "job-789",
			expected: "https://api.example.com/job-789/status/job-789",
		},
		{
			name: "URL without placeholders",
			config: &PollingConfig{
				PollingUrl: "https://api.example.com/status",
			},
			jobID:    "job-123",
			expected: "https://api.example.com/status",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.config.BuildPollURL(tt.jobID)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestPollingConfig_IsCompletionStatus(t *testing.T) {
	tests := []struct {
		name     string
		config   *PollingConfig
		status   string
		expected bool
	}{
		{
			name: "matching status",
			config: &PollingConfig{
				SuccessCondition: &SuccessCondition{
					SuccessValue: "completed",
				},
			},
			status:   "completed",
			expected: true,
		},
		{
			name: "matching status case insensitive",
			config: &PollingConfig{
				SuccessCondition: &SuccessCondition{
					SuccessValue: "COMPLETED",
				},
			},
			status:   "completed",
			expected: true,
		},
		{
			name: "non-matching status",
			config: &PollingConfig{
				SuccessCondition: &SuccessCondition{
					SuccessValue: "completed",
				},
			},
			status:   "pending",
			expected: false,
		},
		{
			name: "nil success condition",
			config: &PollingConfig{
				SuccessCondition: nil,
			},
			status:   "completed",
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.config.IsCompletionStatus(tt.status)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestPollingConfig_IsFailureStatus(t *testing.T) {
	tests := []struct {
		name     string
		config   *PollingConfig
		status   string
		expected bool
	}{
		{
			name: "matching failure status",
			config: &PollingConfig{
				FailureCondition: &FailureCondition{
					FailureValues: []string{"failed", "error"},
				},
			},
			status:   "failed",
			expected: true,
		},
		{
			name: "matching failure status case insensitive",
			config: &PollingConfig{
				FailureCondition: &FailureCondition{
					FailureValues: []string{"FAILED", "ERROR"},
				},
			},
			status:   "failed",
			expected: true,
		},
		{
			name: "non-matching failure status",
			config: &PollingConfig{
				FailureCondition: &FailureCondition{
					FailureValues: []string{"failed", "error"},
				},
			},
			status:   "pending",
			expected: false,
		},
		{
			name: "nil failure condition",
			config: &PollingConfig{
				FailureCondition: nil,
			},
			status:   "failed",
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.config.IsFailureStatus(tt.status)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestPollingConfig_GetStatusPath(t *testing.T) {
	tests := []struct {
		name     string
		config   *PollingConfig
		expected string
	}{
		{
			name: "get status path from success condition",
			config: &PollingConfig{
				SuccessCondition: &SuccessCondition{
					StatusPath: "$.status",
				},
			},
			expected: "$.status",
		},
		{
			name: "get status path from failure condition",
			config: &PollingConfig{
				SuccessCondition: nil,
				FailureCondition: &FailureCondition{
					StatusPath: "$.result.status",
				},
			},
			expected: "$.result.status",
		},
		{
			name: "success condition takes precedence",
			config: &PollingConfig{
				SuccessCondition: &SuccessCondition{
					StatusPath: "$.status",
				},
				FailureCondition: &FailureCondition{
					StatusPath: "$.result.status",
				},
			},
			expected: "$.status",
		},
		{
			name: "no status path",
			config: &PollingConfig{
				SuccessCondition: nil,
				FailureCondition: nil,
			},
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.config.GetStatusPath()
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestPollingConfig_CompleteFlow(t *testing.T) {
	// Test a complete polling configuration flow
	jsonConfig := `{
		"enabled": true,
		"idPath": "$.data.jobId",
		"pollingUrl": "https://api.example.com/jobs/{{id}}/status",
		"pollingMethod": "GET",
		"pollingInterval": 3000,
		"maxPollingAttempts": 15,
		"successCondition": {
			"statusPath": "$.data.status",
			"successValue": "completed"
		},
		"failureCondition": {
			"statusPath": "$.data.status",
			"failureValues": ["failed", "error", "cancelled"]
		},
		"dataPath": "$.data.result",
		"timeoutMs": 90000
	}`

	config, err := ParsePollingConfig(jsonConfig)
	assert.NoError(t, err)
	assert.NotNil(t, config)

	// Set defaults (should not override existing values)
	config.SetDefaults()
	assert.Equal(t, "GET", config.PollingMethod)
	assert.Equal(t, 3000, config.PollingInterval)
	assert.Equal(t, 15, config.MaxPollingAttempts)
	assert.Equal(t, 90000, config.TimeoutMs)

	// Validate configuration
	err = config.Validate()
	assert.NoError(t, err)

	// Test URL building
	url := config.BuildPollURL("job-12345")
	assert.Equal(t, "https://api.example.com/jobs/job-12345/status", url)

	// Test status checks
	assert.True(t, config.IsCompletionStatus("completed"))
	assert.False(t, config.IsCompletionStatus("pending"))
	assert.True(t, config.IsFailureStatus("failed"))
	assert.True(t, config.IsFailureStatus("error"))
	assert.False(t, config.IsFailureStatus("running"))

	// Test durations
	assert.Equal(t, 3*time.Second, config.GetPollInterval())
	assert.Equal(t, 90*time.Second, config.GetTimeout())

	// Test status path
	assert.Equal(t, "$.data.status", config.GetStatusPath())
}
