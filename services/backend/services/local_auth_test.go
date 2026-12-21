package services

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/localauth"
)

const localAuthTestSecret = "0123456789abcdef0123456789abcdef"

// localAuthRepo embeds nopRepo and records the users LocalSignup creates.
type localAuthRepo struct {
	nopRepo
	users       map[string]*models.User
	created     []*models.User
	total       int64
	lastLoginID string
}

func (r *localAuthRepo) AdminListUsers(ctx context.Context, search string, page int, limit int) ([]models.User, int64, error) {
	return nil, r.total, nil
}

func (r *localAuthRepo) GetUserByEmail(ctx context.Context, email string) (*models.User, error) {
	if r.users == nil {
		return nil, nil
	}
	return r.users[email], nil
}

func (r *localAuthRepo) CreateUser(ctx context.Context, user *models.User) error {
	r.created = append(r.created, user)
	if r.users == nil {
		r.users = map[string]*models.User{}
	}
	r.users[user.Email] = user
	return nil
}

func (r *localAuthRepo) UpdateUserLastLogin(ctx context.Context, clerkUserID string) error {
	r.lastLoginID = clerkUserID
	return nil
}

// Return a lookup error instead of a nil organization.
func (r *localAuthRepo) GetOrganizationByID(ctx context.Context, id string) (*models.Organization, error) {
	return nil, errors.New("organization not found")
}

func newLocalAuthService(repo *localAuthRepo) *service {
	base := logrus.New()
	base.SetOutput(io.Discard)
	return &service{
		config:        &entities.Config{JWTSecret: localAuthTestSecret, AllowSignup: true},
		repo:          repo,
		logger:        &clients.Logger{Logger: base},
		postHogClient: &fakePostHogClient{},
		redisClient:   &memRedisClient{data: map[string]string{}},
	}
}

func signupReq(email, password, name string) *requests.LocalSignupRequest {
	return &requests.LocalSignupRequest{Email: email, Password: password, Name: name}
}

func domainCode(t *testing.T, err error) backendErrors.ErrorCode {
	t.Helper()
	var domainErr *backendErrors.DomainError
	require.ErrorAs(t, err, &domainErr)
	return domainErr.Code
}

func TestLocalSignup_FirstUserIsAdmin(t *testing.T) {
	repo := &localAuthRepo{}
	svc := newLocalAuthService(repo)

	_, err := svc.LocalSignup(context.Background(), signupReq("ada@x.io", "correct horse", "Ada Lovelace"))
	require.NoError(t, err)
	require.Len(t, repo.created, 1)
	assert.Equal(t, "admin", repo.created[0].Role)
}

func TestLocalSignup_SecondUserIsUser(t *testing.T) {
	repo := &localAuthRepo{total: 1}
	svc := newLocalAuthService(repo)

	_, err := svc.LocalSignup(context.Background(), signupReq("ada@x.io", "correct horse", "Ada Lovelace"))
	require.NoError(t, err)
	require.Len(t, repo.created, 1)
	assert.Equal(t, "user", repo.created[0].Role)
}

func TestLocalSignup_SetsLocalClerkID(t *testing.T) {
	repo := &localAuthRepo{}
	svc := newLocalAuthService(repo)

	_, err := svc.LocalSignup(context.Background(), signupReq("ada@x.io", "correct horse", "Ada Lovelace"))
	require.NoError(t, err)
	require.Len(t, repo.created, 1)

	user := repo.created[0]
	assert.Equal(t, "local:"+user.ID, user.ClerkUserID)
	require.NotNil(t, user.Password)
	assert.True(t, localauth.CheckPassword(*user.Password, "correct horse"))
	assert.NotEqual(t, "correct horse", *user.Password)
}

func TestLocalSignup_EmailCaseInsensitive(t *testing.T) {
	repo := &localAuthRepo{users: map[string]*models.User{
		"a@x.io": {ID: "existing", Email: "a@x.io"},
	}}
	svc := newLocalAuthService(repo)

	_, err := svc.LocalSignup(context.Background(), signupReq(" A@X.io ", "correct horse", "Ada"))
	assert.Equal(t, backendErrors.CodeEmailTaken, domainCode(t, err))
	assert.Empty(t, repo.created)
}

func TestLocalSignup_ShortPassword(t *testing.T) {
	repo := &localAuthRepo{}
	svc := newLocalAuthService(repo)

	_, err := svc.LocalSignup(context.Background(), signupReq("ada@x.io", "1234567", "Ada"))
	assert.Equal(t, backendErrors.CodeValidationFailed, domainCode(t, err))
	assert.Empty(t, repo.created)
}

func TestLocalSignup_ClosedAfterFirstUser(t *testing.T) {
	t.Run("total 1", func(t *testing.T) {
		repo := &localAuthRepo{total: 1}
		svc := newLocalAuthService(repo)
		svc.config.AllowSignup = false

		_, err := svc.LocalSignup(context.Background(), signupReq("ada@x.io", "correct horse", "Ada"))
		assert.Equal(t, backendErrors.CodeSignupClosed, domainCode(t, err))
		assert.Empty(t, repo.created)
	})

	t.Run("total 0", func(t *testing.T) {
		repo := &localAuthRepo{}
		svc := newLocalAuthService(repo)
		svc.config.AllowSignup = false

		resp, err := svc.LocalSignup(context.Background(), signupReq("ada@x.io", "correct horse", "Ada"))
		require.NoError(t, err)
		assert.NotEmpty(t, resp.Token)
		require.Len(t, repo.created, 1)
		assert.Equal(t, "admin", repo.created[0].Role)
	})
}

func TestLocalSignup_ReturnsContractShape(t *testing.T) {
	repo := &localAuthRepo{}
	svc := newLocalAuthService(repo)

	resp, err := svc.LocalSignup(context.Background(), signupReq("ada@x.io", "correct horse", "Ada Lovelace"))
	require.NoError(t, err)
	require.Len(t, repo.created, 1)

	claims, err := localauth.ParseToken(localAuthTestSecret, resp.Token, time.Now())
	require.NoError(t, err)
	assert.Equal(t, repo.created[0].ID, claims.UserID)

	_, err = time.Parse(time.RFC3339, resp.ExpiresAt)
	require.NoError(t, err)

	assert.Equal(t, "Ada Lovelace", resp.User.Name)
	assert.Equal(t, repo.created[0].ID, resp.User.ID)
	assert.Equal(t, "ada@x.io", resp.User.Email)
	assert.Equal(t, "Ada", repo.created[0].FirstName)
	assert.Equal(t, "Lovelace", repo.created[0].LastName)
	assert.Equal(t, "ACTIVE", repo.created[0].Status)
}

func TestLocalLogin_WrongPassword(t *testing.T) {
	repo := seedLoginUser(t, "correct horse", false)
	svc := newLocalAuthService(repo)

	_, err := svc.LocalLogin(context.Background(), &requests.LocalLoginRequest{Email: "a@x.io", Password: "wrong horse"})
	assert.Equal(t, backendErrors.CodeInvalidCredentials, domainCode(t, err))
	assert.Empty(t, repo.lastLoginID)
}

func TestLocalLogin_UnknownEmail(t *testing.T) {
	repo := &localAuthRepo{}
	svc := newLocalAuthService(repo)

	var compared string
	orig := compareLocalPassword
	t.Cleanup(func() { compareLocalPassword = orig })
	compareLocalPassword = func(hash, password string) bool {
		compared = hash
		return orig(hash, password)
	}

	_, err := svc.LocalLogin(context.Background(), &requests.LocalLoginRequest{Email: "missing@x.io", Password: "correct horse"})
	assert.Equal(t, backendErrors.CodeInvalidCredentials, domainCode(t, err))
	assert.Equal(t, dummyPasswordHash, compared, "unknown email must still pay the dummy bcrypt compare")
}

func TestLocalLogin_EmailAttemptLimit(t *testing.T) {
	repo := seedLoginUser(t, "correct horse", false)
	svc := newLocalAuthService(repo)
	svc.redisClient = &memRedisClient{data: map[string]string{}}

	for i := 0; i < localAuthEmailAttemptLimit; i++ {
		_, err := svc.LocalLogin(context.Background(), &requests.LocalLoginRequest{Email: "a@x.io", Password: "wrong horse"})
		assert.Equal(t, backendErrors.CodeInvalidCredentials, domainCode(t, err))
	}
	_, err := svc.LocalLogin(context.Background(), &requests.LocalLoginRequest{Email: "a@x.io", Password: "correct horse"})
	assert.Equal(t, backendErrors.CodeRateLimited, domainCode(t, err))

	_, err = svc.LocalLogin(context.Background(), &requests.LocalLoginRequest{Email: "other@x.io", Password: "wrong horse"})
	assert.Equal(t, backendErrors.CodeInvalidCredentials, domainCode(t, err), "limit is per email, not global")
}

func TestLocalLogin_ClerkUserWithoutPassword(t *testing.T) {
	repo := &localAuthRepo{users: map[string]*models.User{
		"a@x.io": {ID: "clerk-1", Email: "a@x.io", ClerkUserID: "user_clerk"},
	}}
	svc := newLocalAuthService(repo)

	_, err := svc.LocalLogin(context.Background(), &requests.LocalLoginRequest{Email: "a@x.io", Password: "correct horse"})
	assert.Equal(t, backendErrors.CodeInvalidCredentials, domainCode(t, err))
	assert.Empty(t, repo.lastLoginID)
}

func TestLocalLogin_DeletedUser(t *testing.T) {
	repo := seedLoginUser(t, "correct horse", true)
	svc := newLocalAuthService(repo)

	_, err := svc.LocalLogin(context.Background(), &requests.LocalLoginRequest{Email: "a@x.io", Password: "correct horse"})
	assert.Equal(t, backendErrors.CodeInvalidCredentials, domainCode(t, err))
	assert.Empty(t, repo.lastLoginID)
}

func TestLocalLogin_Success(t *testing.T) {
	repo := seedLoginUser(t, "correct horse", false)
	svc := newLocalAuthService(repo)

	resp, err := svc.LocalLogin(context.Background(), &requests.LocalLoginRequest{Email: " A@X.io ", Password: "correct horse"})
	require.NoError(t, err)
	assert.Equal(t, "local:u1", repo.lastLoginID)

	claims, err := localauth.ParseToken(localAuthTestSecret, resp.Token, time.Now())
	require.NoError(t, err)
	assert.Equal(t, "u1", claims.UserID)
	_, err = time.Parse(time.RFC3339, resp.ExpiresAt)
	require.NoError(t, err)
	assert.Equal(t, "a@x.io", resp.User.Email)
	assert.Equal(t, "u1", resp.User.ID)
	assert.Equal(t, "Ada Lovelace", resp.User.Name)
}

func TestLocalLogout_RevokesToken(t *testing.T) {
	redis := &localAuthRedis{store: map[string]string{}}
	svc := newLocalAuthService(&localAuthRepo{})
	svc.redisClient = redis

	token, claims, err := localauth.IssueToken(localAuthTestSecret, "u1", time.Now())
	require.NoError(t, err)

	require.NoError(t, svc.LocalLogout(context.Background(), token))
	assert.Equal(t, "1", redis.store[localauth.RevokedKey(claims.JTI)])
	assert.Greater(t, redis.ttl, 6*24*time.Hour)

	_, err = svc.VerifyLocalToken(context.Background(), token)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "revoked")
}

func seedLoginUser(t *testing.T, password string, deleted bool) *localAuthRepo {
	t.Helper()
	hash, err := localauth.HashPassword(password)
	require.NoError(t, err)
	user := &models.User{
		ID:          "u1",
		Email:       "a@x.io",
		ClerkUserID: "local:u1",
		FirstName:   "Ada",
		LastName:    "Lovelace",
		Password:    &hash,
		Status:      "ACTIVE",
	}
	if deleted {
		now := time.Now()
		user.DeletedAt = &now
	}
	return &localAuthRepo{users: map[string]*models.User{"a@x.io": user}}
}

// localAuthRedis is the logout fake: only Set and Exists are used.
type localAuthRedis struct {
	clients.RedisClient
	store map[string]string
	ttl   time.Duration
}

func (f *localAuthRedis) Set(ctx context.Context, key string, value string, expiration time.Duration) error {
	if f.store == nil {
		f.store = map[string]string{}
	}
	f.store[key] = value
	f.ttl = expiration
	return nil
}

func (f *localAuthRedis) Exists(ctx context.Context, keys ...string) (int64, error) {
	var n int64
	for _, key := range keys {
		if _, ok := f.store[key]; ok {
			n++
		}
	}
	return n, nil
}
