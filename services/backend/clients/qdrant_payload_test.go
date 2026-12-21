package clients

import (
	"testing"
	"time"
)

func TestSanitizeQdrantPayload_ConvertsUnsupportedTypes(t *testing.T) {
	packageID := "pkg-123"
	now := time.Date(2026, 4, 7, 12, 51, 12, 252000000, time.FixedZone("IST", 19800))

	payload := map[string]interface{}{
		"packageId": &packageID,
		"updatedAt": now,
		"nested": map[string]interface{}{
			"times": []time.Time{now},
		},
	}

	sanitized := sanitizeQdrantPayload(payload)

	gotPackageID, ok := sanitized["packageId"].(string)
	if !ok || gotPackageID != packageID {
		t.Fatalf("expected packageId string %q, got %#v", packageID, sanitized["packageId"])
	}

	gotUpdatedAt, ok := sanitized["updatedAt"].(string)
	if !ok || gotUpdatedAt == "" {
		t.Fatalf("expected updatedAt string, got %#v", sanitized["updatedAt"])
	}

	nested, ok := sanitized["nested"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected nested map, got %#v", sanitized["nested"])
	}

	times, ok := nested["times"].([]interface{})
	if !ok || len(times) != 1 {
		t.Fatalf("expected nested times []interface{} len=1, got %#v", nested["times"])
	}

	if _, ok := times[0].(string); !ok {
		t.Fatalf("expected nested time to be string, got %#v", times[0])
	}
}

func TestSanitizeQdrantPayload_HandlesNilPointers(t *testing.T) {
	var ts *time.Time
	payload := map[string]interface{}{
		"updatedAt": ts,
	}

	sanitized := sanitizeQdrantPayload(payload)
	if val, exists := sanitized["updatedAt"]; !exists || val != nil {
		t.Fatalf("expected updatedAt to be nil, got %#v", sanitized["updatedAt"])
	}
}
