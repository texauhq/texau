package consumer

import (
	"encoding/base64"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

func TestFormatJSONValue(t *testing.T) {
	tests := []struct {
		name     string
		input    interface{}
		expected string
	}{
		{
			name:     "nil value",
			input:    nil,
			expected: "",
		},
		{
			name:     "[]byte from GORM JSONB - simple object",
			input:    []byte(`{"id": "699eb505aad2b7b65a7fec2e", "data": {"Website": "https://www.deloitte.com/us/en.html"}, "message": "success"}`),
			expected: `{"id": "699eb505aad2b7b65a7fec2e", "data": {"Website": "https://www.deloitte.com/us/en.html"}, "message": "success"}`,
		},
		{
			name:     "[]byte from GORM JSONB - array",
			input:    []byte(`["email1@example.com", "email2@example.com", "email3@example.com"]`),
			expected: `["email1@example.com", "email2@example.com", "email3@example.com"]`,
		},
		{
			name:     "base64-encoded JSON object",
			input:    "eyJpZCI6ICI2OTllYjUwNWFhZDJiN2I2NWE3ZmVjMmUiLCAiZGF0YSI6IHsiV2Vic2l0ZSI6ICJodHRwczovL3d3dy5kZWxvaXR0ZS5jb20vdXMvZW4uaHRtbCJ9LCAibWVzc2FnZSI6ICJzdWNjZXNzIn0=",
			expected: `{"data":{"Website":"https://www.deloitte.com/us/en.html"},"id":"699eb505aad2b7b65a7fec2e","message":"success"}`,
		},
		{
			name:     "base64-encoded JSON array",
			input:    "WyJ1c2RlbG9pdHRlZm91bmRhdGlvbmRhdGFmZWxsb3dzQGRlbG9pdHRlLmNvbSIsICJockBkZWxvaXR0ZS5jb20iLCAiaW5mb190aEBkZWxvaXR0ZS5jb20iXQ==",
			expected: `["usdeloittefoundationdatafellows@deloitte.com","hr@deloitte.com","info_th@deloitte.com"]`,
		},
		{
			name:     "plain JSON string (not base64)",
			input:    `{"name":"John","age":30}`,
			expected: `{"name":"John","age":30}`,
		},
		{
			name:     "plain string (not JSON, not base64)",
			input:    "hello world",
			expected: "hello world",
		},
		{
			name: "already-decoded map",
			input: map[string]interface{}{
				"name": "Jane",
				"age":  25,
			},
			expected: `{"age":25,"name":"Jane"}`,
		},
		{
			name:     "already-decoded slice",
			input:    []interface{}{"apple", "banana", "cherry"},
			expected: `["apple","banana","cherry"]`,
		},
		{
			name:     "base64 string that's not valid JSON after decode",
			input:    base64.StdEncoding.EncodeToString([]byte("plain text content")),
			expected: "plain text content",
		},
		{
			name:     "empty JSON object as []byte",
			input:    []byte(`{}`),
			expected: `{}`,
		},
		{
			name:     "empty JSON array as []byte",
			input:    []byte(`[]`),
			expected: `[]`,
		},
		{
			name:     "null as []byte (JSON null literal)",
			input:    []byte(`null`),
			expected: "",
		},
		{
			name:     "null as string (JSON null literal)",
			input:    "null",
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := formatJSONValue(tt.input)
			assert.Equal(t, tt.expected, result, "formatJSONValue output mismatch")
		})
	}
}

func TestFormatCellValue(t *testing.T) {
	consumer := &CSVExportConsumer{}

	t.Run("nil cell", func(t *testing.T) {
		result := consumer.formatCellValue(nil, "text", "", nil, nil)
		assert.Equal(t, "", result)
	})

	t.Run("phone stored as number in phone column exports the number, not a pointer", func(t *testing.T) {
		var n interface{} = "14155550100.000000000000000000000000000000" // how GORM scans numeric(65,30)
		cell := &models.CellData{ValueNumber: &n, ProcessingStatus: "completed"}
		assert.Equal(t, "14155550100", consumer.formatCellValue(cell, "phone", "static", nil, nil))
		assert.Equal(t, "14155550100", consumer.formatCellValue(cell, "text", "static", nil, nil))
	})

	t.Run("plain JSON values export as text instead of Success", func(t *testing.T) {
		wf := "group-1"
		list := `["+14155550100", "+14155550101"]`
		str := `"+14155550100"`
		obj := `{"phone": "+14155550100"}`
		listCell := &models.CellData{ValueJson: []byte(list), ProcessingStatus: "completed"}
		strCell := &models.CellData{ValueJson: &str, ProcessingStatus: "completed"}
		objCell := &models.CellData{ValueJson: []byte(obj), ProcessingStatus: "completed"}

		assert.Equal(t, "+14155550100, +14155550101", consumer.formatCellValue(listCell, "phone", "derived", nil, &wf))
		assert.Equal(t, "+14155550100", consumer.formatCellValue(strCell, "phone", "processor", nil, nil))
		assert.Equal(t, "+14155550100, +14155550101", consumer.formatCellValue(listCell, "json", "processor", nil, nil))
		// Objects still show the placeholder, matching the grid's "View Response" badge.
		assert.Equal(t, "Success", consumer.formatCellValue(objCell, "json", "processor", nil, nil))
		assert.Equal(t, "Success", consumer.formatCellValue(objCell, "phone", "derived", nil, &wf))
	})

	t.Run("text value", func(t *testing.T) {
		text := "Hello World"
		cell := &models.CellData{
			ValueText: &text,
		}
		result := consumer.formatCellValue(cell, "text", "", nil, nil)
		assert.Equal(t, "Hello World", result)
	})

	t.Run("number value - float", func(t *testing.T) {
		cell := &models.CellData{
			ValueNumber: 123.45,
		}
		result := consumer.formatCellValue(cell, "number", "", nil, nil)
		assert.Equal(t, "123.45", result)
	})

	t.Run("number value - integer", func(t *testing.T) {
		cell := &models.CellData{
			ValueNumber: 42,
		}
		result := consumer.formatCellValue(cell, "integer", "", nil, nil)
		assert.Equal(t, "42", result)
	})

	t.Run("number value - pointer to float", func(t *testing.T) {
		floatVal := 123.45
		cell := &models.CellData{
			ValueNumber: &floatVal,
		}
		result := consumer.formatCellValue(cell, "number", "", nil, nil)
		assert.Equal(t, "123.45", result)
	})

	t.Run("number value - pointer to int", func(t *testing.T) {
		intVal := 42
		cell := &models.CellData{
			ValueNumber: &intVal,
		}
		result := consumer.formatCellValue(cell, "integer", "", nil, nil)
		assert.Equal(t, "42", result)
	})

	t.Run("number value - int64", func(t *testing.T) {
		var int64Val int64 = 9876543210
		cell := &models.CellData{
			ValueNumber: int64Val,
		}
		result := consumer.formatCellValue(cell, "number", "", nil, nil)
		assert.Equal(t, "9876543210", result)
	})

	t.Run("number value - pointer to interface with string number", func(t *testing.T) {
		var strNum interface{} = "1.000000000000000000000000000000"
		cell := &models.CellData{
			ValueNumber: &strNum,
		}
		result := consumer.formatCellValue(cell, "number", "", nil, nil)
		assert.Equal(t, "1", result, "pointer to interface containing string number should be formatted correctly")
	})

	t.Run("number value - pointer to interface with float", func(t *testing.T) {
		var floatNum interface{} = 42.123
		cell := &models.CellData{
			ValueNumber: &floatNum,
		}
		result := consumer.formatCellValue(cell, "number", "", nil, nil)
		assert.Equal(t, "42.123", result, "pointer to interface containing float should be formatted correctly")
	})

	t.Run("boolean value - true", func(t *testing.T) {
		boolVal := true
		cell := &models.CellData{
			ValueBoolean: &boolVal,
		}
		result := consumer.formatCellValue(cell, "boolean", "", nil, nil)
		assert.Equal(t, "true", result)
	})

	t.Run("boolean value - false", func(t *testing.T) {
		boolVal := false
		cell := &models.CellData{
			ValueBoolean: &boolVal,
		}
		result := consumer.formatCellValue(cell, "boolean", "", nil, nil)
		assert.Equal(t, "false", result)
	})

	t.Run("JSON value - []byte from GORM", func(t *testing.T) {
		jsonData := []byte(`{"status":"success","count":5}`)
		cell := &models.CellData{
			ValueJson: jsonData,
		}
		result := consumer.formatCellValue(cell, "json", "", nil, nil)

		// Should return the JSON as-is (just converted from []byte to string)
		assert.Equal(t, `{"status":"success","count":5}`, result)
	})

	t.Run("JSON value - base64 encoded string", func(t *testing.T) {
		// Base64 encoded JSON: {"email":"test@example.com"}
		base64Str := base64.StdEncoding.EncodeToString([]byte(`{"email":"test@example.com"}`))
		cell := &models.CellData{
			ValueJson: base64Str,
		}
		result := consumer.formatCellValue(cell, "json", "", nil, nil)

		var resultJSON, expectedJSON map[string]interface{}
		err := json.Unmarshal([]byte(result), &resultJSON)
		assert.NoError(t, err)
		err = json.Unmarshal([]byte(`{"email":"test@example.com"}`), &expectedJSON)
		assert.NoError(t, err)

		assert.Equal(t, expectedJSON, resultJSON)
	})

	t.Run("JSON value - already decoded map", func(t *testing.T) {
		cell := &models.CellData{
			ValueJson: map[string]interface{}{
				"key": "value",
			},
		}
		result := consumer.formatCellValue(cell, "object", "", nil, nil)
		assert.Equal(t, `{"key":"value"}`, result)
	})

	t.Run("fallback to ValueText when ValueJson is nil", func(t *testing.T) {
		text := "fallback text"
		cell := &models.CellData{
			ValueText: &text,
			ValueJson: nil,
		}
		result := consumer.formatCellValue(cell, "json", "", nil, nil)
		assert.Equal(t, "fallback text", result)
	})

	t.Run("empty cell", func(t *testing.T) {
		cell := &models.CellData{}
		result := consumer.formatCellValue(cell, "text", "", nil, nil)
		assert.Equal(t, "", result)
	})

	t.Run("JSON value - null literal as []byte", func(t *testing.T) {
		cell := &models.CellData{
			ValueJson: []byte(`null`),
		}
		result := consumer.formatCellValue(cell, "json", "", nil, nil)
		assert.Equal(t, "", result, "null JSON value should return empty string")
	})

	t.Run("JSON value - null literal as string", func(t *testing.T) {
		cell := &models.CellData{
			ValueJson: "null",
		}
		result := consumer.formatCellValue(cell, "json", "", nil, nil)
		assert.Equal(t, "", result, "null JSON value should return empty string")
	})

	t.Run("Text value - nil string", func(t *testing.T) {
		nilText := "nil"
		cell := &models.CellData{
			ValueText: &nilText,
		}
		result := consumer.formatCellValue(cell, "text", "", nil, nil)
		assert.Equal(t, "", result, "text 'nil' should return empty string")
	})

	t.Run("Text value - null string", func(t *testing.T) {
		nullText := "null"
		cell := &models.CellData{
			ValueText: &nullText,
		}
		result := consumer.formatCellValue(cell, "text", "", nil, nil)
		assert.Equal(t, "", result, "text 'null' should return empty string")
	})

	t.Run("Number value - nil string", func(t *testing.T) {
		cell := &models.CellData{
			ValueNumber: "nil",
		}
		result := consumer.formatCellValue(cell, "number", "", nil, nil)
		assert.Equal(t, "", result, "number 'nil' should return empty string")
	})

	t.Run("Number value - null string", func(t *testing.T) {
		cell := &models.CellData{
			ValueNumber: "null",
		}
		result := consumer.formatCellValue(cell, "number", "", nil, nil)
		assert.Equal(t, "", result, "number 'null' should return empty string")
	})

	t.Run("Processor column with JSON value - show Success", func(t *testing.T) {
		jsonData := []byte(`{"status":"success","count":5}`)
		cell := &models.CellData{
			ValueJson: jsonData,
		}
		result := consumer.formatCellValue(cell, "json", "processor", nil, nil)
		assert.Equal(t, "Success", result, "processor column with JSON should return 'Success'")
	})

	t.Run("Processor column with null JSON - show empty", func(t *testing.T) {
		cell := &models.CellData{
			ValueJson: []byte(`null`),
		}
		result := consumer.formatCellValue(cell, "json", "processor", nil, nil)
		assert.Equal(t, "", result, "processor column with null JSON should return empty string")
	})

	t.Run("Datasource column with JSON value - show Success", func(t *testing.T) {
		jsonData := []byte(`{"status":"success","count":5}`)
		cell := &models.CellData{
			ValueJson: jsonData,
		}
		result := consumer.formatCellValue(cell, "json", "datasource", nil, nil)
		assert.Equal(t, "Success", result, "datasource column with JSON should return 'Success'")
	})

	t.Run("Processor column with text value - show text, not Success", func(t *testing.T) {
		text := "Processing completed"
		cell := &models.CellData{
			ValueText: &text,
		}
		result := consumer.formatCellValue(cell, "text", "processor", nil, nil)
		assert.Equal(t, "Processing completed", result, "processor column with text should show actual text, not 'Success'")
	})

	t.Run("Cell with failed status - show status", func(t *testing.T) {
		text := "some value"
		cell := &models.CellData{
			ValueText:        &text,
			ProcessingStatus: "failed",
		}
		result := consumer.formatCellValue(cell, "text", "", nil, nil)
		assert.Equal(t, "failed", result, "cell with failed status should show 'failed'")
	})

	t.Run("Cell with condition_not_met status - show status", func(t *testing.T) {
		text := "some value"
		cell := &models.CellData{
			ValueText:        &text,
			ProcessingStatus: "condition_not_met",
		}
		result := consumer.formatCellValue(cell, "text", "", nil, nil)
		assert.Equal(t, "condition_not_met", result, "cell with condition_not_met status should show 'condition_not_met'")
	})

	t.Run("Cell with validation_failed status - show status", func(t *testing.T) {
		text := "some value"
		cell := &models.CellData{
			ValueText:        &text,
			ProcessingStatus: "validation_failed",
		}
		result := consumer.formatCellValue(cell, "text", "", nil, nil)
		assert.Equal(t, "validation_failed", result, "cell with validation_failed status should show 'validation_failed'")
	})

	t.Run("Cell with not_found status - show status", func(t *testing.T) {
		text := "some value"
		cell := &models.CellData{
			ValueText:        &text,
			ProcessingStatus: "not_found",
		}
		result := consumer.formatCellValue(cell, "text", "", nil, nil)
		assert.Equal(t, "not_found", result, "cell with not_found status should show 'not_found'")
	})

	t.Run("AI column with JSON value - show JSON (via promptId)", func(t *testing.T) {
		jsonData := []byte(`{"response":"Generated by AI","confidence":0.95}`)
		cell := &models.CellData{
			ValueJson:        jsonData,
			ProcessingStatus: "completed",
		}
		// AI column has promptId in ProcessorConfig
		processorConfig := map[string]interface{}{
			"promptId": "some-prompt-id",
		}
		result := consumer.formatCellValue(cell, "json", "processor", processorConfig, nil)
		assert.Equal(t, `{"response":"Generated by AI","confidence":0.95}`, result, "AI column with JSON should show JSON value")
	})

	t.Run("AI column with JSON value - show JSON (via promptConfig)", func(t *testing.T) {
		jsonData := []byte(`{"response":"AI text","tokens":100}`)
		cell := &models.CellData{
			ValueJson:        jsonData,
			ProcessingStatus: "completed",
		}
		// AI column has promptConfig in ProcessorConfig
		processorConfig := []byte(`{"promptConfig":{"model":"gpt-4","temperature":0.7}}`)
		result := consumer.formatCellValue(cell, "json", "processor", processorConfig, nil)
		assert.Equal(t, `{"response":"AI text","tokens":100}`, result, "AI column with JSON should show JSON value")
	})

	t.Run("AI column with text value - show text", func(t *testing.T) {
		text := "AI generated text"
		cell := &models.CellData{
			ValueText:        &text,
			ProcessingStatus: "completed",
		}
		processorConfig := map[string]interface{}{
			"promptId": "some-prompt-id",
		}
		result := consumer.formatCellValue(cell, "text", "processor", processorConfig, nil)
		assert.Equal(t, "AI generated text", result, "AI column with text should show text value")
	})

	t.Run("Non-AI processor column with JSON - show Success", func(t *testing.T) {
		jsonData := []byte(`{"status":"success"}`)
		cell := &models.CellData{
			ValueJson:        jsonData,
			ProcessingStatus: "completed",
		}
		result := consumer.formatCellValue(cell, "json", "processor", nil, nil)
		assert.Equal(t, "Success", result, "processor (non-AI) column with JSON should show 'Success'")
	})

	t.Run("Failed status takes priority over value", func(t *testing.T) {
		jsonData := []byte(`{"data":"some data"}`)
		cell := &models.CellData{
			ValueJson:        jsonData,
			ProcessingStatus: "failed",
		}
		result := consumer.formatCellValue(cell, "json", "processor", nil, nil)
		assert.Equal(t, "failed", result, "failed status should take priority over showing value or Success")
	})

	t.Run("Waterfall parent column (derived type) with JSON value", func(t *testing.T) {
		waterfallGroupID := "019cdbc0-1234-7890-abcd-ef1234567890"
		jsonData := []byte(`{"organization": {"name": "Playmates Toys Inc.", "city": "El Segundo"}}`)
		cell := &models.CellData{
			ValueJson:        jsonData,
			ValueText:        nil,
			ProcessingStatus: "completed",
		}
		result := consumer.formatCellValue(cell, "text", "derived", nil, &waterfallGroupID)

		// Should return "Success" for waterfall parent columns (like other processor columns)
		assert.Equal(t, "Success", result, "waterfall parent column with JSON should return 'Success'")
	})

	t.Run("Waterfall parent column with empty waterfallGroupID - fallback", func(t *testing.T) {
		emptyWaterfallGroupID := ""
		jsonData := []byte(`{"organization": {"name": "Test Company"}}`)
		cell := &models.CellData{
			ValueJson:        jsonData,
			ValueText:        nil,
			ProcessingStatus: "completed",
		}
		// With empty waterfallGroupID, should fall back to regular text handling
		result := consumer.formatCellValue(cell, "text", "derived", nil, &emptyWaterfallGroupID)

		// Should fallback to ValueJson since ValueText is nil
		assert.Contains(t, result, "Test Company")
	})

	t.Run("Non-AI processor column with JSON in valueJson but dataType text", func(t *testing.T) {
		jsonData := []byte(`{"status": "success", "data": {"value": 123}}`)
		cell := &models.CellData{
			ValueJson:        jsonData,
			ValueText:        nil, // No text value
			ProcessingStatus: "completed",
		}
		// Non-AI processor column with dataType "text" but data in ValueJson
		result := consumer.formatCellValue(cell, "text", "processor", nil, nil)

		// Should return "Success" for processor columns with JSON (like other processor columns)
		assert.Equal(t, "Success", result, "non-AI processor column with JSON should return 'Success'")
	})

	t.Run("Non-AI processor column with both ValueText and ValueJson prefers ValueText for text dataType", func(t *testing.T) {
		text := "Text representation"
		jsonData := []byte(`{"status": "success"}`)
		cell := &models.CellData{
			ValueJson:        jsonData,
			ValueText:        &text,
			ProcessingStatus: "completed",
		}
		// When both exist, text dataType should prefer ValueText
		result := consumer.formatCellValue(cell, "text", "processor", nil, nil)

		assert.Equal(t, "Text representation", result)
	})

	t.Run("Waterfall parent column with nil waterfallGroupID", func(t *testing.T) {
		jsonData := []byte(`{"data": "value"}`)
		cell := &models.CellData{
			ValueJson:        jsonData,
			ValueText:        nil,
			ProcessingStatus: "completed",
		}
		// With nil waterfallGroupID, should fall through to fallback logic
		result := consumer.formatCellValue(cell, "text", "derived", nil, nil)

		// Should still return JSON from fallback
		assert.Contains(t, result, "value")
	})
}

func TestIsAIColumn(t *testing.T) {
	t.Run("nil config - not AI", func(t *testing.T) {
		assert.False(t, isAIColumn(nil))
	})

	t.Run("empty config - not AI", func(t *testing.T) {
		assert.False(t, isAIColumn(map[string]interface{}{}))
	})

	t.Run("config with promptId - is AI", func(t *testing.T) {
		config := map[string]interface{}{
			"promptId": "abc123",
		}
		assert.True(t, isAIColumn(config))
	})

	t.Run("config with promptConfig - is AI", func(t *testing.T) {
		config := map[string]interface{}{
			"promptConfig": map[string]interface{}{
				"model": "gpt-4",
			},
		}
		assert.True(t, isAIColumn(config))
	})

	t.Run("config as []byte with promptId - is AI", func(t *testing.T) {
		config := []byte(`{"promptId":"abc123"}`)
		assert.True(t, isAIColumn(config))
	})

	t.Run("config as string with promptConfig - is AI", func(t *testing.T) {
		config := `{"promptConfig":{"model":"gpt-4"}}`
		assert.True(t, isAIColumn(config))
	})

	t.Run("config with other fields - not AI", func(t *testing.T) {
		config := map[string]interface{}{
			"actionId": "some-action",
			"timeout":  30,
		}
		assert.False(t, isAIColumn(config))
	})

	t.Run("invalid JSON as []byte - not AI", func(t *testing.T) {
		config := []byte(`{invalid json}`)
		assert.False(t, isAIColumn(config))
	})

	t.Run("invalid JSON as string - not AI", func(t *testing.T) {
		config := `{invalid json}`
		assert.False(t, isAIColumn(config))
	})

	t.Run("unsupported type - not AI", func(t *testing.T) {
		config := 12345 // integer
		assert.False(t, isAIColumn(config))
	})
}

func TestFormatJSONValue_RealWorldExamples(t *testing.T) {
	t.Run("Deloitte website data - base64 encoded", func(t *testing.T) {
		// Real example from user's issue
		base64Input := "eyJpZCI6ICI2OTllYjUwNWFhZDJiN2I2NWE3ZmVjMmUiLCAiZGF0YSI6IHsiV2Vic2l0ZSI6ICJodHRwczovL3d3dy5kZWxvaXR0ZS5jb20vdXMvZW4uaHRtbCJ9LCAibWVzc2FnZSI6ICJzdWNjZXNzIn0="

		result := formatJSONValue(base64Input)

		// Verify it's valid JSON
		var jsonResult map[string]interface{}
		err := json.Unmarshal([]byte(result), &jsonResult)
		assert.NoError(t, err, "Result should be valid JSON")

		// Verify structure
		assert.Equal(t, "699eb505aad2b7b65a7fec2e", jsonResult["id"])
		assert.Equal(t, "success", jsonResult["message"])

		data, ok := jsonResult["data"].(map[string]interface{})
		assert.True(t, ok, "data should be an object")
		assert.Equal(t, "https://www.deloitte.com/us/en.html", data["Website"])
	})

	t.Run("Email array - base64 encoded", func(t *testing.T) {
		// Shortened version of real example from user's issue
		emailsJSON := `["usdeloittefoundationdatafellows@deloitte.com", "hr@deloitte.com", "info_th@deloitte.com"]`
		base64Input := base64.StdEncoding.EncodeToString([]byte(emailsJSON))

		result := formatJSONValue(base64Input)

		// Verify it's valid JSON array
		var emails []string
		err := json.Unmarshal([]byte(result), &emails)
		assert.NoError(t, err, "Result should be valid JSON array")

		// Verify contents
		assert.Len(t, emails, 3)
		assert.Contains(t, emails, "usdeloittefoundationdatafellows@deloitte.com")
		assert.Contains(t, emails, "hr@deloitte.com")
		assert.Contains(t, emails, "info_th@deloitte.com")
	})
}

func TestCSVPlainJSONBeforeBase64(t *testing.T) {
	consumer := &CSVExportConsumer{}
	for _, raw := range []string{"true", "447700900123"} {
		for _, input := range []any{raw, &raw} {
			cell := &models.CellData{ValueJson: input, ProcessingStatus: "completed"}
			assert.Equal(t, raw, consumer.formatCellValue(cell, "json", "processor", nil, nil))
		}
	}
}

func TestCSVGridValuePrecedence(t *testing.T) {
	var missing any
	var number any = "14155550100.000000000000000000000000000000"
	text := "shown"
	flag := false
	date := time.Unix(0, 0).UTC()
	scalar := []byte(`"stale"`)
	object := []byte(`{"phone":"123"}`)
	for _, tc := range []struct {
		name string
		cell models.CellData
		want string
	}{
		{"processor numeric with SQL null JSON", models.CellData{ValueNumber: &number, ValueJson: &missing, ProcessingStatus: "completed"}, "14155550100"},
		{"processor empty", models.CellData{ValueNumber: &missing, ValueJson: &missing}, ""},
		{"text before scalar", models.CellData{ValueText: &text, ValueJson: scalar}, "shown"},
		{"boolean before scalar", models.CellData{ValueBoolean: &flag, ValueJson: scalar}, "false"},
		{"date before scalar", models.CellData{ValueDate: &date, ValueJson: scalar}, "1970-01-01T00:00:00Z"},
		{"number before scalar", models.CellData{ValueNumber: &number, ValueJson: scalar}, "14155550100"},
		{"failure before text", models.CellData{ProcessingStatus: "failed", ValueText: &text, ValueJson: scalar}, "failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, (&CSVExportConsumer{}).formatCellValue(&tc.cell, "text", "processor", nil, nil))
		})
	}
	cell := &models.CellData{ValueNumber: &missing, ValueJson: object}
	assert.Equal(t, string(object), (&CSVExportConsumer{}).formatCellValue(cell, "text", "static", nil, nil))
}
