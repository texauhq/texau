package services

import (
	"context"
	"net/http"
	"testing"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

type slugRepo struct {
	nopRepo
	taken   map[string]bool
	created *models.Workspace
}

func (r *slugRepo) WorkspaceSlugExists(ctx context.Context, slug string) (bool, error) {
	return r.taken[slug], nil
}

func (r *slugRepo) GetOrganizationByID(ctx context.Context, id string) (*models.Organization, error) {
	return &models.Organization{ID: id, UserID: "user-1"}, nil
}

// CreateWorkspace fails like the unique index does when the slug is taken.
func (r *slugRepo) CreateWorkspace(ctx context.Context, ws *models.Workspace) error {
	if ws.Slug != nil && r.taken[*ws.Slug] {
		return data.ErrWorkspaceSlugTaken
	}
	r.created = ws
	return nil
}

func newSlugService(taken ...string) (*service, *slugRepo) {
	repo := &slugRepo{taken: map[string]bool{}}
	for _, s := range taken {
		repo.taken[s] = true
	}
	return &service{repo: repo, logger: clients.NewLogger(&entities.Config{LogLevel: "error"})}, repo
}

func TestWorkspaceSlugStatus(t *testing.T) {
	s, _ := newSlugService("acme")
	for slug, want := range map[string]string{
		"":         "invalid",
		"Bad Slug": "invalid",
		"-lead":    "invalid",
		"ab":       "invalid",
		"settings": "reserved",
		"acme":     "taken",
		"acme-2":   "",
	} {
		got, err := s.WorkspaceSlugStatus(context.Background(), slug)
		if err != nil || got != want {
			t.Fatalf("slug %q: got %q (err %v), want %q", slug, got, err, want)
		}
	}
}

func createReq(slug string) *requests.CreateWorkspaceRequest {
	return &requests.CreateWorkspaceRequest{OrganisationID: "org-1", Name: "Acme", Slug: &slug}
}

func TestCreateWorkspace_SlugErrors(t *testing.T) {
	for slug, want := range map[string]int{
		"workbooks": http.StatusBadRequest,
		"Bad Slug":  http.StatusBadRequest,
		"acme":      http.StatusConflict,
	} {
		s, _ := newSlugService("acme")
		_, err := s.CreateWorkspace(context.Background(), "user-1", "a@b.co", createReq(slug))
		de, ok := backendErrors.IsDomainError(err)
		if !ok || de.StatusCode != want {
			t.Fatalf("slug %q: got %v, want status %d", slug, err, want)
		}
	}
}

func TestCreateWorkspace_SavesRequestedSlug(t *testing.T) {
	s, repo := newSlugService()
	func() {
		defer func() { _ = recover() }() // steps after the insert need repos this fake does not have
		_, _ = s.CreateWorkspace(context.Background(), "user-1", "a@b.co", createReq("acme-growth"))
	}()
	if repo.created == nil || repo.created.Slug == nil || *repo.created.Slug != "acme-growth" {
		t.Fatalf("slug not passed to the insert: %+v", repo.created)
	}
}
