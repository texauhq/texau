package models

import "time"

// RunLogFilter narrows the workspace run log. Empty strings mean "any".
type RunLogFilter struct {
	TableID    string
	UserID     string
	BilledOnly bool // only runs that used credits
	Limit      int
	Offset     int
}

// RunLogUser is the person who started a run.
type RunLogUser struct {
	ID        string  `json:"id"`
	Email     string  `json:"email"`
	FirstName string  `json:"firstName"`
	LastName  string  `json:"lastName"`
	AvatarURL *string `json:"avatarUrl,omitempty"`
}

// RunLogColumn is one column a run targeted.
type RunLogColumn struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// RunLogEntry is one run: all JobQueue batches created by one run request.
// Row counts are per row: a row is found when any target cell got a value,
// failed when none did and one failed, not found otherwise once processed.
type RunLogEntry struct {
	ID             string         `json:"id"` // id of the first batch job
	JobIDs         []string       `json:"jobIds"`
	StartedAt      time.Time      `json:"startedAt"`
	CompletedAt    *time.Time     `json:"completedAt,omitempty"`
	Status         string         `json:"status"` // running | failed | cancelled | completed
	JobType        string         `json:"jobType"`
	TargetType     string         `json:"targetType"`
	ScheduledJobID *string        `json:"scheduledJobId,omitempty"`
	TableID        string         `json:"tableId"`
	TableName      string         `json:"tableName"`
	TableDeleted   bool           `json:"tableDeleted"`
	User           *RunLogUser    `json:"user,omitempty"`
	Columns        []RunLogColumn `json:"columns"`
	Rows           int            `json:"rows"`
	Found          int            `json:"found"`
	NotFound       int            `json:"notFound"`
	Failed         int            `json:"failed"`
	CreditsUsed    float64        `json:"creditsUsed"`
	ErrorMessage   *string        `json:"errorMessage,omitempty"`
}
