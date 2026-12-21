package workflow

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

func TestSkipSendOnce(t *testing.T) {
	slackID := "019e0019-0003-7000-8000-000000000001"
	otherID := "019e0019-0003-7000-8000-000000000002"
	slack := &entities.TableColumn{ID: "col-slack", ActionID: &slackID}
	other := &entities.TableColumn{ID: "col-other", ActionID: &otherID}
	done := &entities.CellData{ProcessingStatus: "completed"}
	failed := &entities.CellData{ProcessingStatus: "failed"}
	comp := "completed"
	fail := "failed"
	queued := func(job string, from *string) *entities.CellData {
		return &entities.CellData{ProcessingStatus: "queued", JobID: job, QueuedFromStatus: from}
	}
	up := "col-up"
	self := "col-slack"

	tests := []struct {
		name    string
		col     *entities.TableColumn
		cell    *entities.CellData
		payload *entities.EventPayload
		want    bool
	}{
		{"completed, other column targeted", slack, done, &entities.EventPayload{ColumnID: &up}, true},
		{"completed, whole table run", slack, done, &entities.EventPayload{}, true},
		{"ColumnID is the slack column", slack, done, &entities.EventPayload{ColumnID: &self}, false},
		{"ColumnIDs is only the slack column", slack, done, &entities.EventPayload{ColumnIDs: []string{"col-slack"}}, false},
		{"multi-column list with slack", slack, done, &entities.EventPayload{ColumnIDs: []string{"col-up", "col-slack"}}, true},
		{"queued by this job from completed", slack, queued("j1", &comp), &entities.EventPayload{JobId: "j1"}, true},
		{"queued from failed", slack, queued("j1", &fail), &entities.EventPayload{JobId: "j1"}, false},
		{"queued from completed, targeted", slack, queued("j1", &comp), &entities.EventPayload{JobId: "j1", ColumnIDs: []string{"col-slack"}}, false},
		{"queued by another job", slack, queued("j2", &comp), &entities.EventPayload{JobId: "j1"}, false},
		{"queued, no from status", slack, queued("j1", nil), &entities.EventPayload{JobId: "j1"}, false},
		{"failed cell", slack, failed, &entities.EventPayload{ColumnID: &up}, false},
		{"missing cell", slack, nil, &entities.EventPayload{ColumnID: &up}, false},
		{"non-slack action", other, done, &entities.EventPayload{ColumnID: &up}, false},
		{"no action id", &entities.TableColumn{ID: "x"}, done, &entities.EventPayload{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, skipSendOnce(tt.col, tt.cell, tt.payload))
		})
	}
}

func TestSendOnceCacheEntry(t *testing.T) {
	from := "completed"
	cell := &entities.CellData{ProcessingStatus: "queued", QueuedFromStatus: &from, Value: "ts-1"}
	e := sendOnceCacheEntry(cell)
	assert.Equal(t, "completed", e.CellData.ProcessingStatus)
	assert.Equal(t, "ts-1", e.Value)
	assert.Equal(t, "queued", cell.ProcessingStatus, "original is not mutated")
}
