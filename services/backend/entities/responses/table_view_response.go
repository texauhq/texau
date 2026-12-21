package responses

import (
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// TableViewResponse represents a saved filter+sort configuration on a table.
type TableViewResponse struct {
	ID              string                 `json:"id"`
	Name            string                 `json:"name"`
	AdvancedFilter  map[string]interface{} `json:"advancedFilter"`
	SortBy          *string                `json:"sortBy,omitempty"`
	SortOrder       *string                `json:"sortOrder,omitempty"`
	CreatedByUserID *string                `json:"createdByUserId,omitempty"`
	CreatedAt       time.Time              `json:"createdAt"`
	UpdatedAt       time.Time              `json:"updatedAt"`
}

// ToTableViewResponse converts a TableView model to TableViewResponse
func ToTableViewResponse(view models.TableView) TableViewResponse {
	return TableViewResponse{
		ID:              view.ID,
		Name:            view.Name,
		AdvancedFilter:  map[string]interface{}(view.AdvancedFilter),
		SortBy:          view.SortBy,
		SortOrder:       view.SortOrder,
		CreatedByUserID: view.CreatedByUserID,
		CreatedAt:       view.CreatedAt,
		UpdatedAt:       view.UpdatedAt,
	}
}

// ToTableViewResponses converts a list of TableView models to responses.
func ToTableViewResponses(views models.TableViewList) []TableViewResponse {
	result := make([]TableViewResponse, 0, len(views))
	for _, view := range views {
		result = append(result, ToTableViewResponse(view))
	}
	return result
}
