package services

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

type actionListFilterCaptureRepo struct {
	nopRepo
	filters   map[string]interface{}
	sortBy    string
	sortOrder string
	calls     []actionListRepoCall
	results   []actionListRepoResult
}

type actionListRepoCall struct {
	filters   map[string]interface{}
	limit     int
	skip      int
	sortBy    string
	sortOrder string
}

type actionListRepoResult struct {
	actions []models.ActionRegistry
	total   int
	err     error
}

func (r *actionListFilterCaptureRepo) GetActionsList(ctx context.Context, filters map[string]interface{}, limit int, skip int, sortBy string, sortOrder string, selectFields ...string) ([]models.ActionRegistry, int, error) {
	r.filters = filters
	r.sortBy = sortBy
	r.sortOrder = sortOrder
	r.calls = append(r.calls, actionListRepoCall{
		filters:   cloneActionListFilters(filters),
		limit:     limit,
		skip:      skip,
		sortBy:    sortBy,
		sortOrder: sortOrder,
	})

	callIndex := len(r.calls) - 1
	if callIndex < len(r.results) {
		result := r.results[callIndex]
		return result.actions, result.total, result.err
	}

	return []models.ActionRegistry{}, 0, nil
}

func TestGetAllActions_IsFeaturedTrue_AddsFeaturedFilter(t *testing.T) {
	repo := &actionListFilterCaptureRepo{}
	svc := &service{repo: repo}

	featured := true
	req := &requests.GetActionsRequest{
		PaginationQuery: requests.PaginationQuery{Page: 1, Limit: 20},
		IsFeatured:      &featured,
	}

	_, _, err := svc.GetAllActions(context.Background(), req)
	require.NoError(t, err)
	require.Equal(t, true, repo.filters["isFeatured"])
}

func TestGetAllActions_IsFeaturedFalse_DoesNotAddFeaturedFilter(t *testing.T) {
	repo := &actionListFilterCaptureRepo{}
	svc := &service{repo: repo}

	featured := false
	req := &requests.GetActionsRequest{
		PaginationQuery: requests.PaginationQuery{Page: 1, Limit: 20},
		IsFeatured:      &featured,
	}

	_, _, err := svc.GetAllActions(context.Background(), req)
	require.NoError(t, err)
	_, exists := repo.filters["isFeatured"]
	require.False(t, exists)
}

func TestGetAllActions_IsFeaturedNil_DoesNotAddFeaturedFilter(t *testing.T) {
	repo := &actionListFilterCaptureRepo{}
	svc := &service{repo: repo}

	req := &requests.GetActionsRequest{
		PaginationQuery: requests.PaginationQuery{Page: 1, Limit: 20},
	}

	_, _, err := svc.GetAllActions(context.Background(), req)
	require.NoError(t, err)
	_, exists := repo.filters["isFeatured"]
	require.False(t, exists)
}

func TestGetAllActions_IsFeaturedTrue_WithOtherFilters(t *testing.T) {
	repo := &actionListFilterCaptureRepo{}
	svc := &service{repo: repo}

	featured := true
	req := &requests.GetActionsRequest{
		PaginationQuery: requests.PaginationQuery{Page: 1, Limit: 20, Search: "email"},
		PackageID:       "pkg-1",
		Categories:      []string{"crm"},
		Tags:            []string{"contact"},
		IsFeatured:      &featured,
		Minimal:         true,
	}

	_, _, err := svc.GetAllActions(context.Background(), req)
	require.NoError(t, err)

	require.Equal(t, "email", repo.filters["search"])
	require.Equal(t, "pkg-1", repo.filters["packageId"])
	require.Equal(t, []string{"crm"}, repo.filters["categories"])
	require.Equal(t, []string{"contact"}, repo.filters["tags"])
	require.Equal(t, true, repo.filters["isFeatured"])
}

func TestGetAllActions_CRMDirection_AddsCRMDirectionFilter(t *testing.T) {
	for _, direction := range []string{"incoming", "outgoing"} {
		t.Run(direction, func(t *testing.T) {
			repo := &actionListFilterCaptureRepo{}
			svc := &service{repo: repo}
			req := &requests.GetActionsRequest{
				PaginationQuery: requests.PaginationQuery{Page: 1, Limit: 20},
				CRMDirection:    direction,
			}

			_, _, err := svc.GetAllActions(context.Background(), req)
			require.NoError(t, err)
			require.Equal(t, direction, repo.filters["crmDirection"])
		})
	}
}

func TestGetAllActions_CRMDirectionOmitted_DoesNotAddCRMDirectionFilter(t *testing.T) {
	repo := &actionListFilterCaptureRepo{}
	svc := &service{repo: repo}
	req := &requests.GetActionsRequest{
		PaginationQuery: requests.PaginationQuery{Page: 1, Limit: 20},
	}

	_, _, err := svc.GetAllActions(context.Background(), req)
	require.NoError(t, err)
	_, exists := repo.filters["crmDirection"]
	require.False(t, exists)
}

func TestGetAllActions_CRMDirection_WithOtherFilters(t *testing.T) {
	repo := &actionListFilterCaptureRepo{}
	svc := &service{repo: repo}
	outputsMultipleResults := false
	req := &requests.GetActionsRequest{
		PaginationQuery:        requests.PaginationQuery{Page: 1, Limit: 20},
		Categories:             []string{"crm"},
		Tags:                   []string{"gohighlevel"},
		OutputsMultipleResults: &outputsMultipleResults,
		CRMDirection:           "outgoing",
	}

	_, _, err := svc.GetAllActions(context.Background(), req)
	require.NoError(t, err)
	require.Equal(t, []string{"crm"}, repo.filters["categories"])
	require.Equal(t, []string{"gohighlevel"}, repo.filters["tags"])
	require.Equal(t, &outputsMultipleResults, repo.filters["outputsMultipleResults"])
	require.Equal(t, "outgoing", repo.filters["crmDirection"])
}

func TestGetAllActions_UsageCountSort_PassesSortToRepository(t *testing.T) {
	repo := &actionListFilterCaptureRepo{}
	svc := &service{repo: repo}
	req := &requests.GetActionsRequest{
		PaginationQuery: requests.PaginationQuery{Page: 1, Limit: 10},
		SortBy:          "usageCount",
		SortOrder:       "desc",
	}

	_, _, err := svc.GetAllActions(context.Background(), req)

	require.NoError(t, err)
	require.Equal(t, "usageCount", repo.sortBy)
	require.Equal(t, "desc", repo.sortOrder)
}

func TestGetAllActionsWithSuggestions_SearchMatch_DoesNotFetchSuggestions(t *testing.T) {
	repo := &actionListFilterCaptureRepo{
		results: []actionListRepoResult{
			{
				actions: []models.ActionRegistry{{ID: "action-1", DisplayName: "Email Finder"}},
				total:   1,
			},
		},
	}
	svc := &service{repo: repo}
	req := &requests.GetActionsRequest{
		PaginationQuery: requests.PaginationQuery{Page: 1, Limit: 20, Search: "email"},
	}

	result, err := svc.GetAllActionsWithSuggestions(context.Background(), req)

	require.NoError(t, err)
	require.Len(t, repo.calls, 1)
	require.Len(t, result.Actions, 1)
	require.Empty(t, result.Suggested)
	require.Equal(t, 1, result.Total)
}

func TestGetAllActionsWithSuggestions_SearchMiss_FetchesMostUsedWithSameNonSearchFilters(t *testing.T) {
	repo := &actionListFilterCaptureRepo{
		results: []actionListRepoResult{
			{actions: []models.ActionRegistry{}, total: 0},
			{
				actions: []models.ActionRegistry{
					{ID: "popular-1", DisplayName: "Popular Action", UsageCount: 42},
				},
				total: 3,
			},
		},
	}
	svc := &service{repo: repo}

	active := true
	outputsMultipleResults := false
	req := &requests.GetActionsRequest{
		PaginationQuery:        requests.PaginationQuery{Page: 2, Limit: 10, Search: "does-not-exist"},
		PackageID:              "pkg-1",
		Categories:             []string{"crm"},
		Tags:                   []string{"gohighlevel"},
		DataSemanticTypes:      []string{"email"},
		IsActive:               &active,
		OutputsMultipleResults: &outputsMultipleResults,
		CRMDirection:           "outgoing",
		SortBy:                 "displayName",
		SortOrder:              "asc",
	}

	result, err := svc.GetAllActionsWithSuggestions(context.Background(), req)

	require.NoError(t, err)
	require.Len(t, repo.calls, 2)
	require.Empty(t, result.Actions)
	require.Len(t, result.Suggested, 1)
	require.Equal(t, 0, result.Total)

	searchCall := repo.calls[0]
	require.Equal(t, "does-not-exist", searchCall.filters["search"])
	require.Equal(t, 10, searchCall.limit)
	require.Equal(t, 10, searchCall.skip)
	require.Equal(t, "displayName", searchCall.sortBy)
	require.Equal(t, "asc", searchCall.sortOrder)

	suggestionCall := repo.calls[1]
	_, hasSearch := suggestionCall.filters["search"]
	require.False(t, hasSearch)
	require.Equal(t, "pkg-1", suggestionCall.filters["packageId"])
	require.Equal(t, []string{"crm"}, suggestionCall.filters["categories"])
	require.Equal(t, []string{"gohighlevel"}, suggestionCall.filters["tags"])
	require.Equal(t, []string{"email"}, suggestionCall.filters["dataSemanticTypes"])
	require.Equal(t, &active, suggestionCall.filters["isActive"])
	require.Equal(t, &outputsMultipleResults, suggestionCall.filters["outputsMultipleResults"])
	require.Equal(t, "outgoing", suggestionCall.filters["crmDirection"])
	require.Equal(t, 5, suggestionCall.limit)
	require.Equal(t, 0, suggestionCall.skip)
	require.Equal(t, "usageCount", suggestionCall.sortBy)
	require.Equal(t, "desc", suggestionCall.sortOrder)
}

func TestGetAllActionsWithSuggestions_MinimalSearchMiss_DoesNotFetchSuggestions(t *testing.T) {
	repo := &actionListFilterCaptureRepo{}
	svc := &service{repo: repo}
	req := &requests.GetActionsRequest{
		PaginationQuery: requests.PaginationQuery{Page: 1, Limit: 20, Search: "does-not-exist"},
		Minimal:         true,
	}

	result, err := svc.GetAllActionsWithSuggestions(context.Background(), req)

	require.NoError(t, err)
	require.Len(t, repo.calls, 1)
	require.Empty(t, result.Actions)
	require.Empty(t, result.Suggested)
	require.Equal(t, 0, result.Total)
}
