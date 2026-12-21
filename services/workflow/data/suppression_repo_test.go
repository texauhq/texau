package data

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestRankByGroupQuery_SafeCastAndNoCellDataDeletedAt(t *testing.T) {
	qAsc := rankByGroupQuery("asc")
	assert.NotContains(t, qAsc, `gc."deletedAt"`)
	assert.NotContains(t, qAsc, `sc."deletedAt"`)
	assert.Contains(t, qAsc, `~ '^-?[0-9]+(\.[0-9]+)?$'`)
	assert.Contains(t, qAsc, `ASC NULLS LAST`)

	qDesc := rankByGroupQuery("DESC")
	assert.Contains(t, qDesc, `DESC NULLS LAST`)
}

func TestRankByGroup_RejectsEmptyUUIDParams(t *testing.T) {
	pm := &PostgresManager{DB: &gorm.DB{}}

	_, err := pm.RankByGroup(context.Background(), "", "col-g", "acme", "col-s", "10", "row-1", "asc")
	require.Error(t, err)

	_, err = pm.RankByGroup(context.Background(), "tbl-1", "", "acme", "col-s", "10", "row-1", "asc")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "groupColID")

	_, err = pm.RankByGroup(context.Background(), "tbl-1", "col-g", "acme", "", "10", "row-1", "asc")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "sortColID")
}
