package services

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

type memberExistsRepo struct{ nopRepo }

func (*memberExistsRepo) GetWorkspaceMemberByEmail(context.Context, string, string) (*models.WorkspaceMember, error) {
	return &models.WorkspaceMember{}, nil
}

func requireDomain(t *testing.T, err error, status int, code backendErrors.ErrorCode) {
	t.Helper()
	de, ok := backendErrors.IsDomainError(err)
	require.True(t, ok, "want DomainError, got %v", err)
	require.Equal(t, status, de.StatusCode)
	require.Equal(t, code, de.Code)
}

func TestInviteUserToWorkspace_SelfAndExistingMemberAre4xx(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	req := &requests.InviteUserRequest{Email: "Me@x.co", Role: models.WorkspaceRoleViewer}

	svc := &service{config: &entities.Config{}, repo: &nopRepo{}, logger: logger}
	_, err := svc.InviteUserToWorkspace(context.Background(), "ws-1", req, "u1", "me@x.co")
	requireDomain(t, err, http.StatusBadRequest, backendErrors.CodeSelfInviteBlocked)

	svc = &service{config: &entities.Config{}, repo: &memberExistsRepo{}, logger: logger}
	_, err = svc.InviteUserToWorkspace(context.Background(), "ws-1", req, "u1", "admin@x.co")
	requireDomain(t, err, http.StatusConflict, backendErrors.CodeAlreadyMember)
}

func TestAcceptAndDeclineInvite_ExpiredAndUsedAreTyped(t *testing.T) {
	accepted := time.Now()
	cases := []struct {
		name   string
		invite *models.WorkspaceInvite
		status int
		code   backendErrors.ErrorCode
	}{
		{"expired", &models.WorkspaceInvite{ID: "i", Email: "a@b.co", ExpiresAt: time.Now().Add(-time.Hour), Inviter: &models.User{Name: "Ann"}}, http.StatusGone, backendErrors.CodeInviteExpired},
		{"used", &models.WorkspaceInvite{ID: "i", Email: "a@b.co", ExpiresAt: time.Now().Add(time.Hour), AcceptedAt: &accepted, Workspace: &models.Workspace{Name: "Acme"}}, http.StatusConflict, backendErrors.CodeInviteAlreadyUsed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newBootstrapTestService(&bootstrapTestRepo{invite: tc.invite})
			requireDomain(t, s.AcceptInvite(context.Background(), "i", "u1", "a@b.co"), tc.status, tc.code)
			requireDomain(t, s.DeclineInvite(context.Background(), "i", "a@b.co"), tc.status, tc.code)
		})
	}
}

type rollbackRepo struct{ nopRepo }

// The invite row is written inside the transaction, then the commit fails.
func (r *rollbackRepo) WithTransaction(ctx context.Context, fn func(context.Context) error) error {
	if err := fn(ctx); err != nil {
		return err
	}
	return errors.New("commit failed")
}

func TestInviteUserToWorkspace_NoEmailWhenTransactionFails(t *testing.T) {
	prod := &noteProducer{stubEventProducer: &stubEventProducer{}}
	svc := &service{config: &entities.Config{}, repo: &rollbackRepo{}, logger: clients.NewLogger(&entities.Config{LogLevel: "error"}), eventProducer: prod}

	_, err := svc.InviteUserToWorkspace(context.Background(), "ws-1", &requests.InviteUserRequest{Email: "new@x.co", Role: models.WorkspaceRoleViewer}, "u1", "admin@x.co")

	require.EqualError(t, err, "commit failed")
	require.Nil(t, prod.got, "a rolled-back invite must not send an email")
}

func (*rollbackRepo) GetWorkspaceEntitlement(context.Context, string) (*models.WorkspaceEntitlement, error) {
	return &models.WorkspaceEntitlement{}, nil // nil TotalMembers: unlimited seats
}

// The request is cancelled while the transaction commits (the client hung up).
type cancelOnCommitRepo struct {
	rollbackRepo
	cancel context.CancelFunc
}

func (r *cancelOnCommitRepo) WithTransaction(ctx context.Context, fn func(context.Context) error) error {
	defer r.cancel()
	return fn(ctx)
}

type ctxErrProducer struct {
	*stubEventProducer
	called bool
	ctxErr error
}

func (p *ctxErrProducer) PublishNotification(ctx context.Context, _ *events.NotificationPayload) error {
	p.called, p.ctxErr = true, ctx.Err()
	return errors.New("stop after publish") // the bare test service has no PostHog client for the steps that follow
}

func TestInviteUserToWorkspace_CommittedInviteIsSentAfterClientHangsUp(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	prod := &ctxErrProducer{stubEventProducer: &stubEventProducer{}}
	svc := &service{config: &entities.Config{}, repo: &cancelOnCommitRepo{cancel: cancel}, logger: clients.NewLogger(&entities.Config{LogLevel: "error"}), eventProducer: prod}

	_, err := svc.InviteUserToWorkspace(ctx, "ws-1", &requests.InviteUserRequest{Email: "new@x.co", Role: models.WorkspaceRoleViewer}, "u1", "admin@x.co")

	require.NoError(t, err)
	require.True(t, prod.called)
	require.NoError(t, prod.ctxErr, "the email of a committed invite is sent on a live context")
}

type clerkEmailRepo struct {
	nopRepo
	user    *models.User
	updated string
	eventAt time.Time
	banned  bool
	err     error
}

func (r *clerkEmailRepo) GetUserByClerkID(context.Context, string) (*models.User, error) {
	return r.user, nil
}

func (r *clerkEmailRepo) UpdateUserEmailFromClerk(_ context.Context, _ string, email string, _ time.Time, eventAt time.Time) error {
	r.updated, r.eventAt = email, eventAt
	return r.err
}

func (r *clerkEmailRepo) ApplyClerkBan(context.Context, string, bool, time.Time) error {
	r.banned = true
	return nil
}

func TestClerkUserUpdated_SyncsVerifiedPrimaryEmail(t *testing.T) {
	event := func(email, status string) map[string]interface{} {
		return map[string]interface{}{
			"id": "user_1", "primary_email_address_id": "e2",
			"email_addresses": []interface{}{
				map[string]interface{}{"id": "e1", "email_address": "old@x.co", "verification": map[string]interface{}{"status": "verified"}},
				map[string]interface{}{"id": "e2", "email_address": email, "verification": map[string]interface{}{"status": status}},
			},
		}
	}
	run := func(repo *clerkEmailRepo, ev map[string]interface{}) error {
		s := &service{repo: repo, logger: clients.NewLogger(&entities.Config{LogLevel: "error"})}
		return s.HandleClerkWebhook(context.Background(), "user.updated", ev)
	}
	user := func() *models.User { return &models.User{ID: "u1", Email: "old@x.co"} }

	repo := &clerkEmailRepo{user: user()}
	require.NoError(t, run(repo, event("New@X.co ", "verified")))
	require.Equal(t, "new@x.co", repo.updated)

	repo = &clerkEmailRepo{user: user()}
	require.NoError(t, run(repo, event("new@x.co", "unverified")))
	require.Empty(t, repo.updated, "an unverified address is not trusted")

	repo = &clerkEmailRepo{user: user()}
	require.NoError(t, run(repo, event("OLD@x.co", "verified")))
	require.Empty(t, repo.updated, "unchanged email is not rewritten")

	repo = &clerkEmailRepo{user: user(), err: data.ErrUserEmailTaken}
	require.NoError(t, run(repo, event("taken@x.co", "verified")), "a taken address must not fail the webhook")

	deletedAt := time.Now()
	repo = &clerkEmailRepo{user: &models.User{ID: "u1", Email: "deleted_1_old@x.co", DeletedAt: &deletedAt}}
	require.NoError(t, run(repo, event("old@x.co", "verified")))
	require.Empty(t, repo.updated, "a deleted user keeps the tombstone address")

	// The write carries Clerk's event time, and a failed email write does not hold back a ban.
	repo = &clerkEmailRepo{user: user(), err: errors.New("db down")}
	ev := event("new@x.co", "verified")
	ev["updated_at"], ev["banned"] = float64(1700000000000), true
	require.Error(t, run(repo, ev))
	require.Equal(t, time.UnixMilli(1700000000000).UTC(), repo.eventAt)
	require.True(t, repo.banned)
}
