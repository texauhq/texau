package responses

import "time"

// UpdateStatusResponse is the body of GET /api/v1/admin/update-status.
type UpdateStatusResponse struct {
	Current         string     `json:"current"`
	Latest          string     `json:"latest"` // "" when unknown
	UpdateAvailable bool       `json:"updateAvailable"`
	Security        bool       `json:"security"` // a newer release is marked [security]
	ReleaseURL      string     `json:"releaseUrl"`
	CheckedAt       *time.Time `json:"checkedAt"`
	Enabled         bool       `json:"enabled"`
}
