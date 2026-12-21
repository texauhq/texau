package responses

// MilestoneProgressItem represents a single milestone's progress
type MilestoneProgressItem struct {
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
	Description string `json:"description"`
	Credits     int32  `json:"credits"`
	Completed   bool   `json:"completed"`
}

// MilestoneProgressResponse represents the response for progress-milestone endpoint
type MilestoneProgressResponse struct {
	Milestones []MilestoneProgressItem `json:"milestones"`
}
