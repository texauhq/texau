package utils

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseRetryAfter(t *testing.T) {
	tests := []struct {
		name       string
		header     string
		defaultSec int
		expected   int
	}{
		{
			name:       "integer seconds",
			header:     "5",
			defaultSec: 10,
			expected:   5,
		},
		{
			name:       "zero means retry immediately",
			header:     "0",
			defaultSec: 10,
			expected:   0,
		},
		{
			name:       "large integer",
			header:     "120",
			defaultSec: 10,
			expected:   120,
		},
		{
			name:       "whitespace around integer",
			header:     "  30  ",
			defaultSec: 10,
			expected:   30,
		},
		{
			name:       "whitespace around zero",
			header:     " 0 ",
			defaultSec: 10,
			expected:   0,
		},
		{
			name:       "empty string returns default",
			header:     "",
			defaultSec: 10,
			expected:   10,
		},
		{
			name:       "whitespace-only returns default",
			header:     "   ",
			defaultSec: 10,
			expected:   10,
		},
		{
			name:       "invalid string returns default",
			header:     "not-a-number",
			defaultSec: 5,
			expected:   5,
		},
		{
			name:       "negative integer returns default",
			header:     "-1",
			defaultSec: 10,
			expected:   10,
		},
		{
			name:       "default of zero",
			header:     "garbage",
			defaultSec: 0,
			expected:   0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ParseRetryAfter(tt.header, tt.defaultSec)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestGetRetryConfig(t *testing.T) {
	tests := []struct {
		name         string
		actionConfig map[string]interface{}
		expected     map[string]interface{}
	}{
		{
			name:         "empty config uses defaults",
			actionConfig: map[string]interface{}{},
			expected: map[string]interface{}{
				"maxRetries":           3,
				"retryDelay":           1000,
				"retryableStatusCodes": []interface{}{429, 500, 502, 503, 504},
			},
		},
		{
			name: "custom maxRetries",
			actionConfig: map[string]interface{}{
				"retryConfig": map[string]interface{}{
					"maxRetries": 5,
				},
			},
			expected: map[string]interface{}{
				"maxRetries":           5,
				"retryDelay":           1000,
				"retryableStatusCodes": []interface{}{429, 500, 502, 503, 504},
			},
		},
		{
			name: "custom retryDelay",
			actionConfig: map[string]interface{}{
				"retryConfig": map[string]interface{}{
					"retryDelay": 2000,
				},
			},
			expected: map[string]interface{}{
				"maxRetries":           3,
				"retryDelay":           2000,
				"retryableStatusCodes": []interface{}{429, 500, 502, 503, 504},
			},
		},
		{
			name: "custom retryableStatusCodes",
			actionConfig: map[string]interface{}{
				"retryConfig": map[string]interface{}{
					"retryableStatusCodes": []interface{}{500, 503},
				},
			},
			expected: map[string]interface{}{
				"maxRetries":           3,
				"retryDelay":           1000,
				"retryableStatusCodes": []interface{}{500, 503},
			},
		},
		{
			name: "all custom values",
			actionConfig: map[string]interface{}{
				"retryConfig": map[string]interface{}{
					"maxRetries":           10,
					"retryDelay":           5000,
					"retryableStatusCodes": []interface{}{429, 502, 504},
				},
			},
			expected: map[string]interface{}{
				"maxRetries":           10,
				"retryDelay":           5000,
				"retryableStatusCodes": []interface{}{429, 502, 504},
			},
		},
		{
			name: "no retryConfig key",
			actionConfig: map[string]interface{}{
				"someOtherConfig": "value",
			},
			expected: map[string]interface{}{
				"maxRetries":           3,
				"retryDelay":           1000,
				"retryableStatusCodes": []interface{}{429, 500, 502, 503, 504},
			},
		},
		{
			name: "invalid retryConfig type",
			actionConfig: map[string]interface{}{
				"retryConfig": "not a map",
			},
			expected: map[string]interface{}{
				"maxRetries":           3,
				"retryDelay":           1000,
				"retryableStatusCodes": []interface{}{429, 500, 502, 503, 504},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := GetRetryConfig(tt.actionConfig)
			assert.Equal(t, tt.expected["maxRetries"], result["maxRetries"])
			assert.Equal(t, tt.expected["retryDelay"], result["retryDelay"])
			assert.Equal(t, tt.expected["retryableStatusCodes"], result["retryableStatusCodes"])
		})
	}
}

func TestIsRetryableStatus(t *testing.T) {
	tests := []struct {
		name           string
		statusCode     int
		retryableCodes interface{}
		expected       bool
	}{
		{
			name:           "retryable status in []int",
			statusCode:     429,
			retryableCodes: []int{429, 500, 502, 503, 504},
			expected:       true,
		},
		{
			name:           "non-retryable status in []int",
			statusCode:     404,
			retryableCodes: []int{429, 500, 502, 503, 504},
			expected:       false,
		},
		{
			name:           "retryable status in []interface{}",
			statusCode:     500,
			retryableCodes: []interface{}{429, 500, 502, 503, 504},
			expected:       true,
		},
		{
			name:           "non-retryable status in []interface{}",
			statusCode:     401,
			retryableCodes: []interface{}{429, 500, 502, 503, 504},
			expected:       false,
		},
		{
			name:           "retryable status in []interface{} with float64",
			statusCode:     503,
			retryableCodes: []interface{}{429.0, 500.0, 502.0, 503.0, 504.0},
			expected:       true,
		},
		{
			name:           "empty []int",
			statusCode:     429,
			retryableCodes: []int{},
			expected:       false,
		},
		{
			name:           "empty []interface{}",
			statusCode:     429,
			retryableCodes: []interface{}{},
			expected:       false,
		},
		{
			name:           "nil retryableCodes",
			statusCode:     429,
			retryableCodes: nil,
			expected:       false,
		},
		{
			name:           "invalid type",
			statusCode:     429,
			retryableCodes: "not an array",
			expected:       false,
		},
		{
			name:           "single code match",
			statusCode:     502,
			retryableCodes: []int{502},
			expected:       true,
		},
		{
			name:           "first code match",
			statusCode:     429,
			retryableCodes: []int{429, 500, 502},
			expected:       true,
		},
		{
			name:           "last code match",
			statusCode:     504,
			retryableCodes: []int{429, 500, 502, 503, 504},
			expected:       true,
		},
		{
			name:           "middle code match",
			statusCode:     502,
			retryableCodes: []int{429, 500, 502, 503, 504},
			expected:       true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := IsRetryableStatus(tt.statusCode, tt.retryableCodes)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestGetRetryConfig_IntegrationWithIsRetryableStatus(t *testing.T) {
	// Test integration between GetRetryConfig and IsRetryableStatus
	actionConfig := map[string]interface{}{
		"retryConfig": map[string]interface{}{
			"maxRetries":           5,
			"retryDelay":           2000,
			"retryableStatusCodes": []interface{}{429, 500, 503},
		},
	}

	retryConfig := GetRetryConfig(actionConfig)
	retryableCodes := retryConfig["retryableStatusCodes"]

	// Test retryable codes
	assert.True(t, IsRetryableStatus(429, retryableCodes))
	assert.True(t, IsRetryableStatus(500, retryableCodes))
	assert.True(t, IsRetryableStatus(503, retryableCodes))

	// Test non-retryable codes
	assert.False(t, IsRetryableStatus(404, retryableCodes))
	assert.False(t, IsRetryableStatus(502, retryableCodes))
	assert.False(t, IsRetryableStatus(504, retryableCodes))
}
