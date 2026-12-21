package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	notifsse "github.com/texauhq/texau-v3-workflows/services/backend/notifications/sse"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/localauth"
	tablesse "github.com/texauhq/texau-v3-workflows/services/backend/sse"
)

// adminUserRepo keeps users by id and records password and email writes.
type adminUserRepo struct {
	nopRepo
	users          map[string]*models.User
	passwordHashes map[string]string
	emailUpdates   int
	updateEmailErr error
}

func newAdminUserRepo(users ...*models.User) *adminUserRepo {
	r := &adminUserRepo{users: map[string]*models.User{}, passwordHashes: map[string]string{}}
	for _, u := range users {
		r.users[u.ID] = u
	}
	return r
}

func (r *adminUserRepo) GetUserByID(ctx context.Context, id string) (*models.User, error) {
	if u, ok := r.users[id]; ok {
		return u, nil
	}
	return nil, errors.New("failed to get user by ID: record not found")
}

func (r *adminUserRepo) GetUserByEmail(ctx context.Context, email string) (*models.User, error) {
	for _, u := range r.users {
		if u.Email == email {
			return u, nil
		}
	}
	return nil, nil
}

func (r *adminUserRepo) SetUserPassword(ctx context.Context, userID, hash string) error {
	r.passwordHashes[userID] = hash
	return nil
}

func (r *adminUserRepo) UpdateUserEmail(ctx context.Context, userID, email string, verifiedAt *time.Time) error {
	if r.updateEmailErr != nil {
		return r.updateEmailErr
	}
	r.emailUpdates++
	u := r.users[userID]
	u.Email = email
	u.EmailVerifiedAt = verifiedAt
	return nil
}

// fakeClerk is a Clerk Backend API stand-in. It records each call as "METHOD /path".
type fakeClerk struct {
	mu        sync.Mutex
	calls     []string
	bodies    map[string]map[string]interface{}
	failOn    map[string]int    // "METHOD /path" -> status to answer
	failCode  map[string]string // "METHOD /path" -> Clerk error code
	user      clients.ClerkUser
	newAddrID string
}

func newFakeClerk(t *testing.T, clerkUserID, email string) (*fakeClerk, *clients.ClerkClient) {
	t.Helper()
	fc := &fakeClerk{
		bodies:    map[string]map[string]interface{}{},
		failOn:    map[string]int{},
		failCode:  map[string]string{},
		newAddrID: "idn_new",
		user: clients.ClerkUser{
			ID:                    clerkUserID,
			PrimaryEmailAddressID: "idn_old",
			EmailAddresses:        []clients.ClerkEmailAddress{{ID: "idn_old", EmailAddress: email}},
		},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Method + " " + r.URL.Path
		raw, _ := io.ReadAll(r.Body)
		fc.mu.Lock()
		fc.calls = append(fc.calls, key)
		if len(raw) > 0 {
			body := map[string]interface{}{}
			_ = json.Unmarshal(raw, &body)
			fc.bodies[key] = body
		}
		status, fail := fc.failOn[key]
		code := fc.failCode[key]
		fc.mu.Unlock()

		if r.Header.Get("Authorization") != "Bearer sk_test_admin" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if fail {
			w.WriteHeader(status)
			_, _ = fmt.Fprintf(w, `{"errors":[{"code":%q,"message":"rejected","long_message":"Clerk rejected this request"}]}`, code)
			return
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/users/"+clerkUserID:
			_ = json.NewEncoder(w).Encode(fc.user)
		case r.Method == http.MethodPost && r.URL.Path == "/email_addresses":
			_ = json.NewEncoder(w).Encode(map[string]string{"id": fc.newAddrID, "email_address": "x"})
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	t.Cleanup(srv.Close)

	base := logrus.New()
	base.SetOutput(io.Discard)
	client := clients.NewClerkClient(&entities.Config{ClerkSecretKey: "sk_test_admin"}, &clients.Logger{Logger: base})
	client.BaseURL = srv.URL
	return fc, client
}

func (fc *fakeClerk) callList() []string {
	fc.mu.Lock()
	defer fc.mu.Unlock()
	return append([]string(nil), fc.calls...)
}

func newAdminUserService(repo *adminUserRepo) (*service, *capturedEmails) {
	base := logrus.New()
	base.SetOutput(io.Discard)
	mail := &capturedEmails{}
	return &service{
		config:        &entities.Config{JWTSecret: localAuthTestSecret},
		repo:          repo,
		logger:        &clients.Logger{Logger: base},
		redisClient:   &memRedisClient{data: map[string]string{}},
		eventProducer: mail,
	}, mail
}

func enableTestEmail(svc *service) {
	svc.config.EmailProvider = "smtp"
	svc.config.SMTPHost = "smtp.example.com"
	svc.config.SMTPFrom = "noreply@example.com"
	svc.config.AppURL = "https://texau.example.com"
}

func domainStatus(t *testing.T, err error) int {
	t.Helper()
	var domainErr *backendErrors.DomainError
	require.ErrorAs(t, err, &domainErr)
	return domainErr.StatusCode
}

func localUser(id, email string) *models.User {
	pw, _ := localauth.HashPassword("old-password-123")
	now := time.Now()
	return &models.User{ID: id, Email: email, ClerkUserID: "local:" + id, Password: &pw, EmailVerifiedAt: &now}
}

func clerkUser(id, email string) *models.User {
	return &models.User{ID: id, Email: email, ClerkUserID: "user_clerk_" + id}
}

// ==================== Reset password: lookups ====================

func TestAdminResetUserPassword_TargetLookup(t *testing.T) {
	deletedAt := time.Now()
	deleted := localUser("gone", "gone@example.com")
	deleted.DeletedAt = &deletedAt
	svc, _ := newAdminUserService(newAdminUserRepo(deleted))
	ctx := context.Background()

	_, err := svc.AdminResetUserPassword(ctx, " ", "new-password-123")
	assert.Equal(t, http.StatusBadRequest, domainStatus(t, err))

	_, err = svc.AdminResetUserPassword(ctx, "missing", "new-password-123")
	assert.Equal(t, http.StatusNotFound, domainStatus(t, err))

	_, err = svc.AdminResetUserPassword(ctx, "gone", "new-password-123")
	assert.Equal(t, http.StatusNotFound, domainStatus(t, err), "a deleted user is not a target")
}

// ==================== Reset password: local accounts ====================

func TestAdminResetUserPassword_Local_SetsPasswordAndEndsSessions(t *testing.T) {
	ctx := context.Background()
	user := localUser("u1", "ada@example.com")
	repo := newAdminUserRepo(user)
	svc, _ := newAdminUserService(repo)

	oldToken, _, err := localauth.IssueToken(localAuthTestSecret, user.ID, time.Now().Add(-time.Minute))
	require.NoError(t, err)
	_, err = svc.VerifyLocalToken(ctx, oldToken)
	require.NoError(t, err)

	got, err := svc.AdminResetUserPassword(ctx, user.ID, "new-password-123")
	require.NoError(t, err)
	assert.Equal(t, responses.AdminPasswordResetSet, got.Method)
	assert.Equal(t, user.ID, got.UserID)
	assert.True(t, localauth.CheckPassword(repo.passwordHashes[user.ID], "new-password-123"))

	_, err = svc.VerifyLocalToken(ctx, oldToken)
	assert.Error(t, err, "sessions from before the admin reset must end")
}

func TestAdminResetUserPassword_Local_RejectsShortPassword(t *testing.T) {
	user := localUser("u1", "ada@example.com")
	repo := newAdminUserRepo(user)
	svc, _ := newAdminUserService(repo)

	_, err := svc.AdminResetUserPassword(context.Background(), user.ID, "short")
	assert.Equal(t, backendErrors.CodeValidationFailed, domainCode(t, err))
	assert.Empty(t, repo.passwordHashes)
}

func TestAdminResetUserPassword_Local_NoPasswordEmailsResetLink(t *testing.T) {
	ctx := context.Background()
	user := localUser("u1", "ada@example.com")
	repo := newAdminUserRepo(user)
	svc, mail := newAdminUserService(repo)
	enableTestEmail(svc)

	got, err := svc.AdminResetUserPassword(ctx, user.ID, "")
	require.NoError(t, err)
	assert.Equal(t, responses.AdminPasswordResetEmailSent, got.Method)
	assert.Empty(t, repo.passwordHashes, "sending a link must not change the password")

	require.Len(t, mail.sent, 1)
	assert.Equal(t, "ada@example.com", mail.sent[0].To)
	token := linkToken(t, mail.sent[0].Text)

	// The emailed link is the normal reset link.
	require.NoError(t, svc.LocalResetPassword(ctx, token, "chosen-by-user-1"))
	assert.True(t, localauth.CheckPassword(repo.passwordHashes[user.ID], "chosen-by-user-1"))
}

func TestAdminResetUserPassword_Local_NoPasswordWithoutEmailIsNotImplemented(t *testing.T) {
	user := localUser("u1", "ada@example.com")
	svc, mail := newAdminUserService(newAdminUserRepo(user))

	_, err := svc.AdminResetUserPassword(context.Background(), user.ID, "")
	assert.Equal(t, http.StatusNotImplemented, domainStatus(t, err))
	assert.Empty(t, mail.sent)
}

// ==================== Reset password: Clerk accounts ====================

func TestAdminResetUserPassword_Clerk_SetsPasswordInClerk(t *testing.T) {
	user := clerkUser("u1", "ada@example.com")
	repo := newAdminUserRepo(user)
	svc, _ := newAdminUserService(repo)
	fc, client := newFakeClerk(t, user.ClerkUserID, user.Email)
	svc.clerkClient = client

	got, err := svc.AdminResetUserPassword(context.Background(), user.ID, "new-password-123")
	require.NoError(t, err)
	assert.Equal(t, responses.AdminPasswordResetSet, got.Method)

	key := "PATCH /users/" + user.ClerkUserID
	assert.Equal(t, []string{key}, fc.callList())
	assert.Equal(t, "new-password-123", fc.bodies[key]["password"])
	assert.Equal(t, true, fc.bodies[key]["sign_out_of_other_sessions"])
	assert.Empty(t, repo.passwordHashes, "Clerk accounts keep no password in the database")
}

func TestAdminResetUserPassword_Clerk_RejectedPasswordIsBadRequest(t *testing.T) {
	user := clerkUser("u1", "ada@example.com")
	svc, _ := newAdminUserService(newAdminUserRepo(user))
	fc, client := newFakeClerk(t, user.ClerkUserID, user.Email)
	fc.failOn["PATCH /users/"+user.ClerkUserID] = http.StatusUnprocessableEntity
	fc.failCode["PATCH /users/"+user.ClerkUserID] = "form_password_pwned"
	svc.clerkClient = client

	_, err := svc.AdminResetUserPassword(context.Background(), user.ID, "password123")
	var domainErr *backendErrors.DomainError
	require.ErrorAs(t, err, &domainErr)
	assert.Equal(t, http.StatusBadRequest, domainErr.StatusCode)
	assert.Equal(t, "Clerk rejected this request", domainErr.Message)
}

func TestAdminResetUserPassword_Clerk_RequiresPassword(t *testing.T) {
	user := clerkUser("u1", "ada@example.com")
	svc, _ := newAdminUserService(newAdminUserRepo(user))
	fc, client := newFakeClerk(t, user.ClerkUserID, user.Email)
	svc.clerkClient = client

	_, err := svc.AdminResetUserPassword(context.Background(), user.ID, "")
	assert.Equal(t, backendErrors.CodeMissingField, domainCode(t, err))
	assert.Empty(t, fc.callList())
}

func TestAdminResetUserPassword_Clerk_NoClientIsNotImplemented(t *testing.T) {
	user := clerkUser("u1", "ada@example.com")
	svc, _ := newAdminUserService(newAdminUserRepo(user))

	_, err := svc.AdminResetUserPassword(context.Background(), user.ID, "new-password-123")
	assert.Equal(t, http.StatusNotImplemented, domainStatus(t, err))
}

// ==================== Change email: validation ====================

func TestAdminChangeUserEmail_Validation(t *testing.T) {
	ctx := context.Background()
	user := localUser("u1", "ada@example.com")
	other := localUser("u2", "taken@example.com")
	repo := newAdminUserRepo(user, other)
	svc, _ := newAdminUserService(repo)

	_, err := svc.AdminChangeUserEmail(ctx, user.ID, "not-an-email")
	assert.Equal(t, http.StatusBadRequest, domainStatus(t, err))

	_, err = svc.AdminChangeUserEmail(ctx, user.ID, "ADA@example.com")
	assert.Equal(t, backendErrors.CodeInvalidInput, domainCode(t, err), "same address is refused")

	_, err = svc.AdminChangeUserEmail(ctx, user.ID, "Taken@Example.com")
	assert.Equal(t, backendErrors.CodeEmailTaken, domainCode(t, err))

	_, err = svc.AdminChangeUserEmail(ctx, "missing", "new@example.com")
	assert.Equal(t, http.StatusNotFound, domainStatus(t, err))

	assert.Zero(t, repo.emailUpdates)
}

func TestAdminChangeUserEmail_UniqueViolationIsConflict(t *testing.T) {
	user := localUser("u1", "ada@example.com")
	repo := newAdminUserRepo(user)
	repo.updateEmailErr = data.ErrUserEmailTaken
	svc, _ := newAdminUserService(repo)

	_, err := svc.AdminChangeUserEmail(context.Background(), user.ID, "new@example.com")
	assert.Equal(t, backendErrors.CodeEmailTaken, domainCode(t, err))
}

// ==================== Change email: local accounts ====================

func TestAdminChangeUserEmail_Local_SavesUnverifiedAndSendsVerifyLink(t *testing.T) {
	ctx := context.Background()
	user := localUser("u1", "ada@example.com")
	repo := newAdminUserRepo(user)
	svc, mail := newAdminUserService(repo)
	enableTestEmail(svc)

	got, err := svc.AdminChangeUserEmail(ctx, user.ID, "  Ada.New@Example.com ")
	require.NoError(t, err)
	assert.Equal(t, &responses.AdminChangeEmailResponse{
		UserID:        user.ID,
		Email:         "ada.new@example.com",
		PreviousEmail: "ada@example.com",
		EmailVerified: false,
	}, got)
	assert.Equal(t, "ada.new@example.com", user.Email)
	assert.Nil(t, user.EmailVerifiedAt, "the new address is not verified yet")

	require.Len(t, mail.sent, 1)
	assert.Equal(t, "ada.new@example.com", mail.sent[0].To)
	require.NoError(t, svc.LocalVerifyEmail(ctx, linkToken(t, mail.sent[0].Text)))
}

func TestAdminChangeUserEmail_Local_EndsSessions(t *testing.T) {
	ctx := context.Background()
	user := localUser("local-email-change", "ada@example.com")
	svc, _ := newAdminUserService(newAdminUserRepo(user))
	oldToken, _, err := localauth.IssueToken(localAuthTestSecret, user.ID, time.Now().Add(-time.Minute))
	require.NoError(t, err)
	_, err = svc.VerifyLocalToken(ctx, oldToken)
	require.NoError(t, err)

	_, err = svc.AdminChangeUserEmail(ctx, user.ID, "ada.new@example.com")
	require.NoError(t, err)

	_, err = svc.VerifyLocalToken(ctx, oldToken)
	require.Error(t, err, "the previous local session must end")
}

func TestAdminChangeUserEmail_DisconnectsStreams(t *testing.T) {
	for _, tc := range []struct {
		name string
		user *models.User
	}{
		{name: "local", user: localUser("local-stream-change", "ada@example.com")},
		{name: "Clerk", user: clerkUser("clerk-stream-change", "ada@example.com")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newAdminUserService(newAdminUserRepo(tc.user))
			if tc.name == "Clerk" {
				_, svc.clerkClient = newFakeClerk(t, tc.user.ClerkUserID, tc.user.Email)
			}
			tables := tablesse.NewSSEManager(svc.logger)
			tableClient := &tablesse.SSEClient{
				ID: "table-client", UserID: tc.user.ID, Channel: make(chan []byte, 1), Done: make(chan bool),
			}
			require.NoError(t, tables.AddClient("table", tableClient))
			t.Cleanup(func() { tables.RemoveClient("table", tableClient.ID) })

			notifications := notifsse.NewManager(svc.logger)
			notifClient := &notifsse.Client{
				ID: "notification-client", UserID: tc.user.ID, Channel: make(chan []byte, 1), Done: make(chan bool),
			}
			require.NoError(t, notifications.AddClient(tc.user.ID, notifClient))
			t.Cleanup(func() { notifications.RemoveClient(tc.user.ID, notifClient.ID) })

			_, err := svc.AdminChangeUserEmail(context.Background(), tc.user.ID, "ada.new@example.com")
			require.NoError(t, err)

			assert.True(t, tableClient.IsClosed(), "table stream must close")
			assert.True(t, notifClient.IsClosed(), "notification stream must close")
		})
	}
}

// ==================== Change email: Clerk accounts ====================

func TestAdminChangeUserEmail_Clerk_SwapsAddressInClerkAndDatabase(t *testing.T) {
	user := clerkUser("u1", "ada@example.com")
	repo := newAdminUserRepo(user)
	svc, _ := newAdminUserService(repo)
	fc, client := newFakeClerk(t, user.ClerkUserID, user.Email)
	svc.clerkClient = client

	got, err := svc.AdminChangeUserEmail(context.Background(), user.ID, "ada.new@example.com")
	require.NoError(t, err)
	assert.True(t, got.EmailVerified)
	assert.Equal(t, "ada.new@example.com", user.Email)
	assert.NotNil(t, user.EmailVerifiedAt)

	usersPath := "/users/" + user.ClerkUserID
	assert.Equal(t, []string{
		"GET " + usersPath,
		"POST /email_addresses",
		"PATCH " + usersPath,
		"DELETE /email_addresses/idn_old",
	}, fc.callList())

	created := fc.bodies["POST /email_addresses"]
	assert.Equal(t, user.ClerkUserID, created["user_id"])
	assert.Equal(t, "ada.new@example.com", created["email_address"])
	assert.Equal(t, true, created["verified"])
	assert.Equal(t, false, created["primary"])
	assert.Equal(t, "idn_new", fc.bodies["PATCH "+usersPath]["primary_email_address_id"])
}

func TestAdminChangeUserEmail_Clerk_AddressTakenInClerkIsConflict(t *testing.T) {
	user := clerkUser("u1", "ada@example.com")
	repo := newAdminUserRepo(user)
	svc, _ := newAdminUserService(repo)
	fc, client := newFakeClerk(t, user.ClerkUserID, user.Email)
	fc.failOn["POST /email_addresses"] = http.StatusUnprocessableEntity
	fc.failCode["POST /email_addresses"] = "form_identifier_exists"
	svc.clerkClient = client

	_, err := svc.AdminChangeUserEmail(context.Background(), user.ID, "ada.new@example.com")
	assert.Equal(t, backendErrors.CodeEmailTaken, domainCode(t, err))
	assert.Zero(t, repo.emailUpdates)
	assert.Equal(t, "ada@example.com", user.Email)
}

func TestAdminChangeUserEmail_Clerk_DatabaseFailureRollsBackClerk(t *testing.T) {
	user := clerkUser("u1", "ada@example.com")
	repo := newAdminUserRepo(user)
	repo.updateEmailErr = errors.New("connection reset")
	svc, _ := newAdminUserService(repo)
	fc, client := newFakeClerk(t, user.ClerkUserID, user.Email)
	svc.clerkClient = client

	_, err := svc.AdminChangeUserEmail(context.Background(), user.ID, "ada.new@example.com")
	require.Error(t, err)

	usersPath := "/users/" + user.ClerkUserID
	assert.Equal(t, []string{
		"GET " + usersPath,
		"POST /email_addresses",
		"PATCH " + usersPath, // make new primary
		"PATCH " + usersPath, // restore old primary
		"DELETE /email_addresses/idn_new",
	}, fc.callList())
	assert.Equal(t, "idn_old", fc.bodies["PATCH "+usersPath]["primary_email_address_id"], "last PATCH restores the old primary")
	for _, call := range fc.callList() {
		assert.False(t, strings.HasSuffix(call, "/idn_old") && strings.HasPrefix(call, "DELETE"), "old address must survive a failed change")
	}
}

func TestAdminChangeUserEmail_Clerk_PrimaryFailureDropsNewAddress(t *testing.T) {
	user := clerkUser("u1", "ada@example.com")
	repo := newAdminUserRepo(user)
	svc, _ := newAdminUserService(repo)
	fc, client := newFakeClerk(t, user.ClerkUserID, user.Email)
	fc.failOn["PATCH /users/"+user.ClerkUserID] = http.StatusInternalServerError
	svc.clerkClient = client

	_, err := svc.AdminChangeUserEmail(context.Background(), user.ID, "ada.new@example.com")
	require.Error(t, err)
	assert.Zero(t, repo.emailUpdates)
	assert.Contains(t, fc.callList(), "DELETE /email_addresses/idn_new")
}
