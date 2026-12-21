package services

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

// racyUserRepo counts the users it holds, like the real table, and is slow to insert so two
// sign-ups that both read "no users yet" overlap.
type racyUserRepo struct {
	localAuthRepo
	mu sync.Mutex
}

func (r *racyUserRepo) AdminListUsers(ctx context.Context, search string, page int, limit int) ([]models.User, int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return nil, int64(len(r.users)), nil
}

func (r *racyUserRepo) GetUserByEmail(ctx context.Context, email string) (*models.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.users[email], nil
}

func (r *racyUserRepo) CreateUser(ctx context.Context, user *models.User) error {
	time.Sleep(20 * time.Millisecond)
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.localAuthRepo.CreateUser(ctx, user)
}

func TestLocalSignup_ConcurrentFirstSignupsCreateOneAdmin(t *testing.T) {
	repo := &racyUserRepo{}
	svc := newLocalAuthService(&repo.localAuthRepo)
	svc.repo = repo

	const signups = 8
	errs := make([]error, signups)
	var wg sync.WaitGroup
	for i := 0; i < signups; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = svc.LocalSignup(context.Background(), signupReq(fmt.Sprintf("user%d@x.io", i), "correct horse", "Ada"))
		}()
	}
	wg.Wait()

	admins := 0
	for _, u := range repo.created {
		if u.Role == localAdminRole {
			admins++
		}
	}
	assert.Equal(t, 1, admins, "exactly one concurrent first sign-up becomes admin")
	for _, err := range errs {
		if err != nil {
			assert.Equal(t, backendErrors.CodeInvalidInput, domainCode(t, err), "a refused sign-up asks the caller to retry")
		}
	}
}

func TestLocalSignup_FirstSignupRefusedWhileAnotherHoldsTheLock(t *testing.T) {
	repo := &localAuthRepo{}
	svc := newLocalAuthService(repo)
	require.NoError(t, svc.redisClient.Set(context.Background(), firstUserLockKey, "someone-else", time.Minute))

	_, err := svc.LocalSignup(context.Background(), signupReq("ada@x.io", "correct horse", "Ada"))

	require.Error(t, err)
	assert.Empty(t, repo.created)
}

func TestLocalSignup_FirstSignupReleasesTheLock(t *testing.T) {
	repo := &localAuthRepo{}
	svc := newLocalAuthService(repo)

	_, err := svc.LocalSignup(context.Background(), signupReq("ada@x.io", "correct horse", "Ada"))
	require.NoError(t, err)

	held, err := svc.redisClient.Get(context.Background(), firstUserLockKey)
	require.NoError(t, err)
	assert.Empty(t, held)
}

func TestLocalSignup_FirstSignupFailsClosedWithoutRedis(t *testing.T) {
	repo := &localAuthRepo{}
	svc := newLocalAuthService(repo)
	svc.redisClient = nil

	_, err := svc.LocalSignup(context.Background(), signupReq("ada@x.io", "correct horse", "Ada"))

	require.Error(t, err)
	assert.Empty(t, repo.created)
}
