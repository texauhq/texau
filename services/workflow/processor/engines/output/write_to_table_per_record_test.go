package output

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/mocks"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

const (
	flatPrice      = `{"credits":{"basic":2}}`
	perRecordPrice = `{"credits":{"basic":0,"per_record":1}}`
)

func autoCol(id string, order int, dependsOn string) *entities.TableColumn {
	return &entities.TableColumn{
		ID: id, TableInstanceID: "tbl-dest", ColumnType: "processor", ColumnOrder: order,
		ProcessorConfig: strPtrOut(`{"run_settings":{"auto_trigger":true,"depends_on":[` + dependsOn + `]}}`),
	}
}

// waterfallCols is a waterfall with a flat and a second provider, plus an output column.
func waterfallCols(name string, order int, dependsOn, secondAction string) []*entities.TableColumn {
	group, parent := strPtrOut("grp-"+name), strPtrOut(name)
	return []*entities.TableColumn{
		{
			ID: name, ColumnType: "derived", ColumnOrder: order, WaterfallGroupID: group,
			DerivedConfig: strPtrOut(`{"formula":"coalesce({{` + name + `-p1}},{{` + name + `-p2}})","run_settings":{"auto_trigger":true,"depends_on":[` + dependsOn + `]}}`),
		},
		{ID: name + "-p1", ColumnType: "processor", ColumnOrder: order + 1, WaterfallGroupID: group, ParentColumnID: parent, ActionID: strPtrOut("act-flat")},
		// The action of this provider is only in its config.
		{
			ID: name + "-p2", ColumnType: "processor", ColumnOrder: order + 2, WaterfallGroupID: group, ParentColumnID: parent,
			ProcessorConfig: strPtrOut(`{"action_id":"` + secondAction + `"}`),
		},
		{ID: name + "-out", ColumnType: "static", ColumnOrder: order + 3, ParentColumnID: parent},
	}
}

type destRun struct {
	triggered []string
	jobs      []string
	events    map[string]entities.EventPayload
}

// runDestination writes column W of a new row in a table with cols and returns what was started.
func runDestination(t *testing.T, billing bool, cols []*entities.TableColumn, prices map[string]any) destRun {
	t.Helper()
	dm := mocks.NewMockDataManager(t)
	cm := mocks.NewMockRedisCacheManager(t)
	pub := &recordingEventPublisher{}
	cfg := &entities.Config{LogLevel: "error"}
	cfg.Features.BillingEnabled = billing
	eng := NewEngine(dm, cm, nil, nil, clients.NewLogger(cfg), cfg, nil)
	eng.SetEventPublisher(pub)

	all := append([]*entities.TableColumn{{ID: "W", ColumnType: "static"}}, cols...)
	dm.EXPECT().GetTableColumns(mock.Anything, "tbl-dest").Return(all, nil).Once()
	run := destRun{events: map[string]entities.EventPayload{}}
	dm.EXPECT().CreateJobQueue(mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		run.jobs = append(run.jobs, args.Get(1).(*entities.JobQueue).TargetColumns...)
	}).Return(nil).Maybe()
	for id, price := range prices {
		call := cm.EXPECT().GetActionRegistry(mock.Anything, id)
		if err, failed := price.(error); failed {
			call.Return(nil, err).Maybe()
		} else {
			call.Return(&entities.ActionRegistry{ID: id, PricingConfig: price.(string)}, nil).Maybe()
		}
	}

	req := &utils.ExecutionRequest{JobID: "job-1", UserID: "user-1", OrganizationID: "org-1", WorkspaceID: "ws-1"}
	var err error
	run.triggered, err = eng.fireDestinationAutoTriggers(context.Background(), req, "tbl-dest", "row-1", []string{"W"}, true, 1)
	require.NoError(t, err)
	published := []string{}
	for _, e := range pub.events {
		published = append(published, *e.payload.ColumnID)
		run.events[*e.payload.ColumnID] = e.payload
	}
	assert.ElementsMatch(t, run.triggered, published, "the returned columns are the started ones")
	assert.ElementsMatch(t, run.jobs, published, "no job is left queued without a run")
	return run
}

func TestWriteToTable_PerRecordWaterfallIsNotStarted(t *testing.T) {
	wf := []string{"WF", "WF-p1", "WF-p2", "WF-out"}

	for name, price := range map[string]any{
		"per record":                perRecordPrice,
		"per record, text amount":   `{"credits":{"per_record":"0.5"}}`,
		"per record, encoded twice": `"{\"credits\":{\"per_record\":1}}"`,
		"lookup fails":              errors.New("connection refused"),
	} {
		t.Run("as target: "+name, func(t *testing.T) {
			cols := append(waterfallCols("WF", 1, `"W"`, "act-second"), autoCol("X", 10, `"W"`))
			run := runDestination(t, true, cols, map[string]any{"act-flat": flatPrice, "act-second": price})
			assert.Equal(t, []string{"X"}, run.triggered)
			assert.ElementsMatch(t, wf, run.events["X"].SkipColumnIDs)
		})
	}

	t.Run("the only target", func(t *testing.T) {
		run := runDestination(t, true, waterfallCols("WF", 1, `"W"`, "act-second"), map[string]any{"act-flat": flatPrice, "act-second": perRecordPrice})
		assert.Empty(t, run.triggered)
	})

	t.Run("reached downstream, with a column behind it", func(t *testing.T) {
		cols := append(waterfallCols("WF", 2, `"X"`, "act-second"),
			autoCol("X", 1, `"W"`),
			autoCol("behind", 10, `"WF"`),       // only through the waterfall
			autoCol("behind-2", 11, `"behind"`), // a hop further
			autoCol("both", 12, `"WF","X"`),     // X reaches it too
		)
		run := runDestination(t, true, cols, map[string]any{"act-flat": flatPrice, "act-second": perRecordPrice})
		assert.Equal(t, []string{"X"}, run.triggered)
		assert.ElementsMatch(t, append([]string{"behind", "behind-2"}, wf...), run.events["X"].SkipColumnIDs)
	})

	t.Run("a column that was reached through it gets its own run", func(t *testing.T) {
		cols := append(waterfallCols("WF", 2, `"X"`, "act-second"),
			autoCol("X", 1, `"W"`),
			autoCol("Y", 10, `"W","WF"`),
		)
		run := runDestination(t, true, cols, map[string]any{"act-flat": flatPrice, "act-second": perRecordPrice})
		assert.Equal(t, []string{"X", "Y"}, run.triggered)
		assert.ElementsMatch(t, append([]string{"Y"}, wf...), run.events["X"].SkipColumnIDs)
		assert.ElementsMatch(t, wf, run.events["Y"].SkipColumnIDs)
	})

	t.Run("another waterfall runs whole", func(t *testing.T) {
		good := waterfallCols("OK", 20, `"X"`, "act-flat")
		// A provider that also reads the waterfall that is left out still belongs to its own one.
		good[1].ProcessorConfig = strPtrOut(`{"run_settings":{"auto_trigger":true,"depends_on":["WF"]}}`)
		cols := append(waterfallCols("WF", 2, `"X"`, "act-second"), autoCol("X", 1, `"W"`))
		run := runDestination(t, true, append(cols, good...), map[string]any{"act-flat": flatPrice, "act-second": perRecordPrice})
		assert.Equal(t, []string{"X"}, run.triggered)
		assert.ElementsMatch(t, wf, run.events["X"].SkipColumnIDs)
	})

	t.Run("behind a provider of the waterfall that runs", func(t *testing.T) {
		cols := append(waterfallCols("WF", 10, `"OK-p1"`, "act-second"), waterfallCols("OK", 1, `"W"`, "act-flat")...)
		cols = append(cols, autoCol("behind", 20, `"WF"`))
		run := runDestination(t, true, cols, map[string]any{"act-flat": flatPrice, "act-second": perRecordPrice})
		assert.Equal(t, []string{"OK"}, run.triggered)
		assert.ElementsMatch(t, append([]string{"behind"}, wf...), run.events["OK"].SkipColumnIDs)
	})

	t.Run("a datasource column behind it", func(t *testing.T) {
		ds := &entities.TableColumn{
			ID: "DS", ColumnType: "datasource", ColumnOrder: 10,
			DatasourceConfig: strPtrOut(`{"run_settings":{"auto_trigger":true,"depends_on":["WF"]}}`),
		}
		cols := append(waterfallCols("WF", 2, `"X"`, "act-second"), autoCol("X", 1, `"W"`), ds)
		run := runDestination(t, true, cols, map[string]any{"act-flat": flatPrice, "act-second": perRecordPrice})
		assert.ElementsMatch(t, append([]string{"DS"}, wf...), run.events["X"].SkipColumnIDs)
	})
}

func TestWriteToTable_OtherWaterfallsStartAsBefore(t *testing.T) {
	cols := func() []*entities.TableColumn {
		return append(waterfallCols("WF", 1, `"W"`, "act-second"), autoCol("behind", 10, `"WF"`))
	}
	for name, tc := range map[string]struct {
		billing bool
		second  any
	}{
		"flat price":              {true, flatPrice},
		"price cannot be read":    {true, "no json"},
		"action does not exist":   {true, fmt.Errorf("failed to get action_registry: %w", gorm.ErrRecordNotFound)},
		"self-host, per record":   {false, perRecordPrice},
		"self-host, lookup fails": {false, errors.New("connection refused")},
	} {
		t.Run(name, func(t *testing.T) {
			run := runDestination(t, tc.billing, cols(), map[string]any{"act-flat": flatPrice, "act-second": tc.second})
			assert.Equal(t, []string{"WF"}, run.triggered)
			assert.Empty(t, run.events["WF"].SkipColumnIDs)
		})
	}
}
