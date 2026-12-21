package services

import (
	"context"
	"testing"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

type columnLinksRepo struct {
	crossTableMockRepo
}

func (*columnLinksRepo) GetWaterfallGroupByID(_ context.Context, id string) (*models.WaterfallGroup, error) {
	tbl := map[string]string{"grp-a": "tbl-a", "grp-b": "tbl-b"}[id]
	if tbl == "" {
		return nil, nil
	}
	return &models.WaterfallGroup{ID: id, TableInstanceID: &tbl}, nil
}

func (*columnLinksRepo) GetWebhookConfigByIDUnscoped(_ context.Context, id string) (*models.WebhookConfig, error) {
	tbl := map[string]string{"wh-a": "tbl-a", "wh-b": "tbl-b"}[id]
	if tbl == "" {
		return nil, nil
	}
	return &models.WebhookConfig{ID: id, TableInstanceID: tbl}, nil
}

func TestValidateColumnLinksBelongToTable(t *testing.T) {
	s := &service{repo: &columnLinksRepo{}}
	str := func(v string) *string { return &v }
	ctx := context.Background()
	if err := s.validateColumnLinksBelongToTable(ctx, "tbl-a", str("grp-a"), str("wh-a")); err != nil {
		t.Fatalf("own links: %v", err)
	}
	for name, c := range map[string][2]*string{
		"foreign group":   {str("grp-b"), nil},
		"missing group":   {str("grp-x"), nil},
		"foreign webhook": {nil, str("wh-b")},
	} {
		if err := s.validateColumnLinksBelongToTable(ctx, "tbl-a", c[0], c[1]); err == nil {
			t.Errorf("%s: want refusal", name)
		}
	}
}
