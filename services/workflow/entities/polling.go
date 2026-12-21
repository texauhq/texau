package entities

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// SuccessCondition defines conditions for job success
type SuccessCondition struct {
	StatusPath   string `json:"statusPath"`   // JSONPath to check job status
	SuccessValue string `json:"successValue"` // Value indicating success
}

// FailureCondition defines conditions for job failure
type FailureCondition struct {
	StatusPath    string   `json:"statusPath"`    // JSONPath to check job status
	FailureValues []string `json:"failureValues"` // Values indicating failure
}

// PollingConfig defines configuration for async job polling
type PollingConfig struct {
	Enabled            bool              `json:"enabled"`            // Whether polling is enabled
	IdPath             string            `json:"idPath"`             // JSONPath to extract job ID from initial response
	PollingUrl         string            `json:"pollingUrl"`         // URL for polling (can contain {{id}} placeholder)
	PollingMethod      string            `json:"pollingMethod"`      // HTTP method for polling (default: GET)
	PollingQueryParam  string            `json:"pollingQueryParam"`  // Query parameter name for job ID (e.g., "id")
	PollingInterval    int               `json:"pollingInterval"`    // Interval between polls in ms (default: 2000)
	MaxPollingAttempts int               `json:"maxPollingAttempts"` // Maximum poll attempts (default: 30)
	SuccessCondition   *SuccessCondition `json:"successCondition"`   // Conditions for job success
	FailureCondition   *FailureCondition `json:"failureCondition"`   // Conditions for job failure
	DataPath           string            `json:"dataPath"`           // JSONPath to extract final data from completed job
	PollHeaders        map[string]string `json:"pollHeaders"`        // Additional headers for poll requests (optional)
	PollBody           interface{}       `json:"pollBody"`           // Request body for poll requests (optional, for POST/PUT)
	TimeoutMs          int               `json:"timeoutMs"`          // Total timeout in ms (default: 60000)
}

// ParsePollingConfig parses a JSON string into PollingConfig
func ParsePollingConfig(jsonStr string) (*PollingConfig, error) {
	if jsonStr == "" {
		return nil, fmt.Errorf("polling config is empty")
	}

	var config PollingConfig
	if err := json.Unmarshal([]byte(jsonStr), &config); err != nil {
		return nil, fmt.Errorf("failed to parse polling config: %w", err)
	}

	return &config, nil
}

// SetDefaults sets default values for optional fields
func (pc *PollingConfig) SetDefaults() {
	if pc.PollingMethod == "" {
		pc.PollingMethod = "GET"
	}
	if pc.PollingInterval == 0 {
		pc.PollingInterval = 2000 // 2 seconds
	}
	if pc.MaxPollingAttempts == 0 {
		pc.MaxPollingAttempts = 10 // 10 attempts
	}
	if pc.TimeoutMs == 0 {
		pc.TimeoutMs = 60000 // 60 seconds
	}
}

// Validate validates the polling configuration
func (pc *PollingConfig) Validate() error {
	if !pc.Enabled {
		return fmt.Errorf("polling is not enabled")
	}
	if pc.IdPath == "" {
		return fmt.Errorf("idPath is required")
	}
	if pc.PollingUrl == "" {
		return fmt.Errorf("pollingUrl is required")
	}

	// Validate success condition
	if pc.SuccessCondition == nil {
		return fmt.Errorf("successCondition is required")
	}
	if pc.SuccessCondition.StatusPath == "" {
		return fmt.Errorf("successCondition.statusPath is required")
	}
	if pc.SuccessCondition.SuccessValue == "" {
		return fmt.Errorf("successCondition.successValue is required")
	}

	// Validate failure condition (optional)
	if pc.FailureCondition != nil {
		if pc.FailureCondition.StatusPath == "" {
			return fmt.Errorf("failureCondition.statusPath is required when failureCondition is provided")
		}
		if len(pc.FailureCondition.FailureValues) == 0 {
			return fmt.Errorf("failureCondition.failureValues must have at least one value")
		}
	}

	if pc.PollingInterval < 100 {
		return fmt.Errorf("pollingInterval must be >= 100ms")
	}
	if pc.MaxPollingAttempts > 1000 {
		return fmt.Errorf("maxPollingAttempts must be <= 1000")
	}
	if pc.TimeoutMs > 600000 {
		return fmt.Errorf("timeoutMs must be <= 600000ms (10 minutes)")
	}

	return nil
}

// GetPollInterval returns the poll interval as time.Duration
func (pc *PollingConfig) GetPollInterval() time.Duration {
	return time.Duration(pc.PollingInterval) * time.Millisecond
}

// GetTimeout returns the total timeout as time.Duration
func (pc *PollingConfig) GetTimeout() time.Duration {
	return time.Duration(pc.TimeoutMs) * time.Millisecond
}

// BuildPollURL builds the poll URL, handling both URL placeholders and query parameters
func (pc *PollingConfig) BuildPollURL(jobID string) string {
	url := pc.PollingUrl

	// Replace placeholders like {{id}} or {{jobId}} in the URL
	url = strings.ReplaceAll(url, "{{id}}", jobID)
	url = strings.ReplaceAll(url, "{{jobId}}", jobID)

	// If pollingQueryParam is specified, we'll add it as a query parameter
	// This is handled in buildPollRequest method, so just return the base URL here
	return url
}

// IsCompletionStatus checks if the status indicates completion
func (pc *PollingConfig) IsCompletionStatus(status string) bool {
	if pc.SuccessCondition == nil {
		return false
	}
	return strings.EqualFold(status, pc.SuccessCondition.SuccessValue)
}

// IsFailureStatus checks if the status indicates failure
func (pc *PollingConfig) IsFailureStatus(status string) bool {
	if pc.FailureCondition == nil {
		return false
	}
	for _, v := range pc.FailureCondition.FailureValues {
		if strings.EqualFold(status, v) {
			return true
		}
	}
	return false
}

// GetStatusPath returns the status path from either success or failure condition
func (pc *PollingConfig) GetStatusPath() string {
	if pc.SuccessCondition != nil && pc.SuccessCondition.StatusPath != "" {
		return pc.SuccessCondition.StatusPath
	}
	if pc.FailureCondition != nil && pc.FailureCondition.StatusPath != "" {
		return pc.FailureCondition.StatusPath
	}
	return ""
}
