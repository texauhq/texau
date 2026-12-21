package services

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

type recentInviteRepo struct {
	nopRepo
	invite  models.WorkspaceInvite
	updated bool
}

func (r *recentInviteRepo) GetPendingInvitesByEmailAndWorkspaceWithLock(context.Context, string, string) ([]models.WorkspaceInvite, error) {
	return []models.WorkspaceInvite{r.invite}, nil
}

func (r *recentInviteRepo) UpdateWorkspaceInvite(context.Context, string, map[string]interface{}) error {
	r.updated = true
	return nil
}

func TestInviteUserToWorkspace_ResendCooldown(t *testing.T) {
	repo := &recentInviteRepo{invite: models.WorkspaceInvite{ID: "i1", ExpiresAt: time.Now().Add(time.Hour), UpdatedAt: time.Now()}}
	svc := &service{config: &entities.Config{}, repo: repo, logger: clients.NewLogger(&entities.Config{LogLevel: "error"})}

	_, err := svc.InviteUserToWorkspace(context.Background(), "ws-1", &requests.InviteUserRequest{Email: "a@b.co", Role: models.WorkspaceRoleViewer}, "u1", "me@x.co")

	var de *backendErrors.DomainError
	require.ErrorAs(t, err, &de)
	require.Equal(t, http.StatusTooManyRequests, de.StatusCode)
	require.False(t, repo.updated)
}
