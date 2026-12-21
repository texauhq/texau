package services

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/contextkeys"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/localauth"
)

const auditTestIP = "203.0.113.7"

// auditSink records the audit rows a service writes. Embedding it in a repo double
// makes it win over the no-op CreateAuditLog that double inherits.
type auditSink struct {
	logs     []models.AuditLog
	writeErr error
}

func (a *auditSink) CreateAuditLog(ctx context.Context, log models.AuditLog) error {
	if a.writeErr != nil {
		return a.writeErr
	}
	a.logs = append(a.logs, log)
	return nil
}

// only returns the single row of eventType and fails the test when there is not exactly one.
func (a *auditSink) only(t *testing.T, eventType string) models.AuditLog {
	t.Helper()
	var found []models.AuditLog
	for _, l := range a.logs {
		if l.EventType == eventType {
			found = append(found, l)
		}
	}
	require.Len(t, found, 1, "audit rows of type %s", eventType)
	return found[0]
}

func auditCtx(userID string) context.Context {
	ctx := context.WithValue(context.Background(), contextkeys.ClientIP, auditTestIP)
	if userID != "" {
		ctx = context.WithValue(ctx, contextkeys.UserID, userID)
	}
	return ctx
}

func assertAudit(t *testing.T, got models.AuditLog, actor, affected string) {
	t.Helper()
	require.NotNil(t, got.SourceIP)
	assert.Equal(t, auditTestIP, *got.SourceIP)
	if actor == "" {
		assert.Nil(t, got.InitiatedByUserID)
	} else {
		require.NotNil(t, got.InitiatedByUserID)
		assert.Equal(t, actor, *got.InitiatedByUserID)
	}
	if affected == "" {
		assert.Nil(t, got.AffectedUserID)
	} else {
		require.NotNil(t, got.AffectedUserID)
		assert.Equal(t, affected, *got.AffectedUserID)
	}
	assert.NotNil(t, got.Details, "details column is NOT NULL")
}

type auditedAuthRepo struct {
	auditSink
	emailAuthRepo
}

func newAuditedAuthService(t *testing.T) (*service, *auditedAuthRepo) {
	t.Helper()
	repo := &auditedAuthRepo{}
	svc := newLocalAuthService(&repo.localAuthRepo)
	svc.repo = repo
	svc.redisClient = &memRedisClient{data: map[string]string{}}
	return svc, repo
}

func TestAudit_SignupLoginLogout(t *testing.T) {
	svc, repo := newAuditedAuthService(t)
	ctx := auditCtx("")

	session, err := svc.LocalSignup(ctx, &requests.LocalSignupRequest{Email: "ada@x.io", Password: "correct horse", Name: "Ada", ClientIP: auditTestIP})
	require.NoError(t, err)
	uid := session.User.ID
	signup := repo.only(t, models.EventTypeUserSignup)
	assertAudit(t, signup, uid, uid)
	assert.Equal(t, "ada@x.io", *signup.AffectedUserEmail)

	_, err = svc.LocalLogin(ctx, &requests.LocalLoginRequest{Email: "ada@x.io", Password: "correct horse", ClientIP: auditTestIP})
	require.NoError(t, err)
	assertAudit(t, repo.only(t, models.EventTypeUserLogin), uid, uid)

	require.NoError(t, svc.LocalLogout(ctx, session.Token))
	assertAudit(t, repo.only(t, models.EventTypeUserLogout), uid, uid)
}

func TestAudit_LoginFailureHasNoUserID(t *testing.T) {
	svc, repo := newAuditedAuthService(t)

	_, err := svc.LocalLogin(auditCtx(""), &requests.LocalLoginRequest{Email: "ghost@x.io", Password: "whatever-password", ClientIP: auditTestIP})
	require.Error(t, err)

	failed := repo.only(t, models.EventTypeUserLoginFailed)
	assertAudit(t, failed, "", "")
	assert.Equal(t, models.AuditStatusFailed, failed.Status)
	assert.Equal(t, map[string]interface{}{"email": "ghost@x.io"}, failed.Details)
}

func TestAudit_FailedWriteDoesNotFailLogin(t *testing.T) {
	svc, repo := newAuditedAuthService(t)
	ctx := auditCtx("")
	_, err := svc.LocalSignup(ctx, &requests.LocalSignupRequest{Email: "ada@x.io", Password: "correct horse", Name: "Ada", ClientIP: auditTestIP})
	require.NoError(t, err)

	repo.writeErr = errors.New("audit table unavailable")
	session, err := svc.LocalLogin(ctx, &requests.LocalLoginRequest{Email: "ada@x.io", Password: "correct horse", ClientIP: auditTestIP})
	require.NoError(t, err)
	assert.NotEmpty(t, session.Token)
}

func TestAudit_PasswordResetAndVerifyEmail(t *testing.T) {
	svc, repo := newAuditedAuthService(t)
	user := &models.User{ID: "u1", Email: "ada@example.com", Password: strPtrForTest("hash")}
	repo.users = map[string]*models.User{user.Email: user}
	mail := &capturedEmails{}
	svc.eventProducer = mail
	enableTestEmail(svc)
	ctx := auditCtx("")

	require.NoError(t, svc.LocalForgotPassword(ctx, user.Email))
	assertAudit(t, repo.only(t, models.EventTypePasswordResetRequested), "u1", "u1")

	require.NoError(t, svc.LocalResetPassword(ctx, linkToken(t, mail.sent[0].Text), "new-password-123"))
	assertAudit(t, repo.only(t, models.EventTypePasswordResetCompleted), "u1", "u1")

	require.NoError(t, svc.SendLocalVerifyEmail(ctx, user.ID))
	require.NoError(t, svc.LocalVerifyEmail(ctx, linkToken(t, mail.sent[1].Text)))
	assertAudit(t, repo.only(t, models.EventTypeEmailVerified), "u1", "u1")
}

func strPtrForTest(s string) *string { return &s }

func TestLocalChangePassword(t *testing.T) {
	hash, err := localauth.HashPassword("old-password-123")
	require.NoError(t, err)
	setup := func() (*service, *auditedAuthRepo) {
		svc, repo := newAuditedAuthService(t)
		repo.users = map[string]*models.User{"ada@x.io": {ID: "u1", Email: "ada@x.io", Password: &hash}}
		return svc, repo
	}
	ctx := auditCtx("u1")

	t.Run("happy path", func(t *testing.T) {
		svc, repo := setup()
		session, err := svc.LocalChangePassword(ctx, "u1", "old-password-123", "new-password-123")
		require.NoError(t, err)
		assert.NotEmpty(t, session.Token)
		assert.True(t, localauth.CheckPassword(repo.passwordSet, "new-password-123"))
		assertAudit(t, repo.only(t, models.EventTypePasswordChanged), "u1", "u1")
	})
	t.Run("wrong current password", func(t *testing.T) {
		svc, repo := setup()
		_, err := svc.LocalChangePassword(ctx, "u1", "not-the-password", "new-password-123")
		assert.Equal(t, backendErrors.CodeInvalidCredentials, domainCode(t, err))
		assert.Equal(t, http.StatusUnauthorized, domainStatus(t, err))
		assert.Empty(t, repo.passwordSet)
		assert.Empty(t, repo.logs)
	})
	t.Run("short new password", func(t *testing.T) {
		svc, repo := setup()
		_, err := svc.LocalChangePassword(ctx, "u1", "old-password-123", "short")
		assert.Equal(t, backendErrors.CodeValidationFailed, domainCode(t, err))
		assert.Empty(t, repo.passwordSet)
	})
	t.Run("attempts are limited", func(t *testing.T) {
		svc, _ := setup()
		for i := 0; i < localAuthEmailAttemptLimit; i++ {
			_, err := svc.LocalChangePassword(ctx, "u1", "wrong-password", "new-password-123")
			require.Error(t, err)
		}
		_, err := svc.LocalChangePassword(ctx, "u1", "old-password-123", "new-password-123")
		assert.Equal(t, backendErrors.CodeRateLimited, domainCode(t, err))
	})
}

func TestLocalChangePassword_EndsOtherSessions(t *testing.T) {
	hash, err := localauth.HashPassword("old-password-123")
	require.NoError(t, err)
	svc, repo := newAuditedAuthService(t)
	repo.users = map[string]*models.User{"ada@x.io": {ID: "u1", Email: "ada@x.io", Password: &hash}}
	ctx := auditCtx("u1")

	issuedEarlier := time.Now().Add(-time.Minute)
	callerToken, _, err := localauth.IssueToken(svc.config.JWTSecret, "u1", issuedEarlier)
	require.NoError(t, err)
	otherToken, _, err := localauth.IssueToken(svc.config.JWTSecret, "u1", issuedEarlier)
	require.NoError(t, err)
	for _, token := range []string{callerToken, otherToken} {
		_, err := svc.VerifyLocalToken(ctx, token)
		require.NoError(t, err)
	}

	session, err := svc.LocalChangePassword(ctx, "u1", "old-password-123", "new-password-123")
	require.NoError(t, err)

	_, err = svc.VerifyLocalToken(ctx, callerToken)
	assert.Error(t, err, "the token that made the request is replaced by the returned one")
	_, err = svc.VerifyLocalToken(ctx, otherToken)
	assert.Error(t, err, "another session must end")
	userID, err := svc.VerifyLocalToken(ctx, session.Token)
	require.NoError(t, err)
	assert.Equal(t, "u1", userID)
	_, err = time.Parse(time.RFC3339, session.ExpiresAt)
	assert.NoError(t, err)
}

func TestSignupOpen(t *testing.T) {
	cases := []struct {
		name        string
		allowSignup bool
		users       int64
		want        bool
	}{
		{"open", true, 3, true},
		{"closed with users", false, 3, false},
		{"closed with no users", false, 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &localAuthRepo{total: tc.users}
			svc := newLocalAuthService(repo)
			svc.config.AllowSignup = tc.allowSignup
			got, err := svc.SignupOpen(context.Background())
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

type auditedAdminRepo struct {
	auditSink
	*adminUserRepo
}

func TestAudit_AdminUserActions(t *testing.T) {
	target := localUser("target", "ada@example.com")
	repo := &auditedAdminRepo{adminUserRepo: newAdminUserRepo(target)}
	svc, _ := newAdminUserService(repo.adminUserRepo)
	svc.repo = repo
	ctx := auditCtx("admin-1")

	_, err := svc.AdminResetUserPassword(ctx, target.ID, "new-password-123")
	require.NoError(t, err)
	reset := repo.only(t, models.EventTypeAdminPasswordReset)
	assertAudit(t, reset, "admin-1", target.ID)
	assert.Equal(t, models.AuditSourceAdminAction, *reset.Source)
	assert.Equal(t, responses.AdminPasswordResetSet, reset.Details.(map[string]interface{})["method"])

	_, err = svc.AdminChangeUserEmail(ctx, target.ID, "ada.new@example.com")
	require.NoError(t, err)
	changed := repo.only(t, models.EventTypeAdminEmailChanged)
	assertAudit(t, changed, "admin-1", target.ID)
	assert.Equal(t, "ada.new@example.com", changed.Details.(map[string]interface{})["newEmail"])
}

// nopRepoBase nests nopRepo one level deeper so an embedded auditSink wins over its CreateAuditLog.
type nopRepoBase struct{ *nopRepo }

type deletionRepo struct {
	auditSink
	nopRepoBase
	user *models.User
}

func (r *deletionRepo) GetUserByClerkID(ctx context.Context, clerkUserID string) (*models.User, error) {
	return r.user, nil
}

func (r *deletionRepo) GetUserByID(ctx context.Context, id string) (*models.User, error) {
	return r.user, nil
}

func TestUserDeletionAuditSource(t *testing.T) {
	newService := func() (*service, *deletionRepo) {
		repo := &deletionRepo{nopRepoBase: nopRepoBase{&nopRepo{}}, user: &models.User{ID: "u1", Email: "ada@x.io", FirstName: "Ada", ClerkUserID: "local:u1"}}
		svc := newLocalAuthService(&localAuthRepo{})
		svc.repo = repo
		return svc, repo
	}

	t.Run("clerk webhook", func(t *testing.T) {
		svc, repo := newService()
		require.NoError(t, svc.SoftDeleteUserByClerkID(auditCtx(""), "local:u1"))
		row := repo.only(t, models.EventTypeUserDeletion)
		assert.Equal(t, models.AuditSourceClerkWebhook, *row.Source)
		assert.Contains(t, *row.Message, "Clerk webhook")
		assert.Nil(t, row.InitiatedByUserID)
	})
	t.Run("admin", func(t *testing.T) {
		svc, repo := newService()
		require.NoError(t, svc.AdminDeleteUser(auditCtx("admin-1"), "u1"))
		row := repo.only(t, models.EventTypeUserDeletion)
		assert.Equal(t, models.AuditSourceAdminAction, *row.Source)
		assert.Contains(t, *row.Message, "administrator")
		assert.Equal(t, "admin-1", *row.InitiatedByUserID)
		assertAudit(t, row, "admin-1", "u1")
	})
}

type connectRepoBase struct{ *connectAPIKeyRepoStub }

type auditedConnectRepo struct {
	auditSink
	connectRepoBase
	connection *models.WorkspaceApiKey
}

func (r *auditedConnectRepo) GetWorkspaceApiKeyByIDAndWorkspace(ctx context.Context, id, workspaceID string) (*models.WorkspaceApiKey, error) {
	return r.connection, nil
}

func TestAudit_IntegrationConnectAndDisconnect(t *testing.T) {
	pkg := &models.ActionPackage{ID: "pkg-1", PackageKey: "hubspot", DisplayName: "HubSpot", TestConfig: []byte(`{}`)}
	repo := &auditedConnectRepo{
		connectRepoBase: connectRepoBase{&connectAPIKeyRepoStub{nopRepo: &nopRepo{}, pkg: pkg}},
		connection:      &models.WorkspaceApiKey{ID: "conn-1", OrganizationID: "org-1", PackageID: "pkg-1"},
	}
	svc := newLocalAuthService(&localAuthRepo{})
	svc.repo = repo
	svc.config = &entities.Config{}
	svc.secretsManagerClient = &fakeSecretsManagerClient{}
	ctx := auditCtx("user-1")

	_, err := svc.ConnectWithAPIKey(ctx, "ws-1", "org-1", "user-1", &requests.ConnectWithAPIKeyRequest{
		PackageID: "pkg-1", Credentials: map[string]string{"api_key": "super-secret"},
	})
	require.NoError(t, err)
	connected := repo.only(t, models.EventTypeIntegrationConnected)
	assertAudit(t, connected, "user-1", "")
	assert.Equal(t, "ws-1", *connected.WorkspaceID)
	assert.Equal(t, "hubspot", connected.Details.(map[string]interface{})["provider"])
	assert.NotContains(t, connected.Details, "api_key")

	require.NoError(t, svc.DisconnectIntegration(ctx, "ws-1", "conn-1"))
	deleted := repo.only(t, models.EventTypeIntegrationDeleted)
	assertAudit(t, deleted, "user-1", "")
	assert.Equal(t, "conn-1", deleted.Details.(map[string]interface{})["connectionId"])
}

type workspaceUpdateRepo struct {
	auditSink
	nopRepoBase
}

func (r *workspaceUpdateRepo) GetWorkspaceByID(ctx context.Context, id string) (*models.Workspace, error) {
	return &models.Workspace{ID: id, Name: "Acme"}, nil
}

func TestUpdateWorkspaceAuditRecordsSourceIP(t *testing.T) {
	repo := &workspaceUpdateRepo{nopRepoBase: nopRepoBase{&nopRepo{}}}
	svc := newLocalAuthService(&localAuthRepo{})
	svc.repo = repo
	desc := "new description"

	_, err := svc.UpdateWorkspace(auditCtx("user-1"), "ws-1", &requests.UpdateWorkspaceRequest{Description: &desc})
	require.NoError(t, err)

	row := repo.only(t, models.EventTypeWorkspaceUpdation)
	require.NotNil(t, row.SourceIP)
	assert.Equal(t, auditTestIP, *row.SourceIP)
}

type meRepo struct {
	*nopRepo
	user *models.User
}

func (r *meRepo) GetUserByIDWithWorkspaces(ctx context.Context, id string) (*models.User, error) {
	return r.user, nil
}

func TestGetUserData_IsPlatformAdmin(t *testing.T) {
	for _, tc := range []struct {
		role string
		want bool
	}{{"admin", true}, {"user", false}, {"", false}} {
		t.Run("role "+tc.role, func(t *testing.T) {
			user := &models.User{ID: "u1", Email: "ada@x.io", Role: tc.role, Members: []models.WorkspaceMember{{ID: "m1", WorkspaceID: "w1", Workspace: &models.Workspace{ID: "w1"}}}}
			svc := newLocalAuthService(&localAuthRepo{})
			svc.repo = &meRepo{nopRepo: &nopRepo{}, user: user}

			got, err := svc.GetUserDataWithWorkspaces(context.Background(), "u1")
			require.NoError(t, err)
			assert.Equal(t, tc.want, got.Data.IsPlatformAdmin)
			assert.Equal(t, tc.want, user.IsPlatformAdmin())
		})
	}
}
