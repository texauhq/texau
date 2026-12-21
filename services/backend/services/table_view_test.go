package services

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

type tableViewRepoFake struct {
	nopRepo
	views models.TableViewList
}

func (r *tableViewRepoFake) WithTransaction(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

func (r *tableViewRepoFake) LockTableForUpdate(_ context.Context, tableID, workspaceID string) (*models.TableInstance, error) {
	return &models.TableInstance{
		ID:          tableID,
		WorkspaceID: workspaceID,
		Views:       append(models.TableViewList(nil), r.views...),
	}, nil
}

func (r *tableViewRepoFake) UpdateTableViews(_ context.Context, _, _ string, views models.TableViewList) error {
	r.views = append(models.TableViewList(nil), views...)
	return nil
}

func TestCreateTableView_AllowsUpTo20ViewsAndRejects21st(t *testing.T) {
	assert.Equal(t, 20, maxViewsPerTable)

	repo := &tableViewRepoFake{}
	svc := &service{
		repo:   repo,
		logger: newTestLogger(),
	}

	for i := 1; i <= 20; i++ {
		resp, err := svc.CreateTableView(context.Background(), "tbl-1", &requests.CreateTableViewRequest{
			WorkspaceID: "ws-1",
			Name:        fmt.Sprintf("View %d", i),
		}, "user-1")
		require.NoError(t, err, "creating view %d should succeed", i)
		require.NotNil(t, resp)
	}
	assert.Len(t, repo.views, 20)

	_, err := svc.CreateTableView(context.Background(), "tbl-1", &requests.CreateTableViewRequest{
		WorkspaceID: "ws-1",
		Name:        "View 21",
	}, "user-1")
	require.Error(t, err)
	domainErr, ok := backendErrors.IsDomainError(err)
	require.True(t, ok)
	assert.Equal(t, http.StatusForbidden, domainErr.StatusCode)
	assert.Equal(t, backendErrors.CodeQuotaExceeded, domainErr.Code)
	assert.Contains(t, domainErr.Message, "20 views")
}
