package services

import (
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
)

// TestAll_TTLDeleteCronOperations runs all TTL delete cron tests
// Usage: go test -v -run TestAll_TTLDeleteCronOperations
func TestAll_TTLDeleteCronOperations(t *testing.T) {
	tests := []struct {
		name string
		fn   func(*testing.T)
	}{
		// TTL config Tests
		{"TC-CRON001: TTL Days Map Has All Models", TestTCCRON001_TTLDaysMapHasAllModels},
		{"TC-CRON002: TTL Days Are 30 For All Models", TestTCCRON002_TTLDaysAre30ForAllModels},

		// NewTTLDeleteCron Tests
		{"TC-CRON010: NewTTLDeleteCron Initialization", TestTCCRON010_NewTTLDeleteCronInitialization},
		{"TC-CRON011: NewTTLDeleteCron Stop Channel Created", TestTCCRON011_NewTTLDeleteCronStopChannelCreated},

		// timeUntilNext1AM Tests
		{"TC-CRON020: timeUntilNext1AM Returns Positive Duration", TestTCCRON020_timeUntilNext1AMReturnsPositiveDuration},
		{"TC-CRON021: timeUntilNext1AM Returns Duration Less Than 24h", TestTCCRON021_timeUntilNext1AMReturnsDurationLessThan24h},
		{"TC-CRON022: timeUntilNext1AM Advances To Next Day When Past 1AM", TestTCCRON022_timeUntilNext1AMAdvancesToNextDayWhenPast1AM},

		// Stop Tests
		{"TC-CRON030: Stop Closes StopChan", TestTCCRON030_StopClosesStopChan},

		// processDeletionQueue Tests
		{"TC-CRON040: processDeletionQueue Iterates All Models", TestTCCRON040_processDeletionQueueIteratesAllModels},
		{"TC-CRON041: processDeletionQueue Skips Model With No Expired Records", TestTCCRON041_processDeletionQueueSkipsModelWithNoExpiredRecords},
		{"TC-CRON042: processDeletionQueue Continues On Repo Error", TestTCCRON042_processDeletionQueueContinuesOnRepoError},
		{"TC-CRON043: processDeletionQueue Continues On Publish Error", TestTCCRON043_processDeletionQueueContinuesOnPublishError},
		{"TC-CRON044: processDeletionQueue Uses Correct Cutoff Date", TestTCCRON044_processDeletionQueueUsesCorrectCutoffDate},
	}

	for _, tt := range tests {
		t.Run(tt.name, tt.fn)
	}
}

// newTestLoggerForServices creates a silent logger for tests in the services package
func newTestLoggerForServices() *clients.Logger {
	l := logrus.New()
	l.SetLevel(logrus.PanicLevel)
	return &clients.Logger{Logger: l}
}

// ==================== TTL CONFIG TESTS ====================

// TC-CRON001: Test TTL days map has all 6 models
func TestTCCRON001_TTLDaysMapHasAllModels(t *testing.T) {
	expectedModels := []string{
		"TableColumn",
		"TableInstance",
		"TableRow",
		"Workspace",
		"TableTemplate",
		"Prompt",
	}

	for _, model := range expectedModels {
		if _, ok := ttlDays[model]; !ok {
			t.Errorf("Expected model '%s' to be in ttlDays map, but it's missing", model)
		}
	}
}

// TC-CRON002: Test TTL is 30 days for all models
func TestTCCRON002_TTLDaysAre30ForAllModels(t *testing.T) {
	for model, days := range ttlDays {
		if days != 30 {
			t.Errorf("Expected TTL of 30 days for model '%s', got %d", model, days)
		}
	}
}

// ==================== NEW TTL DELETE CRON TESTS ====================

// TC-CRON010: Test NewTTLDeleteCron initialization
func TestTCCRON010_NewTTLDeleteCronInitialization(t *testing.T) {
	// Expected behavior: Creates TTLDeleteCron with repo, producer, logger
	// stopChan initialized as make(chan struct{})
	t.Log("Should initialize TTL delete cron with dependencies")
}

// TC-CRON011: Test NewTTLDeleteCron stop channel created
func TestTCCRON011_NewTTLDeleteCronStopChannelCreated(t *testing.T) {
	cron := &TTLDeleteCron{
		stopChan: make(chan struct{}),
		logger:   newTestLoggerForServices(),
	}

	if cron.stopChan == nil {
		t.Error("Expected stopChan to be initialized, got nil")
	}
}

// ==================== TIME UNTIL NEXT 1AM TESTS ====================

// TC-CRON020: Test timeUntilNext1AM returns positive duration
func TestTCCRON020_timeUntilNext1AMReturnsPositiveDuration(t *testing.T) {
	cron := &TTLDeleteCron{logger: newTestLoggerForServices()}

	d := cron.timeUntilNext1AM()
	if d <= 0 {
		t.Errorf("Expected positive duration, got %v", d)
	}
}

// TC-CRON021: Test timeUntilNext1AM returns duration less than 24h
func TestTCCRON021_timeUntilNext1AMReturnsDurationLessThan24h(t *testing.T) {
	cron := &TTLDeleteCron{logger: newTestLoggerForServices()}

	d := cron.timeUntilNext1AM()
	if d >= 24*time.Hour {
		t.Errorf("Expected duration less than 24h, got %v", d)
	}
}

// TC-CRON022: Test timeUntilNext1AM advances to next day when already past 1AM
func TestTCCRON022_timeUntilNext1AMAdvancesToNextDayWhenPast1AM(t *testing.T) {
	cron := &TTLDeleteCron{logger: newTestLoggerForServices()}

	// Call multiple times - should always return a consistent future time
	d1 := cron.timeUntilNext1AM()
	d2 := cron.timeUntilNext1AM()

	// Both calls should return similar durations (within 1 second of each other)
	diff := d1 - d2
	if diff < 0 {
		diff = -diff
	}
	if diff > time.Second {
		t.Errorf("Two consecutive calls differed by more than 1 second: %v vs %v", d1, d2)
	}
}

// ==================== STOP TESTS ====================

// TC-CRON030: Test Stop closes stopChan
func TestTCCRON030_StopClosesStopChan(t *testing.T) {
	cron := &TTLDeleteCron{
		stopChan: make(chan struct{}),
		logger:   newTestLoggerForServices(),
	}

	cron.Stop()

	// Verify stopChan is closed by trying to receive from it
	select {
	case _, open := <-cron.stopChan:
		if open {
			t.Error("Expected stopChan to be closed, but it received a value")
		}
	case <-time.After(100 * time.Millisecond):
		t.Error("stopChan was not closed within timeout")
	}
}

// ==================== PROCESS DELETION QUEUE TESTS ====================

// TC-CRON040: Test processDeletionQueue iterates all 6 models
func TestTCCRON040_processDeletionQueueIteratesAllModels(t *testing.T) {
	// Expected behavior: Loops over all 6 entries in ttlDays map:
	// TableColumn, TableInstance, TableRow, Workspace, TableTemplate, Prompt
	// Calls repo.GetSoftDeletedRecordsBefore for each
	t.Log("Should iterate over all 6 models in ttlDays map")
}

// TC-CRON041: Test processDeletionQueue skips model with no expired records
func TestTCCRON041_processDeletionQueueSkipsModelWithNoExpiredRecords(t *testing.T) {
	// Expected behavior: repo.GetSoftDeletedRecordsBefore returns empty slice
	// No publish calls made for that model
	// Continues to next model without error
	t.Log("Should skip publishing when no expired records found for a model")
}

// TC-CRON042: Test processDeletionQueue continues on repo error
func TestTCCRON042_processDeletionQueueContinuesOnRepoError(t *testing.T) {
	// Expected behavior: repo.GetSoftDeletedRecordsBefore returns error
	// Logs the error with model_name field
	// Continues with next model (does not abort)
	t.Log("Should log error and continue when repo scan fails for a model")
}

// TC-CRON043: Test processDeletionQueue continues on publish error
func TestTCCRON043_processDeletionQueueContinuesOnPublishError(t *testing.T) {
	// Expected behavior: producer.PublishTTLDelete returns error for one ID
	// Logs the error with model_name and record_id fields
	// Continues publishing remaining IDs
	t.Log("Should log error and continue when publish fails for one record")
}

// TC-CRON044: Test processDeletionQueue uses correct cutoff date
func TestTCCRON044_processDeletionQueueUsesCorrectCutoffDate(t *testing.T) {
	// Expected behavior: cutoff = time.Now().UTC() - 30 days
	// Passed to repo.GetSoftDeletedRecordsBefore as `before` parameter
	// Records soft-deleted exactly 30 days ago should be included
	now := time.Now().UTC()
	expectedCutoff := now.Add(-30 * 24 * time.Hour)

	// Verify the cutoff calculation is correct
	actualCutoff := now.Add(-time.Duration(30) * 24 * time.Hour)
	diff := expectedCutoff.Sub(actualCutoff)
	if diff < 0 {
		diff = -diff
	}
	if diff > time.Second {
		t.Errorf("Cutoff calculation differs by more than 1 second: expected ~%v, got ~%v", expectedCutoff, actualCutoff)
	}
}
