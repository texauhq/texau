package services

import "fmt"

// ColumnDependency represents a single column dependency
type ColumnDependency struct {
	ColumnID       string `json:"columnId"`
	ColumnName     string `json:"columnName"`
	DisplayName    string `json:"displayName"`
	DependencyType string `json:"dependencyType"` // "depends_on", "formula", etc.
	WaterfallGroup string `json:"waterfallGroup,omitempty"`
}

// ColumnDeletionErrorCode represents different error codes for column deletion
type ColumnDeletionErrorCode string

const (
	ErrorCodeColumnHasDependencies ColumnDeletionErrorCode = "COLUMN_HAS_DEPENDENCIES"
	ErrorCodeColumnHasTriggers     ColumnDeletionErrorCode = "COLUMN_HAS_TRIGGERS"
	ErrorCodeLastActionInWaterfall ColumnDeletionErrorCode = "LAST_ACTION_IN_WATERFALL"
	ErrorCodeColumnNotFound        ColumnDeletionErrorCode = "COLUMN_NOT_FOUND"
	ErrorCodeInternalError         ColumnDeletionErrorCode = "INTERNAL_ERROR"
)

// Dependency type constants
const (
	DependencyTypeDependsOn   = "depends_on"
	DependencyTypeTriggeredBy = "triggered_by"
)

// ColumnDeletionError represents a structured error for column deletion failures
type ColumnDeletionError struct {
	Code             ColumnDeletionErrorCode
	Message          string
	ColumnID         string
	ColumnName       string
	DependentColumns []ColumnDependency
	WaterfallGroups  []string
}

func (e *ColumnDeletionError) Error() string {
	return e.Message
}

// NewDependencyError creates a new dependency error
func NewDependencyError(columnID, columnName string, dependencies []ColumnDependency, waterfallGroups []string) *ColumnDeletionError {
	message := fmt.Sprintf("Cannot delete column '%s' because it has dependencies", columnName)

	if len(waterfallGroups) > 0 {
		message += fmt.Sprintf(" on %d waterfall group(s)", len(waterfallGroups))
	}

	return &ColumnDeletionError{
		Code:             ErrorCodeColumnHasDependencies,
		Message:          message,
		ColumnID:         columnID,
		ColumnName:       columnName,
		DependentColumns: dependencies,
		WaterfallGroups:  waterfallGroups,
	}
}

// NewLastActionError creates a new last action error
func NewLastActionError(columnID, columnName string) *ColumnDeletionError {
	return &ColumnDeletionError{
		Code:       ErrorCodeLastActionInWaterfall,
		Message:    fmt.Sprintf("Cannot delete column '%s' - at least one action must remain in the waterfall", columnName),
		ColumnID:   columnID,
		ColumnName: columnName,
	}
}

// NewColumnNotFoundError creates a new column not found error
func NewColumnNotFoundError(columnID string) *ColumnDeletionError {
	return &ColumnDeletionError{
		Code:       ErrorCodeColumnNotFound,
		Message:    "Column not found or already deleted",
		ColumnID:   columnID,
		ColumnName: "",
	}
}

// WaterfallGroupDependencyError is returned when columns outside the group depend on columns inside it.
type WaterfallGroupDependencyError struct {
	GroupID      string
	GroupName    string
	Dependencies []ColumnDependency // deduplicated by ColumnID
}

func (e *WaterfallGroupDependencyError) Error() string {
	return fmt.Sprintf(
		"Cannot delete waterfall group '%s' because %d column(s) outside the group depend on it",
		e.GroupName,
		len(e.Dependencies),
	)
}
