package models

// ActionFillRate is how often an action found data in a recent window.
// FillRate = Found / (Found + NotFound); failed calls are counted apart.
type ActionFillRate struct {
	ActionID     string  `json:"actionId" gorm:"column:action_id"`
	ActionKey    string  `json:"actionKey" gorm:"column:action_key"`
	ActionName   string  `json:"actionName" gorm:"column:action_name"`
	ProviderName *string `json:"providerName,omitempty" gorm:"column:provider_name"`
	Attempts     int     `json:"attempts" gorm:"column:attempts"`
	Found        int     `json:"found" gorm:"column:found"`
	NotFound     int     `json:"notFound" gorm:"column:not_found"`
	Failed       int     `json:"failed" gorm:"column:failed"`
	FillRate     float64 `json:"fillRate" gorm:"column:fill_rate"` // 0..1
}
