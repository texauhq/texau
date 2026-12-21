package services

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

type tableLookupRepo struct {
	nopRepo
	err error
}

func (r *tableLookupRepo) GetTableByIDWithColumns(_ context.Context, _, _ string) (*models.TableInstance, error) {
	return nil, r.err
}

// A table that is missing, or belongs to another workspace, is a plain 404 "table not found"
// on the table-scoped read routes, not an internal error.
func TestTableReads_MissingOrForeignTableIsNotFound(t *testing.T) {
	svc := newDeleteTableService(nil)
	svc.repo = &tableLookupRepo{err: errors.New("table not found")}

	reads := map[string]func() error{
		"GetTableData": func() error {
			_, err := svc.GetTableData(context.Background(), "t", "ws-b", 1, 10, nil, "", "", "")
			return err
		},
		"GetTableByID": func() error {
			_, err := svc.GetTableByID(context.Background(), "t", "ws-b")
			return err
		},
	}
	for name, read := range reads {
		t.Run(name, func(t *testing.T) {
			var domainErr *backendErrors.DomainError
			require.True(t, errors.As(read(), &domainErr), "want a DomainError")
			assert.Equal(t, http.StatusNotFound, domainErr.StatusCode)
			assert.Equal(t, "table not found", domainErr.Message)
		})
	}
}

func TestGetTableData_LookupFailureOtherThanNotFoundStaysInternal(t *testing.T) {
	svc := newDeleteTableService(nil)
	svc.repo = &tableLookupRepo{err: errors.New("failed to get table with columns: connection refused")}
	_, err := svc.GetTableData(context.Background(), "t", "ws-b", 1, 10, nil, "", "", "")
	require.Error(t, err)
	var domainErr *backendErrors.DomainError
	assert.False(t, errors.As(err, &domainErr))
}
