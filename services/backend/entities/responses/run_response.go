package responses

import "time"

// RunEstimateLookup is the provider bill on the user's own key. Empty on the legacy money model.
type RunEstimateLookup struct {
	Provider string  `json:"provider"`
	Credits  float64 `json:"credits"`
}

// RunEstimateResponse is the body of POST /tables/:tableId/run-estimate.
// Credits is the TexAu charge for enrichment. Actions (infra work) are not part of a run.
type RunEstimateResponse struct {
	WillRun   int                 `json:"willRun"`
	Skipped   int                 `json:"skipped"`
	CacheHits int                 `json:"cacheHits"`
	Credits   float64             `json:"credits"`
	Lookups   []RunEstimateLookup `json:"lookups"`
	AiUsd     float64             `json:"aiUsd"`
}

// ActiveJobColumnProgress is the cell-level progress of one column within an active job.
type ActiveJobColumnProgress struct {
	Done    int `json:"done"`
	Total   int `json:"total"`
	Found   int `json:"found"`
	NoMatch int `json:"noMatch"`
	Failed  int `json:"failed"`
	NotRun  int `json:"notRun"`
}

// ActiveJob is a queued or running job of a table.
type ActiveJob struct {
	JobID     string                             `json:"jobId"`
	ColumnIDs []string                           `json:"columnIds"`
	StartedAt time.Time                          `json:"startedAt"`
	Done      int                                `json:"done"`
	Total     int                                `json:"total"`
	Columns   map[string]ActiveJobColumnProgress `json:"columns,omitempty"`
}

// ActiveJobsResponse is the body of GET /tables/:tableId/jobs/active.
type ActiveJobsResponse struct {
	Jobs []ActiveJob `json:"jobs"`
}

// ColumnStat is the count of empty and failed cells in one column.
type ColumnStat struct {
	Empty  int `json:"empty"`
	Failed int `json:"failed"`
}

// ColumnStatsResponse is the body of GET /tables/:tableId/column-stats, keyed by column id.
type ColumnStatsResponse struct {
	Columns map[string]ColumnStat `json:"columns"`
}
