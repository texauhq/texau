package utils

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestQuotaBaseKey ensures int anchors (gateway) and string anchors (credit sync messages)
// produce the same Redis key
func TestQuotaBaseKey(t *testing.T) {
	want := "quota:org_1:ws_1:credits:1735689600"

	assert.Equal(t, want, QuotaBaseKey("org_1", "ws_1", MetricCredits, 1735689600))
	assert.Equal(t, want, QuotaBaseKey("org_1", "ws_1", MetricCredits, int64(1735689600)))
	assert.Equal(t, want, QuotaBaseKey("org_1", "ws_1", MetricCredits, "1735689600"))
}
