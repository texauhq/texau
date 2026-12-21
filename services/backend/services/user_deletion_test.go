package services

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

type ownershipTransferRepo struct {
	nopRepo
	org, successorOrg models.Organization
	admins, members   []models.WorkspaceMember
}

func (r *ownershipTransferRepo) GetOrganizationAdminMembers(context.Context, string, string) ([]models.WorkspaceMember, error) {
	return r.admins, nil
}

func (r *ownershipTransferRepo) GetOrganizationAnyMembers(context.Context, string, string) ([]models.WorkspaceMember, error) {
	return r.members, nil
}

func (r *ownershipTransferRepo) GetOrganizationByID(_ context.Context, id string) (*models.Organization, error) {
	if id != r.org.ID {
		return nil, fmt.Errorf("unknown organization %q", id)
	}
	return &r.org, nil
}

func (r *ownershipTransferRepo) UpdateOrganization(_ context.Context, id string, updates map[string]interface{}) (*models.Organization, error) {
	if id != r.org.ID {
		return nil, fmt.Errorf("unknown organization %q", id)
	}
	if slug, ok := updates["slug"].(string); ok {
		if slug == r.successorOrg.Slug {
			return nil, fmt.Errorf("duplicate organization slug %q", slug)
		}
		r.org.Slug = slug
	}
	r.org.UserID = updates["userId"].(string)
	return &r.org, nil
}

func TestTransferOrganizationOwnership_UpdatesSlugForEmailKeyedOrganizations(t *testing.T) {
	for _, role := range []models.WorkspaceRole{models.WorkspaceRoleAdmin, models.WorkspaceRoleViewer} {
		t.Run(string(role), func(t *testing.T) {
			for _, tt := range []struct {
				name, slug, departingEmail string
				wantRename                 bool
			}{
				{name: "company_domain", slug: "company.example", departingEmail: "owner@company.example"},
				{name: "departing_email", slug: "owner@example.com", departingEmail: "owner@example.com", wantRename: true},
				{name: "legacy_email_slug", slug: "former@example.com", departingEmail: "owner@example.com", wantRename: true},
				{name: "normalized_legacy_match", slug: " LEGACY-OWNER ", departingEmail: " legacy-owner ", wantRename: true},
			} {
				t.Run(tt.name, func(t *testing.T) {
					departing := &models.User{ID: "previous-owner", Email: tt.departingEmail}
					successor := models.WorkspaceMember{
						UserID: "successor", Role: role,
						User: &models.User{ID: "successor", Email: "successor@example.com"},
					}
					repo := &ownershipTransferRepo{
						org:          models.Organization{ID: "org", Slug: tt.slug, UserID: departing.ID},
						successorOrg: models.Organization{ID: "other-org", Slug: successor.User.Email, UserID: successor.UserID},
						members:      []models.WorkspaceMember{successor},
					}
					if role == models.WorkspaceRoleAdmin {
						repo.admins = []models.WorkspaceMember{successor}
					}
					s := &service{repo: repo}

					newOwnerID, err := s.transferOrganizationOwnership(context.Background(), repo.org.ID, departing)

					require.NoError(t, err)
					require.Equal(t, successor.UserID, newOwnerID)
					require.Equal(t, successor.UserID, repo.org.UserID)
					if tt.wantRename {
						require.True(t, strings.HasPrefix(repo.org.Slug, "transferred_"+repo.org.ID+"_"))
						require.NotContains(t, repo.org.Slug, "@")
						require.NotEqual(t, tt.slug, repo.org.Slug)
						require.NotEqual(t, repo.successorOrg.Slug, repo.org.Slug)
					} else {
						require.Equal(t, tt.slug, repo.org.Slug)
					}
				})
			}
		})
	}
}
