package services

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/contextkeys"
)

func TestRefreshTemplatePreview_BatchLimit(t *testing.T) {
	ids := make([]string, 21)
	for i := range ids {
		ids[i] = fmt.Sprintf("item-%d", i)
	}
	for name, req := range map[string]requests.RefreshTemplatePreviewRequest{
		"templates": {TemplateIDs: ids},
		"tables":    {TableInstanceIDs: ids},
		"combined":  {TemplateIDs: ids[:10], TableInstanceIDs: ids[10:]},
	} {
		t.Run(name, func(t *testing.T) {
			result, err := (&service{}).RefreshTemplatePreview(context.Background(), "", &req)
			require.Nil(t, result)
			var validation *backenderr.DomainError
			require.ErrorAs(t, err, &validation)
			require.ErrorContains(t, err, "20")
			require.Equal(t, http.StatusBadRequest, validation.StatusCode)
		})
	}
}

type templatePreviewLimitsRepo struct {
	nopRepo
}

func (*templatePreviewLimitsRepo) GetUserByID(context.Context, string) (*models.User, error) {
	return &models.User{Role: models.PlatformAdminRole}, nil
}

func (*templatePreviewLimitsRepo) GetTemplates(_ context.Context, _ map[string]interface{}, limit, _ int, _, _ string, _ ...string) ([]models.TableTemplate, int, error) {
	templates := make([]models.TableTemplate, min(limit, 21))
	for i := range templates {
		templates[i].ID = fmt.Sprintf("template-%d", i)
	}
	return templates, 21, nil
}

func (*templatePreviewLimitsRepo) GetTemplateByID(context.Context, string) (*models.TableTemplate, error) {
	return nil, errors.New("template lookup unavailable")
}

func (*templatePreviewLimitsRepo) GetTableByID(context.Context, string, string) (*models.TableInstance, error) {
	return nil, errors.New("table lookup unavailable")
}

func TestRefreshTemplatePreview_AllModeRespectsBatchLimit(t *testing.T) {
	s := &service{
		repo:   &templatePreviewLimitsRepo{},
		logger: clients.NewLogger(&entities.Config{LogLevel: "fatal"}),
	}
	result, err := s.RefreshTemplatePreview(context.Background(), "admin", &requests.RefreshTemplatePreviewRequest{All: true})
	require.Nil(t, result)
	var validation *backenderr.DomainError
	require.ErrorAs(t, err, &validation)
	require.Equal(t, http.StatusBadRequest, validation.StatusCode)
}

func TestRefreshTemplatePreview_DeduplicatesUUIDVariants(t *testing.T) {
	s := &service{
		repo:   &templatePreviewLimitsRepo{},
		logger: clients.NewLogger(&entities.Config{LogLevel: "fatal"}),
	}
	ctx := context.WithValue(context.Background(), contextkeys.WorkspaceID, "workspace")
	result, err := s.RefreshTemplatePreview(ctx, "", &requests.RefreshTemplatePreviewRequest{
		TemplateIDs: []string{
			"019636fa-20b9-7feb-a525-f5ef488f98bd",
			"019636FA-20B9-7FEB-A525-F5EF488F98BD",
			"  {019636FA-20B9-7FEB-A525-F5EF488F98BD}  ",
		},
	})
	require.NoError(t, err)
	require.Len(t, result.Results, 1)
}

func TestRefreshTemplatePreview_DeduplicatesExplicitIDs(t *testing.T) {
	s := &service{
		repo:   &templatePreviewLimitsRepo{},
		logger: clients.NewLogger(&entities.Config{LogLevel: "fatal"}),
	}
	ctx := context.WithValue(context.Background(), contextkeys.WorkspaceID, "workspace")
	ids := make([]string, 0, 40)
	for i := range 20 {
		id := fmt.Sprintf("item-%d", i)
		ids = append(ids, id, id)
	}
	for name, req := range map[string]requests.RefreshTemplatePreviewRequest{
		"templates": {TemplateIDs: ids},
		"tables":    {TableInstanceIDs: ids},
	} {
		t.Run(name, func(t *testing.T) {
			result, err := s.RefreshTemplatePreview(ctx, "", &req)
			require.NoError(t, err)
			require.Len(t, result.Results, 20)
			require.Equal(t, 20, result.TotalCount)
			require.Equal(t, 20, result.FailureCount)
			if name == "tables" {
				require.Equal(t, "item-0", result.Results[0].PreviewTableInstanceID)
				require.Equal(t, "item-19", result.Results[19].PreviewTableInstanceID)
			}
		})
	}
}
