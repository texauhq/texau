package consumer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	datamocks "github.com/texauhq/texau-v3-workflows/services/backend/data/mocks"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// ─────────────────────────────────────────────────────────────
// Test doubles
// ─────────────────────────────────────────────────────────────

// mockEmailSender satisfies clients.EmailProvider with a controllable error.
type mockEmailSender struct{ err error }

func (m *mockEmailSender) SendEmail(_ context.Context, _ []string, _, _ string) error {
	return m.err
}

// mockSlack and mockTeams let HandleInvite / etc. complete without real network calls.
// (SlackClient and TeamsClient are structs, not interfaces, so we set empty config fields.)

// noopEmailProvider always returns nil — used when email delivery is not the focus.
var noopEmailProvider = &mockEmailSender{}

// waitForN returns a (chan struct{}, run-func) pair.
// Pass run-func to mock's .Run(); the channel closes after n invocations.
func waitForN(n int) (chan struct{}, func(mock.Arguments)) {
	ch := make(chan struct{})
	var once sync.Once
	var mu sync.Mutex
	count := 0
	return ch, func(_ mock.Arguments) {
		mu.Lock()
		count++
		c := count
		mu.Unlock()
		if c >= n {
			once.Do(func() { close(ch) })
		}
	}
}

// buildHandler assembles a NotificationHandler wired to the supplied repo mock.
func buildHandler(t *testing.T, repo *datamocks.RepositoryManager) *NotificationHandler {
	t.Helper()
	return &NotificationHandler{
		emailProvider: noopEmailProvider,
		logger:        newTestLogger(),
		frontendURL:   "http://localhost:3000",
		repo:          repo,
		config:        &entities.Config{}, // SlackPackageID="", TeamsPackageID="" → skips SSM lookups
	}
}

// awaitOrFail blocks until ch is closed, or fails the test after timeout.
func awaitOrFail(t *testing.T, ch <-chan struct{}, timeout time.Duration, msg string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(timeout):
		t.Fatalf("timed out waiting for: %s", msg)
	}
}

// ─────────────────────────────────────────────────────────────
// Test suite runner
// ─────────────────────────────────────────────────────────────

func TestAll_NotificationPersist(t *testing.T) {
	tests := []struct {
		name string
		fn   func(*testing.T)
	}{
		// notificationSubject helper
		{"NP-001 subject: invite", TestNP001_Subject_Invite},
		{"NP-002 subject: invite_reminder", TestNP002_Subject_InviteReminder},
		{"NP-003 subject: invite_final", TestNP003_Subject_InviteFinal},
		{"NP-004 subject: scheduler", TestNP004_Subject_Scheduler},
		{"NP-005 subject: job", TestNP005_Subject_Job},
		{"NP-006 subject: access_granted", TestNP006_Subject_AccessGranted},
		{"NP-010 subject: integration_disconnected", TestNP010_Subject_IntegrationDisconnected},
		{"NP-011 subject: integration_reminder", TestNP011_Subject_IntegrationReminder},
		{"NP-012 subject: ownership_transferred", TestNP012_Subject_OwnershipTransferred},
		{"NP-013 subject: unknown type uses type string", TestNP013_Subject_UnknownType},
		{"NP-014 subject: always returns non-nil pointer", TestNP014_Subject_NeverNil},

		// notificationChannels helper
		{"NP-020 channels: email", TestNP020_Channels_Email},
		{"NP-021 channels: empty defaults to email", TestNP021_Channels_EmptyDefaultsToEmail},
		{"NP-022 channels: slack", TestNP022_Channels_Slack},
		{"NP-023 channels: teams maps to webhook", TestNP023_Channels_TeamsMapsToWebhook},
		{"NP-024 channels: all includes email,slack,webhook", TestNP024_Channels_All},

		// buildChannelStatus helper
		{"NP-030 channelStatus: success", TestNP030_ChannelStatus_Success},
		{"NP-031 channelStatus: failure captures error", TestNP031_ChannelStatus_Failure},
		{"NP-032 channelStatus: empty channel defaults to email", TestNP032_ChannelStatus_EmptyDefaultsToEmail},
		{"NP-033 channelStatus: timestamp is RFC3339", TestNP033_ChannelStatus_TimestampRFC3339},
		{"NP-034 channelStatus: all fans out to three rows", TestNP034_ChannelStatus_AllFansOutToThreeRows},

		// notificationMetadata helper
		{"NP-050 metadata: basic fields always present", TestNP050_Metadata_BasicFields},
		{"NP-051 metadata: workspace name included when set", TestNP051_Metadata_WorkspaceName},
		{"NP-052 metadata: credit fields included when non-zero", TestNP052_Metadata_CreditFields},
		{"NP-053 metadata: provider name included when set", TestNP053_Metadata_ProviderName},
		{"NP-054 metadata: empty payload returns base fields", TestNP054_Metadata_EmptyPayload},

		// PersistNotification behaviour
		{"NP-060 persist: registered recipient gets userId", TestNP060_Persist_RegisteredRecipientGetsID},
		{"NP-061 persist: unregistered recipient stored with nil userId", TestNP061_Persist_UnregisteredRecipient},
		{"NP-062 persist: multiple recipients create multiple records", TestNP062_Persist_MultipleRecipients},
		{"NP-063 persist: delivery failure stores failed status", TestNP063_Persist_DeliveryFailureStatus},
		{"NP-064 persist: delivery failure stores error message", TestNP064_Persist_DeliveryFailureErrorMessage},
		{"NP-065 persist: no recipients creates one record", TestNP065_Persist_NoRecipients},
		{"NP-066 persist: correct notification type stored", TestNP066_Persist_CorrectType},
		{"NP-067 persist: correct channel stored", TestNP067_Persist_CorrectChannel},
		{"NP-068 persist: subject is populated", TestNP068_Persist_SubjectPopulated},
		{"NP-069 persist: workspaceId forwarded", TestNP069_Persist_WorkspaceIDForwarded},

		// processNotification → PersistNotification integration
		{"NP-080 process: invite persisted on success", TestNP080_Process_InvitePersistedOnSuccess},
		{"NP-081 process: unknown type persisted as failed", TestNP081_Process_UnknownTypePersistedAsFailed},
		{"NP-082 process: error from handler stored in record", TestNP082_Process_HandlerErrorStoredInRecord},
	}

	for _, tt := range tests {
		t.Run(tt.name, tt.fn)
	}
}

// ─────────────────────────────────────────────────────────────
// NP-001 … NP-014  notificationSubject
// ─────────────────────────────────────────────────────────────

func TestNP001_Subject_Invite(t *testing.T) {
	n := &NotificationPayload{Type: events.NotificationTypeInvite, WorkspaceName: "Acme"}
	s := notificationSubject(n)
	require.NotNil(t, s)
	assert.Contains(t, *s, "Acme")
	assert.Contains(t, *s, "invitation")
}

func TestNP002_Subject_InviteReminder(t *testing.T) {
	n := &NotificationPayload{Type: events.NotificationTypeInviteReminder, WorkspaceName: "Beta Corp"}
	s := notificationSubject(n)
	require.NotNil(t, s)
	assert.Contains(t, *s, "Beta Corp")
	assert.Contains(t, *s, "pending")
}

func TestNP003_Subject_InviteFinal(t *testing.T) {
	n := &NotificationPayload{Type: events.NotificationTypeInviteFinal, WorkspaceName: "Gamma LLC"}
	s := notificationSubject(n)
	require.NotNil(t, s)
	assert.Contains(t, *s, "Gamma LLC")
	assert.Contains(t, *s, "expires")
}

func TestNP004_Subject_Scheduler(t *testing.T) {
	n := &NotificationPayload{Type: events.NotificationTypeScheduler}
	s := notificationSubject(n)
	require.NotNil(t, s)
	assert.Contains(t, *s, "job")
}

func TestNP005_Subject_Job(t *testing.T) {
	n := &NotificationPayload{Type: events.NotificationTypeJob, JobID: "job-42"}
	s := notificationSubject(n)
	require.NotNil(t, s)
	assert.Contains(t, *s, "job-42")
}

func TestNP006_Subject_AccessGranted(t *testing.T) {
	n := &NotificationPayload{Type: events.NotificationTypeAccessGranted, WorkspaceName: "Delta"}
	s := notificationSubject(n)
	require.NotNil(t, s)
	assert.Contains(t, *s, "Access")
}

func TestNP010_Subject_IntegrationDisconnected(t *testing.T) {
	n := &NotificationPayload{Type: events.NotificationTypeIntegrationDisconnect, ProviderName: "Salesforce"}
	s := notificationSubject(n)
	require.NotNil(t, s)
	assert.Contains(t, *s, "Salesforce")
}

func TestNP011_Subject_IntegrationReminder(t *testing.T) {
	n := &NotificationPayload{Type: events.NotificationTypeIntegrationReminder, ProviderName: "HubSpot"}
	s := notificationSubject(n)
	require.NotNil(t, s)
	assert.Contains(t, *s, "HubSpot")
}

func TestNP012_Subject_OwnershipTransferred(t *testing.T) {
	n := &NotificationPayload{Type: events.NotificationTypeOwnershipTransferred, NewRole: "Owner", WorkspaceName: "Zeta"}
	s := notificationSubject(n)
	require.NotNil(t, s)
	assert.Contains(t, *s, "Owner")
	assert.Contains(t, *s, "Zeta")
}

func TestNP013_Subject_UnknownType(t *testing.T) {
	n := &NotificationPayload{Type: "some_future_type"}
	s := notificationSubject(n)
	require.NotNil(t, s)
	assert.Equal(t, "some_future_type", *s)
}

func TestNP014_Subject_NeverNil(t *testing.T) {
	types := []string{
		events.NotificationTypeInvite,
		events.NotificationTypeInviteReminder,
		events.NotificationTypeInviteFinal,
		events.NotificationTypeScheduler,
		events.NotificationTypeJob,
		events.NotificationTypeAccessGranted,
		events.NotificationTypeCreditsLow,
		events.NotificationTypeCreditsExhausted,
		events.NotificationTypeTableLimitReached,
		events.NotificationTypeIntegrationDisconnect,
		events.NotificationTypeIntegrationReminder,
		events.NotificationTypeOwnershipTransferred,
		events.NotificationTypeMemberJoined,
		"", // zero value
	}
	for _, tp := range types {
		n := &NotificationPayload{Type: tp}
		assert.NotNil(t, notificationSubject(n), "subject must never be nil for type %q", tp)
	}
}

// ─────────────────────────────────────────────────────────────
// NP-020 … NP-024  notificationChannels
// ─────────────────────────────────────────────────────────────

func TestNP020_Channels_Email(t *testing.T) {
	ch := notificationChannels(events.NotificationChannelEmail)
	require.Len(t, ch, 1)
	assert.Equal(t, "email", ch[0])
}

func TestNP021_Channels_EmptyDefaultsToEmail(t *testing.T) {
	ch := notificationChannels("")
	require.Len(t, ch, 1)
	assert.Equal(t, "email", ch[0])
}

func TestNP022_Channels_Slack(t *testing.T) {
	ch := notificationChannels(events.NotificationChannelSlack)
	require.Len(t, ch, 1)
	assert.Equal(t, "slack", ch[0])
}

func TestNP023_Channels_TeamsMapsToWebhook(t *testing.T) {
	// Teams uses incoming webhooks; map to the DB enum value "webhook"
	ch := notificationChannels(events.NotificationChannelTeams)
	require.Len(t, ch, 1)
	assert.Equal(t, "webhook", ch[0])
}

func TestNP024_Channels_All(t *testing.T) {
	ch := notificationChannels(events.NotificationChannelAll)
	assert.Len(t, ch, 3)
	assert.Contains(t, []string(ch), "email")
	assert.Contains(t, []string(ch), "slack")
	assert.Contains(t, []string(ch), "webhook")
}

// ─────────────────────────────────────────────────────────────
// NP-030 … NP-033  buildChannelStatus
// ─────────────────────────────────────────────────────────────

func TestNP030_ChannelStatus_Success(t *testing.T) {
	statuses := buildChannelStatus(events.NotificationChannelEmail, nil)
	require.Len(t, statuses, 1)
	assert.True(t, statuses[0].Success)
	assert.Nil(t, statuses[0].ErrorMessage)
	assert.Equal(t, "email", statuses[0].Channel)
}

func TestNP031_ChannelStatus_Failure(t *testing.T) {
	err := errors.New("SMTP timeout")
	statuses := buildChannelStatus(events.NotificationChannelEmail, err)
	require.Len(t, statuses, 1)
	assert.False(t, statuses[0].Success)
	require.NotNil(t, statuses[0].ErrorMessage)
	assert.Contains(t, *statuses[0].ErrorMessage, "SMTP timeout")
}

func TestNP032_ChannelStatus_EmptyDefaultsToEmail(t *testing.T) {
	statuses := buildChannelStatus("", nil)
	require.Len(t, statuses, 1)
	assert.Equal(t, "email", statuses[0].Channel)
}

func TestNP033_ChannelStatus_TimestampRFC3339(t *testing.T) {
	before := time.Now().UTC().Add(-time.Second)
	statuses := buildChannelStatus(events.NotificationChannelEmail, nil)
	after := time.Now().UTC().Add(time.Second)

	require.Len(t, statuses, 1)

	ts, err := time.Parse(time.RFC3339, statuses[0].Timestamp)
	require.NoError(t, err, "timestamp must be valid RFC3339")
	assert.True(t, ts.After(before) && ts.Before(after), "timestamp must be within test window")
}

func TestNP034_ChannelStatus_AllFansOutToThreeRows(t *testing.T) {
	statuses := buildChannelStatus(events.NotificationChannelAll, nil)
	require.Len(t, statuses, 3, "'all' channel must produce one row per underlying channel")

	gotChannels := map[string]bool{}
	for _, s := range statuses {
		gotChannels[s.Channel] = true
		assert.True(t, s.Success)
		assert.Nil(t, s.ErrorMessage)
	}
	assert.True(t, gotChannels["email"])
	assert.True(t, gotChannels["slack"])
	assert.True(t, gotChannels["webhook"])
}

// ─────────────────────────────────────────────────────────────
// NP-050 … NP-054  notificationMetadata
// ─────────────────────────────────────────────────────────────

func asMap(t *testing.T, raw interface{}) map[string]interface{} {
	t.Helper()
	b, err := json.Marshal(raw)
	require.NoError(t, err)
	var m map[string]interface{}
	require.NoError(t, json.Unmarshal(b, &m))
	return m
}

func TestNP050_Metadata_BasicFields(t *testing.T) {
	n := &NotificationPayload{
		NotificationID: "n-1",
		OrganizationID: "org-2",
		RecipientIDs:   []string{"a@b.com", "c@d.com"},
	}
	m := asMap(t, notificationMetadata(n))
	assert.Equal(t, "n-1", m["notification_id"])
	assert.Equal(t, "org-2", m["organization_id"])
	assert.EqualValues(t, 2, m["recipient_count"])
}

func TestNP051_Metadata_WorkspaceName(t *testing.T) {
	n := &NotificationPayload{WorkspaceName: "Finance"}
	m := asMap(t, notificationMetadata(n))
	assert.Equal(t, "Finance", m["workspace_name"])
}

func TestNP052_Metadata_CreditFields(t *testing.T) {
	n := &NotificationPayload{TotalCredits: 1000, UsedCredits: 900, AvailableCredits: 100}
	m := asMap(t, notificationMetadata(n))
	assert.EqualValues(t, 1000, m["total_credits"])
	assert.EqualValues(t, 900, m["used_credits"])
	assert.EqualValues(t, 100, m["available_credits"])
}

func TestNP053_Metadata_ProviderName(t *testing.T) {
	n := &NotificationPayload{ProviderName: "Salesforce", TotalAffected: 5}
	m := asMap(t, notificationMetadata(n))
	assert.Equal(t, "Salesforce", m["provider_name"])
	assert.EqualValues(t, 5, m["total_affected"])
}

func TestNP054_Metadata_EmptyPayload(t *testing.T) {
	n := &NotificationPayload{}
	m := asMap(t, notificationMetadata(n))
	// Base keys are always present even for empty payloads
	_, hasNotifID := m["notification_id"]
	_, hasOrgID := m["organization_id"]
	_, hasCount := m["recipient_count"]
	assert.True(t, hasNotifID)
	assert.True(t, hasOrgID)
	assert.True(t, hasCount)
}

// ─────────────────────────────────────────────────────────────
// NP-060 … NP-069  PersistNotification behaviour
// ─────────────────────────────────────────────────────────────

func TestNP060_Persist_RegisteredRecipientGetsID(t *testing.T) {
	repo := new(datamocks.RepositoryManager)
	userID := "user-uuid-111"
	repo.On("GetUserByEmail", mock.Anything, "alice@example.com").
		Return(&models.User{ID: userID}, nil)

	done, runFn := waitForN(1)
	repo.On("CreateNotification", mock.Anything, mock.AnythingOfType("*models.Notification")).
		Return(nil).Run(runFn)

	h := buildHandler(t, repo)
	h.PersistNotification(context.Background(), &NotificationPayload{
		Type:         events.NotificationTypeInvite,
		RecipientIDs: []string{"alice@example.com"},
	}, nil)

	awaitOrFail(t, done, 500*time.Millisecond, "CreateNotification")

	// Verify userId was set to the resolved user ID
	calls := repo.Calls
	var created *models.Notification
	for _, c := range calls {
		if c.Method == "CreateNotification" {
			created = c.Arguments.Get(1).(*models.Notification)
		}
	}
	require.NotNil(t, created)
	require.NotNil(t, created.UserID)
	assert.Equal(t, userID, *created.UserID)

	repo.AssertExpectations(t)
}

func TestNP061_Persist_UnregisteredRecipient(t *testing.T) {
	repo := new(datamocks.RepositoryManager)
	// User not found
	repo.On("GetUserByEmail", mock.Anything, "ghost@example.com").
		Return((*models.User)(nil), fmt.Errorf("not found"))

	done, runFn := waitForN(1)
	repo.On("CreateNotification", mock.Anything, mock.AnythingOfType("*models.Notification")).
		Return(nil).Run(runFn)

	h := buildHandler(t, repo)
	h.PersistNotification(context.Background(), &NotificationPayload{
		Type:         events.NotificationTypeInvite,
		RecipientIDs: []string{"ghost@example.com"},
	}, nil)

	awaitOrFail(t, done, 500*time.Millisecond, "CreateNotification")

	calls := repo.Calls
	var created *models.Notification
	for _, c := range calls {
		if c.Method == "CreateNotification" {
			created = c.Arguments.Get(1).(*models.Notification)
		}
	}
	require.NotNil(t, created)
	assert.Nil(t, created.UserID, "userId should be nil when user not found")

	repo.AssertExpectations(t)
}

func TestNP062_Persist_MultipleRecipients(t *testing.T) {
	repo := new(datamocks.RepositoryManager)
	emails := []string{"a@ex.com", "b@ex.com", "c@ex.com"}

	repo.On("GetUserByEmail", mock.Anything, "a@ex.com").Return(&models.User{ID: "uid-a"}, nil)
	repo.On("GetUserByEmail", mock.Anything, "b@ex.com").Return((*models.User)(nil), fmt.Errorf("not found"))
	repo.On("GetUserByEmail", mock.Anything, "c@ex.com").Return(&models.User{ID: "uid-c"}, nil)

	done, runFn := waitForN(3) // 3 records expected, one per email
	repo.On("CreateNotification", mock.Anything, mock.AnythingOfType("*models.Notification")).
		Return(nil).Run(runFn)

	h := buildHandler(t, repo)
	h.PersistNotification(context.Background(), &NotificationPayload{
		Type:         events.NotificationTypeJob,
		RecipientIDs: emails,
		JobID:        "j-99",
	}, nil)

	awaitOrFail(t, done, 500*time.Millisecond, "3 × CreateNotification")

	// Count actual CreateNotification invocations
	count := 0
	for _, c := range repo.Calls {
		if c.Method == "CreateNotification" {
			count++
		}
	}
	assert.Equal(t, 3, count, "one record per recipient email")
	repo.AssertExpectations(t)
}

func TestNP063_Persist_DeliveryFailureStatus(t *testing.T) {
	repo := new(datamocks.RepositoryManager)
	repo.On("GetUserByEmail", mock.Anything, mock.Anything).Return((*models.User)(nil), nil)

	done, runFn := waitForN(1)
	repo.On("CreateNotification", mock.Anything, mock.AnythingOfType("*models.Notification")).
		Return(nil).Run(runFn)

	h := buildHandler(t, repo)
	deliveryErr := errors.New("SMTP connection refused")
	h.PersistNotification(context.Background(), &NotificationPayload{
		Type:         events.NotificationTypeCreditsLow,
		RecipientIDs: []string{"admin@corp.com"},
	}, deliveryErr)

	awaitOrFail(t, done, 500*time.Millisecond, "CreateNotification")

	var created *models.Notification
	for _, c := range repo.Calls {
		if c.Method == "CreateNotification" {
			created = c.Arguments.Get(1).(*models.Notification)
		}
	}
	require.NotNil(t, created)
	assert.Equal(t, models.NotificationAggregatedStatusFailed, created.AggregatedStatus)
}

func TestNP064_Persist_DeliveryFailureErrorMessage(t *testing.T) {
	repo := new(datamocks.RepositoryManager)
	repo.On("GetUserByEmail", mock.Anything, mock.Anything).Return((*models.User)(nil), nil)

	done, runFn := waitForN(1)
	repo.On("CreateNotification", mock.Anything, mock.AnythingOfType("*models.Notification")).
		Return(nil).Run(runFn)

	h := buildHandler(t, repo)
	deliveryErr := errors.New("rate limit exceeded")
	h.PersistNotification(context.Background(), &NotificationPayload{
		Type:         events.NotificationTypeCreditsExhausted,
		RecipientIDs: []string{"owner@corp.com"},
	}, deliveryErr)

	awaitOrFail(t, done, 500*time.Millisecond, "CreateNotification")

	var created *models.Notification
	for _, c := range repo.Calls {
		if c.Method == "CreateNotification" {
			created = c.Arguments.Get(1).(*models.Notification)
		}
	}
	require.NotNil(t, created)
	require.NotNil(t, created.ErrorMessage)
	assert.Contains(t, *created.ErrorMessage, "rate limit exceeded")
}

func TestNP065_Persist_NoRecipients(t *testing.T) {
	// Slack-only notification: no email recipients → still write one record
	repo := new(datamocks.RepositoryManager)

	done, runFn := waitForN(1)
	repo.On("CreateNotification", mock.Anything, mock.AnythingOfType("*models.Notification")).
		Return(nil).Run(runFn)

	h := buildHandler(t, repo)
	h.PersistNotification(context.Background(), &NotificationPayload{
		Type:    events.NotificationTypeScheduler,
		Channel: events.NotificationChannelSlack,
		// RecipientIDs intentionally empty
	}, nil)

	awaitOrFail(t, done, 500*time.Millisecond, "CreateNotification with no recipients")

	count := 0
	for _, c := range repo.Calls {
		if c.Method == "CreateNotification" {
			count++
		}
	}
	assert.Equal(t, 1, count)
	repo.AssertExpectations(t)
}

func TestNP066_Persist_CorrectType(t *testing.T) {
	repo := new(datamocks.RepositoryManager)
	repo.On("GetUserByEmail", mock.Anything, mock.Anything).Return((*models.User)(nil), nil)

	done, runFn := waitForN(1)
	repo.On("CreateNotification", mock.Anything, mock.AnythingOfType("*models.Notification")).
		Return(nil).Run(runFn)

	h := buildHandler(t, repo)
	h.PersistNotification(context.Background(), &NotificationPayload{
		Type:          events.NotificationTypeOwnershipTransferred,
		RecipientIDs:  []string{"new-owner@corp.com"},
		NewRole:       "Owner",
		WorkspaceName: "HQ",
	}, nil)

	awaitOrFail(t, done, 500*time.Millisecond, "CreateNotification")

	var created *models.Notification
	for _, c := range repo.Calls {
		if c.Method == "CreateNotification" {
			created = c.Arguments.Get(1).(*models.Notification)
		}
	}
	require.NotNil(t, created)
	require.NotNil(t, created.Type)
	assert.Equal(t, events.NotificationTypeOwnershipTransferred, *created.Type)
}

func TestNP067_Persist_CorrectChannel(t *testing.T) {
	repo := new(datamocks.RepositoryManager)
	repo.On("GetUserByEmail", mock.Anything, mock.Anything).Return((*models.User)(nil), nil)

	done, runFn := waitForN(1)
	repo.On("CreateNotification", mock.Anything, mock.AnythingOfType("*models.Notification")).
		Return(nil).Run(runFn)

	h := buildHandler(t, repo)
	h.PersistNotification(context.Background(), &NotificationPayload{
		Type:         events.NotificationTypeJob,
		Channel:      events.NotificationChannelSlack,
		RecipientIDs: []string{"ops@corp.com"},
	}, nil)

	awaitOrFail(t, done, 500*time.Millisecond, "CreateNotification")

	var created *models.Notification
	for _, c := range repo.Calls {
		if c.Method == "CreateNotification" {
			created = c.Arguments.Get(1).(*models.Notification)
		}
	}
	require.NotNil(t, created)
	assert.Contains(t, []string(created.Channels), "slack")
}

func TestNP068_Persist_SubjectPopulated(t *testing.T) {
	repo := new(datamocks.RepositoryManager)
	repo.On("GetUserByEmail", mock.Anything, mock.Anything).Return((*models.User)(nil), nil)

	done, runFn := waitForN(1)
	repo.On("CreateNotification", mock.Anything, mock.AnythingOfType("*models.Notification")).
		Return(nil).Run(runFn)

	h := buildHandler(t, repo)
	h.PersistNotification(context.Background(), &NotificationPayload{
		Type:          events.NotificationTypeInvite,
		WorkspaceName: "Rocket",
		RecipientIDs:  []string{"hire@rocket.io"},
	}, nil)

	awaitOrFail(t, done, 500*time.Millisecond, "CreateNotification")

	var created *models.Notification
	for _, c := range repo.Calls {
		if c.Method == "CreateNotification" {
			created = c.Arguments.Get(1).(*models.Notification)
		}
	}
	require.NotNil(t, created)
	require.NotNil(t, created.Subject)
	assert.Contains(t, *created.Subject, "Rocket")
}

func TestNP069_Persist_WorkspaceIDForwarded(t *testing.T) {
	repo := new(datamocks.RepositoryManager)
	repo.On("GetUserByEmail", mock.Anything, mock.Anything).Return((*models.User)(nil), nil)

	done, runFn := waitForN(1)
	repo.On("CreateNotification", mock.Anything, mock.AnythingOfType("*models.Notification")).
		Return(nil).Run(runFn)

	h := buildHandler(t, repo)
	h.PersistNotification(context.Background(), &NotificationPayload{
		Type:         events.NotificationTypeTableLimitReached,
		WorkspaceID:  "ws-789",
		RecipientIDs: []string{"admin@corp.com"},
	}, nil)

	awaitOrFail(t, done, 500*time.Millisecond, "CreateNotification")

	var created *models.Notification
	for _, c := range repo.Calls {
		if c.Method == "CreateNotification" {
			created = c.Arguments.Get(1).(*models.Notification)
		}
	}
	require.NotNil(t, created)
	require.NotNil(t, created.WorkspaceID)
	assert.Equal(t, "ws-789", *created.WorkspaceID)
}

// ─────────────────────────────────────────────────────────────
// NP-080 … NP-082  processNotification → PersistNotification
// ─────────────────────────────────────────────────────────────

// buildProcessConsumer creates a minimal NotificationConsumer suitable for
// calling processNotification directly.
func buildProcessConsumer(t *testing.T, handler *NotificationHandler) *NotificationConsumer {
	t.Helper()
	return &NotificationConsumer{
		handler:  handler,
		logger:   newTestLogger(),
		stopChan: make(chan struct{}),
	}
}

// inviteMessage returns a pre-marshalled notification message for an invite
// using the supplied email as the single recipient.
func inviteMessage(email, wsName, inviteID string) *NotificationMessage {
	payload := map[string]interface{}{
		"type":            events.NotificationTypeInvite,
		"notification_id": "notif-auto-1",
		"recipient_ids":   []string{email},
		"workspace_name":  wsName,
		"inviter_name":    "Test Inviter",
		"inviter_email":   "inviter@test.com",
		"role":            "viewer",
		"invite_id":       inviteID,
		"channel":         "",
	}
	return &NotificationMessage{
		Payload:       payload,
		MessageConfig: &MessageConfig{},
		EventType:     "notification",
	}
}

func TestNP080_Process_InvitePersistedOnSuccess(t *testing.T) {
	repo := new(datamocks.RepositoryManager)
	repo.On("GetUserByEmail", mock.Anything, "member@example.com").
		Return(&models.User{ID: "uid-mem"}, nil)

	done, runFn := waitForN(1)
	repo.On("CreateNotification", mock.Anything, mock.AnythingOfType("*models.Notification")).
		Return(nil).Run(runFn)

	h := buildHandler(t, repo)
	c := buildProcessConsumer(t, h)

	err := c.processNotification(context.Background(), inviteMessage("member@example.com", "Acme", "inv-1"))
	assert.NoError(t, err, "valid invite should not return an error")

	awaitOrFail(t, done, 500*time.Millisecond, "CreateNotification after processNotification")

	var created *models.Notification
	for _, call := range repo.Calls {
		if call.Method == "CreateNotification" {
			created = call.Arguments.Get(1).(*models.Notification)
		}
	}
	require.NotNil(t, created)
	assert.Equal(t, models.NotificationAggregatedStatusSuccess, created.AggregatedStatus)
	assert.Nil(t, created.ErrorMessage, "no error message on success")
	repo.AssertExpectations(t)
}

func TestNP081_Process_UnknownTypePersistedAsFailed(t *testing.T) {
	repo := new(datamocks.RepositoryManager)
	// No GetUserByEmail call expected (no recipients in payload)
	done, runFn := waitForN(1)
	repo.On("CreateNotification", mock.Anything, mock.AnythingOfType("*models.Notification")).
		Return(nil).Run(runFn)

	h := buildHandler(t, repo)
	c := buildProcessConsumer(t, h)

	msg := &NotificationMessage{
		Payload: map[string]interface{}{
			"type":          "totally_unknown_type",
			"recipient_ids": []string{},
		},
		MessageConfig: &MessageConfig{},
		EventType:     "notification",
	}

	err := c.processNotification(context.Background(), msg)
	assert.Error(t, err, "unknown type should return error")
	assert.Contains(t, err.Error(), "totally_unknown_type")

	awaitOrFail(t, done, 500*time.Millisecond, "CreateNotification after unknown-type")

	var created *models.Notification
	for _, call := range repo.Calls {
		if call.Method == "CreateNotification" {
			created = call.Arguments.Get(1).(*models.Notification)
		}
	}
	require.NotNil(t, created)
	assert.Equal(t, models.NotificationAggregatedStatusFailed, created.AggregatedStatus)
}

func TestNP082_Process_HandlerErrorStoredInRecord(t *testing.T) {
	// Use an email provider that always fails so HandleInvite returns an error.
	repo := new(datamocks.RepositoryManager)
	repo.On("GetUserByEmail", mock.Anything, "fail@example.com").
		Return((*models.User)(nil), nil)

	done, runFn := waitForN(1)
	repo.On("CreateNotification", mock.Anything, mock.AnythingOfType("*models.Notification")).
		Return(nil).Run(runFn)

	// Failing email provider
	failingEmail := &mockEmailSender{err: errors.New("provider unavailable")}
	h := &NotificationHandler{
		emailProvider: failingEmail,
		logger:        newTestLogger(),
		frontendURL:   "http://localhost:3000",
		repo:          repo,
		config:        &entities.Config{},
	}
	c := buildProcessConsumer(t, h)

	err := c.processNotification(context.Background(),
		inviteMessage("fail@example.com", "ErrWorkspace", "inv-err"))
	assert.Error(t, err, "email failure should propagate as handler error")

	awaitOrFail(t, done, 500*time.Millisecond, "CreateNotification after handler error")

	var created *models.Notification
	for _, call := range repo.Calls {
		if call.Method == "CreateNotification" {
			created = call.Arguments.Get(1).(*models.Notification)
		}
	}
	require.NotNil(t, created)
	assert.Equal(t, models.NotificationAggregatedStatusFailed, created.AggregatedStatus)
	require.NotNil(t, created.ErrorMessage)
	assert.Contains(t, *created.ErrorMessage, "provider unavailable")
}

func TestBillingNotificationDelivery(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		wantDelivery := false
		for _, kind := range []string{NotificationTypeCreditsWarning, NotificationTypeCreditsLow, NotificationTypeCreditsExhausted, NotificationTypeTableLimitReached} {
			t.Run(fmt.Sprintf("%s/enabled=%t", kind, enabled), func(t *testing.T) {
				repo := new(datamocks.RepositoryManager)
				repo.On("GetUserByEmail", mock.Anything, mock.Anything).Return((*models.User)(nil), nil).Maybe()
				repo.On("CreateNotification", mock.Anything, mock.Anything).Return(nil).Maybe()
				h := buildHandler(t, repo)
				rec := &recordingEmailProvider{}
				h.emailProvider = rec
				c := buildProcessConsumer(t, h)
				c.config = &entities.Config{}
				c.config.Features.BillingEnabled = enabled
				err := c.processNotification(context.Background(), &NotificationMessage{Payload: NotificationPayload{Type: kind, RecipientIDs: []string{"admin@example.test"}}})
				require.NoError(t, err)
				assert.Equal(t, wantDelivery, rec.body != "")
			})
		}
	}
}
