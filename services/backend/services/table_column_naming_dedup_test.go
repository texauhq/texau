package services

import (
	"testing"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

func TestEnsureUniqueNamesForColumns_DeduplicatesDisplayAndColumnNames(t *testing.T) {
	s := &service{}

	existing := []models.TableColumn{
		{DisplayName: "First Name", ColumnName: "first_name"},
		{DisplayName: "First Name 1", ColumnName: "first_name1"},
	}

	pending := []models.TableColumn{
		{DisplayName: "First Name", ColumnName: "first_name"},
		{DisplayName: "First Name", ColumnName: "first_name"},
		{DisplayName: "First Name", ColumnName: "first_name"},
	}

	s.ensureUniqueNamesForColumns(pending, existing)

	expectedDisplayNames := []string{"First Name 2", "First Name 3", "First Name 4"}
	expectedColumnNames := []string{"first_name_2", "first_name_3", "first_name_4"}

	for i := range pending {
		if pending[i].DisplayName != expectedDisplayNames[i] {
			t.Fatalf("unexpected displayName at index %d: got %q, want %q", i, pending[i].DisplayName, expectedDisplayNames[i])
		}
		if pending[i].ColumnName != expectedColumnNames[i] {
			t.Fatalf("unexpected columnName at index %d: got %q, want %q", i, pending[i].ColumnName, expectedColumnNames[i])
		}
	}
}
