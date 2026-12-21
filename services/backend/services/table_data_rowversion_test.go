package services

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

type tableDataRepo struct {
	nopRepo
	rows []models.TableRow
}

func (r *tableDataRepo) GetTableByIDWithColumns(_ context.Context, id, _ string) (*models.TableInstance, error) {
	return &models.TableInstance{ID: id}, nil
}

func (r *tableDataRepo) GetTableRows(_ context.Context, _, _ string, _, _ int) ([]models.TableRow, int, error) {
	return r.rows, len(r.rows), nil
}

// TestGetTableData_RowObjectCarriesRowVersion pins the JSON placement the web client reads:
// data[i].rowVersion is the "TableRow"."version" number.
func TestGetTableData_RowObjectCarriesRowVersion(t *testing.T) {
	now := time.Now()
	repo := &tableDataRepo{rows: []models.TableRow{
		{ID: "row-1", Version: 12, CreatedAt: now, UpdatedAt: now},
		{ID: "row-2", Version: 1, CreatedAt: now, UpdatedAt: now},
	}}
	svc := &service{repo: repo, logger: clients.NewLogger(&entities.Config{LogLevel: "error"})}

	result, err := svc.GetTableData(context.Background(), "table-1", "ws-1", 1, 50, nil, "", "", "")
	require.NoError(t, err)

	raw, err := json.Marshal(result)
	require.NoError(t, err)
	var decoded struct {
		Data []map[string]interface{} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(raw, &decoded))
	require.Len(t, decoded.Data, 2)
	assert.Equal(t, float64(12), decoded.Data[0]["rowVersion"])
	assert.Equal(t, float64(1), decoded.Data[1]["rowVersion"])
}
