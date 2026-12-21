package requests

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// M2: the schedule a run belongs to is set by the scheduler, never by a request body. The
// completion consumer loads that schedule by id without a workspace check.
func TestRunTableRequest_ScheduledJobIDNotFromBody(t *testing.T) {
	var req RunTableRequest
	require.NoError(t, json.Unmarshal([]byte(`{"targetType":"table","scheduledJobId":"11111111-1111-4111-8111-111111111111"}`), &req))
	assert.Nil(t, req.ScheduledJobID)
	var est RunEstimateRequest
	require.NoError(t, json.Unmarshal([]byte(`{"scheduledJobId":"11111111-1111-4111-8111-111111111111"}`), &est))
	assert.Nil(t, est.RunRequest().ScheduledJobID)
}
