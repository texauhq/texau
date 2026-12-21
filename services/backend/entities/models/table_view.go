package models

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"time"
)

// TableView is a named filter+sort configuration saved on a table. Views are stored
// as elements of TableInstance.Views (a jsonb array), not as rows in their own table.
type TableView struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// AdvancedFilter holds the inner filter object ({operator, conditions[], groups[]}),
	// the shape utils.ParseAdvancedFilter consumes.
	AdvancedFilter JSONB `json:"advancedFilter"`
	// SortBy is a TableColumn ID, not a column name.
	SortBy          *string   `json:"sortBy,omitempty"`
	SortOrder       *string   `json:"sortOrder,omitempty"`
	CreatedByUserID *string   `json:"createdByUserId,omitempty"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

// TableViewList marshals to a jsonb array.
type TableViewList []TableView

// Value implements the driver.Valuer interface for TableViewList
func (l TableViewList) Value() (driver.Value, error) {
	if l == nil {
		return json.Marshal([]TableView{})
	}
	return json.Marshal(l)
}

// Scan implements the sql.Scanner interface for TableViewList
func (l *TableViewList) Scan(value interface{}) error {
	if value == nil {
		*l = TableViewList{}
		return nil
	}
	bytes, ok := value.([]byte)
	if !ok {
		return errors.New("type assertion to []byte failed")
	}
	return json.Unmarshal(bytes, l)
}
