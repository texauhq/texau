package responses

import "time"

// AgentColumnInfo is what the server derives about a column for a personal access token. It
// comes from services.ComputeAgentColumnInsights and never carries configuration.
type AgentColumnInfo struct {
	// AgentRunnable is true when a token may run this column, reach it through a run or a
	// write, or change it. Only plain and formula columns, waterfall parents, and actions on
	// the enrichment allow-list qualify.
	AgentRunnable bool
	// BlockedReason is a short code saying why AgentRunnable is false.
	BlockedReason string
	// AutoRun is true when the column's run settings have auto_trigger on.
	AutoRun bool
	// Runnable is true when the column has an engine that does work (not a plain column).
	Runnable bool
	// DependsOn lists ids of columns of the same table this column reads.
	DependsOn []string
}

// AgentColumnResponse is a column as a personal access token sees it: schema and
// server-derived facts, no configuration.
type AgentColumnResponse struct {
	ID                 string    `json:"id"`
	ColumnName         string    `json:"columnName"`
	DisplayName        string    `json:"displayName"`
	ColumnType         string    `json:"columnType"`
	DataType           string    `json:"dataType"`
	DataSemanticType   *string   `json:"dataSemanticType,omitempty"`
	ColumnOrder        int       `json:"columnOrder"`
	IsVisible          bool      `json:"isVisible"`
	IsRequired         bool      `json:"isRequired"`
	IsHiddenByDefault  bool      `json:"isHiddenByDefault"`
	ActionID           *string   `json:"actionId,omitempty"`
	ParentColumnID     *string   `json:"parentColumnId,omitempty"`
	WaterfallGroupID   *string   `json:"waterfallGroupId,omitempty"`
	Credits            *float64  `json:"credits,omitempty"`
	IsCrm              *bool     `json:"isCrm,omitempty"`
	Runnable           bool      `json:"runnable"`
	AutoRun            bool      `json:"autoRun"`
	AgentRunnable      bool      `json:"agentRunnable"`
	AgentBlockedReason string    `json:"agentBlockedReason,omitempty"`
	DependsOn          []string  `json:"dependsOn"`
	CreatedAt          time.Time `json:"createdAt"`
	UpdatedAt          time.Time `json:"updatedAt"`
}

// AgentTableResponse is a table as a personal access token sees it.
type AgentTableResponse struct {
	ID                  string                `json:"id"`
	Name                string                `json:"name"`
	Description         *string               `json:"description,omitempty"`
	DefaultRowLimit     *int                  `json:"defaultRowLimit,omitempty"`
	MaxRowLimit         *int                  `json:"maxRowLimit,omitempty"`
	IsActive            bool                  `json:"isActive"`
	Status              string                `json:"status"`
	HasScheduler        bool                  `json:"hasScheduler"`
	HasWebhook          bool                  `json:"hasWebhook"`
	CreditCostEstimate  float64               `json:"creditCostEstimate"`
	TotalCreditConsumed *float64              `json:"totalCreditConsumed"`
	IsFavorite          bool                  `json:"isFavorite"`
	CreatedAt           time.Time             `json:"createdAt"`
	UpdatedAt           time.Time             `json:"updatedAt"`
	RowCount            int                   `json:"rowCount"`
	ColumnCount         int                   `json:"columnCount"`
	WorkbookID          *string               `json:"workbookId,omitempty"`
	WorkbookOrder       int                   `json:"workbookOrder"`
	WorkbookName        string                `json:"workbookName,omitempty"`
	Columns             []AgentColumnResponse `json:"columns"`
}

// AgentSafeTable returns the part of a table response a personal access token may read: the
// table's identity, counts and column schema. It is an allow-list of fields: column configs
// (which can hold decrypted HTTP headers, API keys, prompts and auth), validation rules,
// waterfall settings, table settings, saved views and the createdBy/updatedBy users (other
// members' emails) are left out. The input is not modified.
func AgentSafeTable(in *TableResponse, infos map[string]AgentColumnInfo) *AgentTableResponse {
	if in == nil {
		return nil
	}
	out := &AgentTableResponse{
		ID:                  in.ID,
		Name:                in.Name,
		Description:         in.Description,
		DefaultRowLimit:     in.DefaultRowLimit,
		MaxRowLimit:         in.MaxRowLimit,
		IsActive:            in.IsActive,
		Status:              in.Status,
		HasScheduler:        in.HasScheduler,
		HasWebhook:          in.HasWebhook,
		CreditCostEstimate:  in.CreditCostEstimate,
		TotalCreditConsumed: in.TotalCreditConsumed,
		IsFavorite:          in.IsFavorite,
		CreatedAt:           in.CreatedAt,
		UpdatedAt:           in.UpdatedAt,
		RowCount:            in.RowCount,
		ColumnCount:         in.ColumnCount,
		WorkbookID:          in.WorkbookID,
		WorkbookOrder:       in.WorkbookOrder,
		WorkbookName:        in.WorkbookName,
		Columns:             make([]AgentColumnResponse, 0, len(in.Columns)),
	}
	for _, c := range in.Columns {
		out.Columns = append(out.Columns, AgentSafeColumn(c, infos[c.ID]))
	}
	return out
}

// AgentSafeColumn returns a column's schema and server-derived facts without any of its
// configuration. A column with no verdict (zero info) is reported as not runnable by a token.
func AgentSafeColumn(c ColumnResponse, info AgentColumnInfo) AgentColumnResponse {
	reason := info.BlockedReason
	if !info.AgentRunnable && reason == "" {
		reason = "unknown"
	}
	deps := info.DependsOn
	if deps == nil {
		deps = []string{}
	}
	return AgentColumnResponse{
		ID:                 c.ID,
		ColumnName:         c.ColumnName,
		DisplayName:        c.DisplayName,
		ColumnType:         c.ColumnType,
		DataType:           c.DataType,
		DataSemanticType:   c.DataSemanticType,
		ColumnOrder:        c.ColumnOrder,
		IsVisible:          c.IsVisible,
		IsRequired:         c.IsRequired,
		IsHiddenByDefault:  c.IsHiddenByDefault,
		ActionID:           c.ActionID,
		ParentColumnID:     c.ParentColumnID,
		WaterfallGroupID:   c.WaterfallGroupID,
		Credits:            c.Credits,
		IsCrm:              c.IsCrm,
		Runnable:           info.Runnable,
		AutoRun:            info.AutoRun,
		AgentRunnable:      info.AgentRunnable,
		AgentBlockedReason: reason,
		DependsOn:          deps,
		CreatedAt:          c.CreatedAt,
		UpdatedAt:          c.UpdatedAt,
	}
}
