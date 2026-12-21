package responses

import "github.com/texauhq/texau-v3-workflows/services/backend/entities/models"

type SubscriptionStatusResponse struct {
	Status       string                       `json:"status"`
	Term         string                       `json:"term"`
	Plan         *SubscriptionPlanInfo        `json:"plan,omitempty"`
	Entitlements *models.WorkspaceEntitlement `json:"entitlements,omitempty"`
}

type SubscriptionPlanInfo struct {
	Key         string `json:"key"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

// The MCP client can also connect to a metered server.
type CreditsBucket struct {
	Total, Used, Available float64
}

type CreditBalanceResponse struct {
	TotalCredits, UsedCredits, AvailableCredits float64
	Total, Used, Available, InFlightUsage       float64
	Recurring, Addon                            CreditsBucket
}
