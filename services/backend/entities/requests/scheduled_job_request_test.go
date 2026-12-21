package requests

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

func TestScheduledJobRequest_RejectsUnknownCronTimezone(t *testing.T) {
	bad := "CRON_TZ=Not/AZone 0 9 * * *"
	create := CreateScheduledJobRequest{Mode: models.ScheduledJobModeInterval, CronExpression: &bad}
	assert.Error(t, create.Validate())

	cron := "0 9 * * *"
	existing := &models.ScheduledJob{Mode: models.ScheduledJobModeInterval, CronExpression: &cron}
	assert.Error(t, (&UpdateScheduledJobRequest{CronExpression: &bad}).Validate(existing))
}

func TestScheduledJobRequest_RejectsUnknownTimezone(t *testing.T) {
	cron := "0 9 * * *"
	bad := "Mars/Olympus"
	good := "Asia/Kolkata"
	local := "Local"

	create := CreateScheduledJobRequest{Mode: models.ScheduledJobModeInterval, CronExpression: &cron, UserTimezone: &bad}
	assert.Error(t, create.Validate())
	create.UserTimezone = &local
	assert.Error(t, create.Validate())
	create.UserTimezone = &good
	assert.NoError(t, create.Validate())

	existing := &models.ScheduledJob{Mode: models.ScheduledJobModeInterval, CronExpression: &cron}
	assert.Error(t, (&UpdateScheduledJobRequest{UserTimezone: &bad}).Validate(existing))
	assert.NoError(t, (&UpdateScheduledJobRequest{UserTimezone: &good}).Validate(existing))
}

func TestUpdateScheduledJobRequest_ResumingPastOneTimeScheduleNeedsNewTime(t *testing.T) {
	past := time.Now().Add(-time.Hour)
	future := time.Now().Add(time.Hour)
	active := models.ScheduledJobStatusActive
	existing := &models.ScheduledJob{Mode: models.ScheduledJobModeOnce, ScheduledAt: &past, Status: models.ScheduledJobStatusPaused}

	assert.Error(t, (&UpdateScheduledJobRequest{Status: &active}).Validate(existing))
	assert.NoError(t, (&UpdateScheduledJobRequest{Status: &active, ScheduledAt: &future}).Validate(existing))

	// Renaming a paused past schedule without resuming it is fine.
	name := "renamed"
	assert.NoError(t, (&UpdateScheduledJobRequest{Name: &name}).Validate(existing))
}
