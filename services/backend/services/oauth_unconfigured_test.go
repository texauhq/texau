package services

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

type oauthPackagesRepo struct {
	nopRepo
	packages []models.ActionPackage
}

func (r *oauthPackagesRepo) GetPackagesWithAuthConfig(ctx context.Context) ([]models.ActionPackage, error) {
	return r.packages, nil
}

func TestUnconfiguredOAuthHidesOnlyOAuthWithoutCredentials(t *testing.T) {
	t.Setenv("TEST_HUBSPOT_ID", "")
	t.Setenv("TEST_HUBSPOT_SECRET", "")
	t.Setenv("TEST_GHL_ID", "id")
	t.Setenv("TEST_GHL_SECRET", "secret")
	pkg := func(id, cfg string) models.ActionPackage {
		return models.ActionPackage{ID: id, AuthConfig: json.RawMessage(cfg)}
	}
	repo := &oauthPackagesRepo{packages: []models.ActionPackage{
		pkg("hubspot", `{"type":"oauth2","client":{"idEnv":"TEST_HUBSPOT_ID","secretEnv":"TEST_HUBSPOT_SECRET"}}`),
		pkg("ghl", `{"type":"oauth2","client":{"idEnv":"TEST_GHL_ID","secretEnv":"TEST_GHL_SECRET"}}`),
		pkg("pipedrive", `{"type":"api_key"}`),
	}}
	svc := newLocalAuthService(&localAuthRepo{})
	svc.repo = repo

	assert.Equal(t, []string{"hubspot"}, svc.unconfiguredOAuthPackageIDs(context.Background()))
	filters := svc.actionListFilters(context.Background(), &requests.GetActionsRequest{})
	assert.Equal(t, []string{"hubspot"}, filters["excludePackageIds"])

	t.Setenv("TEST_HUBSPOT_ID", "id")
	t.Setenv("TEST_HUBSPOT_SECRET", "secret")
	_, hidden := svc.actionListFilters(context.Background(), &requests.GetActionsRequest{})["excludePackageIds"]
	assert.False(t, hidden, "with credentials set, nothing is hidden")
}
