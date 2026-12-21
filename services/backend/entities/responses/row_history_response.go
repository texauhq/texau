package responses

import (
	"encoding/json"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// RowHistoryItem is one recorded cell change. OldValue and NewValue are JSON null when absent.
type RowHistoryItem struct {
	ID         string          `json:"id"`
	ColumnID   string          `json:"columnId"`
	RowVersion int             `json:"rowVersion"`
	OldValue   json.RawMessage `json:"oldValue"`
	NewValue   json.RawMessage `json:"newValue"`
	Actor      models.Actor    `json:"actor"`
	Source     string          `json:"source"`
	CreatedAt  time.Time       `json:"createdAt"`
}

// RowHistoryResponse is the response body for GET /tables/:tableId/rows/:rowId/history, newest first.
type RowHistoryResponse struct {
	Items []RowHistoryItem `json:"items"`
	Page  int              `json:"page"`
	Limit int              `json:"limit"`
	Total int              `json:"total"`
}
