package services

import (
	"context"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	datamocks "github.com/texauhq/texau-v3-workflows/services/backend/data/mocks"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"gorm.io/gorm"
)

func newInviteLinkService(repo *datamocks.RepositoryManager, provider string) *service {
	svc := newWorkspaceAuthzService(repo)
	svc.config = &entities.Config{FrontendURL: "https://texau.example.com", Features: edition.Defaults(edition.OSS)}
	if provider == "hosted" {
		svc.config.Features = edition.Defaults(edition.Hosted)
	}
	return svc
}

func pendingInvite() *models.WorkspaceInvite {
	return &models.WorkspaceInvite{
		ID: "invite-1", WorkspaceID: "ws-1", Email: "invitee@example.com", Role: models.WorkspaceRoleEditor,
		InviterUserID: "inviter-1", ExpiresAt: time.Now().Add(24 * time.Hour),
		Inviter:   &models.User{ID: "inviter-1", FirstName: "Ada", LastName: "Lovelace"},
		Workspace: &models.Workspace{ID: "ws-1", Name: "Research"},
	}
}

func TestRegenerateInviteLink_IssuesNewTokenAndReplacesHash(t *testing.T) {
	repo := &datamocks.RepositoryManager{}
	invite := pendingInvite()
	repo.On("GetWorkspaceInviteByIDIncludingDeleted", mock.Anything, "invite-1").Return(invite, nil)
	var storedHash string
	repo.On("SetWorkspaceInviteAcceptanceTokenHash", mock.Anything, "invite-1", mock.Anything).
		Run(func(args mock.Arguments) { storedHash = args.String(2) }).Return(nil)
	var audit models.AuditLog
	repo.On("CreateAuditLog", mock.Anything, mock.Anything).
		Run(func(args mock.Arguments) { audit = args.Get(1).(models.AuditLog) }).Return(nil)
	svc := newInviteLinkService(repo, "local")

	first, err := svc.RegenerateInviteLink(context.Background(), "ws-1", "invite-1", "admin-1")
	require.NoError(t, err)
	firstHash := storedHash
	second, err := svc.RegenerateInviteLink(context.Background(), "ws-1", "invite-1", "admin-1")
	require.NoError(t, err)

	parsed, err := url.Parse(second.InviteLink)
	require.NoError(t, err)
	token := parsed.Query().Get("inviteId")
	assert.Equal(t, "https://texau.example.com/invite", parsed.Scheme+"://"+parsed.Host+parsed.Path)
	assert.Equal(t, "Ada Lovelace", parsed.Query().Get("sender"))
	assert.Equal(t, "Research", parsed.Query().Get("workspace"))
	assert.True(t, isInviteAcceptanceToken(token))
	assert.Equal(t, hashInviteAcceptanceToken(token), storedHash, "the new token's hash is stored")
	assert.NotEqual(t, first.InviteLink, second.InviteLink)
	assert.NotEqual(t, firstHash, storedHash, "the previous link stops working")

	assert.Equal(t, models.EventTypeWorkspaceInviteLinkRegenerated, audit.EventType)
	assert.Equal(t, "ws-1", *audit.WorkspaceID)
	assert.Equal(t, "admin-1", *audit.InitiatedByUserID)
	assert.Equal(t, "invitee@example.com", *audit.AffectedUserEmail)
	assert.NotContains(t, audit.Details, "inviteId")
	assert.NotContains(t, *audit.Message, token)
	repo.AssertNotCalled(t, "CreateWorkspaceInvite", mock.Anything, mock.Anything)
}

func TestRegenerateInviteLink_WrongWorkspaceIsNotFound(t *testing.T) {
	repo := &datamocks.RepositoryManager{}
	repo.On("GetWorkspaceInviteByIDIncludingDeleted", mock.Anything, "invite-1").Return(pendingInvite(), nil)
	repo.On("GetWorkspaceInviteByIDIncludingDeleted", mock.Anything, "missing").Return(nil, nil)
	svc := newInviteLinkService(repo, "local")

	for _, inviteID := range []string{"invite-1", "missing"} {
		workspaceID := "ws-other"
		if inviteID == "missing" {
			workspaceID = "ws-1"
		}
		_, err := svc.RegenerateInviteLink(context.Background(), workspaceID, inviteID, "admin-1")
		require.Error(t, err)
		assert.Equal(t, http.StatusNotFound, domainStatus(t, err), inviteID)
	}
	repo.AssertNotCalled(t, "SetWorkspaceInviteAcceptanceTokenHash", mock.Anything, mock.Anything, mock.Anything)
}

func TestRegenerateInviteLink_NonPendingIsConflict(t *testing.T) {
	accepted := time.Now()
	cases := map[string]func(*models.WorkspaceInvite){
		"accepted": func(i *models.WorkspaceInvite) { i.AcceptedAt = &accepted },
		"revoked":  func(i *models.WorkspaceInvite) { i.DeletedAt = gorm.DeletedAt{Time: accepted, Valid: true} },
		"expired":  func(i *models.WorkspaceInvite) { i.ExpiresAt = time.Now().Add(-time.Hour) },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			repo := &datamocks.RepositoryManager{}
			invite := pendingInvite()
			mutate(invite)
			repo.On("GetWorkspaceInviteByIDIncludingDeleted", mock.Anything, "invite-1").Return(invite, nil)
			svc := newInviteLinkService(repo, "local")

			_, err := svc.RegenerateInviteLink(context.Background(), "ws-1", "invite-1", "admin-1")

			require.Error(t, err)
			assert.Equal(t, http.StatusConflict, domainStatus(t, err))
			repo.AssertNotCalled(t, "SetWorkspaceInviteAcceptanceTokenHash", mock.Anything, mock.Anything, mock.Anything)
		})
	}
}

func TestRegenerateInviteLink_HostedHasNoLinks(t *testing.T) {
	repo := &datamocks.RepositoryManager{}
	svc := newInviteLinkService(repo, "hosted")

	_, err := svc.RegenerateInviteLink(context.Background(), "ws-1", "invite-1", "admin-1")

	require.Error(t, err)
	assert.Equal(t, http.StatusNotFound, domainStatus(t, err))
	repo.AssertNotCalled(t, "SetWorkspaceInviteAcceptanceTokenHash", mock.Anything, mock.Anything, mock.Anything)
}
